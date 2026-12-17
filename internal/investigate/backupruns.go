package investigate

// list_backup_runs: recent backup runs across every server the caller may
// see, with the reasons the failed and skipped ones give, grouped by reason,
// and what is running or waiting on each server now (#1952). It reads only
// the runs of services the caller may see (projects.VisibleTo), and a reason
// that names an app the caller may not see is not passed on.

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
)

// BackupRunLine is one backup run.
type BackupRunLine struct {
	Service     string     `json:"service"`
	Environment string     `json:"environment"`
	Server      string     `json:"server"`
	Part        string     `json:"part"`
	Status      string     `json:"status"`
	Trigger     string     `json:"trigger"`
	QueuedAt    time.Time  `json:"queuedAt"`
	StartedAt   *time.Time `json:"startedAt,omitempty"`
	FinishedAt  *time.Time `json:"finishedAt,omitempty"`
	Bytes       int64      `json:"bytes,omitempty"`
	// Reason is why a run failed or was skipped; it can hold error text.
	Reason string `json:"untrusted_reason,omitempty"`
}

// BackupReason is a reason several parts share, so a whole group reads at once.
type BackupReason struct {
	Status   string   `json:"status"`
	Reason   string   `json:"untrusted_reason"`
	Parts    int      `json:"parts"`
	Services []string `json:"services"`
}

// BackupNow is what backups do on a server now.
type BackupNow struct {
	Server  string          `json:"server"`
	Running []BackupRunLine `json:"running"`
	Waiting int             `json:"waiting"`
}

// hider rewords a skip reason that names an app the reader does not see:
// "Skipped: ingenuary's database base backup had been running on biokpo"
// reads "Skipped: another app's database base backup…". A reason is text kept
// from when the skip happened, so the name in it may be one the app no longer
// has: only the exact name of a service the reader sees is left. Only the
// form the backup slot writes is touched, and only in a skipped reason. A
// reader who sees every app gets it as it is.
type hider struct {
	all     bool
	visible map[string]bool
}

func newHider(ctx context.Context, tx pgx.Tx, c actions.Call) (hider, error) {
	all, _, err := projects.VisibleTo(ctx, tx, c)
	if err != nil || all {
		return hider{all: all}, err
	}
	list, err := visibleServices(ctx, tx, c)
	if err != nil {
		return hider{}, err
	}
	h := hider{visible: map[string]bool{}}
	for _, t := range list {
		h.visible[t.Name] = true
	}
	return h, nil
}

// heldName captures the app named in a skip reason the backup slot wrote
// ("Skipped: <name>'s <what> had been running on <server> …"): a service-name
// character set, nothing wider. The reason may start the text or be said
// inside a longer sentence ("The last try: Skipped: …").
var heldName = regexp.MustCompile(`(?:^|[:.] )Skipped: ([a-z0-9][a-z0-9-]*)'s [^.]* had been running on `)

func (h hider) reason(s string) string {
	if h.all {
		return s
	}
	var b strings.Builder
	last := 0
	for _, m := range heldName.FindAllStringSubmatchIndex(s, -1) {
		if h.visible[s[m[2]:m[3]]] {
			continue
		}
		b.WriteString(s[last:m[2]])
		b.WriteString("another app")
		last = m[3]
	}
	if last == 0 {
		return s
	}
	b.WriteString(s[last:])
	return b.String()
}

func registerBackupRuns(reg *actions.Registry, d Deps) {
	type runsInput struct {
		Service string `json:"service,omitempty" jsonschema:"one service, or empty for every one you can see"`
		Status  string `json:"status,omitempty" jsonschema:"only runs with this status: failed, skipped, succeeded, running or queued"`
		Days    int    `json:"days,omitempty" jsonschema:"how many days back, 1 to 30; default 7"`
	}
	reg.RegisterQuery(actions.Query{
		Name: "list_backup_runs",
		Description: "Recent backup runs across every server you can see, newest first (at most 50), each with its service, server, part, status and, if it failed or was skipped, the reason. " +
			"Also: byReason, the parts whose latest run failed or was skipped, grouped by shared reason (one line for a whole group); and now, what is running or waiting on each server. " +
			"Use it with list_alerts to explain what is wrong with backups right now.",
		MinRole: tenancy.RoleViewer, Input: runsInput{},
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (any, error) {
			in, err := decode[runsInput](c)
			if err != nil {
				return nil, err
			}
			if in.Status != "" && !slices.Contains([]string{"failed", "skipped", "succeeded", "running", "queued"}, in.Status) {
				return nil, actions.Invalid("status is one of failed, skipped, succeeded, running or queued.")
			}
			days := 7
			if in.Days > 0 {
				days = min(in.Days, 30)
			}
			list, err := visibleServices(ctx, tx, c)
			if err != nil {
				return nil, err
			}
			byID := map[uuid.UUID]target{}
			var ids []uuid.UUID
			for _, t := range list {
				byID[t.ID] = t
				ids = append(ids, t.ID)
			}
			if in.Service != "" {
				t, err := service(ctx, tx, c, in.Service)
				if err != nil {
					return nil, err
				}
				ids = []uuid.UUID{t.ID}
			}
			hide, err := newHider(ctx, tx, c)
			if err != nil {
				return nil, err
			}
			cleaners := map[uuid.UUID]func(string) string{}
			clean := func(svc uuid.UUID, s string) (string, error) {
				f, ok := cleaners[svc]
				if !ok {
					if f, err = variables.CleanerFor(ctx, tx, d.Box, c.WorkspaceID, svc); err != nil {
						return "", err
					}
					cleaners[svc] = f
				}
				return hide.reason(f(s)), nil
			}
			servers := map[uuid.UUID]string{}
			srows, err := tx.Query(ctx, `select id, name from servers where workspace_id = $1`, c.WorkspaceID)
			if err != nil {
				return nil, err
			}
			for srows.Next() {
				var id uuid.UUID
				var n string
				if err := srows.Scan(&id, &n); err != nil {
					srows.Close()
					return nil, err
				}
				servers[id] = n
			}
			srows.Close()
			if err := srows.Err(); err != nil {
				return nil, err
			}

			type row struct {
				BackupRunLine
				svc    uuid.UUID
				server uuid.UUID
			}
			scan := func(rows pgx.Rows) ([]row, error) {
				return pgx.CollectRows(rows, func(r pgx.CollectableRow) (row, error) {
					var x row
					err := r.Scan(&x.svc, &x.server, &x.Part, &x.Status, &x.Reason, &x.Trigger, &x.QueuedAt, &x.StartedAt, &x.FinishedAt, &x.Bytes)
					return x, err
				})
			}
			const cols = `r.service_id, coalesce(r.server_id, '00000000-0000-0000-0000-000000000000'), r.part, r.status, r.reason, r.trigger, r.queued_at, r.started_at, r.finished_at, r.bytes`
			since := d.now().Add(-time.Duration(days) * 24 * time.Hour)
			rows, err := tx.Query(ctx, `select `+cols+` from backup_runs r
				where r.workspace_id = $1 and r.service_id = any($2) and r.queued_at > $3 and ($4 = '' or r.status = $4)
				order by r.queued_at desc, r.id desc limit 50`, c.WorkspaceID, ids, since, in.Status)
			if err != nil {
				return nil, err
			}
			recent, err := scan(rows)
			if err != nil {
				return nil, err
			}
			fill := func(x *row) error {
				t := byID[x.svc]
				x.Service, x.Environment = t.Name, t.Environment
				x.Server = servers[t.ServerID]
				if x.server != uuid.Nil {
					x.Server = servers[x.server]
				}
				if x.Status != "failed" && x.Status != "skipped" {
					x.Reason = ""
					return nil
				}
				var err error
				x.Reason, err = clean(x.svc, x.Reason)
				return err
			}
			out := make([]BackupRunLine, 0, len(recent))
			for i := range recent {
				if err := fill(&recent[i]); err != nil {
					return nil, err
				}
				out = append(out, recent[i].BackupRunLine)
			}

			// The parts whose latest run in the last week failed or was skipped.
			rows, err = tx.Query(ctx, `select `+cols+` from (select distinct on (service_id, storage_id, part) * from backup_runs
					where workspace_id = $1 and service_id = any($2) and status in ('succeeded', 'failed', 'skipped')
						and coalesce(finished_at, queued_at) > $3
					order by service_id, storage_id, part, coalesce(finished_at, queued_at) desc) r
				where r.status in ('failed', 'skipped')`, c.WorkspaceID, ids, d.now().Add(-7*24*time.Hour))
			if err != nil {
				return nil, err
			}
			latest, err := scan(rows)
			if err != nil {
				return nil, err
			}
			groups := map[[2]string]*BackupReason{}
			var order [][2]string
			for i := range latest {
				if err := fill(&latest[i]); err != nil {
					return nil, err
				}
				k := [2]string{latest[i].Status, latest[i].Reason}
				g := groups[k]
				if g == nil {
					g = &BackupReason{Status: k[0], Reason: k[1], Services: []string{}}
					groups[k] = g
					order = append(order, k)
				}
				g.Parts++
				if !slices.Contains(g.Services, latest[i].Service) {
					g.Services = append(g.Services, latest[i].Service)
				}
			}
			byReason := make([]BackupReason, 0, len(order))
			for _, k := range order {
				slices.Sort(groups[k].Services)
				byReason = append(byReason, *groups[k])
			}
			slices.SortStableFunc(byReason, func(a, b BackupReason) int { return b.Parts - a.Parts })

			// What runs or waits now.
			rows, err = tx.Query(ctx, `select `+cols+` from backup_runs r
				where r.workspace_id = $1 and r.service_id = any($2) and r.status in ('queued', 'running')
				order by r.queued_at limit 200`, c.WorkspaceID, ids)
			if err != nil {
				return nil, err
			}
			open, err := scan(rows)
			if err != nil {
				return nil, err
			}
			nowBy := map[string]*BackupNow{}
			var nowOrder []string
			for i := range open {
				if err := fill(&open[i]); err != nil {
					return nil, err
				}
				n := nowBy[open[i].Server]
				if n == nil {
					n = &BackupNow{Server: open[i].Server, Running: []BackupRunLine{}}
					nowBy[open[i].Server] = n
					nowOrder = append(nowOrder, open[i].Server)
				}
				if open[i].Status == "running" {
					n.Running = append(n.Running, open[i].BackupRunLine)
				} else {
					n.Waiting++
				}
			}
			now := make([]BackupNow, 0, len(nowOrder))
			for _, s := range nowOrder {
				now = append(now, *nowBy[s])
			}
			return map[string]any{"days": days, "runs": out, "byReason": byReason, "now": now}, nil
		},
	})
}
