package backups

// Policies (design, 6.1): when to back up, how many points to keep, and to
// which storages; and which policy and parts each service follows.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

var clock = regexp.MustCompile(`^([01][0-9]|2[0-3]):[0-5][0-9]$`)

// maxKeep is the most restore points of one kind a policy keeps.
const maxKeep = 1000

type policyInput struct {
	ID          *uuid.UUID  `json:"id"`
	Name        string      `json:"name"`
	Every       string      `json:"every"`
	Hours       int         `json:"hours"`
	At          string      `json:"at"`
	At2         string      `json:"at2"`
	Days        []int       `json:"days"`
	MonthDay    int         `json:"monthDay"`
	KeepHourly  int         `json:"keepHourly"`
	KeepDaily   int         `json:"keepDaily"`
	KeepWeekly  int         `json:"keepWeekly"`
	KeepMonthly int         `json:"keepMonthly"`
	StorageIDs  []uuid.UUID `json:"storageIds"`
	// ConfirmLower is the person's yes to keeping fewer restore points of a
	// kind than before, which removes points at the next backup (#1271).
	ConfirmLower bool `json:"confirmLower"`
	// ConfirmedRemoves is the count of points the yes was given for: when
	// more would go now, it asks again (#1290).
	ConfirmedRemoves *int `json:"confirmedRemoves"`
}

func (in *policyInput) check() error {
	in.Name = strings.TrimSpace(in.Name)
	switch {
	case in.Name == "" || len(in.Name) > 60:
		return actions.Invalid("Give the policy a name of up to 60 characters.")
	case !slices.Contains([]string{"hour", "day", "week", "month"}, in.Every):
		return actions.Invalid("A policy runs every few hours, every day, every week or every month.")
	case in.Every != "hour" && !clock.MatchString(in.At):
		return actions.Invalid("Choose the time a backup runs, as HH:MM in UTC (for example 03:00).")
	case len(in.StorageIDs) == 0:
		return actions.Invalid("Choose at least one storage to keep backups in.")
	}
	// What does not belong to the schedule is cleared, so a plan reads as
	// it runs (#987).
	days := slices.Clone(in.Days)
	slices.Sort(days)
	days = slices.Compact(days)
	for _, d := range days {
		if d < 0 || d > 6 {
			return actions.Invalid("Days of the week go from 0 (Sunday) to 6 (Saturday).")
		}
	}
	hours, at, at2, monthDay := 1, in.At, "", 0
	switch in.Every {
	case "hour":
		hours, at, days = in.Hours, "", nil
		if hours == 0 {
			hours = 1 // a plan from before
		}
		if !slices.Contains([]int{1, 2, 3, 4, 6, 12}, hours) {
			return actions.Invalid("An every-few-hours backup runs every 1, 2, 3, 4, 6 or 12 hours.")
		}
	case "day":
		if in.At2 != "" {
			if !clock.MatchString(in.At2) {
				return actions.Invalid("Choose the second time as HH:MM in UTC (for example 15:00).")
			}
			if in.At2 == in.At {
				return actions.Invalid("Choose two different times for a backup twice a day.")
			}
			at, at2 = min(in.At, in.At2), max(in.At, in.At2)
		}
		if len(days) == 7 {
			days = nil // every day
		}
	case "week":
		if len(days) != 1 {
			return actions.Invalid("Choose the one day of the week a weekly backup runs on.")
		}
	case "month":
		monthDay, days = in.MonthDay, nil
		if monthDay != -1 && (monthDay < 1 || monthDay > 28) {
			return actions.Invalid("Choose the day of the month a monthly backup runs on: 1 to 28, or the last day.")
		}
	}
	in.Hours, in.At, in.At2, in.Days, in.MonthDay = hours, at, at2, days, monthDay
	any := false
	for _, n := range []int{in.KeepHourly, in.KeepDaily, in.KeepWeekly, in.KeepMonthly} {
		if n < 0 || n > maxKeep {
			return actions.Invalid(fmt.Sprintf("Keep between 0 and %d restore points of each kind.", maxKeep))
		}
		any = any || n > 0
	}
	if !any {
		return actions.Invalid("Keep at least one restore point, or the backups would be removed as soon as they are made.")
	}
	// Keeps that fit the schedule: a weekly backup makes no daily points to
	// keep, and "keep 7 daily" would quietly keep 7 weeks (#987).
	switch {
	case in.Every == "week" && in.KeepHourly+in.KeepDaily > 0:
		return actions.Invalid("A weekly backup makes one restore point a week, so keep weekly and monthly points only.")
	case in.Every == "month" && in.KeepHourly+in.KeepDaily+in.KeepWeekly > 0:
		return actions.Invalid("A monthly backup makes one restore point a month, so keep monthly points only.")
	}
	return nil
}

// isUnique reports a unique-constraint violation.
func isUnique(err error) bool {
	var pe *pgconn.PgError
	return errors.As(err, &pe) && pe.Code == "23505"
}

func registerPolicyActions(reg *actions.Registry) {
	reg.Register(actions.Definition{
		Name: "backup.policy.save", Risk: actions.RiskMedium, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in policyInput
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			// A save that leaves out the schedule's newer fields (an older
			// dashboard tab, a script) keeps what the plan has, while it runs
			// on the same kind of schedule (#987).
			// A field sent as null counts as sent (empty).
			var sent struct {
				Hours    json.RawMessage `json:"hours"`
				At2      json.RawMessage `json:"at2"`
				Days     json.RawMessage `json:"days"`
				MonthDay json.RawMessage `json:"monthDay"`
			}
			if err := c.Decode(&sent); err != nil {
				return actions.Result{}, err
			}
			if in.ID != nil {
				old, err := GetPolicy(ctx, tx, c.WorkspaceID, *in.ID)
				if err != nil {
					return actions.Result{}, err
				}
				if old.Every == in.Every {
					if sent.Hours == nil {
						in.Hours = old.Hours
					}
					if sent.At2 == nil {
						in.At2 = old.At2
					}
					if sent.Days == nil {
						in.Days = old.Days
					}
					if sent.MonthDay == nil {
						in.MonthDay = old.MonthDay
					}
				}
			}
			if err := in.check(); err != nil {
				return actions.Result{}, err
			}
			for _, id := range in.StorageIDs {
				s, err := GetStorage(ctx, tx, c.WorkspaceID, id)
				if err != nil {
					return actions.Result{}, err
				}
				if s.CheckedAt == nil || s.CheckError != "" {
					return actions.Result{}, actions.Invalid("The storage " + s.Name + " has not passed a test yet. Test it first.")
				}
			}
			p := Policy{WorkspaceID: c.WorkspaceID}
			summary := "Saved the backup policy "
			if in.ID != nil {
				old, err := GetPolicy(ctx, tx, c.WorkspaceID, *in.ID)
				if err != nil {
					return actions.Result{}, err
				}
				p = old
				// Fewer points kept means points removed at the next backup:
				// never without the person's yes, which says how many (#1271).
				from, to := keepsOf(old), Keeps{in.KeepHourly, in.KeepDaily, in.KeepWeekly, in.KeepMonthly}
				n, _, err := PointsLost(ctx, tx, c.WorkspaceID, old.ID, nil, RegimeOf(old), &Regime{Keeps: to, Storages: in.StorageIDs})
				if err != nil {
					return actions.Result{}, err
				}
				if from.Lowers(to) || n > 0 {
					if !confirmed(in.ConfirmLower, in.ConfirmedRemoves, n) {
						return actions.Result{}, actions.Invalid(askAgain(in.ConfirmLower) + LoweringWords(n) + " Confirm to save.")
					}
					summary = "Lowered the keeps" + removingWords(n) + " of the backup policy "
				}
			}
			p.Name, p.Every, p.Hours, p.At, p.At2, p.Days, p.MonthDay = in.Name, in.Every, in.Hours, in.At, in.At2, in.Days, in.MonthDay
			p.KeepHourly, p.KeepDaily, p.KeepWeekly, p.KeepMonthly = in.KeepHourly, in.KeepDaily, in.KeepWeekly, in.KeepMonthly
			p.StorageIDs = slices.Compact(slices.Clone(in.StorageIDs))
			if err := SavePolicy(ctx, tx, &p); err != nil {
				if isUnique(err) {
					return actions.Result{}, actions.Invalid("A policy called " + p.Name + " exists already.")
				}
				return actions.Result{}, err
			}
			return actions.Result{Output: map[string]any{"id": p.ID},
				Activity: activity.Entry{Summary: summary + p.Name, TargetKind: "backup-policy", TargetID: p.ID.String()}}, nil
		},
	})

	reg.Register(actions.Definition{
		Name: "backup.policy.delete", Risk: actions.RiskMedium, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				ID           uuid.UUID `json:"id"`
				ConfirmLower bool      `json:"confirmLower"`
				// The count the yes was given for (#1290).
				ConfirmedRemoves *int `json:"confirmedRemoves"`
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			p, err := GetPolicy(ctx, tx, c.WorkspaceID, in.ID)
			if err != nil {
				return actions.Result{}, err
			}
			if p.IsDefault {
				return actions.Result{}, actions.Invalid("The default policy is what new services follow, so it stays. Change it instead.")
			}
			def, err := DefaultPolicy(ctx, tx, c.WorkspaceID)
			if err != nil {
				return actions.Result{}, err
			}
			moved, removes := int64(0), 0
			if def != nil {
				// Its services follow the default policy now: when that keeps
				// fewer points, never without the person's yes (#1271).
				// The count is close, not exact: fewer kept of any kind asks
				// too, while there are points.
				n, total, err := PointsLost(ctx, tx, c.WorkspaceID, p.ID, nil, RegimeOf(p), RegimeOf(*def))
				if err != nil {
					return actions.Result{}, err
				}
				if (n > 0 || total > 0 && keepsOf(p).Lowers(keepsOf(*def))) && !confirmed(in.ConfirmLower, in.ConfirmedRemoves, n) {
					return actions.Result{}, actions.Invalid(askAgain(in.ConfirmLower) + movingWords(def.Name, n) + " Confirm to remove the policy.")
				}
				removes = n
				tag, err := tx.Exec(ctx, `update service_backup set policy_id = $2 where policy_id = $1`, p.ID, def.ID)
				if err != nil {
					return actions.Result{}, err
				}
				moved = tag.RowsAffected()
			}
			if _, err := tx.Exec(ctx, `delete from backup_policies where id = $1`, p.ID); err != nil {
				return actions.Result{}, err
			}
			summary := "Removed the backup policy " + p.Name
			if moved > 0 {
				summary += fmt.Sprintf("; its %d services follow %s now", moved, def.Name)
			}
			summary += removingWords(removes)
			return actions.Result{Output: map[string]any{"ok": true, "moved": moved},
				Activity: activity.Entry{Summary: summary, TargetKind: "backup-policy", TargetID: p.ID.String()}}, nil
		},
	})

	reg.Register(actions.Definition{
		Name: "backup.attach", Risk: actions.RiskMedium, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				ServiceID    uuid.UUID  `json:"serviceId"`
				PolicyID     *uuid.UUID `json:"policyId"`
				Parts        []string   `json:"parts"`
				ConfirmLower bool       `json:"confirmLower"`
				// The count the yes was given for (#1290).
				ConfirmedRemoves *int `json:"confirmedRemoves"`
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			name, kind, err := serviceOf(ctx, tx, c, in.ServiceID)
			if err != nil {
				return actions.Result{}, err
			}
			if in.PolicyID == nil {
				if err := Detach(ctx, tx, in.ServiceID); err != nil {
					return actions.Result{}, err
				}
				return actions.Result{Output: map[string]any{"ok": true},
					Activity: activity.Entry{Summary: "Stopped backing up " + name, TargetKind: "service", TargetID: in.ServiceID.String()}}, nil
			}
			p, err := GetPolicy(ctx, tx, c.WorkspaceID, *in.PolicyID)
			if err != nil {
				return actions.Result{}, err
			}
			// A policy that keeps fewer points removes the service's points at
			// its next backup: never without the person's yes (#1271).
			n, ask, err := AttachLost(ctx, tx, c.WorkspaceID, in.ServiceID, p)
			if err != nil {
				return actions.Result{}, err
			}
			if ask && !confirmed(in.ConfirmLower, in.ConfirmedRemoves, n) {
				return actions.Result{}, actions.Invalid(askAgain(in.ConfirmLower) + movingWords(p.Name, n) + " Confirm to change the policy.")
			}
			can := partsOfKind(kind)
			var parts []string
			for _, part := range can { // in a steady order
				if slices.Contains(in.Parts, part) {
					parts = append(parts, part)
				}
			}
			for _, part := range in.Parts {
				if !slices.Contains(can, part) {
					return actions.Result{}, actions.Invalid(fmt.Sprintf("%s can't back up its %s: it is a %s.", name, part, kindWord(kind)))
				}
			}
			if len(parts) == 0 {
				return actions.Result{}, actions.Invalid("Choose at least one part to back up, or choose no policy to stop backing up " + name + ".")
			}
			if err := Attach(ctx, tx, Attachment{ServiceID: in.ServiceID, PolicyID: p.ID, Parts: parts}); err != nil {
				return actions.Result{}, err
			}
			return actions.Result{Output: map[string]any{"ok": true},
				Activity: activity.Entry{Summary: name + " backs up its " + strings.Join(parts, " and ") + " with the policy " + p.Name + removingWords(n),
					TargetKind: "service", TargetID: in.ServiceID.String()}}, nil
		},
	})
}

func kindWord(kind string) string {
	if kind == "database" {
		return "database"
	}
	return "app"
}

// serviceOf is a service the caller may see, with its name and kind. Test
// copies are not found.
func serviceOf(ctx context.Context, q db.Querier, c actions.Call, id uuid.UUID) (name, kind string, err error) {
	var project uuid.UUID
	err = q.QueryRow(ctx, `select s.name, s.kind, e.project_id from services s join environments e on e.id = s.environment_id
		where s.workspace_id = $1 and s.id = $2 and s.restore_of is null`, c.WorkspaceID, id).Scan(&name, &kind, &project)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", ErrNotFound
	}
	if err != nil {
		return "", "", err
	}
	if err := canSee(ctx, q, c, project); err != nil {
		return "", "", err
	}
	return name, kind, nil
}

// CanSeeService refuses (as not found) a service the actor may not see, and
// gives its name.
func CanSeeService(ctx context.Context, q db.Querier, a actions.Actor, ws, id uuid.UUID) (string, error) {
	name, _, err := serviceOf(ctx, q, actions.Call{Actor: a, WorkspaceID: ws}, id)
	return name, err
}

// LoweringWords says what lowering a policy's keeps does, with about how
// many restore points it removes.
func LoweringWords(n int) string {
	switch n {
	case 0:
		return "This keeps fewer restore points than before. None of the points there are now would be removed."
	case 1:
		return "This keeps fewer restore points than before: about 1 point there is now would be removed at the next backup."
	}
	return fmt.Sprintf("This keeps fewer restore points than before: about %d points there are now would be removed at the next backup.", n)
}

// confirmed reports whether the person's yes covers n points going: a yes
// given for fewer points than go now (backups ran since it was asked) asks
// again (#1290); a yes sent without its count covers any.
func confirmed(yes bool, shown *int, n int) bool {
	return yes && (shown == nil || n <= *shown)
}

// askAgain opens the words when a yes was given, for fewer points.
func askAgain(yes bool) string {
	if yes {
		return "Backups ran since you said yes, so more would go now. "
	}
	return ""
}

// removingWords is how an Activity entry ends when points are to go.
func removingWords(n int) string {
	switch n {
	case 0:
		return ""
	case 1:
		return " (about 1 restore point to be removed)"
	}
	return fmt.Sprintf(" (about %d restore points to be removed)", n)
}

// movingWords says what moving to the policy name removes.
func movingWords(name string, n int) string {
	if n == 1 {
		return name + " keeps fewer restore points: about 1 point there is now would be removed at the next backup."
	}
	return fmt.Sprintf("%s keeps fewer restore points: about %d points there are now would be removed at the next backup.", name, n)
}

// AttachLost is about how many of the service's existing restore points
// the next backup would remove if it followed to instead of what it follows
// now (no policy keeps them all). ask is whether to ask first: points would
// go, or to keeps fewer of any kind than its policy now while it has points
// (the count is close, not exact).
func AttachLost(ctx context.Context, q db.Querier, ws, service uuid.UUID, to Policy) (n int, ask bool, err error) {
	at, err := AttachmentOf(ctx, q, service)
	if err != nil {
		return 0, false, err
	}
	var from *Regime
	lowers := false
	if at != nil {
		if at.PolicyID == to.ID {
			return 0, false, nil
		}
		old, err := GetPolicy(ctx, q, ws, at.PolicyID)
		if err != nil {
			return 0, false, err
		}
		from, lowers = RegimeOf(old), keepsOf(old).Lowers(keepsOf(to))
	}
	n, total, err := PointsLost(ctx, q, ws, uuid.Nil, &service, from, RegimeOf(to))
	return n, n > 0 || total > 0 && lowers, err
}
