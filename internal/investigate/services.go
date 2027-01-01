package investigate

// The tools about services: what there is, how one is now, what changed
// around it, its settings (variable names, never values), its deploys and
// its alerts.

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/alerts"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
)

// ServiceLine is a service in a list.
type ServiceLine struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	App         string    `json:"app"`
	Environment string    `json:"environment"`
	Kind        string    `json:"kind"`
	State       string    `json:"state"`
}

// Crash is a copy of a service that ended on its own.
type Crash struct {
	At          time.Time `json:"at"`
	ExitCode    *int      `json:"exitCode"` // null when Docker restarted the copy before its exit was seen
	OutOfMemory bool      `json:"outOfMemory"`
}

// DeployLine is one deploy.
type DeployLine struct {
	ID         uuid.UUID `json:"id"`
	Status     string    `json:"status"`
	Trigger    string    `json:"trigger"`
	StartedBy  string    `json:"startedBy"`
	Tag        string    `json:"tag,omitempty"`
	Commit     string    `json:"commit,omitempty"`
	FailedStep string    `json:"failedStep,omitempty"`
	// Reason can hold raw output: cleaned, and only for those who may read
	// logs.
	Reason     string     `json:"untrusted_reason,omitempty"`
	At         time.Time  `json:"at"`
	FinishedAt *time.Time `json:"finishedAt,omitempty"`
}

// AlertLine is an alert in what, why it matters, what to do form.
type AlertLine struct {
	ID         uuid.UUID  `json:"id"`
	Title      string     `json:"title"`
	Severity   string     `json:"severity"`
	State      string     `json:"state"`
	OpenedAt   time.Time  `json:"openedAt"`
	ResolvedAt *time.Time `json:"resolvedAt,omitempty"`
	What       string     `json:"untrusted_what"`
	Matters    string     `json:"untrusted_matters"`
	Todo       string     `json:"untrusted_todo"`
	// The cause, as far as Stackstead can tell: known, likely or none.
	CauseStrength string `json:"cause_strength,omitempty"`
	Cause         string `json:"untrusted_cause,omitempty"`
	// Server and Parts are for a grouped backup alert: its server, and every
	// part it holds, only those of apps the caller may see.
	Server string      `json:"server,omitempty"`
	Parts  []AlertPart `json:"parts,omitempty"`
}

// AlertPart is a part (of a service) in a grouped backup alert.
type AlertPart struct {
	App     string `json:"app"`
	Service string `json:"service"`
}

// ChangeLine is one thing that changed around a service.
type ChangeLine struct {
	At   time.Time `json:"at"`
	Who  string    `json:"who"`
	What string    `json:"untrusted_what"`
}

// Variable is a variable's name and whether it is secret; never its value.
type Variable struct {
	Name   string `json:"name"`
	Secret bool   `json:"secret"`
}

// deployLine is a deploy for a tool; clean is nil for a caller who may not
// read logs, who then gets no reason.
func deployLine(d deploys.Deployment, clean func(string) string) DeployLine {
	x := DeployLine{ID: d.ID, Status: string(d.Status), Trigger: string(d.Trigger), StartedBy: d.StartedBy, Tag: d.Tag, Commit: d.CommitSHA,
		FailedStep: d.FailedStep, At: d.CreatedAt, FinishedAt: d.FinishedAt}
	if clean != nil {
		x.Reason = clean(d.Reason)
	}
	return x
}

// reasonCleaner gives a cleaner for deploy reasons if the call may read
// logs, nil if not.
func (d Deps) reasonCleaner(ctx context.Context, tx pgx.Tx, c actions.Call, svc uuid.UUID) (func(string) string, error) {
	if !c.Actor.Role.AtLeast(tenancy.RoleDeveloper) || (c.Scope != nil && !c.Scope.Logs) {
		return nil, nil
	}
	return variables.CleanerFor(ctx, tx, d.Box, c.WorkspaceID, svc)
}

func registerServices(reg *actions.Registry, d Deps) {
	reg.RegisterQuery(actions.Query{
		Name:        "list_services",
		Description: "List the services (an app's parts and databases) you can see, each with its app, environment, state and kind. Start here to find an app's and a service's name.",
		MinRole:     tenancy.RoleViewer, Input: struct{}{},
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (any, error) {
			list, err := visibleServices(ctx, tx, c)
			if err != nil {
				return nil, err
			}
			out := []ServiceLine{}
			for _, t := range list {
				var state string
				_ = tx.QueryRow(ctx, `select status from services where id = $1`, t.ID).Scan(&state)
				out = append(out, ServiceLine{ID: t.ID, Name: t.Name, App: t.App, Environment: t.Environment, Kind: t.Kind, State: state})
			}
			return map[string]any{"services": out}, nil
		},
	})

	reg.RegisterQuery(actions.Query{
		Name:        "service_status",
		Description: "How a service is now: copies running and wanted, their health, crashes in the last day (with exit codes and out-of-memory), the last deploy and its outcome, and open alerts.",
		MinRole:     tenancy.RoleViewer, Input: ServiceInput{},
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (any, error) {
			in, err := decode[ServiceInput](c)
			if err != nil {
				return nil, err
			}
			t, err := service(ctx, tx, c, in.Service)
			if err != nil {
				return nil, err
			}
			s, err := services.Get(ctx, tx, actions.Actor{Kind: actions.ActorSystem}, c.WorkspaceID, t.ID)
			if err != nil {
				return nil, projects.ErrNotFound
			}
			out := map[string]any{"name": t.Name, "environment": t.Environment, "state": s.Status}
			wanted := s.Settings.Replicas
			if s.LiveSettings != nil {
				wanted = s.LiveSettings.Replicas
			}
			if s.Kind == services.KindDatabase {
				wanted = 1
			}
			running, health := 0, map[string]int{}
			if d.Actual != nil {
				if a, ok := d.Actual(t.ServerID); ok {
					for _, as := range a.Services {
						if as.ID != t.ID.String() {
							continue
						}
						for _, ct := range as.Containers {
							if ct.State == "running" {
								running++
							}
							if ct.Health != "" {
								health[ct.Health]++
							}
						}
					}
				}
			}
			out["copiesWanted"], out["copiesRunning"], out["health"] = wanted, running, health
			rows, err := tx.Query(ctx, `select at, exit_code, oom_killed from service_deaths where service_id = $1 and at > $2 order by at desc limit 50`,
				t.ID, d.now().Add(-24*time.Hour))
			if err != nil {
				return nil, err
			}
			crashes, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Crash, error) {
				var x Crash
				err := r.Scan(&x.At, &x.ExitCode, &x.OutOfMemory)
				return x, err
			})
			if err != nil {
				return nil, err
			}
			out["crashesLastDay"] = crashes
			if ds, err := deploys.ForService(ctx, tx, c.WorkspaceID, t.ID, 1); err == nil && len(ds) > 0 {
				clean, err := d.reasonCleaner(ctx, tx, c, t.ID)
				if err != nil {
					return nil, err
				}
				out["lastDeploy"] = deployLine(ds[0], clean)
			}
			alerts, err := alertsFor(ctx, tx, c, &t.ID, true)
			if err != nil {
				return nil, err
			}
			out["openAlerts"] = alerts
			return out, nil
		},
	})

	type changesInput struct {
		ServiceInput
		RangeInput
	}
	reg.RegisterQuery(actions.Query{
		Name:        "recent_changes",
		Description: "What changed around a service in a time range, newest first: deploys, settings and variable changes (names only), restarts, and who made them. Default range: the last day.",
		MinRole:     tenancy.RoleViewer, Input: changesInput{},
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (any, error) {
			in, err := decode[changesInput](c)
			if err != nil {
				return nil, err
			}
			t, err := service(ctx, tx, c, in.Service)
			if err != nil {
				return nil, err
			}
			if in.From.IsZero() {
				in.From = d.now().Add(-24 * time.Hour)
			}
			from, to := in.bounds(d.now())
			// What is recorded against the service, its deploys, its variables
			// (and the environment's shared ones), its domains, and its
			// environment as a whole (a promote, discarded changes).
			rows, err := tx.Query(ctx, `select a.at, a.actor_label, a.summary, a.action from activity a
				where a.workspace_id = $1 and a.at between $3 and $4 and (
					(a.target_kind = 'service' and a.target_id = $2::uuid::text)
					or (a.target_kind = 'deployment' and a.target_id in (select id::text from deployments where $2::uuid = any(service_ids) or service_id = $2::uuid))
					or (a.target_kind = 'variable' and a.target_id in (select v.id::text from variables v join services s on s.environment_id = v.environment_id
						where s.id = $2 and (v.service_id = $2 or v.service_id is null)))
					or (a.target_kind = 'domain' and a.target_id in (select id::text from domains where service_id = $2))
					or (a.target_kind = 'environment' and a.target_id = (select environment_id::text from services where id = $2)))
				order by a.at desc limit 50`, c.WorkspaceID, t.ID, from, to)
			if err != nil {
				return nil, err
			}
			changes := []ChangeLine{}
			for rows.Next() {
				var x ChangeLine
				var action string
				if err := rows.Scan(&x.At, &x.Who, &x.What, &action); err != nil {
					rows.Close()
					return nil, err
				}
				switch {
				case seesNames(c):
				case strings.HasPrefix(action, "variable"):
					x.What = "Changed a variable"
				case action == "service.set_required_vars":
					x.What = "Changed which variables a deploy needs"
				case action == "service.create": // these two end with the shared variables it reads
					x.What = "Added it to the app"
				case action == "service.set_group":
					x.What = "Changed its deploy group"
				}
				changes = append(changes, x)
			}
			rows.Close()
			return map[string]any{"from": from, "to": to, "changes": changes}, rows.Err()
		},
	})

	reg.RegisterQuery(actions.Query{
		Name:        "service_settings",
		Description: "A service's settings as they run: image or source, port, health check, copies, limits, volumes, domains, linked databases, and its variables' names marked secret or not. Never a value.",
		MinRole:     tenancy.RoleViewer, Input: ServiceInput{},
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (any, error) {
			in, err := decode[ServiceInput](c)
			if err != nil {
				return nil, err
			}
			t, err := service(ctx, tx, c, in.Service)
			if err != nil {
				return nil, err
			}
			s, err := services.Get(ctx, tx, actions.Actor{Kind: actions.ActorSystem}, c.WorkspaceID, t.ID)
			if err != nil {
				return nil, projects.ErrNotFound
			}
			st := s.Settings
			image, tag := s.Image, s.Tag
			if s.LiveSettings != nil {
				st, image, tag = *s.LiveSettings, s.LiveImage, s.LiveTag
			}
			// A command line can carry a secret: clean both commands.
			clean, err := variables.CleanerFor(ctx, tx, d.Box, c.WorkspaceID, t.ID)
			if err != nil {
				return nil, err
			}
			cleanAll := func(in []string) []string {
				out := make([]string, len(in))
				for i, a := range in {
					out[i] = clean(a)
				}
				return out
			}
			st.Command, st.Health.Command = cleanAll(st.Command), cleanAll(st.Health.Command)
			out := map[string]any{"name": t.Name, "environment": t.Environment, "kind": s.Kind, "image": image + ":" + tag,
				"source": s.Source.Active, "port": st.Port, "health": st.Health, "copies": st.Replicas, "cpu": st.CPU,
				"memoryBytes": st.MemoryBytes, "volumes": st.Volumes, "command": st.Command, "schedule": st.Schedule}
			if s.Source.Active == services.SourceGit {
				out["repository"] = s.Source.Git.FullName
			}
			domains := []map[string]any{}
			drows, err := tx.Query(ctx, `select host, coalesce(cert->>'state', '') from domains where service_id = $1 order by host`, t.ID)
			if err != nil {
				return nil, err
			}
			for drows.Next() {
				var host, cert string
				if err := drows.Scan(&host, &cert); err != nil {
					drows.Close()
					return nil, err
				}
				domains = append(domains, map[string]any{"host": host, "certificate": cert})
			}
			drows.Close()
			out["domains"] = domains
			var linked []string
			lrows, err := tx.Query(ctx, `select d.name from database_links l join services d on d.id = l.database_id where l.service_id = $1 order by d.name`, t.ID)
			if err != nil {
				return nil, err
			}
			for lrows.Next() {
				var n string
				_ = lrows.Scan(&n)
				linked = append(linked, n)
			}
			lrows.Close()
			out["linkedDatabases"] = linked
			if seesNames(c) {
				vars := []Variable{}
				vrows, err := tx.Query(ctx, `select distinct on (name) name, coalesce(live, next) from variables
					where workspace_id = $1 and environment_id = $2 and (service_id = $3 or service_id is null)
					order by name, service_id nulls last`, c.WorkspaceID, t.EnvironmentID, t.ID)
				if err != nil {
					return nil, err
				}
				for vrows.Next() {
					var v Variable
					var meta []byte
					if err := vrows.Scan(&v.Name, &meta); err != nil {
						vrows.Close()
						return nil, err
					}
					var m struct{ Secret bool }
					_ = json.Unmarshal(meta, &m)
					v.Secret = m.Secret
					vars = append(vars, v)
				}
				vrows.Close()
				out["variables"] = vars
			}
			return out, nil
		},
	})

	reg.RegisterQuery(actions.Query{
		Name:        "list_deployments",
		Description: "A service's recent deploys, newest first: when, who or what started them, the commit or image, the outcome, and the failed step if one failed.",
		MinRole:     tenancy.RoleViewer, Input: ServiceInput{},
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (any, error) {
			in, err := decode[ServiceInput](c)
			if err != nil {
				return nil, err
			}
			t, err := service(ctx, tx, c, in.Service)
			if err != nil {
				return nil, err
			}
			ds, err := deploys.ForService(ctx, tx, c.WorkspaceID, t.ID, 20)
			if err != nil {
				return nil, err
			}
			clean, err := d.reasonCleaner(ctx, tx, c, t.ID)
			if err != nil {
				return nil, err
			}
			out := []DeployLine{}
			for _, x := range ds {
				out = append(out, deployLine(x, clean))
			}
			return map[string]any{"deployments": out}, nil
		},
	})

	type alertsInput struct {
		Service string `json:"service,omitempty" jsonschema:"a service, or empty for every alert you can see"`
		Ended   bool   `json:"ended,omitempty" jsonschema:"also alerts that ended in the last 7 days"`
	}
	reg.RegisterQuery(actions.Query{
		Name:        "list_alerts",
		Description: "Open alerts (and, if asked, ones that ended in the last 7 days) for a service or for everything you can see, each with what happened, why it matters and what to do.",
		MinRole:     tenancy.RoleViewer, Input: alertsInput{},
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (any, error) {
			in, err := decode[alertsInput](c)
			if err != nil {
				return nil, err
			}
			var svc *uuid.UUID
			if in.Service != "" {
				t, err := service(ctx, tx, c, in.Service)
				if err != nil {
					return nil, err
				}
				svc = &t.ID
			}
			list, err := alertsFor(ctx, tx, c, svc, !in.Ended)
			if err != nil {
				return nil, err
			}
			return map[string]any{"alerts": list}, nil
		},
	})
}

// alertsFor lists alerts about the services (and their servers) the call may
// see, or about one service.
func alertsFor(ctx context.Context, tx pgx.Tx, c actions.Call, svc *uuid.UUID, openOnly bool) ([]AlertLine, error) {
	list, err := visibleServices(ctx, tx, c)
	if err != nil {
		return nil, err
	}
	// groupSrv are the servers whose grouped backup alerts may cover the
	// parts asked about: asked about one part, its server's, kept only when
	// the group holds that part (#1958).
	var svcIDs, srvIDs, groupSrv []uuid.UUID
	for _, t := range list {
		if svc == nil || t.ID == *svc {
			svcIDs = append(svcIDs, t.ID)
			groupSrv = append(groupSrv, t.ServerID)
			if svc == nil {
				srvIDs = append(srvIDs, t.ServerID)
			}
		}
	}
	all, ids, err := projects.VisibleTo(ctx, tx, c)
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `select title, severity, state, opened_at, resolved_at, what, matters, todo, cause_strength, cause_text, id, kind, name, detail from alerts
		where workspace_id = $1 and ((subject_kind = 'service' and subject_id = any($2)) or (subject_kind = 'server' and subject_id = any($3)) or (kind = 'backup-group' and server_id = any($5)))
		and (state = 'open' or (not $4 and resolved_at > now() - interval '7 days'))
		order by case severity when 'outage' then 0 when 'action' then 1 else 2 end, opened_at desc limit 50`,
		c.WorkspaceID, svcIDs, srvIDs, openOnly, groupSrv)
	if err != nil {
		return nil, err
	}
	type line struct {
		AlertLine
		id                 uuid.UUID
		kind, name, detail string
	}
	lines, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (line, error) {
		var a line
		return a, r.Scan(&a.Title, &a.Severity, &a.State, &a.OpenedAt, &a.ResolvedAt, &a.What, &a.Matters, &a.Todo, &a.CauseStrength, &a.Cause, &a.id, &a.kind, &a.name, &a.detail)
	})
	if err != nil {
		return nil, err
	}
	out := make([]AlertLine, 0, len(lines))
	hide, err := newHider(ctx, tx, c)
	if err != nil {
		return nil, err
	}
	for _, l := range lines {
		l.ID = l.id
		// A grouped backup alert names the apps it holds: someone who sees only some read only those (#1951).
		if l.kind == alerts.KindBackupGroup {
			every := alerts.GroupMembersOf(ctx, tx, l.id, time.Now()) // none once it has ended
			if svc != nil && !slices.ContainsFunc(every, func(m alerts.GroupMember) bool { return m.Service == *svc }) {
				continue // another part's group on the same server
			}
			var seen []alerts.GroupMember
			for _, m := range every {
				if all || slices.Contains(ids, m.App) {
					seen = append(seen, m)
					l.Parts = append(l.Parts, AlertPart{App: m.AppName, Service: m.Name})
				}
			}
			l.Server = l.name
			if !all {
				l.Title, l.What, l.Todo = alerts.GroupWords(l.name, hide.reason(l.detail), seen, len(seen))
				l.Cause = hide.reason(l.Cause)
			}
		}
		out = append(out, l.AlertLine)
	}
	return out, nil
}
