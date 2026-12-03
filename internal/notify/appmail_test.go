// Tests for Send email through the workspace's mail: the names each
// framework reads, the apps' key and never Stackstead's own, and none at all
// when the app sets any mail variable itself (Review Focus 1).
package notify_test

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/notify"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
)

// appWorld is a workspace with a mail service, a key for apps, and an app
// "Telema" with one part.
type appWorld struct {
	*nworld
	env, svc uuid.UUID
}

func newAppWorld(t *testing.T, image string) *appWorld {
	t.Helper()
	w := &appWorld{nworld: newNWorld(t)}
	ctx := context.Background()
	server, project := uuid.New(), uuid.New()
	w.env, w.svc = uuid.New(), uuid.New()
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`insert into servers (id, workspace_id, name) values ($1, $2, 'edge-01')`, []any{server, w.ws}},
		{`insert into projects (id, workspace_id, name) values ($1, $2, 'Telema')`, []any{project, w.ws}},
		{`insert into environments (id, workspace_id, project_id, name, server_id) values ($1, $2, $3, 'production', $4)`, []any{w.env, w.ws, project, server}},
		{`insert into services (id, workspace_id, environment_id, kind, name, image, tag, settings) values ($1, $2, $3, 'app', 'web', $4, '1', '{"port": 8000}')`,
			[]any{w.svc, w.ws, w.env, image}},
	} {
		if _, err := w.pool.Exec(ctx, q.sql, q.args...); err != nil {
			t.Fatal(err)
		}
	}
	w.saveMail(t)
	if _, err := w.exec(t, "notify.mail.apps_key.set", map[string]any{"username": "apps-key", "secret": "apps-password", "from": "Telema <noreply@telema.example>"}); err != nil {
		t.Fatal(err)
	}
	return w
}

func (w *appWorld) service(t *testing.T) services.Service {
	t.Helper()
	s, err := services.Get(context.Background(), w.pool, actions.Actor{Kind: actions.ActorSystem}, w.ws, w.svc)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func (w *appWorld) fill(t *testing.T) map[string]variables.Automatic {
	t.Helper()
	out, err := notify.AppMailAutomatic(w.d.Box)(context.Background(), w.pool, w.service(t))
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func (w *appWorld) switchOn(t *testing.T, on bool) error {
	t.Helper()
	_, err := w.exec(t, "service.mail.set", map[string]any{"serviceId": w.svc, "on": on})
	return err
}

// own sets a variable on the part (service) or its environment (shared).
func (w *appWorld) own(t *testing.T, name string, shared bool, limitedTo ...uuid.UUID) {
	t.Helper()
	var svc any = w.svc
	if shared {
		svc = nil
	}
	meta := map[string]any{"version": 1}
	if len(limitedTo) > 0 {
		meta["limitedTo"] = limitedTo
	}
	// Set now and staged alike, as after a deploy.
	if _, err := w.pool.Exec(context.Background(), `insert into variables (id, workspace_id, environment_id, service_id, name, next, next_value_sealed, live, live_value_sealed)
		values ($1, $2, $3, $4, $5, $6, 'x', $6, 'x')`, uuid.New(), w.ws, w.env, svc, name, meta); err != nil {
		t.Fatal(err)
	}
}

func TestAppMailOffFillsNothing(t *testing.T) {
	w := newAppWorld(t, "ghcr.io/acme/telema")
	if out := w.fill(t); len(out) != 0 {
		t.Fatalf("off = %v", out)
	}
}

func TestAppMailLaravel(t *testing.T) {
	w := newAppWorld(t, "ghcr.io/acme/laravel-telema")
	if err := w.switchOn(t, true); err != nil {
		t.Fatal(err)
	}
	out := w.fill(t)
	want := map[string]string{"MAIL_MAILER": "smtp", "MAIL_HOST": "smtp.zeptomail.com", "MAIL_PORT": "587", "MAIL_USERNAME": "apps-key",
		"MAIL_PASSWORD": "apps-password", "MAIL_ENCRYPTION": "tls", "MAIL_SCHEME": "smtp", "MAIL_FROM_ADDRESS": "noreply@telema.example",
		"MAIL_FROM_NAME": "Telema"}
	if len(out) != len(want) {
		t.Fatalf("laravel = %v", out)
	}
	for k, v := range want {
		if out[k].Value != v {
			t.Fatalf("%s = %q, want %q", k, out[k].Value, v)
		}
	}
	if !out["MAIL_PASSWORD"].Secret || out["MAIL_HOST"].Secret {
		t.Fatal("only the password is secret")
	}
	// Never Stackstead's own password.
	for k, v := range out {
		if strings.Contains(v.Value, "stackstead-own-password") {
			t.Fatalf("%s carries Stackstead's own password", k)
		}
	}
	var summary string
	_ = w.pool.QueryRow(context.Background(), `select summary from activity where action = 'service.mail.set' order by id desc limit 1`).Scan(&summary)
	if summary != "Turned on the workspace's mail for Telema. It takes effect at its next deploy." {
		t.Fatalf("activity = %q", summary)
	}
}

func TestAppMailNodeAndUnknown(t *testing.T) {
	w := newAppWorld(t, "node")
	if err := w.switchOn(t, true); err != nil {
		t.Fatal(err)
	}
	out := w.fill(t)
	if len(out) != 8 || out["SMTP_HOST"].Value != "smtp.zeptomail.com" || out["SMTP_USER"].Value != "apps-key" ||
		out["SMTP_PASS"].Value != "apps-password" || !out["SMTP_PASS"].Secret || out["SMTP_FROM"].Value != "Telema <noreply@telema.example>" {
		t.Fatalf("node = %v", out)
	}
	// The names many Node apps read instead (#716).
	if out["SMTP_PASSWORD"].Value != "apps-password" || !out["SMTP_PASSWORD"].Secret ||
		out["EMAIL_FROM"].Value != out["SMTP_FROM"].Value || out["MAIL_FROM"].Value != out["SMTP_FROM"].Value {
		t.Fatalf("node aliases = %v", out)
	}
	// An image that says nothing: both sets.
	if _, err := w.pool.Exec(context.Background(), `update services set image = 'ghcr.io/acme/telema' where id = $1`, w.svc); err != nil {
		t.Fatal(err)
	}
	if out := w.fill(t); len(out) != 17 {
		t.Fatalf("unknown = %d names", len(out))
	}
}

func TestAppMailOwnVariableFillsNone(t *testing.T) {
	// Review Focus 1: only MAIL_HOST of its own, and nothing is filled, not
	// even the password beside the app's own host.
	w := newAppWorld(t, "laravel")
	if err := w.switchOn(t, true); err != nil {
		t.Fatal(err)
	}
	w.own(t, "MAIL_HOST", false)
	if out := w.fill(t); len(out) != 0 {
		t.Fatalf("own MAIL_HOST = %v", out)
	}
	m, err := notify.GetAppMail(context.Background(), w.pool, admin, w.ws, w.svc)
	if err != nil || len(m.Own) != 1 || m.Own[0] != "MAIL_HOST" || m.Line != "Telema sets its own mail settings; the workspace's are not used." {
		t.Fatalf("own = %+v %v", m, err)
	}
}

func TestAppMailSharedVariable(t *testing.T) {
	w := newAppWorld(t, "node")
	if err := w.switchOn(t, true); err != nil {
		t.Fatal(err)
	}
	// Shared by the environment but limited to another part: not its own.
	w.own(t, "SMTP_HOST", true, uuid.New())
	if out := w.fill(t); len(out) != 8 {
		t.Fatalf("limited elsewhere = %v", out)
	}
	// Shared with every part: its own, so nothing is filled.
	w.own(t, "MAIL_FROM_ADDRESS", true)
	if out := w.fill(t); len(out) != 0 {
		t.Fatalf("shared = %v", out)
	}
}

func TestAppMailNeedsAKeyForApps(t *testing.T) {
	w := newAppWorld(t, "node")
	if _, err := w.exec(t, "notify.mail.apps_key.set", map[string]any{"remove": true}); err != nil {
		t.Fatal(err)
	}
	if err := w.switchOn(t, true); err == nil {
		t.Fatal("turned on without a key for apps")
	}
	m, _ := notify.GetAppMail(context.Background(), w.pool, admin, w.ws, w.svc)
	if m.Ready || m.Line != "Add a key for apps in Settings, Mail" {
		t.Fatalf("no key = %+v", m)
	}
	// On, then the key removed: nothing is filled.
	if _, err := w.pool.Exec(context.Background(), `update services set use_workspace_mail = true where id = $1`, w.svc); err != nil {
		t.Fatal(err)
	}
	if out := w.fill(t); len(out) != 0 {
		t.Fatalf("no key = %v", out)
	}
}

func TestAppMailWordsAndList(t *testing.T) {
	ctx := context.Background()
	w := newAppWorld(t, "wordpress:6")
	m, err := notify.GetAppMail(ctx, w.pool, admin, w.ws, w.svc)
	if err != nil || !m.Ready || m.On || m.Line != "ZeptoMail, from Telema <noreply@telema.example>. Takes effect at its next deploy. WordPress sends through these settings only with an SMTP plugin, such as WP Mail SMTP." {
		t.Fatalf("words = %+v %v", m, err)
	}
	// Viewers cannot switch it; developers can.
	raw := []byte(`{"serviceId":"` + w.svc.String() + `","on":true}`)
	if _, err := w.reg.Execute(ctx, "service.mail.set", actions.Call{Actor: actions.Actor{Kind: actions.ActorPerson, Label: "v", Role: tenancy.RoleViewer}, WorkspaceID: w.ws, Input: raw}); err == nil {
		t.Fatal("a viewer turned it on")
	}
	if _, err := w.reg.Execute(ctx, "service.mail.set", actions.Call{Actor: actions.Actor{Kind: actions.ActorPerson, Label: "d", Role: tenancy.RoleDeveloper}, WorkspaceID: w.ws, Input: raw}); err != nil {
		t.Fatal(err)
	}
	// Listed, not yet redeployed; then deployed after the change.
	list, err := notify.AppsUsingMail(ctx, w.pool, w.ws)
	if err != nil || len(list) != 1 || list[0].Name != "Telema" || list[0].Redeployed {
		t.Fatalf("list = %+v %v", list, err)
	}
	if _, err := w.pool.Exec(ctx, `insert into deployments (id, workspace_id, environment_id, service_id, trigger, status, created_at, started_at, finished_at)
		values ($1, $2, $3, $4, 'dashboard', 'succeeded', now(), now(), now() + interval '1 minute')`, uuid.New(), w.ws, w.env, w.svc); err != nil {
		t.Fatal(err)
	}
	if list, _ := notify.AppsUsingMail(ctx, w.pool, w.ws); !list[0].Redeployed {
		t.Fatalf("after a deploy = %+v", list)
	}
	// A new key for apps: not yet redeployed again.
	if _, err := w.pool.Exec(ctx, `update notification_mail set apps_changed_at = now() + interval '5 minutes'`); err != nil {
		t.Fatal(err)
	}
	if list, _ := notify.AppsUsingMail(ctx, w.pool, w.ws); list[0].Redeployed {
		t.Fatalf("after a change = %+v", list)
	}
}

// An app's own SMTP_PASSWORD is its own mail login: nothing is filled, so it
// is never overwritten nor paired with the workspace's host. Its own sender
// (EMAIL_FROM, MAIL_FROM) is only its sender: it keeps it, and the rest is
// filled (#716).
func TestAppMailAliasesAndTheAppsOwn(t *testing.T) {
	w := newAppWorld(t, "node")
	if err := w.switchOn(t, true); err != nil {
		t.Fatal(err)
	}
	w.own(t, "EMAIL_FROM", false)
	w.own(t, "MAIL_FROM", true)
	if out := w.fill(t); out["SMTP_PASSWORD"].Value != "apps-password" || out["SMTP_HOST"].Value == "" {
		t.Fatalf("own sender = %v, want the rest filled", out)
	}
	m, err := notify.GetAppMail(context.Background(), w.pool, admin, w.ws, w.svc)
	if err != nil || len(m.Own) != 0 {
		t.Fatalf("own = %+v %v, want a sender of its own not to count", m, err)
	}
	w.own(t, "SMTP_PASSWORD", false)
	if out := w.fill(t); len(out) != 0 {
		t.Fatalf("own SMTP_PASSWORD = %v, want nothing filled", out)
	}
}

// A mail server or login under a name Stackstead does not fill is the app's
// own too: nothing is filled beside it (#716 review).
func TestAppMailOtherServerNamesFillNone(t *testing.T) {
	for _, n := range []string{"SMTP_SERVER", "EMAIL_HOST", "MAIL_SERVER", "MAILER_DSN"} {
		w := newAppWorld(t, "node")
		if err := w.switchOn(t, true); err != nil {
			t.Fatal(err)
		}
		w.own(t, n, false)
		if out := w.fill(t); len(out) != 0 {
			t.Fatalf("own %s = %v, want nothing filled", n, out)
		}
	}
}

// With a sender of its own, the switch says the app sends from it.
func TestAppMailOwnSenderSaid(t *testing.T) {
	w := newAppWorld(t, "node")
	if err := w.switchOn(t, true); err != nil {
		t.Fatal(err)
	}
	w.own(t, "EMAIL_FROM", false)
	m, err := notify.GetAppMail(context.Background(), w.pool, admin, w.ws, w.svc)
	if err != nil || !strings.Contains(m.Line, "from its own EMAIL_FROM") {
		t.Fatalf("line = %q %v", m.Line, err)
	}
}
