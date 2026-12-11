// Staged variable changes: what differs between the next and live values,
// putting changes live with a deploy, and discarding them.
package variables

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
)

// Change is how the next deploy changes a variable.
type Change string

// Kinds of change.
const (
	Added   Change = "added"
	Changed Change = "changed"
	Deleted Change = "deleted"
)

func change(x row) Change {
	switch {
	case x.Live == nil && x.Next != nil:
		return Added
	case x.Next == nil && x.Live != nil:
		return Deleted
	case x.Next != nil && x.Live != nil && x.Next.Version != x.Live.Version:
		return Changed
	}
	return ""
}

// StagedVar is one variable change waiting for a deploy. Before and After are
// only filled for variables that are not secret.
type StagedVar struct {
	ID        uuid.UUID  `json:"id"`
	Name      string     `json:"name"`
	ServiceID *uuid.UUID `json:"serviceId"`
	Change    Change     `json:"change"`
	Secret    bool       `json:"secret"`
	Before    string     `json:"before,omitempty"`
	After     string     `json:"after,omitempty"`
}

// Pending lists an environment's variable changes not deployed yet.
func Pending(ctx context.Context, q db.Querier, box *secrets.Box, wsID, envID uuid.UUID) ([]StagedVar, error) {
	rows, err := load(ctx, q, wsID, envID)
	if err != nil {
		return nil, err
	}
	var out []StagedVar
	for _, x := range rows {
		c := change(x)
		if c == "" {
			continue
		}
		s := StagedVar{ID: x.ID, Name: x.Name, ServiceID: x.ServiceID, Change: c}
		s.Secret = x.Next != nil && x.Next.Secret || x.Live != nil && x.Live.Secret
		if !s.Secret {
			if x.Live != nil {
				v, err := box.Open(x.LiveSealed, aad(x.ID))
				if err != nil {
					return nil, err
				}
				s.Before = string(v)
			}
			if x.Next != nil {
				v, err := box.Open(x.NextSealed, aad(x.ID))
				if err != nil {
					return nil, err
				}
				s.After = string(v)
			}
		}
		out = append(out, s)
	}
	return out, nil
}

// inScope reports whether a row belongs to the deploy: shared rows always,
// service rows when their service is deployed (nil serviceIDs means all).
func inScope(x row, serviceIDs []uuid.UUID) bool {
	return serviceIDs == nil || x.ServiceID == nil || slices.Contains(serviceIDs, *x.ServiceID)
}

// ApplyNext puts staged changes live for a deploy of serviceIDs (nil: the
// whole environment). Shared variables apply to the environment.
func ApplyNext(ctx context.Context, q db.Querier, wsID, envID uuid.UUID, serviceIDs ...uuid.UUID) error {
	rows, err := load(ctx, q, wsID, envID)
	if err != nil {
		return err
	}
	if len(serviceIDs) == 0 {
		serviceIDs = nil
	}
	for _, x := range rows {
		if change(x) == "" || !inScope(x, serviceIDs) {
			continue
		}
		if x.Next == nil {
			if _, err := q.Exec(ctx, `delete from variables where workspace_id = $1 and id = $2`, wsID, x.ID); err != nil {
				return err
			}
			continue
		}
		if _, err := q.Exec(ctx, `update variables set live = next, live_value_sealed = next_value_sealed where workspace_id = $1 and id = $2`, wsID, x.ID); err != nil {
			return err
		}
	}
	return nil
}

// Discard drops staged changes (only ids, or all when ids is nil): a changed
// variable goes back to its live value, a new one is removed. It says how
// many it dropped. When all are dropped, variables of the services in keep
// are not touched: they belong to a service that has not been deployed yet,
// and go with it. One named by id is dropped even there (#1060).
func Discard(ctx context.Context, q db.Querier, wsID, envID uuid.UUID, ids []uuid.UUID, keep map[uuid.UUID]bool) (int, error) {
	rows, err := load(ctx, q, wsID, envID)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, x := range rows {
		// keep spares a never-deployed part's variables from "discard all";
		// one named by id goes, as the person asked (#1060).
		if change(x) == "" || ids != nil && !slices.Contains(ids, x.ID) || ids == nil && x.ServiceID != nil && keep[*x.ServiceID] {
			continue
		}
		n++
		if x.Live == nil {
			if _, err := q.Exec(ctx, `delete from variables where workspace_id = $1 and id = $2`, wsID, x.ID); err != nil {
				return n, err
			}
			continue
		}
		if _, err := q.Exec(ctx, `update variables set next = live, next_value_sealed = live_value_sealed where workspace_id = $1 and id = $2`, wsID, x.ID); err != nil {
			return n, err
		}
	}
	return n, nil
}

// Ref names one variable version a deploy used. It never holds the value.
type Ref struct {
	ID      uuid.UUID `json:"id"`
	Name    string    `json:"name"`
	Shared  bool      `json:"shared"`
	Secret  bool      `json:"secret"`
	Version int       `json:"version"`
}

// Refs lists the variable versions a service's next deploy uses, and the
// variables whose deletion it carries out.
func Refs(ctx context.Context, q db.Querier, wsID, serviceID uuid.UUID) (refs []Ref, deleted []uuid.UUID, err error) {
	var envID uuid.UUID
	if err := q.QueryRow(ctx, `select environment_id from services where workspace_id = $1 and id = $2`, wsID, serviceID).Scan(&envID); err != nil {
		return nil, nil, err
	}
	rows, err := load(ctx, q, wsID, envID)
	if err != nil {
		return nil, nil, err
	}
	for _, x := range rows {
		if x.ServiceID != nil && *x.ServiceID != serviceID {
			continue
		}
		if x.Next == nil {
			if x.Live != nil {
				deleted = append(deleted, x.ID)
			}
			continue
		}
		if x.ServiceID == nil && len(x.Next.LimitedTo) > 0 && !slices.Contains(x.Next.LimitedTo, serviceID) {
			continue
		}
		refs = append(refs, Ref{ID: x.ID, Name: x.Name, Shared: x.ServiceID == nil, Secret: x.Next.Secret, Version: x.Next.Version})
	}
	return refs, deleted, nil
}

// ApplyVersions puts exactly these versions live (a version changed since is
// left staged) and carries out these deletions (unless the variable was set
// again since).
func ApplyVersions(ctx context.Context, q db.Querier, wsID uuid.UUID, refs []Ref, deleted []uuid.UUID) error {
	for _, r := range refs {
		if _, err := q.Exec(ctx, `update variables set live = next, live_value_sealed = next_value_sealed
			where workspace_id = $1 and id = $2 and (next->>'version')::int = $3`, wsID, r.ID, r.Version); err != nil {
			return err
		}
	}
	for _, id := range deleted {
		if _, err := q.Exec(ctx, `delete from variables where workspace_id = $1 and id = $2 and next is null`, wsID, id); err != nil {
			return err
		}
	}
	return nil
}

// ApplyFirstDeploy is ApplyVersions for a part's first deploy from CI, the
// registry or Git (#1653): the part's own variables go live as planned, but a
// shared one only when nothing has it live yet, since a shared variable has
// one live value for every part and a change to it is the owner's to deploy.
// Shared deletions are left staged.
func ApplyFirstDeploy(ctx context.Context, q db.Querier, wsID uuid.UUID, refs []Ref, deleted []uuid.UUID) error {
	for _, r := range refs {
		extra := ""
		if r.Shared {
			extra = " and live is null"
		}
		if _, err := q.Exec(ctx, `update variables set live = next, live_value_sealed = next_value_sealed
			where workspace_id = $1 and id = $2 and (next->>'version')::int = $3`+extra, wsID, r.ID, r.Version); err != nil {
			return err
		}
	}
	for _, id := range deleted {
		if _, err := q.Exec(ctx, `delete from variables where workspace_id = $1 and id = $2 and next is null and service_id is not null`, wsID, id); err != nil {
			return err
		}
	}
	return nil
}

// CopyVar is a variable to copy into another environment. Value is empty
// for secrets, which are never copied.
type CopyVar struct {
	Name      string
	ServiceID *uuid.UUID
	Secret    bool
	Value     string
	AsFile    string
	LimitedTo []uuid.UUID
	// Expand and ForApp keep the value's meaning in the copy: filled in at
	// deploy or kept as typed, and Add an app's own or not (#1225).
	Expand bool
	ForApp bool
	// Linked is a secret that is nothing but references, such as an app's
	// DATABASE_URL = ${DATABASE_URL_NOTES_DB}: it holds no secret text, so a
	// copy keeps it (with Value) and it follows the copy's own values,
	// instead of asking for it and inviting the original's address (#1225).
	Linked bool
	// InPreviews: a secret let into previews, with its Value
	// (CopyableForPreview only).
	InPreviews bool
}

// bareRefs is a value made only of ${NAME} references, with no default or
// message that could hold secret text.
var bareRefs = regexp.MustCompile(`^(?:\$\{[A-Za-z_][A-Za-z0-9_]*\})+$`)

// Meta is what a copy of v is saved with, its parts given as limited (the
// copy's own ids).
func (v CopyVar) Meta(limited []uuid.UUID) Meta {
	return Meta{Secret: v.Secret, AsFile: v.AsFile, LimitedTo: limited, Version: 1, Expand: v.Expand, ForApp: v.ForApp && len(limited) > 0}
}

// Copyable lists an environment's variables as the next deploy uses them,
// with the values of the ones that are not secret and of the Linked ones.
func Copyable(ctx context.Context, q db.Querier, box *secrets.Box, wsID, envID uuid.UUID) ([]CopyVar, error) {
	rows, err := load(ctx, q, wsID, envID)
	if err != nil {
		return nil, err
	}
	var out []CopyVar
	for _, x := range rows {
		if x.Next == nil {
			continue
		}
		v := CopyVar{Name: x.Name, ServiceID: x.ServiceID, Secret: x.Next.Secret, AsFile: x.Next.AsFile, LimitedTo: x.Next.LimitedTo,
			Expand: x.Next.Expand, ForApp: x.Next.ForApp}
		if !v.Secret || v.Expand && v.AsFile == "" {
			b, err := box.Open(x.NextSealed, aad(x.ID))
			if err != nil {
				return nil, err
			}
			if !v.Secret {
				v.Value = string(b)
			} else if bareRefs.Match(b) {
				v.Value, v.Linked = string(b), true
			}
		}
		out = append(out, v)
	}
	return out, nil
}

// CopyableForPreview is Copyable for an inside pull request's preview
// (#1306, decision 0019 "Variables"): the same, plus the value of each
// secret an admin let into previews ("In previews"). Every other secret
// is listed without its value, as Copyable lists it. The caller never
// uses it for a copy that is production, nor for an outside pull request,
// which gets no variables at all.
func CopyableForPreview(ctx context.Context, q db.Querier, box *secrets.Box, wsID, envID uuid.UUID) ([]CopyVar, error) {
	rows, err := load(ctx, q, wsID, envID)
	if err != nil {
		return nil, err
	}
	vars, err := Copyable(ctx, q, box, wsID, envID)
	if err != nil {
		return nil, err
	}
	in := map[string]row{}
	for _, x := range rows {
		if x.Next != nil && x.Next.Secret && x.InPreviews {
			in[key(x.Name, x.ServiceID)] = x
		}
	}
	for i, v := range vars {
		x, ok := in[key(v.Name, v.ServiceID)]
		if !ok || !v.Secret || v.Linked {
			continue
		}
		b, err := box.Open(x.NextSealed, aad(x.ID))
		if err != nil {
			return nil, err
		}
		vars[i].Value, vars[i].InPreviews = string(b), true
	}
	return vars, nil
}

func key(name string, svc *uuid.UUID) string {
	if svc == nil {
		return name
	}
	return name + "\x00" + svc.String()
}

// Insert adds a new (staged) variable.
func Insert(ctx context.Context, q db.Querier, box *secrets.Box, wsID, envID uuid.UUID, serviceID *uuid.UUID, name, value string, meta Meta) error {
	id := uuid.Must(uuid.NewV7())
	sealed, err := box.Seal([]byte(value), aad(id))
	if err != nil {
		return err
	}
	mb, _ := json.Marshal(meta)
	_, err = q.Exec(ctx, `insert into variables (id, workspace_id, environment_id, service_id, name, next, next_value_sealed) values ($1, $2, $3, $4, $5, $6, $7)`,
		id, wsID, envID, serviceID, name, mb, sealed)
	return err
}

// ValueOf returns one variable's value on a service (live if deployed,
// otherwise the one the next deploy uses), or "" if it is not set.
func ValueOf(ctx context.Context, q db.Querier, box *secrets.Box, wsID, serviceID uuid.UUID, name string) (string, error) {
	var id uuid.UUID
	var next, live []byte
	err := q.QueryRow(ctx, `select id, next_value_sealed, live_value_sealed from variables where workspace_id = $1 and service_id = $2 and name = $3`,
		wsID, serviceID, name).Scan(&id, &next, &live)
	if err != nil {
		return "", nil //nolint:nilerr // not set
	}
	sealed := live
	if sealed == nil {
		sealed = next
	}
	if sealed == nil {
		return "", nil
	}
	v, err := box.Open(sealed, aad(id))
	return string(v), err
}

// NextValueOf returns the value the next deploy would use for one of a
// service's own variables, secret or not, and whether it is set. It is for
// comparing against a value that came in (an import again), never for showing:
// the caller must not return or log it (#128).
func NextValueOf(ctx context.Context, q db.Querier, box *secrets.Box, wsID, serviceID uuid.UUID, name string) (string, bool, error) {
	var id uuid.UUID
	var next []byte
	err := q.QueryRow(ctx, `select id, next_value_sealed from variables where workspace_id = $1 and service_id = $2 and name = $3 and next is not null`,
		wsID, serviceID, name).Scan(&id, &next)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	v, err := box.Open(next, aad(id))
	if err != nil {
		return "", false, err
	}
	return string(v), true, nil
}

// ReplaceNext stages a new value for a service's own variable, keeping how
// it is used (secret, a file) and raising its version, so the next deploy
// takes it. The variable must exist (#116: a Redis's config file).
func ReplaceNext(ctx context.Context, q db.Querier, box *secrets.Box, wsID, serviceID uuid.UUID, name, value string) error {
	var id uuid.UUID
	var nextRaw, liveRaw []byte
	if err := q.QueryRow(ctx, `select id, next, live from variables where workspace_id = $1 and service_id = $2 and name = $3`,
		wsID, serviceID, name).Scan(&id, &nextRaw, &liveRaw); err != nil {
		return fmt.Errorf("the variable %s: %w", name, err)
	}
	var meta Meta
	for _, raw := range [][]byte{liveRaw, nextRaw} {
		var m Meta
		if raw != nil && json.Unmarshal(raw, &m) == nil && m.Version >= meta.Version {
			meta = m
		}
	}
	meta.Version++
	sealed, err := box.Seal([]byte(value), aad(id))
	if err != nil {
		return err
	}
	mb, _ := json.Marshal(meta)
	_, err = q.Exec(ctx, `update variables set next = $3, next_value_sealed = $4, updated_at = now() where workspace_id = $1 and id = $2`, wsID, id, mb, sealed)
	return err
}

// SetFor returns the value of name as a service sees it before Stackstead
// fills anything in: its own variable, else its environment's, and whether
// either is set (the next deploy's, else what runs). It is for choosing
// what to fill in (#96), never for showing.
func SetFor(ctx context.Context, q db.Querier, box *secrets.Box, wsID, serviceID uuid.UUID, name string) (string, bool, error) {
	var id uuid.UUID
	var next, live []byte
	err := q.QueryRow(ctx, `select v.id, v.next_value_sealed, v.live_value_sealed from variables v join services s on s.environment_id = v.environment_id
		where v.workspace_id = $1 and s.id = $2 and v.name = $3 and (v.service_id = s.id or v.service_id is null)
		and (v.next is not null or v.live is not null)
		order by v.service_id is null limit 1`, wsID, serviceID, name).Scan(&id, &next, &live)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	sealed := next
	if sealed == nil {
		sealed = live
	}
	if sealed == nil {
		return "", true, nil
	}
	v, err := box.Open(sealed, aad(id))
	return string(v), true, err
}

// NamesSetFor are the names among names that a service, or its environment,
// sets itself.
func NamesSetFor(ctx context.Context, q db.Querier, wsID, serviceID uuid.UUID, names []string) (map[string]bool, error) {
	rows, err := q.Query(ctx, `select distinct v.name from variables v join services s on s.environment_id = v.environment_id
		where v.workspace_id = $1 and s.id = $2 and v.name = any($3) and (v.service_id = s.id or v.service_id is null)
		and (v.next is not null or v.live is not null)`, wsID, serviceID, names)
	if err != nil {
		return nil, err
	}
	got, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, n := range got {
		out[n] = true
	}
	return out, nil
}

// EnvValue is one variable of an environment, as the next deploy uses it
// (or as deployed, when no change waits).
type EnvValue struct {
	ID        uuid.UUID
	ServiceID *uuid.UUID // nil: the environment's own, every part reads it
	Name      string
	Value     string
	AsFile    string
}

// EnvValues are an environment's variables with their values, for a look
// at which parts name another (#96: the apps of a MariaDB or MySQL part).
// A variable deleted at the next deploy is left out.
func EnvValues(ctx context.Context, q db.Querier, box *secrets.Box, wsID, envID uuid.UUID) ([]EnvValue, error) {
	return EnvValuesOf(ctx, q, box, wsID, envID, Next)
}

// EnvValuesOf is EnvValues as which reads them: Next (staged, what the next
// dashboard deploy uses) or Live (as deployed, what runs now; a variable
// not deployed yet is left out).
func EnvValuesOf(ctx context.Context, q db.Querier, box *secrets.Box, wsID, envID uuid.UUID, which Which) ([]EnvValue, error) {
	cols := `next, next_value_sealed from variables where workspace_id = $1 and environment_id = $2 and next is not null`
	if which == Live {
		cols = `live, live_value_sealed from variables where workspace_id = $1 and environment_id = $2 and live is not null`
	}
	rows, err := q.Query(ctx, `select id, service_id, name, `+cols+` order by name`, wsID, envID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []EnvValue
	for rows.Next() {
		var v EnvValue
		var meta []byte
		var sealed []byte
		if err := rows.Scan(&v.ID, &v.ServiceID, &v.Name, &meta, &sealed); err != nil {
			return nil, err
		}
		var m Meta
		_ = json.Unmarshal(meta, &m)
		v.AsFile = m.AsFile
		if sealed != nil {
			b, err := box.Open(sealed, aad(v.ID))
			if err != nil {
				return nil, err
			}
			v.Value = string(b)
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
