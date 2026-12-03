// Package integrations stores a workspace's connections to outside services:
// registry logins (for private images) and, later, the Cloudflare connector.
// Their secrets are sealed and never returned; lists show names and details.
package integrations

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/registry"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// Kinds of integration.
const (
	KindRegistry   = "registry"
	KindCloudflare = "cloudflare"
)

// Integration is one connection, without its secret.
type Integration struct {
	ID          uuid.UUID         `json:"id"`
	Kind        string            `json:"kind"`
	Name        string            `json:"name"`
	Meta        map[string]string `json:"meta"`
	CreatedAt   time.Time         `json:"createdAt"`
	LastCheckAt *time.Time        `json:"lastCheckAt"`
	LastError   string            `json:"lastError,omitempty"`
}

// AAD is the sealing context of an integration's secret.
func AAD(id uuid.UUID) string { return "integrations:" + id.String() }

// List returns a workspace's integrations.
func List(ctx context.Context, q db.Querier, wsID uuid.UUID) ([]Integration, error) {
	rows, err := q.Query(ctx, `select id, kind, name, meta, created_at, last_check_at, coalesce(last_error, '') from integrations
		where workspace_id = $1 order by kind, lower(name)`, wsID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Integration, error) {
		var i Integration
		var meta []byte
		if err := r.Scan(&i.ID, &i.Kind, &i.Name, &meta, &i.CreatedAt, &i.LastCheckAt, &i.LastError); err != nil {
			return i, err
		}
		return i, json.Unmarshal(meta, &i.Meta)
	})
}

// save adds or replaces an integration by kind and name.
func save(ctx context.Context, tx pgx.Tx, box *secrets.Box, wsID uuid.UUID, kind, name string, meta map[string]string, secret string) (uuid.UUID, bool, error) {
	id := uuid.Must(uuid.NewV7())
	var existing uuid.UUID
	err := tx.QueryRow(ctx, `select id from integrations where workspace_id = $1 and kind = $2 and lower(name) = lower($3)`, wsID, kind, name).Scan(&existing)
	replaced := err == nil
	if replaced {
		id = existing
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, false, err
	}
	sealed, err := box.Seal([]byte(secret), AAD(id))
	if err != nil {
		return uuid.Nil, false, err
	}
	mb, _ := json.Marshal(meta)
	_, err = tx.Exec(ctx, `insert into integrations (id, workspace_id, kind, name, meta, secret_sealed, last_check_at) values ($1, $2, $3, $4, $5, $6, now())
		on conflict (id) do update set meta = excluded.meta, secret_sealed = excluded.secret_sealed, last_check_at = now(), last_error = null`,
		id, wsID, kind, name, mb, sealed)
	return id, replaced, err
}

func normalizeServer(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.TrimPrefix(strings.TrimPrefix(s, "https://"), "http://")
	s = strings.TrimSuffix(s, "/")
	switch s {
	case "index.docker.io", "registry-1.docker.io", "hub.docker.com":
		s = "docker.io"
	}
	return s
}

// Options are what the integration actions talk to.
type Options struct {
	Registry      registry.Client // reads registries when a login is tested
	CloudflareURL string          // empty means Cloudflare's API
}

// RegisterActions adds the integration actions.
func RegisterActions(reg *actions.Registry, box *secrets.Box, o Options) {
	c := o.Registry
	reg.Register(actions.Definition{
		Name: "integration.registry.add", Risk: actions.RiskNeverAI, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, call actions.Call) (actions.Result, error) {
			var in struct {
				Server, Username, Token, TestImage string
				// PushBuilds sends every image built from Git to Repository too.
				PushBuilds bool
				Repository string
			}
			if err := call.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			server := normalizeServer(in.Server)
			if server == "" || strings.ContainsAny(server, " /") {
				return actions.Result{}, actions.Invalid("Give the registry's address, for example ghcr.io or registry.example.com.")
			}
			if strings.TrimSpace(in.Username) == "" || in.Token == "" {
				return actions.Result{}, actions.Invalid("Give the username and the token (or password) to sign in with.")
			}
			note := " It is checked at the next deploy."
			if img := strings.TrimSpace(in.TestImage); img != "" {
				if registry.ServerOf(img) != server {
					return actions.Result{}, actions.Invalid("The test image must be on " + server + ".")
				}
				if _, err := c.Digest(ctx, img, &proto.RegistryAuth{Server: server, Username: in.Username, Password: in.Token}); err != nil {
					var p *registry.Problem
					if errors.As(err, &p) {
						msg := "Could not sign in to " + server + " with this login: " + p.Message
						if errors.Is(err, registry.ErrAuth) && server == "ghcr.io" {
							msg += " For GitHub, the token needs the read:packages scope."
						}
						return actions.Result{}, actions.Invalid(msg)
					}
					return actions.Result{}, actions.Invalid("Could not reach " + server + " to test the login. Try again, or save it without a test image.")
				}
				note = " It worked with " + img + "."
			}
			meta := map[string]string{"server": server, "username": in.Username}
			if in.PushBuilds {
				repo := strings.TrimSuffix(strings.TrimSpace(in.Repository), "/")
				if registry.ServerOf(repo) != server || strings.Contains(repo, ":") && strings.LastIndex(repo, ":") > strings.LastIndex(repo, "/") {
					return actions.Result{}, actions.Invalid("Give the repository to push builds to on " + server + ", for example " + server + "/harbourpine/stackstead, without a tag.")
				}
				// Checked before the first push: the login must be able to push there.
				if err := c.CanPush(ctx, repo, &proto.RegistryAuth{Server: server, Username: in.Username, Password: in.Token}); err != nil {
					return actions.Result{}, actions.Invalid(err.Error())
				}
				var others int
				if err := tx.QueryRow(ctx, `select count(*) from integrations where workspace_id = $1 and kind = 'registry' and meta->>'pushBuilds' = 'true' and lower(name) <> lower($2)`,
					call.WorkspaceID, server).Scan(&others); err != nil {
					return actions.Result{}, err
				}
				if others > 0 {
					return actions.Result{}, actions.Invalid("Another registry already takes the builds. Turn that off first: builds go to one registry.")
				}
				meta["pushBuilds"], meta["repository"] = "true", repo
				note += " Every build is pushed to " + repo + " too."
			}
			id, replaced, err := save(ctx, tx, box, call.WorkspaceID, KindRegistry, server, meta, in.Token)
			if err != nil {
				return actions.Result{}, err
			}
			verb := "Added"
			if replaced {
				verb = "Replaced"
			}
			return actions.Result{
				Output:   map[string]any{"id": id},
				Activity: activity.Entry{Summary: verb + " the registry login for " + server + " (" + in.Username + ")." + note, TargetKind: "integration", TargetID: id.String()},
			}, nil
		},
	})

	reg.Register(actions.Definition{
		Name: "integration.cloudflare.add", Risk: actions.RiskNeverAI, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, call actions.Call) (actions.Result, error) {
			var in struct{ Name, Token string }
			if err := call.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			name := strings.TrimSpace(in.Name)
			if name == "" {
				name = "Cloudflare"
			}
			if strings.TrimSpace(in.Token) == "" {
				return actions.Result{}, actions.Invalid("Paste an API token from Cloudflare (My Profile, API Tokens) with Zone, Zone, Read and Zone, DNS, Edit.")
			}
			zones, err := Cloudflare{BaseURL: o.CloudflareURL, Token: in.Token}.Test(ctx)
			if err != nil {
				return actions.Result{}, actions.Invalid(err.Error())
			}
			zb, _ := json.Marshal(zones)
			var names []string
			for _, z := range zones {
				names = append(names, z.Name)
			}
			id, replaced, err := save(ctx, tx, box, call.WorkspaceID, KindCloudflare, name, map[string]string{"zones": string(zb), "domains": strings.Join(names, ", ")}, in.Token)
			if err != nil {
				return actions.Result{}, err
			}
			verb := "Connected"
			if replaced {
				verb = "Reconnected"
			}
			return actions.Result{
				Output:   map[string]any{"id": id, "domains": names},
				Activity: activity.Entry{Summary: verb + " Cloudflare (" + strings.Join(names, ", ") + "). Stackstead adds and fixes DNS records it makes, and never touches others.", TargetKind: "integration", TargetID: id.String()},
			}, nil
		},
	})

	reg.Register(actions.Definition{
		Name: "integration.delete", Risk: actions.RiskHigh, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, call actions.Call) (actions.Result, error) {
			var in struct{ ID uuid.UUID }
			if err := call.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			var kind, name string
			err := tx.QueryRow(ctx, `delete from integrations where workspace_id = $1 and id = $2 returning kind, name`, call.WorkspaceID, in.ID).Scan(&kind, &name)
			if errors.Is(err, pgx.ErrNoRows) {
				return actions.Result{}, projects.ErrNotFound
			}
			if err != nil {
				return actions.Result{}, err
			}
			return actions.Result{Output: map[string]any{"ok": true},
				Activity: activity.Entry{Summary: "Removed the " + kind + " connection " + name, TargetKind: "integration", TargetID: in.ID.String()}}, nil
		},
	})
}

// cfRow is a connected Cloudflare token and the zones saved with it.
type cfRow struct {
	id     uuid.UUID
	zones  string
	sealed []byte
}

func cloudflareRows(ctx context.Context, q db.Querier, wsID uuid.UUID) ([]cfRow, error) {
	// In the order they were connected (ids are UUIDv7), so a zone two
	// tokens both list is always looked up through the same one (#1249
	// review: an empty answer from the other would read as a record gone).
	rows, err := q.Query(ctx, `select id, meta->>'zones', secret_sealed from integrations where workspace_id = $1 and kind = 'cloudflare' order by id`, wsID)
	if err != nil {
		return nil, err
	}
	var list []cfRow
	for rows.Next() {
		var r cfRow
		if rows.Scan(&r.id, &r.zones, &r.sealed) == nil {
			list = append(list, r)
		}
	}
	rows.Close()
	return list, rows.Err()
}

// SavedZones are the Cloudflare zones saved with every token of workspace
// wsID, read without opening a token.
func SavedZones(ctx context.Context, q db.Querier, wsID uuid.UUID) ([]Zone, error) {
	list, err := cloudflareRows(ctx, q, wsID)
	if err != nil {
		return nil, err
	}
	var all []Zone
	for _, r := range list {
		var zones []Zone
		_ = json.Unmarshal([]byte(r.zones), &zones)
		all = append(all, zones...)
	}
	return all, nil
}

// CloudflareFor finds a connected Cloudflare zone that host belongs to,
// among the zones saved with each token. It never calls Cloudflare, so the
// background loops can use it freely.
func CloudflareFor(ctx context.Context, q db.Querier, box *secrets.Box, wsID uuid.UUID, host, baseURL string) (Cloudflare, Zone, bool, error) {
	list, err := cloudflareRows(ctx, q, wsID)
	if err != nil {
		return Cloudflare{}, Zone{}, false, err
	}
	return storedZone(box, list, host, baseURL)
}

// CloudflareForFresh is CloudflareFor, and when no saved zone fits, asks
// Cloudflare again: a domain added to Cloudflare after the token was
// connected is found, checked for edit rights, and saved (#604). For an
// owner's action, not a loop.
func CloudflareForFresh(ctx context.Context, q db.Querier, box *secrets.Box, wsID uuid.UUID, host, baseURL string) (Cloudflare, Zone, bool, error) {
	list, err := cloudflareRows(ctx, q, wsID)
	if err != nil {
		return Cloudflare{}, Zone{}, false, err
	}
	if cf, z, ok, err := storedZone(box, list, host, baseURL); ok || err != nil {
		return cf, z, ok, err
	}
	return freshZone(ctx, q, box, list, host, baseURL)
}

// storedZone finds host's zone in the saved zones of every token, taking the
// longest match across them all, so a child zone delegated to another token
// wins over its parent (#1249 review of #1258); among equal matches, the
// oldest token's.
func storedZone(box *secrets.Box, list []cfRow, host, baseURL string) (Cloudflare, Zone, bool, error) {
	var best Zone
	var bestRow *cfRow
	for i, r := range list {
		var zones []Zone
		_ = json.Unmarshal([]byte(r.zones), &zones)
		if z, ok := ZoneFor(zones, host); ok && len(z.Name) > len(best.Name) {
			best, bestRow = z, &list[i]
		}
	}
	if bestRow == nil {
		return Cloudflare{}, Zone{}, false, nil
	}
	tok, err := box.Open(bestRow.sealed, AAD(bestRow.id))
	if err != nil {
		return Cloudflare{}, Zone{}, false, err
	}
	return Cloudflare{BaseURL: baseURL, Token: string(tok)}, best, true, nil
}

func freshZone(ctx context.Context, q db.Querier, box *secrets.Box, list []cfRow, host, baseURL string) (Cloudflare, Zone, bool, error) {
	for _, r := range list {
		tok, err := box.Open(r.sealed, AAD(r.id))
		if err != nil {
			continue
		}
		cf := Cloudflare{BaseURL: baseURL, Token: string(tok)}
		zones, err := cf.Zones(ctx)
		if err != nil {
			continue
		}
		z, ok := ZoneFor(zones, host)
		if !ok || !cf.canEdit(ctx, z) {
			continue
		}
		var saved []Zone
		_ = json.Unmarshal([]byte(r.zones), &saved)
		saved = append(saved, z)
		var names []string
		for _, s := range saved {
			names = append(names, s.Name)
		}
		zb, _ := json.Marshal(saved)
		_, _ = q.Exec(ctx, `update integrations set meta = meta || jsonb_build_object('zones', $2::text, 'domains', $3::text) where id = $1`,
			r.id, string(zb), strings.Join(names, ", "))
		return cf, z, true, nil
	}
	return Cloudflare{}, Zone{}, false, nil
}

// PushTarget gives where a build is also pushed: the workspace's registry
// set to take builds, with its login, or nil. The image goes to that
// repository under a tag of its own, the service's short id and the build's
// tag (local is stackstead/<service>:<tag>), so no tag is ever pushed twice.
func PushTarget(box *secrets.Box) func(ctx context.Context, q db.Querier, wsID uuid.UUID, local string) (*proto.RegistryPush, error) {
	return func(ctx context.Context, q db.Querier, wsID uuid.UUID, local string) (*proto.RegistryPush, error) {
		var id uuid.UUID
		var meta []byte
		var sealed []byte
		err := q.QueryRow(ctx, `select id, meta, secret_sealed from integrations where workspace_id = $1 and kind = 'registry' and meta->>'pushBuilds' = 'true'
			order by created_at limit 1`, wsID).Scan(&id, &meta, &sealed)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		var m map[string]string
		if err := json.Unmarshal(meta, &m); err != nil {
			return nil, err
		}
		pw, err := box.Open(sealed, AAD(id))
		if err != nil {
			return nil, errors.New("the login of the registry set to take builds could not be read; save it again in Settings")
		}
		svc, tag, ok := strings.Cut(strings.TrimPrefix(local, "stackstead/"), ":")
		if !ok {
			return nil, errors.New("the image " + local + " has no tag of its own")
		}
		return &proto.RegistryPush{Image: m["repository"] + ":" + svc + "-" + tag,
			Auth: proto.RegistryAuth{Server: m["server"], Username: m["username"], Password: string(pw)}}, nil
	}
}
