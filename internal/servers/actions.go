// Server actions: create a join code (adding a server), rename, remove.
package servers

import (
	"context"
	"crypto/rand"
	"fmt"
	"strings"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/pki"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// JoinCodeTTL is how long a join code works.
const JoinCodeTTL = time.Hour

// codeAlphabet leaves out look-alike characters (0/O, 1/I).
const codeAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

// ActionDeps are what server actions need.
type ActionDeps struct {
	Store     *Store
	CA        *pki.CA
	PublicURL string
	// PublicURLFunc, if set, gives the live dashboard address and wins over PublicURL.
	PublicURLFunc   func() string
	HelperPublicURL string
	// HelperURLFunc, if set, gives the live helper address and wins over
	// HelperPublicURL, so Add server follows the control server (issue 882).
	HelperURLFunc func() string
	// OnRemove is called after a removal is saved, to disconnect the helper.
	OnRemove func(serverID uuid.UUID)
	// Connected says whether a server's helper is connected now.
	Connected func(serverID uuid.UUID) bool
	// ClearBuildCache has a server's helper clear its build cache and says
	// how many bytes that freed. It waits for running builds to finish.
	ClearBuildCache func(ctx context.Context, serverID uuid.UUID) (freed int64, err error)
	// ClearDisk has a server's helper remove the given images, each only if
	// nothing uses it when the helper looks again, and says what it removed
	// and kept (#845). It never removes a volume.
	ClearDisk func(ctx context.Context, serverID uuid.UUID, images []string) (proto.DiskCleared, error)
	// UnusedVolumes lists a server's volumes nothing uses, freshly (#227);
	// RemoveVolumes has its helper remove the given ones, each only if it
	// finds it unused again right before.
	UnusedVolumes func(ctx context.Context, serverID uuid.UUID) (VolumesView, error)
	RemoveVolumes func(ctx context.Context, serverID uuid.UUID, vols []proto.VolumeSeen) ([]proto.VolumeRemoved, error)
	// RestartProxy has a server's helper restart its web proxy and load its
	// routes again (issue 455).
	RestartProxy func(ctx context.Context, serverID uuid.UUID) error
	// OnProxyRestarted is told once a restart went well, to check the
	// server's reach again.
	OnProxyRestarted func(serverID uuid.UUID)
	// OnBuildLimits is called after a server's build limits change, to send
	// its helper the new ones.
	OnBuildLimits func(serverID uuid.UUID)
	// OnTerminalsOff is called after a server's terminals are switched off,
	// to end every terminal open on it.
	OnTerminalsOff func(serverID uuid.UUID)
}

// NewCode returns a random code like "K7QM-3XPA".
func NewCode() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	out := make([]byte, 0, 9)
	for i, x := range b {
		if i == 4 {
			out = append(out, '-')
		}
		out = append(out, codeAlphabet[int(x)%len(codeAlphabet)])
	}
	return string(out)
}

// NormalizeCode turns what someone typed into the stored form: upper case,
// without dashes or spaces.
func NormalizeCode(s string) string {
	return strings.NewReplacer("-", "", " ", "").Replace(strings.ToUpper(strings.TrimSpace(s)))
}

// RegisterActions adds the server actions to reg.
func RegisterActions(reg *actions.Registry, d ActionDeps) {
	reg.Register(actions.Definition{
		Name: "server.join_code.create", Risk: actions.RiskNeverAI, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct{ Name string }
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			name := strings.TrimSpace(in.Name)
			if name == "" {
				return actions.Result{}, actions.Invalid("Give the server a name, for example main-01 or edge-london.")
			}
			code := NewCode()
			expires := time.Now().Add(JoinCodeTTL)
			var by any
			if c.Actor.UserID != uuid.Nil {
				by = c.Actor.UserID
			}
			if _, err := tx.Exec(ctx,
				`insert into join_codes (code_hash, workspace_id, server_name, created_by, expires_at) values ($1, $2, $3, $4, $5)`,
				tenancy.HashToken(NormalizeCode(code)), c.WorkspaceID, name, by, expires); err != nil {
				return actions.Result{}, err
			}
			publicURL := d.PublicURL
			if d.PublicURLFunc != nil {
				publicURL = d.PublicURLFunc()
			}
			helperURL := d.HelperPublicURL
			if d.HelperURLFunc != nil {
				helperURL = d.HelperURLFunc()
			}
			command := "curl -fsSL " + strings.TrimRight(publicURL, "/") + "/install.sh | sudo sh -s -- --control " +
				strings.TrimRight(helperURL, "/") + " --join " + code + " --ca-sha256 " + d.CA.Fingerprint()
			return actions.Result{
				Output:   map[string]any{"code": code, "expiresAt": expires, "command": command},
				Activity: activity.Entry{Summary: "Created a join code for server " + name, TargetKind: "server", TargetID: name},
			}, nil
		},
	})

	reg.Register(actions.Definition{
		Name: "server.rename", Risk: actions.RiskLow, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				ServerID uuid.UUID
				Name     string
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			name := strings.TrimSpace(in.Name)
			if name == "" {
				return actions.Result{}, actions.Invalid("Give the server a name.")
			}
			s, err := getIn(ctx, tx, c.WorkspaceID, in.ServerID)
			if err != nil {
				return actions.Result{}, err
			}
			if _, err := tx.Exec(ctx, `update servers set name = $3 where workspace_id = $1 and id = $2`, c.WorkspaceID, in.ServerID, name); err != nil {
				return actions.Result{}, err
			}
			return actions.Result{
				Output:   map[string]any{"ok": true},
				Activity: activity.Entry{Summary: "Renamed server " + s.Name + " to " + name, TargetKind: "server", TargetID: s.ID.String()},
			}, nil
		},
	})

	registerBuildActions(reg, d)
	registerClearCache(reg, d)
	registerClearDisk(reg, d)
	registerVolumes(reg, d)
	registerTerminals(reg, d)
	registerControlApps(reg)
	registerRestartProxy(reg, d)

	reg.Register(actions.Definition{
		Name: "server.remove", Risk: actions.RiskHigh, MinRole: tenancy.RoleOwner,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct{ ServerID uuid.UUID }
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			s, err := getIn(ctx, tx, c.WorkspaceID, in.ServerID)
			if err != nil {
				return actions.Result{}, err
			}
			if msg, err := stillRunning(ctx, tx, c.WorkspaceID, s); err != nil {
				return actions.Result{}, err
			} else if msg != "" {
				return actions.Result{}, actions.Invalid(msg)
			}
			if _, err := tx.Exec(ctx, `update servers set removed_at = now() where workspace_id = $1 and id = $2`, c.WorkspaceID, s.ID); err != nil {
				return actions.Result{}, err
			}
			res := actions.Result{
				Output: map[string]any{"ok": true},
				Activity: activity.Entry{Summary: "Removed server " + s.Name + ". Its helper can no longer connect. The machine itself was not deleted at the provider.",
					TargetKind: "server", TargetID: s.ID.String()},
			}
			if d.OnRemove != nil {
				id := s.ID
				res.AfterCommit = func() { d.OnRemove(id) }
			}
			return res, nil
		},
	})
}

// maxNamed is how many environments the refusal names before saying "and N more".
const maxNamed = 5

// stillRunning returns the sentence that refuses removing a server that
// environments still live on, naming them (#194), or "" when none do. Removing
// it would leave their next deploy with nowhere to run, and nobody would have
// been told.
func stillRunning(ctx context.Context, q db.Querier, wsID uuid.UUID, s Server) (string, error) {
	rows, err := q.Query(ctx, `select p.name, e.name, count(sv.id)
		from environments e
		join projects p on p.id = e.project_id and p.workspace_id = e.workspace_id
		left join services sv on sv.environment_id = e.id
		where e.workspace_id = $1 and e.server_id = $2
		group by p.name, e.name
		order by lower(p.name), lower(e.name)`, wsID, s.ID)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var project, env string
		var n int
		if err := rows.Scan(&project, &env, &n); err != nil {
			return "", err
		}
		names = append(names, fmt.Sprintf("%s, %s (%s)", project, env, plural(n, "service")))
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	if len(names) == 0 {
		return "", nil
	}
	list := strings.Join(names, "; ")
	if len(names) > maxNamed {
		list = strings.Join(names[:maxNamed], "; ") + fmt.Sprintf("; and %d more", len(names)-maxNamed)
	}
	return s.Name + " still runs " + plural(len(names), "environment") + ": " + list + ". Removing it would leave them with nowhere to deploy. Nothing was changed. Move them to another server or delete them first, then remove " + s.Name + ".", nil
}

// plural is "1 service" or "3 services".
func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}
