// Package sftpaccess is the control server's side of SFTP to one volume
// (issue #815, decision 0021): an owner or admin turns it on for one volume
// of one part, which makes a sign-in for it (a key pair, or a password)
// shown once, and a host key of its own; it ends after 7 days, or when it is
// turned off. The server's helper runs the SFTP container from the desired
// state (ForServer), and what it says is recorded in Activity (Recorder).
package sftpaccess

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"
	"golang.org/x/crypto/ssh"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/filesvc"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// Lasts is how long SFTP stays on: then it ends by itself (decision 0021,
// question 2).
const Lasts = 7 * 24 * time.Hour

// Auth ways.
const (
	AuthKey      = "key"
	AuthPassword = "password"
)

// passwordLen is a made password's length (decision 0021, "Sign-in").
const passwordLen = 24

// ErrOldHelper refuses SFTP on a server whose helper doesn't run it.
var ErrOldHelper = actions.Invalid("Update this server's helper to use SFTP. Its helper is from before SFTP, so nothing was turned on.")

// Access is one volume's SFTP while it is on.
type Access struct {
	ID          uuid.UUID
	WorkspaceID uuid.UUID
	ServiceID   uuid.UUID
	ServerID    uuid.UUID
	Volume      string // the volume's name in the part's settings
	ReadOnly    bool
	Port        int
	User        string
	Auth        string
	Fingerprint string
	Until       time.Time
	Since       time.Time
}

const accessCols = `id, workspace_id, service_id, server_id, volume, read_only, port, username, auth, host_fingerprint, expires_at, created_at`

func scanAccess(r pgx.Row) (Access, error) {
	var a Access
	err := r.Scan(&a.ID, &a.WorkspaceID, &a.ServiceID, &a.ServerID, &a.Volume, &a.ReadOnly, &a.Port, &a.User, &a.Auth, &a.Fingerprint, &a.Until, &a.Since)
	return a, err
}

// On is the volume's SFTP while it is on, or nil.
func On(ctx context.Context, q db.Querier, ws, service uuid.UUID, volume string, now time.Time) (*Access, error) {
	a, err := scanAccess(q.QueryRow(ctx, `select `+accessCols+` from sftp_access
		where workspace_id = $1 and service_id = $2 and volume = $3 and turned_off_at is null and expires_at > $4`, ws, service, volume, now))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

// LastOff is the volume's SFTP last turned off, when it would still be in
// its 7 days: the server may not have ended it yet (its helper away).
func LastOff(ctx context.Context, q db.Querier, ws, service uuid.UUID, volume string, now time.Time) (*Access, error) {
	a, err := scanAccess(q.QueryRow(ctx, `select `+accessCols+` from sftp_access
		where workspace_id = $1 and service_id = $2 and volume = $3 and turned_off_at is not null and expires_at > $4
		order by turned_off_at desc limit 1`, ws, service, volume, now))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

// hostAAD binds a sealed host key to its access.
func hostAAD(id uuid.UUID) string { return "sftp-host-key:" + id.String() }

// ForServer is every volume the server answers SFTP for now: on, not
// ended, and its part still on that server and mounting it. A volume made
// read-only since SFTP was turned on is served read-only from then on.
func ForServer(ctx context.Context, q db.Querier, box *secrets.Box, server uuid.UUID, now time.Time) ([]proto.SFTPAccess, error) {
	rows, err := q.Query(ctx, `select a.id, a.docker_volume, a.read_only, a.port, a.username, a.public_key, a.password_hash, a.host_key_sealed, a.expires_at,
			a.volume, s.environment_id, s.settings, s.live_settings
		from sftp_access a join services s on s.id = a.service_id join environments e on e.id = s.environment_id
		where a.server_id = $1 and e.server_id = $1 and a.turned_off_at is null and a.expires_at > $2
		order by a.id`, server, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	type row struct {
		id     uuid.UUID
		a      proto.SFTPAccess
		sealed []byte
		until  time.Time
	}
	var rs []row
	for rows.Next() {
		var x row
		var name string
		var env uuid.UUID
		var next, live *services.Settings
		if err := rows.Scan(&x.id, &x.a.Volume, &x.a.ReadOnly, &x.a.Port, &x.a.User, &x.a.AuthorizedKey, &x.a.PasswordHash, &x.sealed, &x.until,
			&name, &env, &next, &live); err != nil {
			return nil, err
		}
		v, ok := currentVolume(env, next, live, name, x.a.Volume)
		if !ok {
			continue // no longer the part's: Ends turns it off
		}
		x.a.ReadOnly = x.a.ReadOnly || v.ReadOnly
		rs = append(rs, x)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := []proto.SFTPAccess{}
	for _, x := range rs {
		key, err := box.Open(x.sealed, hostAAD(x.id))
		if err != nil {
			return nil, fmt.Errorf("SFTP %s: the host key could not be opened: %w", x.id, err)
		}
		x.a.ID, x.a.HostKey, x.a.Until = x.id.String(), string(key), x.until.Unix()
		out = append(out, x.a)
	}
	return out, nil
}

// currentVolume is the part's volume name as its settings say now (live,
// else the next deploy's), when it is still the Docker volume served.
func currentVolume(env uuid.UUID, next, live *services.Settings, name, docker string) (services.Volume, bool) {
	st := next
	if live != nil {
		st = live
	}
	if st == nil {
		return services.Volume{}, false
	}
	for _, v := range st.Volumes {
		if v.Name == name && deploys.PartVolume(env, v) == docker {
			return v, true
		}
	}
	return services.Volume{}, false
}

// UserName is the SFTP user of a part's volume: <part>-<volume>, in
// letters, digits and dashes.
func UserName(part, volume string) string {
	clean := func(s string) string {
		var b strings.Builder
		dash := false
		for _, r := range strings.ToLower(s) {
			if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
				b.WriteRune(r)
				dash = false
			} else if !dash && b.Len() > 0 {
				b.WriteByte('-')
				dash = true
			}
		}
		return strings.Trim(b.String(), "-")
	}
	u := clean(part) + "-" + clean(volume)
	u = strings.Trim(u, "-")
	if len(u) > 32 {
		u = strings.TrimRight(u[:32], "-")
	}
	if u == "" {
		u = "sftp"
	}
	return u
}

// freePort is the lowest port from 2222 to 2299 on the server that no
// volume's SFTP and no app's published port takes.
func freePort(ctx context.Context, q db.Querier, server uuid.UUID) (int, error) {
	taken := map[int]bool{}
	rows, err := q.Query(ctx, `select port from sftp_access where server_id = $1 and turned_off_at is null`, server)
	if err != nil {
		return 0, err
	}
	for rows.Next() {
		var p int
		if err := rows.Scan(&p); err != nil {
			rows.Close()
			return 0, err
		}
		taken[p] = true
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	sets, err := q.Query(ctx, `select s.settings, s.live_settings from services s join environments e on e.id = s.environment_id where e.server_id = $1`, server)
	if err != nil {
		return 0, err
	}
	defer sets.Close()
	for sets.Next() {
		var next, live *services.Settings
		if err := sets.Scan(&next, &live); err != nil {
			return 0, err
		}
		for _, st := range []*services.Settings{next, live} {
			if st == nil {
				continue
			}
			for _, p := range st.Ports {
				taken[p.Host] = true
			}
		}
	}
	if err := sets.Err(); err != nil {
		return 0, err
	}
	for p := proto.SFTPPortFirst; p <= proto.SFTPPortLast; p++ {
		if !taken[p] {
			return p, nil
		}
	}
	return 0, actions.Invalid(fmt.Sprintf("Every SFTP port on this server (%d to %d) is taken. Turn SFTP off for another volume first.", proto.SFTPPortFirst, proto.SFTPPortLast))
}

// keyPair makes an Ed25519 key pair: the private key in OpenSSH form, and
// the public key in authorized_keys form.
func keyPair(comment string) (private []byte, public string, err error) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, "", err
	}
	block, err := ssh.MarshalPrivateKey(priv, comment)
	if err != nil {
		return nil, "", err
	}
	sp, err := ssh.NewPublicKey(pub)
	if err != nil {
		return nil, "", err
	}
	return pem.EncodeToMemory(block), strings.TrimSpace(string(ssh.MarshalAuthorizedKey(sp))), nil
}

// hostKey makes a server identity: its private key (PEM) and fingerprint.
func hostKey() (private []byte, fingerprint string, err error) {
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, "", err
	}
	block, err := ssh.MarshalPrivateKey(priv, "")
	if err != nil {
		return nil, "", err
	}
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		return nil, "", err
	}
	return pem.EncodeToMemory(block), ssh.FingerprintSHA256(signer.PublicKey()), nil
}

// password is passwordLen random letters and digits.
func password() (string, error) {
	const alphabet = "abcdefghijkmnopqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	b := make([]byte, passwordLen)
	for i := range b {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(alphabet))))
		if err != nil {
			return "", err
		}
		b[i] = alphabet[n.Int64()]
	}
	return string(b), nil
}

// Deps are what the actions need.
type Deps struct {
	Box *secrets.Box
	// Supports says whether a server's helper runs SFTP (HelperCaps.SFTP).
	Supports func(server uuid.UUID) bool
	// Push sends a server its desired state again, which starts or removes
	// the SFTP container.
	Push func(ctx context.Context, server uuid.UUID)
	Now  func() time.Time
}

type volumeIn struct {
	ServiceID uuid.UUID `json:"serviceId"`
	Volume    string    `json:"volume"`
	Auth      string    `json:"auth,omitempty"`
}

// RegisterActions adds sftp.on and sftp.off, for owners and admins.
func RegisterActions(reg *actions.Registry, d Deps) {
	now := d.Now
	if now == nil {
		now = time.Now
	}
	reg.Register(actions.Definition{
		Name: "sftp.on", Risk: actions.RiskNeverAI, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in volumeIn
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			if in.Auth == "" {
				in.Auth = AuthKey
			}
			if in.Auth != AuthKey && in.Auth != AuthPassword {
				return actions.Result{}, actions.Invalid("Sign in to SFTP with a key or a password.")
			}
			// The role again, in this transaction and under the membership's
			// lock: an admin demoted or removed meanwhile either waits for
			// this access to exist, and then ends it (EndByUser), or is
			// refused here (#1493 review).
			if id := actorID(c.Actor); id != nil {
				var role string
				err := tx.QueryRow(ctx, `select role from memberships where workspace_id = $1 and user_id = $2 for share`, c.WorkspaceID, *id).Scan(&role)
				switch {
				case errors.Is(err, pgx.ErrNoRows):
					// Only members reach it, so no row is one just removed or
					// gone (review of #1537).
					return actions.Result{}, actions.ErrForbidden
				case err != nil:
					return actions.Result{}, err
				case !tenancy.Role(role).AtLeast(tenancy.RoleAdmin):
					return actions.Result{}, actions.ErrForbidden
				}
			}
			s, err := services.Get(ctx, tx, c.Actor, c.WorkspaceID, in.ServiceID)
			if err != nil {
				return actions.Result{}, err
			}
			t, err := filesvc.Resolve(ctx, tx, s, in.Volume)
			if err != nil {
				return actions.Result{}, err
			}
			if d.Supports == nil || !d.Supports(t.Server) {
				return actions.Result{}, ErrOldHelper
			}
			// One choice of port at a time on a server.
			if _, err := tx.Exec(ctx, `select 1 from servers where id = $1 for update`, t.Server); err != nil {
				return actions.Result{}, err
			}
			at := now()
			// Turning on again makes a new sign-in: the old one stops working.
			if _, err := tx.Exec(ctx, `update sftp_access set turned_off_at = $4, turned_off_by = $5
				where workspace_id = $1 and service_id = $2 and volume = $3 and turned_off_at is null`,
				c.WorkspaceID, s.ID, t.Name, at, actorID(c.Actor)); err != nil {
				return actions.Result{}, err
			}
			port, err := freePort(ctx, tx, t.Server)
			if err != nil {
				return actions.Result{}, err
			}
			id := uuid.New()
			user := UserName(s.Name, t.Name)
			out := map[string]any{"user": user, "port": port, "auth": in.Auth}
			var publicKey, hash string
			if in.Auth == AuthKey {
				priv, pub, err := keyPair(user)
				if err != nil {
					return actions.Result{}, err
				}
				publicKey, out["privateKey"] = pub, string(priv)
			} else {
				pw, err := password()
				if err != nil {
					return actions.Result{}, err
				}
				h, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.DefaultCost)
				if err != nil {
					return actions.Result{}, err
				}
				hash, out["password"] = string(h), pw
			}
			hk, fp, err := hostKey()
			if err != nil {
				return actions.Result{}, err
			}
			sealed, err := d.Box.Seal(hk, hostAAD(id))
			if err != nil {
				return actions.Result{}, err
			}
			until := at.Add(Lasts)
			if _, err := tx.Exec(ctx, `insert into sftp_access (id, workspace_id, service_id, server_id, volume, docker_volume, read_only, port, username,
				auth, public_key, password_hash, host_key_sealed, host_fingerprint, expires_at, created_by, created_at)
				values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17)`,
				id, c.WorkspaceID, s.ID, t.Server, t.Name, t.Volume, t.ReadOnly, port, user,
				in.Auth, publicKey, hash, sealed, fp, until, actorID(c.Actor), at); err != nil {
				return actions.Result{}, err
			}
			out["fingerprint"], out["until"], out["readOnly"] = fp, until, t.ReadOnly
			detail := map[string]any{"volume": t.Name, "port": port, "user": user, "auth": in.Auth, "until": until, "fingerprint": fp}
			server := t.Server
			return actions.Result{Output: out,
				Activity: activity.Entry{
					Summary:    fmt.Sprintf("Turned on SFTP for volume %s of %s, on port %d until %s", t.Name, s.Name, port, until.UTC().Format("2 Jan 15:04 UTC")),
					TargetKind: "service", TargetID: s.ID.String(), Detail: detail,
				},
				AfterCommit: func() {
					if d.Push != nil {
						d.Push(context.WithoutCancel(ctx), server)
					}
				}}, nil
		},
	})
	reg.Register(actions.Definition{
		Name: "sftp.off", Risk: actions.RiskLow, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in volumeIn
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			s, err := services.Get(ctx, tx, c.Actor, c.WorkspaceID, in.ServiceID)
			if err != nil {
				return actions.Result{}, err
			}
			var server uuid.UUID
			err = tx.QueryRow(ctx, `update sftp_access set turned_off_at = $4, turned_off_by = $5
				where workspace_id = $1 and service_id = $2 and volume = $3 and turned_off_at is null returning server_id`,
				c.WorkspaceID, s.ID, in.Volume, now(), actorID(c.Actor)).Scan(&server)
			if errors.Is(err, pgx.ErrNoRows) {
				return actions.Result{Output: map[string]any{"ok": true}}, nil // off already
			}
			if err != nil {
				return actions.Result{}, err
			}
			return actions.Result{Output: map[string]any{"ok": true},
				Activity: activity.Entry{
					Summary:    fmt.Sprintf("Turned off SFTP for volume %s of %s", in.Volume, s.Name),
					TargetKind: "service", TargetID: s.ID.String(), Detail: map[string]any{"volume": in.Volume},
				},
				AfterCommit: func() {
					if d.Push != nil {
						d.Push(context.WithoutCancel(ctx), server)
					}
				}}, nil
		},
	})
}

func actorID(a actions.Actor) *uuid.UUID {
	if a.Kind != actions.ActorPerson || a.UserID == uuid.Nil {
		return nil
	}
	id := a.UserID
	return &id
}

// EndByUser ends every SFTP access user turned on in ws that is still on, as
// they leave the workspace or stop being an admin (#1493): the key they were
// given must not outlive their access. It gives the servers to send their
// desired state again, which removes the containers.
func EndByUser(ctx context.Context, q db.Querier, ws, user uuid.UUID, by *uuid.UUID, at time.Time) (servers []uuid.UUID, ended int, err error) {
	rows, err := q.Query(ctx, `update sftp_access set turned_off_at = $3, turned_off_by = $4
		where workspace_id = $1 and created_by = $2 and turned_off_at is null returning server_id`, ws, user, at, by)
	if err != nil {
		return nil, 0, err
	}
	servers, err = pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return nil, 0, err
	}
	ended = len(servers)
	slices.SortFunc(servers, func(a, b uuid.UUID) int { return strings.Compare(a.String(), b.String()) })
	return slices.Compact(servers), ended, nil
}
