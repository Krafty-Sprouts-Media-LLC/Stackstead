// Tests for the Stackstead way's offer of the workspace's mail: only for a
// part with its own SMTP settings and a workspace with a key for apps; never
// for an API key; Keep records the exception; Use removes only what it
// lists, at the next deploy, and turns the switch on.
package apps_test

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/apps"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/notify"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

type oworld struct {
	pool               *pgxpool.Pool
	reg                *actions.Registry
	ws, project, env   uuid.UUID
	web, worker, other uuid.UUID
}

var dev = actions.Actor{Kind: actions.ActorPerson, Label: "d@example.com", Role: tenancy.RoleDeveloper}
var adm = actions.Actor{Kind: actions.ActorPerson, Label: "a@example.com", Role: tenancy.RoleAdmin}

func newOWorld(t *testing.T) *oworld {
	t.Helper()
	ctx := context.Background()
	pool := dbtest.New(t)
	box, _ := secrets.LoadOrCreateKey(filepath.Join(t.TempDir(), "master.key"))
	ws, _ := tenancy.NewStore(pool).CreateWorkspace(ctx, pool, "W")
	w := &oworld{pool: pool, reg: actions.NewRegistry(pool), ws: ws.ID, project: uuid.New(), env: uuid.New(),
		web: uuid.New(), worker: uuid.New(), other: uuid.New()}
	notify.RegisterActions(w.reg, &notify.Deps{Pool: pool, Box: box, Senders: map[string]notify.Sender{}, Logf: t.Logf})
	apps.RegisterActions(w.reg, box, nil)
	server, otherProject, otherEnv := uuid.New(), uuid.New(), uuid.New()
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`insert into servers (id, workspace_id, name) values ($1, $2, 'edge-01')`, []any{server, w.ws}},
		{`insert into projects (id, workspace_id, name) values ($1, $2, 'Telema'), ($3, $2, 'Beleteye')`, []any{w.project, w.ws, otherProject}},
		{`insert into environments (id, workspace_id, project_id, name, server_id) values ($1, $2, $3, 'production', $4), ($5, $2, $6, 'production', $4)`,
			[]any{w.env, w.ws, w.project, server, otherEnv, otherProject}},
		{`insert into services (id, workspace_id, environment_id, kind, name, image, tag, settings) values
			($1, $2, $3, 'app', 'web', 'laravel', '1', '{}'), ($4, $2, $3, 'app', 'worker', 'laravel', '1', '{}'), ($5, $2, $6, 'app', 'web', 'node', '1', '{}')`,
			[]any{w.web, w.ws, w.env, w.worker, w.other, otherEnv}},
	} {
		if _, err := pool.Exec(ctx, q.sql, q.args...); err != nil {
			t.Fatal(err)
		}
	}
	w.do(t, adm, "notify.mail.save", map[string]any{"host": "smtp.zeptomail.com", "port": "587", "tls": "starttls",
		"username": "emailapikey", "secret": "own", "from": "alerts@example.com"})
	return w
}

func (w *oworld) do(t *testing.T, a actions.Actor, name string, in any) map[string]any {
	t.Helper()
	out, err := w.try(a, name, in)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return out
}

func (w *oworld) try(a actions.Actor, name string, in any) (map[string]any, error) {
	raw, _ := json.Marshal(in)
	out, err := w.reg.Execute(context.Background(), name, actions.Call{Actor: a, WorkspaceID: w.ws, Input: raw})
	m, _ := out.(map[string]any)
	return m, err
}

// variable sets one on a part (live when live, else only staged), or shared
// by the environment when svc is nil.
func (w *oworld) variable(t *testing.T, svc any, name string, live bool) {
	t.Helper()
	q := `insert into variables (id, workspace_id, environment_id, service_id, name, next, next_value_sealed) values ($1, $2, $3, $4, $5, '{"version":1}', 'x')`
	if live {
		q = `insert into variables (id, workspace_id, environment_id, service_id, name, next, next_value_sealed, live, live_value_sealed)
			values ($1, $2, $3, $4, $5, '{"version":1}', 'x', '{"version":1}', 'x')`
	}
	if _, err := w.pool.Exec(context.Background(), q, uuid.New(), w.ws, w.env, svc, name); err != nil {
		t.Fatal(err)
	}
}

func (w *oworld) offers(t *testing.T) []apps.MailOffer {
	t.Helper()
	o, err := apps.MailOffers(context.Background(), w.pool, dev, w.ws, w.project)
	if err != nil {
		t.Fatal(err)
	}
	return o
}

func TestMailOfferNeedsOwnSMTPAndAKey(t *testing.T) {
	w := newOWorld(t)
	w.variable(t, w.web, "MAIL_HOST", true)
	w.variable(t, w.web, "MAIL_PASSWORD", true)
	w.variable(t, w.worker, "ZEPTOMAIL_TOKEN", true) // an API key: never offered
	// No key for apps yet: nothing offered.
	if o := w.offers(t); len(o) != 0 {
		t.Fatalf("without a key = %+v", o)
	}
	w.do(t, adm, "notify.mail.apps_key.set", map[string]any{"username": "apps", "secret": "pw"})
	o := w.offers(t)
	if len(o) != 1 || o[0].ServiceID != w.web || len(o[0].Remove) != 2 || o[0].Remove[0] != "MAIL_HOST" || o[0].Remove[1] != "MAIL_PASSWORD" {
		t.Fatalf("offers = %+v", o)
	}
	if o[0].Words != "Telema's web sets its own mail server (MAIL_HOST, MAIL_PASSWORD). The workspace's mail, ZeptoMail, can send for it instead and follow a change of provider by itself." {
		t.Fatalf("words = %q", o[0].Words)
	}
}

func TestMailOfferKeep(t *testing.T) {
	w := newOWorld(t)
	w.do(t, adm, "notify.mail.apps_key.set", map[string]any{"username": "apps", "secret": "pw"})
	w.variable(t, w.web, "SMTP_HOST", true)
	if _, err := w.try(actions.Actor{Kind: actions.ActorPerson, Label: "v", Role: tenancy.RoleViewer}, "apps.mail.keep", map[string]any{"serviceId": w.web}); err == nil {
		t.Fatal("a viewer kept it")
	}
	w.do(t, dev, "apps.mail.keep", map[string]any{"serviceId": w.web})
	w.do(t, dev, "apps.mail.keep", map[string]any{"serviceId": w.web}) // once is enough
	if o := w.offers(t); len(o) != 0 {
		t.Fatalf("after Keep = %+v", o)
	}
	notes, _ := apps.Notes(context.Background(), w.pool, w.ws, w.project)
	if len(notes) != 1 || notes[0].Kind != "exception" || notes[0].Text != "Sends mail through its own mail server, not the workspace's mail." {
		t.Fatalf("notes = %+v", notes)
	}
}

func TestMailOfferUse(t *testing.T) {
	ctx := context.Background()
	w := newOWorld(t)
	w.do(t, adm, "notify.mail.apps_key.set", map[string]any{"username": "apps", "secret": "pw"})
	w.variable(t, w.web, "MAIL_HOST", true)      // live: removed at the next deploy
	w.variable(t, w.web, "MAIL_USERNAME", false) // only staged: gone now
	w.variable(t, w.web, "APP_KEY", true)        // not mail: kept
	out := w.do(t, dev, "apps.mail.use", map[string]any{"serviceId": w.web})
	if r, _ := out["removed"].([]string); len(r) != 2 {
		t.Fatalf("removed = %v", out["removed"])
	}
	var staged, gone, kept bool
	_ = w.pool.QueryRow(ctx, `select next is null and live is not null from variables where service_id = $1 and name = 'MAIL_HOST'`, w.web).Scan(&staged)
	_ = w.pool.QueryRow(ctx, `select not exists (select 1 from variables where service_id = $1 and name = 'MAIL_USERNAME')`, w.web).Scan(&gone)
	_ = w.pool.QueryRow(ctx, `select next is not null from variables where service_id = $1 and name = 'APP_KEY'`, w.web).Scan(&kept)
	if !staged || !gone || !kept {
		t.Fatalf("staged %v gone %v kept %v", staged, gone, kept)
	}
	var on bool
	_ = w.pool.QueryRow(ctx, `select use_workspace_mail from services where id = $1`, w.web).Scan(&on)
	if !on {
		t.Fatal("the switch is not on")
	}
	if o := w.offers(t); len(o) != 0 {
		t.Fatalf("after Use = %+v", o)
	}
}

func TestMailOfferSharedVariable(t *testing.T) {
	w := newOWorld(t)
	w.do(t, adm, "notify.mail.apps_key.set", map[string]any{"username": "apps", "secret": "pw"})
	w.variable(t, nil, "MAIL_HOST", true) // shared by the environment
	if o := w.offers(t); len(o) != 0 {
		t.Fatalf("shared = %+v", o)
	}
	if _, err := w.try(dev, "apps.mail.use", map[string]any{"serviceId": w.web}); err == nil {
		t.Fatal("Use removed a shared variable's part")
	}
}

func TestMailOfferOtherWorkspace(t *testing.T) {
	w := newOWorld(t)
	w.do(t, adm, "notify.mail.apps_key.set", map[string]any{"username": "apps", "secret": "pw"})
	raw, _ := json.Marshal(map[string]any{"serviceId": w.web})
	if _, err := w.reg.Execute(context.Background(), "apps.mail.use", actions.Call{Actor: dev, WorkspaceID: uuid.New(), Input: raw}); err == nil {
		t.Fatal("used from another workspace")
	}
}

// A part with a mail server under a name Stackstead does not fill is offered
// the workspace's mail too, and Use removes its own sender with it, so it
// sends as the workspace (#716).
func TestMailOfferOtherServerNamesAndSender(t *testing.T) {
	ctx := context.Background()
	w := newOWorld(t)
	w.do(t, adm, "notify.mail.apps_key.set", map[string]any{"username": "apps", "secret": "pw"})
	w.variable(t, w.web, "SMTP_SERVER", true)
	w.variable(t, w.web, "EMAIL_FROM", false)
	o := w.offers(t)
	if len(o) != 1 || strings.Join(o[0].Remove, ",") != "SMTP_SERVER,EMAIL_FROM" {
		t.Fatalf("offers = %+v", o)
	}
	w.do(t, dev, "apps.mail.use", map[string]any{"serviceId": w.web})
	var gone bool
	_ = w.pool.QueryRow(ctx, `select not exists (select 1 from variables where service_id = $1 and name = 'EMAIL_FROM')`, w.web).Scan(&gone)
	if !gone {
		t.Fatal("its own EMAIL_FROM was kept")
	}
}

// A part with the workspace's mail switched on that sets a mail server of
// its own gets none of it: it is offered Use, which removes what blocks the
// fill, and Keep, which keeps its own and turns the switch off (#1286 review).
func TestMailOfferPartSwitchedOnButBlocked(t *testing.T) {
	ctx := context.Background()
	w := newOWorld(t)
	w.do(t, adm, "notify.mail.apps_key.set", map[string]any{"username": "apps", "secret": "pw"})
	if _, err := w.pool.Exec(ctx, `update services set use_workspace_mail = true where id = $1`, w.web); err != nil {
		t.Fatal(err)
	}
	w.variable(t, w.web, "MAIL_SERVER", true)
	o := w.offers(t)
	if len(o) != 1 || o[0].ServiceID != w.web || strings.Join(o[0].Remove, ",") != "MAIL_SERVER" {
		t.Fatalf("offers = %+v", o)
	}
	if o[0].Words != "Telema's web is switched to the workspace's mail, but sets its own mail server (MAIL_SERVER), so none of the workspace's mail is filled. Use removes MAIL_SERVER at its next deploy." {
		t.Fatalf("words = %q", o[0].Words)
	}
	if _, err := w.pool.Exec(ctx, `insert into alerts (id, workspace_id, kind, subject_kind, subject_id, name, severity, opened_at, title, what, matters, todo)
		values ($1, $2, 'mail-stopped', 'service', $3, 'web', 'action', now(), 'Mail stopped: web', 'w', 'm', 't')`, uuid.New(), w.ws, w.web); err != nil {
		t.Fatal(err)
	}
	w.do(t, dev, "apps.mail.keep", map[string]any{"serviceId": w.web})
	var on, open bool
	_ = w.pool.QueryRow(ctx, `select use_workspace_mail from services where id = $1`, w.web).Scan(&on)
	_ = w.pool.QueryRow(ctx, `select exists (select 1 from alerts where kind = 'mail-stopped' and state = 'open')`).Scan(&open)
	if on || open {
		t.Fatalf("Keep left the switch on %v, the alert open %v", on, open)
	}
}

// A shared EMAIL_FROM never blocks the fill and Use does not remove it: the
// offer says it stays, and Use removes the rest (#1286 review).
func TestMailOfferSharedSender(t *testing.T) {
	w := newOWorld(t)
	w.do(t, adm, "notify.mail.apps_key.set", map[string]any{"username": "apps", "secret": "pw"})
	w.variable(t, w.web, "SMTP_HOST", true)
	w.variable(t, nil, "EMAIL_FROM", true)
	o := w.offers(t)
	if len(o) != 1 || strings.Join(o[0].Remove, ",") != "SMTP_HOST" || !strings.Contains(o[0].Words, "EMAIL_FROM stays, shared by the whole environment") {
		t.Fatalf("offers = %+v", o)
	}
	w.do(t, dev, "apps.mail.use", map[string]any{"serviceId": w.web})
}

// A part kept as an exception, whose switch was turned on later, is offered
// Use again when its own mail blocks the fill.
func TestMailOfferKeptThenSwitchedOn(t *testing.T) {
	ctx := context.Background()
	w := newOWorld(t)
	w.do(t, adm, "notify.mail.apps_key.set", map[string]any{"username": "apps", "secret": "pw"})
	w.variable(t, w.web, "MAIL_SERVER", true)
	w.do(t, dev, "apps.mail.keep", map[string]any{"serviceId": w.web})
	if _, err := w.pool.Exec(ctx, `update services set use_workspace_mail = true where id = $1`, w.web); err != nil {
		t.Fatal(err)
	}
	if o := w.offers(t); len(o) != 1 {
		t.Fatalf("offers = %+v", o)
	}
}

// Use removes the part's own sender with the switch on too, as the docs say;
// a part's own EMAIL_FROM under a shared one is removed, and the shared one
// is said to stay (#1292 review).
func TestMailOfferUseRemovesOwnSenderSwitchedOn(t *testing.T) {
	ctx := context.Background()
	w := newOWorld(t)
	w.do(t, adm, "notify.mail.apps_key.set", map[string]any{"username": "apps", "secret": "pw"})
	if _, err := w.pool.Exec(ctx, `update services set use_workspace_mail = true where id = $1`, w.web); err != nil {
		t.Fatal(err)
	}
	w.variable(t, w.web, "MAIL_SERVER", true)
	w.variable(t, w.web, "MAIL_FROM", false)
	w.variable(t, w.web, "EMAIL_FROM", false)
	w.variable(t, nil, "EMAIL_FROM", true)
	o := w.offers(t)
	if len(o) != 1 || strings.Join(o[0].Remove, ",") != "MAIL_SERVER,EMAIL_FROM,MAIL_FROM" || !strings.Contains(o[0].Words, "EMAIL_FROM stays, shared by the whole environment") {
		t.Fatalf("offers = %+v", o)
	}
	w.do(t, dev, "apps.mail.use", map[string]any{"serviceId": w.web})
	var left int
	_ = w.pool.QueryRow(ctx, `select count(*) from variables where service_id = $1 and name in ('MAIL_FROM', 'EMAIL_FROM') and next is not null`, w.web).Scan(&left)
	if left != 0 {
		t.Fatalf("%d own senders left", left)
	}
}
