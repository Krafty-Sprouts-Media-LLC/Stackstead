// Package fleet is the control server's side of the helper connection: the
// one-time /join endpoint and (in hub.go) the long-lived /connect socket.
package fleet

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/metrics"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/pki"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/servers"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// JoinAttempts failed joins are allowed from one address per JoinWindow
// (#47); a successful join clears the address's count. Only failures count
// (#1138): adding many servers from one network at once is not a failure.
// JoinsAtOnce bounds the joins running at once from one address: guesses
// sent together can pass the failure limit by at most that many, still a
// handful against a code's 40 bits.
const (
	JoinAttempts = 10
	JoinWindow   = 10 * time.Minute
	JoinsAtOnce  = 32
)

// joinGate keeps the join limits per address: failures within JoinWindow
// and joins running now. Both are checked and a place taken under one lock.
type joinGate struct {
	now     func() time.Time
	mu      sync.Mutex
	failed  map[string][]time.Time
	running map[string]int
}

func newJoinGate(now func() time.Time) *joinGate {
	return &joinGate{now: now, failed: map[string][]time.Time{}, running: map[string]int{}}
}

// Refusals for the join limits, in the message style.
const (
	joinsFailedMsg = "Too many joins failed from this address. Nothing was changed, and your join codes still work. Wait 10 minutes, then run the join command again."
	joinsBusyMsg   = "Too many servers are joining from this address at the same moment. Nothing was changed, and your join codes still work. Wait a few seconds, then run the join command again."
)

// begin takes a place for a join from addr, or returns why it is refused.
func (g *joinGate) begin(addr string) string {
	g.mu.Lock()
	defer g.mu.Unlock()
	cut := g.now().Add(-JoinWindow)
	kept := g.failed[addr][:0]
	for _, t := range g.failed[addr] {
		if t.After(cut) {
			kept = append(kept, t)
		}
	}
	if len(kept) == 0 {
		delete(g.failed, addr)
	} else {
		g.failed[addr] = kept
	}
	switch {
	case len(kept) >= JoinAttempts:
		return joinsFailedMsg
	case g.running[addr] >= JoinsAtOnce:
		return joinsBusyMsg
	}
	g.running[addr]++
	return ""
}

// end gives the place back. A failure counts against addr; a success
// clears its failures.
func (g *joinGate) end(addr string, failed bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.running[addr]--; g.running[addr] <= 0 {
		delete(g.running, addr)
	}
	if failed {
		g.failed[addr] = append(g.failed[addr], g.now())
	} else {
		delete(g.failed, addr)
	}
}

// HelperCertTTL is how long a helper's certificate is valid.
const HelperCertTTL = 90 * 24 * time.Hour

// Deps are the fleet's collaborators.
type Deps struct {
	Pool            *pgxpool.Pool
	Servers         *servers.Store
	CA              *pki.CA
	HelperPublicURL string
	// HelperURL, if set, gives the live helper address and wins over
	// HelperPublicURL: it follows the dashboard when that moves (issue 882).
	HelperURL func() string
	// HelperOlderURLs, if set, lists the older helper addresses
	// (https://host:port) that still reach the control server, and its IP
	// (#965). They go to helpers with the current address, as a last resort
	// (issue 955).
	HelperOlderURLs func() []string
	Now             func() time.Time
	MetricsInterval time.Duration
	Logf            func(string, ...any)
	// StoppedCleaner, if set, hides a part's secrets in the last lines of a
	// copy that stopped before they are stored (#1014).
	StoppedCleaner metrics.StoppedCleaner
	// OnMessage receives every helper message the hub does not handle itself
	// (actual state, job results, logs...). It runs on the connection's read
	// loop, so it must not block.
	OnMessage func(ctx context.Context, serverID uuid.UUID, env proto.Envelope)
	// OnFrame receives a helper's binary frames (database tunnel bytes).
	OnFrame func(serverID uuid.UUID, streamID uint32, p []byte)
	// OnHello is told each time a helper connects (after joining, after a
	// restart), once its hello is stored. It must not block.
	OnHello func(serverID uuid.UUID)
	// OnGone is told each time a helper's connection ends (dropped, or
	// replaced by a newer one): the helper ended its terminals with it.
	OnGone func(serverID uuid.UUID)
	// OnAddress is told when a server connects from a new public address
	// (not its first), so the DNS records made for it can follow (#1082).
	// It must not block.
	OnAddress func(serverID uuid.UUID)
	// PingInterval and PingTimeout: the hub pings each helper this often
	// and drops one that does not answer in time (#47). Defaults 30 s and
	// 20 s.
	PingInterval time.Duration
	PingTimeout  time.Duration
}

var errCodeInvalid = errors.New("This join code was already used or has expired. Create a new one in Servers, Add server.") //nolint:staticcheck // user-facing sentence

func writeErr(w http.ResponseWriter, status int, code, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"code": code, "message": msg}})
}

// helperURL is the address helpers should dial right now.
func (d Deps) helperURL() string {
	if d.HelperURL != nil {
		return d.HelperURL()
	}
	return d.HelperPublicURL
}

// connectURL turns https://host:port into wss://host:port/connect.
func connectURL(helperPublicURL string) string {
	u, err := url.Parse(helperPublicURL)
	if err != nil {
		return ""
	}
	u.Scheme = "wss"
	u.Path = "/connect"
	return u.String()
}

// JoinHandler serves POST /join on the helper port. With a valid, unused join
// code it creates the server, signs the helper's certificate request and
// records Activity, all in one transaction; a failed join leaves the code usable.
// Failed joins are limited per address (JoinAttempts per JoinWindow), so
// codes cannot be guessed at speed.
func JoinHandler(d Deps) http.Handler {
	now := d.Now
	if now == nil {
		now = time.Now
	}
	gate := newJoinGate(now)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		addr := r.RemoteAddr
		if host, _, err := net.SplitHostPort(addr); err == nil {
			addr = host
		}
		if why := gate.begin(addr); why != "" {
			wait := int(JoinWindow.Seconds())
			if why == joinsBusyMsg {
				wait = 5
			}
			w.Header().Set("Retry-After", strconv.Itoa(wait))
			writeErr(w, http.StatusTooManyRequests, "rate_limited", why)
			return
		}
		failed := true // a request the helper got wrong counts; a fault here does not
		defer func() { gate.end(addr, failed) }()
		var req proto.JoinRequest
		if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&req); err != nil {
			writeErr(w, 400, "invalid", "The helper sent a request the control server could not read.")
			return
		}
		res, err := join(r.Context(), d, req)
		switch {
		case errors.Is(err, errCodeInvalid):
			writeErr(w, 422, "invalid", err.Error())
		case errors.Is(err, errBadCSR):
			writeErr(w, 422, "invalid", "The helper sent an invalid certificate request. Run the join command again.")
		case err != nil:
			failed = false
			if d.Logf != nil {
				d.Logf("helper join failed: %v", err)
			}
			writeErr(w, 500, "internal", "Something went wrong on the control server. It has been logged.")
		default:
			failed = false
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(res)
		}
	})
}

var errBadCSR = errors.New("bad certificate request")

func join(ctx context.Context, d Deps, req proto.JoinRequest) (proto.JoinResponse, error) {
	tx, err := d.Pool.Begin(ctx)
	if err != nil {
		return proto.JoinResponse{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	codeHash := tenancy.HashToken(servers.NormalizeCode(req.Code))
	var wsID uuid.UUID
	var name string
	err = tx.QueryRow(ctx,
		`select workspace_id, server_name from join_codes
		 where code_hash = $1 and used_at is null and expires_at > now() for update`, codeHash).Scan(&wsID, &name)
	if errors.Is(err, pgx.ErrNoRows) {
		return proto.JoinResponse{}, errCodeInvalid
	}
	if err != nil {
		return proto.JoinResponse{}, err
	}

	id := uuid.Must(uuid.NewV7())
	certPEM, serial, err := d.CA.SignHelperCSR([]byte(req.CSRPEM), id, HelperCertTTL)
	if err != nil {
		return proto.JoinResponse{}, errBadCSR
	}
	h := req.Hello
	if _, err := tx.Exec(ctx,
		`insert into servers (id, workspace_id, name, hostname, os, os_version, arch, cpu_count, mem_total_bytes,
		 disk_total_bytes, agent_version, cert_serial) values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)`,
		id, wsID, name, h.Hostname, h.OS, h.OSVersion, h.Arch, h.CPUCount, int64(h.MemTotalBytes), int64(h.DiskTotalBytes),
		h.AgentVersion, serial); err != nil {
		return proto.JoinResponse{}, err
	}
	if _, err := tx.Exec(ctx, `update join_codes set used_at = now(), server_id = $2 where code_hash = $1`, codeHash, id); err != nil {
		return proto.JoinResponse{}, err
	}
	label := "Helper on " + h.Hostname
	if h.Hostname == "" {
		label = "Helper"
	}
	if err := activity.Insert(ctx, tx, activity.Entry{
		WorkspaceID: &wsID, ActorKind: "system", ActorLabel: label, Action: "server.join",
		Summary: "Server " + name + " joined", TargetKind: "server", TargetID: id.String(),
	}); err != nil {
		return proto.JoinResponse{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return proto.JoinResponse{}, err
	}
	return proto.JoinResponse{ServerID: id.String(), CertPEM: string(certPEM), CAPEM: string(d.CA.CertPEM()), ConnectURL: connectURL(d.helperURL())}, nil
}
