// Tests for the helper join endpoint.
package fleet_test

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/fleet"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/pki"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/servers"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type joinEnv struct {
	pool  *pgxpool.Pool
	reg   *actions.Registry
	deps  fleet.Deps
	srv   *httptest.Server
	ws    uuid.UUID
	store *servers.Store
}

func newJoinEnv(t *testing.T) *joinEnv {
	t.Helper()
	ctx := context.Background()
	pool := dbtest.New(t)
	box, _ := secrets.LoadOrCreateKey(filepath.Join(t.TempDir(), "k"))
	ca, _ := pki.LoadOrCreateCA(ctx, pool, box)
	ws, _ := tenancy.NewStore(pool).CreateWorkspace(ctx, pool, "Harbour & Pine Studio")
	store := servers.NewStore(pool)
	reg := actions.NewRegistry(pool)
	servers.RegisterActions(reg, servers.ActionDeps{Store: store, CA: ca, PublicURL: "https://c.example", HelperPublicURL: "https://c.example:7443"})
	d := fleet.Deps{Pool: pool, Servers: store, CA: ca, HelperPublicURL: "https://c.example:7443", Now: time.Now, MetricsInterval: 15 * time.Second}
	mux := http.NewServeMux()
	mux.Handle("POST /join", fleet.JoinHandler(d))
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return &joinEnv{pool: pool, reg: reg, deps: d, srv: srv, ws: ws.ID, store: store}
}

func (e *joinEnv) code(t *testing.T, name string) string {
	t.Helper()
	raw, _ := json.Marshal(map[string]any{"name": name})
	out, err := e.reg.Execute(context.Background(), "server.join_code.create", actions.Call{
		Actor: actions.Actor{Kind: actions.ActorPerson, Label: "k", Role: tenancy.RoleOwner}, WorkspaceID: e.ws, Input: raw})
	if err != nil {
		t.Fatal(err)
	}
	return out.(map[string]any)["code"].(string)
}

func csrPEM(t *testing.T) string {
	t.Helper()
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	der, _ := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{}, key)
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: der}))
}

func (e *joinEnv) join(t *testing.T, code string) (int, proto.JoinResponse, string) {
	t.Helper()
	body, _ := json.Marshal(proto.JoinRequest{Code: code, CSRPEM: csrPEM(t), Hello: proto.Hello{Hostname: "edge-01.lon", OS: "linux", OSVersion: "Debian 12", Arch: "amd64", CPUCount: 4, MemTotalBytes: 8 << 30, DiskTotalBytes: 160 << 30, AgentVersion: "0.1.0"}})
	res, err := http.Post(e.srv.URL+"/join", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	var raw map[string]any
	_ = json.NewDecoder(res.Body).Decode(&raw)
	var jr proto.JoinResponse
	b, _ := json.Marshal(raw)
	_ = json.Unmarshal(b, &jr)
	msg := ""
	if er, ok := raw["error"].(map[string]any); ok {
		msg, _ = er["message"].(string)
	}
	return res.StatusCode, jr, msg
}

func TestJoin_HappyPath_CreatesServerAndActivity(t *testing.T) {
	e := newJoinEnv(t)
	code := e.code(t, "edge-01")
	status, jr, msg := e.join(t, strings.ToLower(code))
	if status != 200 {
		t.Fatalf("join = %d %s", status, msg)
	}
	if jr.ConnectURL != "wss://c.example:7443/connect" || !strings.Contains(jr.CAPEM, "BEGIN CERTIFICATE") || !strings.Contains(jr.CertPEM, "BEGIN CERTIFICATE") {
		t.Fatalf("join response = %+v", jr)
	}
	id := uuid.MustParse(jr.ServerID)
	s, err := e.store.Get(context.Background(), e.ws, id)
	if err != nil || s.Name != "edge-01" || s.Hostname != "edge-01.lon" || s.CPUCount != 4 || s.CertSerial == "" || s.OSVersion != "Debian 12" {
		t.Fatalf("server = %+v, %v", s, err)
	}
	b, _ := pem.Decode([]byte(jr.CertPEM))
	cert, _ := x509.ParseCertificate(b.Bytes)
	if got, _ := pki.ServerIDFromCert(cert); got != id || cert.SerialNumber.Text(16) != s.CertSerial {
		t.Fatalf("cert id %v serial %s, server %v %s", got, cert.SerialNumber.Text(16), id, s.CertSerial)
	}
	var summary, label string
	_ = e.pool.QueryRow(context.Background(), `select summary, actor_label from activity where action = 'server.join'`).Scan(&summary, &label)
	if summary != "Server edge-01 joined" || label != "Helper on edge-01.lon" {
		t.Fatalf("activity = %q by %q", summary, label)
	}
}

func TestJoin_CodeReuseRejected(t *testing.T) {
	e := newJoinEnv(t)
	code := e.code(t, "edge-01")
	if status, _, _ := e.join(t, code); status != 200 {
		t.Fatal("first join failed")
	}
	status, _, msg := e.join(t, code)
	if status != 422 || msg != "This join code was already used or has expired. Create a new one in Servers, Add server." {
		t.Fatalf("reuse = %d %q", status, msg)
	}
	var n int
	_ = e.pool.QueryRow(context.Background(), `select count(*) from servers`).Scan(&n)
	if n != 1 {
		t.Fatalf("%d servers, want 1", n)
	}
}

func TestJoin_ExpiredCodeRejected(t *testing.T) {
	e := newJoinEnv(t)
	code := e.code(t, "edge-01")
	_, _ = e.pool.Exec(context.Background(), `update join_codes set expires_at = now() - interval '1 second'`)
	if status, _, _ := e.join(t, code); status != 422 {
		t.Fatalf("expired join = %d, want 422", status)
	}
}

func TestJoin_BadCSRRejectedAndCodeKept(t *testing.T) {
	e := newJoinEnv(t)
	code := e.code(t, "edge-01")
	body, _ := json.Marshal(proto.JoinRequest{Code: code, CSRPEM: "garbage"})
	res, _ := http.Post(e.srv.URL+"/join", "application/json", bytes.NewReader(body))
	_ = res.Body.Close()
	if res.StatusCode != 422 {
		t.Fatalf("bad csr = %d", res.StatusCode)
	}
	if status, _, msg := e.join(t, code); status != 200 {
		t.Fatalf("code was consumed by a failed join: %d %s", status, msg)
	}
}

// A server that joins after the control server moved is sent to the new
// helper address, never the install-time one (issue 882).
func TestJoin_UsesTheCurrentHelperAddress(t *testing.T) {
	e := newJoinEnv(t)
	d := e.deps
	d.HelperURL = func() string { return "https://panel.example.com:7443" }
	mux := http.NewServeMux()
	mux.Handle("POST /join", fleet.JoinHandler(d))
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	e.srv = srv
	status, jr, msg := e.join(t, e.code(t, "edge-02"))
	if status != 200 || jr.ConnectURL != "wss://panel.example.com:7443/connect" {
		t.Fatalf("join = %d %s %+v", status, msg, jr)
	}
}

// #47: join codes cannot be guessed at speed. After JoinAttempts failed
// joins from one address, that address waits, even with a good code.
func TestJoin_FailedAttemptsPerAddressAreLimited(t *testing.T) {
	e := newJoinEnv(t)
	for i := range fleet.JoinAttempts {
		if status, _, _ := e.join(t, "WRONG-CODE-"+strconv.Itoa(i)); status != 422 {
			t.Fatalf("attempt %d = %d, want 422", i+1, status)
		}
	}
	code := e.code(t, "edge-01")
	status, _, msg := e.join(t, code)
	if status != http.StatusTooManyRequests || !strings.Contains(msg, "Wait") {
		t.Fatalf("join after %d failures = %d %q, want 429", fleet.JoinAttempts, status, msg)
	}
}

// A successful join clears the address's failures: adding many servers
// from one network, with a typo now and then, keeps working.
func TestJoin_SuccessClearsFailures(t *testing.T) {
	e := newJoinEnv(t)
	for round := range 3 {
		for i := range fleet.JoinAttempts - 1 {
			_, _, _ = e.join(t, "WRONG-"+strconv.Itoa(round)+"-"+strconv.Itoa(i))
		}
		if status, _, msg := e.join(t, e.code(t, "edge-"+strconv.Itoa(round))); status != 200 {
			t.Fatalf("round %d: good join = %d %s", round, status, msg)
		}
	}
}

// #1138: only failed joins count. Adding more servers than the limit from
// one network at once (a script, or a fleet behind one NAT) all succeed.
func TestJoin_SuccessfulJoinsAreNotLimited(t *testing.T) {
	e := newJoinEnv(t)
	n := fleet.JoinAttempts + 5
	codes := make([]string, n)
	for i := range codes {
		codes[i] = e.code(t, "edge-"+strconv.Itoa(i))
	}
	type answer struct {
		status int
		msg    string
	}
	answers := make(chan answer, n)
	start := make(chan struct{})
	for _, c := range codes {
		go func() {
			<-start
			status, _, msg := e.join(t, c)
			answers <- answer{status, msg}
		}()
	}
	close(start)
	for range n {
		if a := <-answers; a.status != 200 {
			t.Fatalf("one of %d joins at once = %d %q: successful joins counted against the failure limit", n, a.status, a.msg)
		}
	}
}

// The 429 after failures says joins failed; it is not given for joins that did not.
func TestJoin_TheLimitSaysJoinsFailed(t *testing.T) {
	e := newJoinEnv(t)
	for i := range fleet.JoinAttempts {
		_, _, _ = e.join(t, "WRONG-"+strconv.Itoa(i))
	}
	status, _, msg := e.join(t, e.code(t, "edge-01"))
	if status != http.StatusTooManyRequests || !strings.Contains(msg, "failed") {
		t.Fatalf("join after failures = %d %q", status, msg)
	}
}
