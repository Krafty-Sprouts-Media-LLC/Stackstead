// Notification settings: a workspace's channels with their levels, its mail
// service, quiet hours and where an outage goes right now; each person's own
// choice; what an app hears; and the installation's own. Changes go through
// actions (internal/notify); a secret is never returned.
package api

import (
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/alerts"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/notify"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

func (s *server) mountNotify(h func(string, http.HandlerFunc)) {
	ws := func(fn http.HandlerFunc) http.HandlerFunc { return s.requireAuth(s.requireWorkspace(fn)) }
	act := func(name string, status int, path map[string]string) http.HandlerFunc {
		return ws(func(w http.ResponseWriter, r *http.Request) { s.runWithPath(w, r, name, status, path) })
	}
	inst := func(fn http.HandlerFunc) http.HandlerFunc { return s.requireSession(false, s.requireInstanceAdmin(fn)) }
	instAct := func(name string, path map[string]string) http.HandlerFunc {
		return inst(func(w http.ResponseWriter, r *http.Request) { s.runWithPath(w, r, name, 200, path) })
	}
	id := map[string]string{"id": "id"}
	h("GET /api/v1/workspaces/{ws}/notifications/channels", ws(s.listChannels(false)))
	h("POST /api/v1/workspaces/{ws}/notifications/channels", act("notify.channel.save", 200, nil))
	h("PUT /api/v1/workspaces/{ws}/notifications/channels/{id}", act("notify.channel.save", 200, id))
	h("POST /api/v1/workspaces/{ws}/notifications/channels/{id}/test", act("notify.channel.test", 200, id))
	h("DELETE /api/v1/workspaces/{ws}/notifications/channels/{id}", act("notify.channel.delete", 200, id))
	h("GET /api/v1/instance/notifications/channels", inst(s.listChannels(true)))
	h("POST /api/v1/instance/notifications/channels", instAct("notify.instance.channel.save", nil))
	h("PUT /api/v1/instance/notifications/channels/{id}", instAct("notify.instance.channel.save", id))
	h("POST /api/v1/instance/notifications/channels/{id}/test", instAct("notify.instance.channel.test", id))
	h("DELETE /api/v1/instance/notifications/channels/{id}", instAct("notify.instance.channel.delete", id))

	h("GET /api/v1/workspaces/{ws}/notifications", ws(s.notifications(false)))
	h("PUT /api/v1/workspaces/{ws}/notifications/channels/{id}/levels", act("notify.channel.levels", 200, id))
	h("PUT /api/v1/workspaces/{ws}/notifications/quiet", act("notify.quiet.set", 200, nil))
	h("PUT /api/v1/workspaces/{ws}/notifications/mail", act("notify.mail.save", 200, nil))
	h("POST /api/v1/workspaces/{ws}/notifications/mail/test", act("notify.mail.test", 200, nil))
	h("PUT /api/v1/workspaces/{ws}/notifications/mail/apps", act("notify.mail.apps_key.set", 200, nil))
	h("PUT /api/v1/workspaces/{ws}/notifications/mail/records", act("notify.mail.records.set", 200, nil))
	h("GET /api/v1/workspaces/{ws}/services/{id}/mail", ws(s.appMail))
	h("PUT /api/v1/workspaces/{ws}/services/{id}/mail", act("service.mail.set", 200, map[string]string{"id": "serviceId"}))
	h("POST /api/v1/workspaces/{ws}/services/{id}/mail/keep", act("apps.mail.keep", 200, map[string]string{"id": "serviceId"}))
	h("POST /api/v1/workspaces/{ws}/services/{id}/mail/use", act("apps.mail.use", 200, map[string]string{"id": "serviceId"}))
	h("PUT /api/v1/workspaces/{ws}/notifications/me", act("notify.choice.set", 200, nil))
	h("GET /api/v1/instance/notifications", inst(s.notifications(true)))
	h("PUT /api/v1/instance/notifications/channels/{id}/levels", instAct("notify.instance.channel.levels", id))
	h("PUT /api/v1/instance/notifications/mail", instAct("notify.instance.mail.save", nil))
	h("POST /api/v1/instance/notifications/mail/test", instAct("notify.instance.mail.test", nil))
	h("PUT /api/v1/instance/notifications/mail/records", instAct("notify.instance.mail.records.set", nil))
	h("PUT /api/v1/instance/notifications/me", instAct("notify.instance.choice.set", nil))
	h("GET /api/v1/me/notifications", s.requireSession(false, s.myNotifications))
	h("GET /api/v1/workspaces/{ws}/projects/{id}/notifications", ws(s.appNotifications))
	h("PUT /api/v1/workspaces/{ws}/projects/{id}/notifications", act("project.notify.set", 200, map[string]string{"id": "projectId"}))
	// An app's own limits (Phase 8 rest): anyone who sees the app reads them; developers and above change them.
	h("GET /api/v1/workspaces/{ws}/projects/{id}/limits", ws(s.appLimits))
	h("POST /api/v1/workspaces/{ws}/projects/{id}/limits", act("limit.add", 200, map[string]string{"id": "projectId"}))
	h("PUT /api/v1/workspaces/{ws}/projects/{id}/limits/{limitId}", act("limit.change", 200, map[string]string{"limitId": "id"}))
	h("DELETE /api/v1/workspaces/{ws}/projects/{id}/limits/{limitId}", act("limit.remove", 200, map[string]string{"limitId": "id"}))
}

// appLimits are the limits set on an app: each with the line the settings
// show, the copy it watches and who set it.
func (s *server) appLimits(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		WriteError(w, errNotFound, s.Logf)
		return
	}
	list, err := alerts.ListLimits(r.Context(), s.Pool, actorFrom(r), workspaceFrom(r), id)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	writeJSON(w, 200, map[string]any{"limits": list})
}

// roleDefaults are where each role starts, for the screen to show.
var roleDefaults = map[string]notify.Choice{
	string(tenancy.RoleOwner): notify.DefaultChoice(tenancy.RoleOwner), string(tenancy.RoleAdmin): notify.DefaultChoice(tenancy.RoleAdmin),
	string(tenancy.RoleDeveloper): notify.DefaultChoice(tenancy.RoleDeveloper), string(tenancy.RoleViewer): notify.DefaultChoice(tenancy.RoleViewer),
}

// notifications is the workspace's (or the installation's) settings: where
// an outage goes now, quiet hours, the mail service and the channels. Below
// admin, only where an outage goes and the quiet hours: who else gets what
// is for admins.
func (s *server) notifications(instance bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		var ws *uuid.UUID
		admin := true
		if !instance {
			id := workspaceFrom(r)
			ws, admin = &id, actorFrom(r).Role.AtLeast(tenancy.RoleAdmin)
		}
		outage, err := notify.Overview(ctx, s.Pool, ws)
		if err != nil {
			WriteError(w, err, s.Logf)
			return
		}
		z, err := notify.QuietOf(ctx, s.Pool, ws)
		if err != nil {
			WriteError(w, err, s.Logf)
			return
		}
		out := map[string]any{"outage": map[string]any{"nobody": outage.Nobody, "sentence": outage.Sentence},
			"quiet": notify.QuietState(z, s.clock()), "roleDefaults": roleDefaults, "admin": admin}
		if admin {
			out["outage"] = outage
			chs, err := notify.Channels(ctx, s.Pool, ws)
			if err != nil {
				WriteError(w, err, s.Logf)
				return
			}
			if chs == nil {
				chs = []notify.Channel{}
			}
			out["channels"] = chs
			mail := map[string]any{"configured": false}
			m, err := notify.GetMail(ctx, s.Pool, ws)
			if err != nil {
				WriteError(w, err, s.Logf)
				return
			}
			if m != nil {
				mail = map[string]any{"configured": true, "provider": notify.ProviderName(m.Host), "host": m.Host, "port": m.Port, "tls": m.TLS, "username": m.Username, "from": m.From, "hasSecret": m.HasSecret}
				records, err := notify.GetRecords(ctx, s.Pool, m.ID)
				if err != nil {
					WriteError(w, err, s.Logf)
					return
				}
				mail["records"] = records
				if ws != nil {
					apps, err := notify.GetAppsState(ctx, s.Pool, *ws)
					if err != nil {
						WriteError(w, err, s.Logf)
						return
					}
					mail["apps"] = apps
					// The apps that send through it, and whether each was deployed since the last change.
					using, err := notify.AppsUsingMail(ctx, s.Pool, *ws)
					if err != nil {
						WriteError(w, err, s.Logf)
						return
					}
					if using == nil {
						using = []notify.AppUsingMail{}
					}
					mail["appsUsing"] = using
				}
				for _, c := range chs {
					if c.Kind == notify.KindEmail {
						mail["status"], mail["lastError"], mail["channelId"] = c.Status(), c.LastError, c.ID
					}
				}
			}
			out["mail"] = mail
		}
		writeJSON(w, 200, out)
	}
}

// myNotifications is the person's own choice in each of their workspaces,
// and for the installation when they are an instance admin.
func (s *server) myNotifications(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	u := userFrom(r)
	type row struct {
		WorkspaceID *uuid.UUID    `json:"workspaceId"`
		Name        string        `json:"name"`
		Role        string        `json:"role"`
		Choice      notify.Choice `json:"choice"`
		Default     notify.Choice `json:"default"`
	}
	list := []row{}
	ms, err := s.Store.Memberships(ctx, u.ID)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	for _, m := range ms {
		id := m.Workspace.ID
		c, err := notify.ChoiceOf(ctx, s.Pool, &id, u.ID)
		if err != nil {
			WriteError(w, err, s.Logf)
			return
		}
		list = append(list, row{WorkspaceID: &id, Name: m.Workspace.Name, Role: string(m.Role), Choice: c, Default: notify.DefaultChoice(m.Role)})
	}
	if u.InstanceAdmin {
		if c, err := notify.ChoiceOf(ctx, s.Pool, nil, u.ID); err == nil {
			list = append(list, row{Name: "This installation", Role: "instance admin", Choice: c, Default: notify.All})
		}
	}
	writeJSON(w, 200, map[string]any{"workspaces": list})
}

// appNotifications is what an app hears: matters less, the people added to
// it, which environment is production and which others are as loud, and
// where its outages go right now.
func (s *server) appNotifications(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	wsID := workspaceFrom(r)
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		WriteError(w, errNotFound, s.Logf)
		return
	}
	p, err := projects.Get(ctx, s.Pool, actorFrom(r), wsID, id)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	var less bool
	var prod *uuid.UUID
	if err := s.Pool.QueryRow(ctx, `select matters_less, coalesce(production_env_id,
			(select e.id from environments e where e.project_id = p.id order by lower(e.name) = 'production' desc, e.created_at, e.id limit 1))
		from projects p where p.id = $1`, p.ID).Scan(&less, &prod); err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	type env struct {
		ID    uuid.UUID `json:"id"`
		Name  string    `json:"name"`
		Loud  bool      `json:"loud"`
		Quiet bool      `json:"quiet"`
	}
	envs := []env{}
	rows, err := s.Pool.Query(ctx, `select id, name, loud from environments where project_id = $1 order by created_at, id`, p.ID)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	for rows.Next() {
		var e env
		if err := rows.Scan(&e.ID, &e.Name, &e.Loud); err != nil {
			rows.Close()
			WriteError(w, err, s.Logf)
			return
		}
		e.Quiet = !e.Loud && (prod == nil || e.ID != *prod)
		envs = append(envs, e)
	}
	rows.Close()
	type person struct {
		UserID uuid.UUID `json:"userId"`
		Email  string    `json:"email"`
	}
	people := []person{}
	rows, err = s.Pool.Query(ctx, `select u.id, u.email from project_people pp join users u on u.id = pp.user_id
		join memberships m on m.user_id = u.id and m.workspace_id = $2 where pp.project_id = $1 order by u.email`, p.ID, wsID)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	for rows.Next() {
		var x person
		if rows.Scan(&x.UserID, &x.Email) == nil {
			people = append(people, x)
		}
	}
	rows.Close()
	sentence, err := notify.AppSentence(ctx, s.Pool, wsID, p.ID)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	writeJSON(w, 200, map[string]any{"mattersLess": less, "people": people, "productionEnvId": prod, "environments": envs, "outageSentence": sentence})
}

func (s *server) listChannels(instance bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var ws *uuid.UUID
		if !instance {
			// Who gets the messages is for admins, like the Settings section.
			if !actorFrom(r).Role.AtLeast(tenancy.RoleAdmin) {
				WriteError(w, errForbidden, s.Logf)
				return
			}
			id := workspaceFrom(r)
			ws = &id
		}
		list, err := notify.Channels(r.Context(), s.Pool, ws)
		if err != nil {
			WriteError(w, err, s.Logf)
			return
		}
		if list == nil {
			list = []notify.Channel{}
		}
		writeJSON(w, 200, map[string]any{"channels": list})
	}
}

// clock is the server's time, or the wall clock.
func (s *server) clock() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// appMail is a part's switch for the workspace's mail, and what it would fill.
func (s *server) appMail(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		WriteError(w, errNotFound, s.Logf)
		return
	}
	m, err := notify.GetAppMail(r.Context(), s.Pool, actorFrom(r), workspaceFrom(r), id)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	writeJSON(w, 200, m)
}
