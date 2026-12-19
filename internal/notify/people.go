// People and email: each person chooses, per workspace, how much they hear
// by email: Everything, Only what wakes me, Only what is mine, or None. The
// default follows their role; their role only sets where they start. What
// is theirs (a deploy they started, an app they were added to) reaches them
// unless they chose None. The installation's own alerts go to instance
// admins (spec section 8).
package notify

import (
	"context"
	"errors"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// Choice is how much a person hears by email.
type Choice string

// The four choices.
const (
	// All is Everything: Wake me and Tell me today.
	All Choice = "all"
	// WakeOnly is Only what wakes me.
	WakeOnly Choice = "wake"
	// Mine is Only what is mine.
	Mine Choice = "mine"
	// None is None.
	None Choice = "none"
)

// Words is the choice as the dashboard says it.
func (c Choice) Words() string {
	switch c {
	case All:
		return "Everything"
	case WakeOnly:
		return "Only what wakes me"
	case Mine:
		return "Only what is mine"
	}
	return "None"
}

// DefaultChoice is where a role starts: owners and admins hear everything,
// developers and viewers what is theirs. The installation's admins (role
// "") hear everything.
func DefaultChoice(role tenancy.Role) Choice {
	switch role {
	case tenancy.RoleDeveloper, tenancy.RoleViewer:
		return Mine
	}
	return All
}

// Hears reports whether a person with choice c gets a message of level l;
// mine says the message is theirs.
func (c Choice) Hears(l Level, mine bool) bool {
	if l != Wake && l != Today || c == None {
		return false
	}
	return mine || c == All || c == WakeOnly && l == Wake
}

// ChoiceOf is a person's choice in a workspace (the installation when ws is
// nil): the stored one, else their role's default.
func ChoiceOf(ctx context.Context, q db.Querier, ws *uuid.UUID, user uuid.UUID) (Choice, error) {
	var c *string
	var role string
	var err error
	if ws == nil {
		err = q.QueryRow(ctx, `select (select choice from notification_choices where workspace_id is null and user_id = u.id), ''
			from users u where u.id = $1 and u.is_instance_admin`, user).Scan(&c, &role)
	} else {
		err = q.QueryRow(ctx, `select (select choice from notification_choices where workspace_id = m.workspace_id and user_id = m.user_id), m.role
			from memberships m where m.workspace_id = $1 and m.user_id = $2`, *ws, user).Scan(&c, &role)
	}
	if err != nil {
		return "", err
	}
	if c != nil {
		return Choice(*c), nil
	}
	return DefaultChoice(tenancy.Role(role)), nil
}

// setChoice stores a person's choice; they must be a member (or, for the
// installation, an instance admin).
func setChoice(ctx context.Context, tx pgx.Tx, ws *uuid.UUID, user uuid.UUID, c Choice) error {
	switch c {
	case All, WakeOnly, Mine, None:
	default:
		return actions.Invalid("Choose Everything, Only what wakes me, Only what is mine, or None.")
	}
	if user == uuid.Nil {
		return actions.Invalid("Only a person chooses how much they hear.")
	}
	if _, err := ChoiceOf(ctx, tx, ws, user); errors.Is(err, pgx.ErrNoRows) {
		return actions.ErrForbidden
	} else if err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `insert into notification_choices (workspace_id, user_id, choice) values ($1, $2, $3)
		on conflict (workspace_id, user_id) do update set choice = $3`, ws, user, string(c))
	return err
}

// Person is someone an email goes to.
type Person struct {
	UserID uuid.UUID
	Email  string
	// Mine says the message is theirs (it reached them for that reason).
	Mine bool
}

// people are everyone who could hear a workspace's (or the installation's)
// email, with their current choice.
func people(ctx context.Context, q db.Querier, ws *uuid.UUID) (map[uuid.UUID]Person, map[uuid.UUID]Choice, error) {
	var rows pgx.Rows
	var err error
	if ws == nil {
		rows, err = q.Query(ctx, `select u.id, u.email, '', (select choice from notification_choices c where c.workspace_id is null and c.user_id = u.id)
			from users u where u.is_instance_admin`)
	} else {
		rows, err = q.Query(ctx, `select u.id, u.email, m.role, (select choice from notification_choices c where c.workspace_id = m.workspace_id and c.user_id = u.id)
			from memberships m join users u on u.id = m.user_id where m.workspace_id = $1`, *ws)
	}
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	ps, cs := map[uuid.UUID]Person{}, map[uuid.UUID]Choice{}
	for rows.Next() {
		var p Person
		var role string
		var stored *string
		if err := rows.Scan(&p.UserID, &p.Email, &role, &stored); err != nil {
			return nil, nil, err
		}
		c := DefaultChoice(tenancy.Role(role))
		if stored != nil {
			c = Choice(*stored)
		}
		ps[p.UserID], cs[p.UserID] = p, c
	}
	return ps, cs, rows.Err()
}

// Recipients are the people a message on route r reaches by email, in a
// workspace or (ws nil) the installation. Just keep it reaches nobody.
func Recipients(ctx context.Context, q db.Querier, ws *uuid.UUID, r Route) ([]Person, error) {
	if r.Level != Wake && r.Level != Today {
		return nil, nil
	}
	ps, cs, err := people(ctx, q, ws)
	if err != nil {
		return nil, err
	}
	mine := map[uuid.UUID]bool{}
	for _, u := range r.Mine {
		mine[u] = true
	}
	limited, err := limitedTo(ctx, q, ws)
	if err != nil {
		return nil, err
	}
	need := slices.Clone(r.Apps)
	if r.ProjectID != nil {
		need = append(need, *r.ProjectID)
	}
	var out []Person
	for id, p := range ps {
		// A member who sees only some apps hears of those alone (private
		// security item, 2.0.5): the words may name the app and its reasons.
		if sees, ok := limited[id]; ok {
			if !everyIn(need, sees) || r.AppsUnknown && !mine[id] {
				continue
			}
		}
		if cs[id].Hears(r.Level, mine[id]) {
			p.Mine = mine[id]
			out = append(out, p)
		}
	}
	return out, nil
}

// stillHears reports, at send time, whether a person still hears a message
// queued for them: they are still a member (or instance admin) and their
// choice now still takes it.
func stillHears(ctx context.Context, q db.Querier, ws *uuid.UUID, user uuid.UUID, l Level, mine bool) bool {
	c, err := ChoiceOf(ctx, q, ws, user)
	return err == nil && c.Hears(l, mine)
}

// limitedTo is, for each member of ws who sees only some apps, the apps they
// see. Admins and owners see every app, as everywhere else.
func limitedTo(ctx context.Context, q db.Querier, ws *uuid.UUID) (map[uuid.UUID][]uuid.UUID, error) {
	out := map[uuid.UUID][]uuid.UUID{}
	if ws == nil {
		return out, nil
	}
	rows, err := q.Query(ctx, `select m.user_id, coalesce(array_agg(mp.project_id) filter (where mp.project_id is not null), '{}')
		from memberships m left join member_projects mp on mp.workspace_id = m.workspace_id and mp.user_id = m.user_id
		where m.workspace_id = $1 and m.projects_limited and m.role not in ('owner', 'admin')
		group by m.user_id`, *ws)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var u uuid.UUID
		var ids []uuid.UUID
		if err := rows.Scan(&u, &ids); err != nil {
			return nil, err
		}
		out[u] = ids
	}
	return out, rows.Err()
}

// everyIn says whether each of need is in have.
func everyIn(need, have []uuid.UUID) bool {
	for _, n := range need {
		if !slices.Contains(have, n) {
			return false
		}
	}
	return true
}
