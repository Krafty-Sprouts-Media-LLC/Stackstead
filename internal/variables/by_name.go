// The Variables page shows one row for each name (#2478): these are the
// actions that work on a name across several parts at once, and what the page
// needs to put a name's values together without being given a secret.
package variables

import (
	"context"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// Follows says whether a part's own value is only a reference to its own
// name, as an import keeps `X: ${X:-}` (#2016): the part then reads the value
// set for every part, or nothing when there is none.
func Follows(name, value string) bool {
	const under = "\x00"
	out, used, _, _ := expandRefs(value, nil, name, func() (string, bool) { return under, true })
	return out == under && len(used) == 0
}

// remove stages a variable's removal; one never deployed goes at once.
func remove(ctx context.Context, tx pgx.Tx, wsID uuid.UUID, x row) error {
	q := `update variables set next = null, next_value_sealed = null, updated_at = now() where workspace_id = $1 and id = $2`
	if x.Live == nil {
		q = `delete from variables where workspace_id = $1 and id = $2`
	}
	_, err := tx.Exec(ctx, q, wsID, x.ID)
	return err
}

// Unused is a part's own empty value that stands in the way of a filled one
// set for every part (#2479).
type Unused struct {
	ID        uuid.UUID
	ServiceID uuid.UUID
	Name      string
}

// UnusedShared lists the parts' own empty values that keep those parts from a
// filled shared value, as the next deploy would read them.
func UnusedShared(ctx context.Context, q db.Querier, box *secrets.Box, wsID, envID uuid.UUID) ([]Unused, error) {
	rows, err := load(ctx, q, wsID, envID)
	if err != nil {
		return nil, err
	}
	return unusedOf(box, rows)
}

func unusedOf(box *secrets.Box, rows []row) ([]Unused, error) {
	shared := map[string]*Meta{}
	for _, x := range rows {
		if x.ServiceID != nil || x.Next == nil {
			continue
		}
		v, err := box.Open(x.NextSealed, aad(x.ID))
		if err != nil {
			return nil, err
		}
		if len(v) > 0 {
			shared[x.Name] = x.Next
		}
	}
	var out []Unused
	for _, x := range rows {
		m := shared[x.Name]
		if x.ServiceID == nil || x.Next == nil || m == nil || len(m.LimitedTo) > 0 && !slices.Contains(m.LimitedTo, *x.ServiceID) {
			continue
		}
		v, err := box.Open(x.NextSealed, aad(x.ID))
		if err != nil {
			return nil, err
		}
		if len(v) == 0 {
			out = append(out, Unused{ID: x.ID, ServiceID: *x.ServiceID, Name: x.Name})
		}
	}
	return out, nil
}

// registerByName adds the actions on a name across parts.
func registerByName(reg *actions.Registry, box *secrets.Box, set func(context.Context, pgx.Tx, actions.Call, setInput) (actions.Result, error)) {
	// variable.set_for gives a name one value on the parts chosen, all of it or
	// none. For every part it is one shared value, and the parts' own ones go;
	// for some it is their own. The parts left out keep what they have.
	reg.Register(actions.Definition{
		Name: "variable.set_for", Risk: actions.RiskMedium, MinRole: tenancy.RoleDeveloper,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				EnvironmentID uuid.UUID
				Name          string
				Value         string
				Secret        bool
				// Parts are the parts chosen, of the Shown ones: all of them
				// chosen means every part.
				Parts, Shown []uuid.UUID
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			env, err := projects.GetEnvironment(ctx, tx, c.Actor, c.WorkspaceID, in.EnvironmentID)
			if err != nil {
				return actions.Result{}, err
			}
			if len(in.Parts) == 0 {
				return actions.Result{}, actions.Invalid("Choose at least one part.")
			}
			slices.SortFunc(in.Parts, func(a, b uuid.UUID) int { return strings.Compare(a.String(), b.String()) })
			in.Parts = slices.Compact(in.Parts)
			for _, id := range in.Parts {
				if !slices.Contains(in.Shown, id) {
					return actions.Result{}, actions.Invalid("Choose from the app's own parts.")
				}
			}
			// Held, so two people changing one name do not mix their halves.
			if _, err := tx.Exec(ctx, `select 1 from environments where workspace_id = $1 and id = $2 for no key update`, c.WorkspaceID, env.ID); err != nil {
				return actions.Result{}, err
			}
			parts, err := names(ctx, tx, `select name from services where workspace_id = $1 and environment_id = $2 and kind <> 'database' and id = any($3) order by name`, c.WorkspaceID, env.ID, in.Parts)
			if err != nil {
				return actions.Result{}, err
			}
			if len(parts) != len(in.Parts) {
				return actions.Result{}, actions.Invalid("The app's parts changed while this was open. Open it again, then save.")
			}
			name := strings.TrimSpace(in.Name)
			all, err := load(ctx, tx, c.WorkspaceID, env.ID)
			if err != nil {
				return actions.Result{}, err
			}
			var shared *row
			own := map[uuid.UUID]row{}
			secret := in.Secret
			for _, x := range all {
				if x.Name != name || x.Next == nil {
					continue
				}
				// A name kept secret anywhere stays secret everywhere.
				secret = secret || x.Next.Secret
				if x.ServiceID == nil {
					shared = &x
				} else {
					own[*x.ServiceID] = x
				}
			}
			follows := map[uuid.UUID]bool{}
			asFile := ""
			for _, id := range in.Shown {
				x, has := own[id]
				if !has {
					continue
				}
				v, err := box.Open(x.NextSealed, aad(x.ID))
				if err != nil {
					return actions.Result{}, err
				}
				follows[id] = x.Next.Expand && Follows(name, string(v))
				if slices.Contains(in.Parts, id) && asFile == "" {
					asFile = x.Next.AsFile
				}
			}
			reaches := func(id uuid.UUID) bool {
				return shared != nil && (len(shared.Next.LimitedTo) == 0 || slices.Contains(shared.Next.LimitedTo, id))
			}
			ownValue := func(id uuid.UUID) bool { _, has := own[id]; return has && !follows[id] }
			if shared != nil {
				asFile = shared.Next.AsFile
			}
			every := sameParts(in.Parts, in.Shown)
			// The shared value is the one to change when it is for every part,
			// or when all who read it now are chosen: else the parts left out
			// would change too, or an unread value would stay behind.
			read, others := false, false
			for _, id := range in.Shown {
				if reaches(id) && !ownValue(id) {
					read = true
					others = others || !slices.Contains(in.Parts, id)
				}
			}
			// An app of one part keeps that part's own value its own.
			alone := len(in.Shown) == 1 && shared == nil && ownValue(in.Shown[0])
			toShared := every && !alone || read && !others

			one := setInput{EnvironmentID: env.ID, Name: name, Value: in.Value, Secret: secret}
			var res actions.Result
			keep := func(r actions.Result) {
				// The words say how the value is kept; one part keeping it as
				// typed is the one to hear of.
				if o, _ := r.Output.(map[string]any); res.Output == nil || o["kept"] != "" {
					res = r
				}
			}
			if toShared {
				all := one
				all.AsFile = asFile
				if every && slices.ContainsFunc(in.Parts, func(id uuid.UUID) bool { return !reaches(id) }) {
					all.LimitedTo = []uuid.UUID{} // no longer for some parts only
				}
				r, err := set(ctx, tx, c, all)
				if err != nil {
					return actions.Result{}, err
				}
				keep(r)
			}
			for _, id := range in.Parts {
				x, has := own[id]
				if toShared && (every || reaches(id)) {
					if ownValue(id) {
						if err := remove(ctx, tx, c.WorkspaceID, x); err != nil {
							return actions.Result{}, err
						}
					}
					continue
				}
				each := one
				each.ServiceID = &id
				if has {
					each.AsFile = x.Next.AsFile
				} else if reaches(id) {
					each.AsFile = shared.Next.AsFile
				}
				r, err := set(ctx, tx, c, each)
				if err != nil {
					return actions.Result{}, err
				}
				keep(r)
			}
			kind, to := "variable", strings.Join(parts, ", ")
			if secret {
				kind = "secret"
			}
			if every {
				to = "every part"
			}
			res.Activity.Summary = "Set " + kind + " " + name + " for " + to + " in " + env.Name + ". It takes effect with the next deploy."
			return res, nil
		},
	})

	// variable.use_shared takes away parts' own empty values, so those parts
	// read the filled one set for every part (#2479). Any other value named is
	// left alone: an empty value may be meant, so only a person asks for this.
	reg.Register(actions.Definition{
		Name: "variable.use_shared", Risk: actions.RiskMedium, MinRole: tenancy.RoleDeveloper,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				EnvironmentID uuid.UUID
				IDs           []uuid.UUID
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			env, err := projects.GetEnvironment(ctx, tx, c.Actor, c.WorkspaceID, in.EnvironmentID)
			if err != nil {
				return actions.Result{}, err
			}
			if _, err := tx.Exec(ctx, `select 1 from variables where workspace_id = $1 and environment_id = $2 for update`, c.WorkspaceID, env.ID); err != nil {
				return actions.Result{}, err
			}
			rows, err := load(ctx, tx, c.WorkspaceID, env.ID)
			if err != nil {
				return actions.Result{}, err
			}
			unused, err := unusedOf(box, rows)
			if err != nil {
				return actions.Result{}, err
			}
			var used []string
			n := 0
			for _, u := range unused {
				if !slices.Contains(in.IDs, u.ID) {
					continue
				}
				if err := guardDatabase(ctx, tx, c, &u.ServiceID, u.Name); err != nil {
					return actions.Result{}, err
				}
				at := slices.IndexFunc(rows, func(x row) bool { return x.ID == u.ID })
				if err := remove(ctx, tx, c.WorkspaceID, rows[at]); err != nil {
					return actions.Result{}, err
				}
				n++
				if !slices.Contains(used, u.Name) {
					used = append(used, u.Name)
				}
			}
			if n == 0 {
				return actions.Result{}, actions.Invalid("Nothing to change: these parts already read the values set for every part.")
			}
			return actions.Result{
				Output: map[string]any{"names": used, "removed": n},
				Activity: activity.Entry{Summary: "Took away empty values in " + env.Name + ", so its parts read the ones set for every part: " + strings.Join(used, ", ") + ". It takes effect with the next deploy.",
					TargetKind: "environment", TargetID: env.ID.String()},
			}, nil
		},
	})
}
