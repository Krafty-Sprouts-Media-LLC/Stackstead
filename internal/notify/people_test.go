// Tests for people and email: each person's choice starts from their role,
// decides which levels reach them, and is checked again at send time; what
// is theirs reaches them unless they chose None; other addresses follow the
// email channel's levels; the installation's alerts go to instance admins;
// and today's email channels move onto one mail service.
package notify_test

import (
	"context"
	"encoding/json"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/notify"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// mailbox is an email sender that keeps who each message went to.
type mailbox struct {
	mu sync.Mutex
	to []string
}

func (m *mailbox) Send(_ context.Context, c notify.Channel, _ string, _ notify.Message) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.to = append(m.to, c.Config["to"])
	return nil
}

func (m *mailbox) got() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := append([]string(nil), m.to...)
	sort.Strings(out)
	m.to = nil
	return out
}

type pworld struct {
	*nworld
	mail  *mailbox
	users map[string]uuid.UUID // by email
	email uuid.UUID            // the email channel
}

// newPWorld is a workspace with a mail service, its email channel on, and
// four people: owner@, admin@, dev@ and viewer@example.com.
func newPWorld(t *testing.T) *pworld {
	t.Helper()
	ctx := context.Background()
	w := &pworld{nworld: newNWorld(t), mail: &mailbox{}, users: map[string]uuid.UUID{}}
	w.d.Senders["email"] = w.mail
	store := tenancy.NewStore(w.pool)
	for _, r := range []tenancy.Role{tenancy.RoleOwner, tenancy.RoleAdmin, tenancy.RoleDeveloper, tenancy.RoleViewer} {
		short := map[tenancy.Role]string{tenancy.RoleOwner: "owner", tenancy.RoleAdmin: "admin", tenancy.RoleDeveloper: "dev", tenancy.RoleViewer: "viewer"}[r]
		u, err := store.CreateUser(ctx, w.pool, short+"@example.com", "x", false)
		if err != nil {
			t.Fatal(err)
		}
		if err := store.AddMember(ctx, w.pool, w.ws, u.ID, r); err != nil {
			t.Fatal(err)
		}
		w.users[short] = u.ID
	}
	if _, err := w.as(t, "owner", "notify.mail.save", map[string]any{"host": "smtp.example.com", "port": "587", "tls": "starttls",
		"username": "alerts@example.com", "from": "alerts@example.com", "secret": "pw"}); err != nil {
		t.Fatal(err)
	}
	out, err := w.as(t, "owner", "notify.mail.test", map[string]any{})
	if err != nil || out["ok"] != true {
		t.Fatalf("mail test = %v, %v", out, err)
	}
	if got := w.mail.got(); len(got) != 1 || got[0] != "owner@example.com" {
		t.Fatalf("the test went to %v, want the person testing", got)
	}
	ch, err := notify.Channels(ctx, w.pool, &w.ws)
	if err != nil || len(ch) != 1 || ch[0].Kind != "email" || !ch[0].On {
		t.Fatalf("channels = %+v, %v; want one email channel, on", ch, err)
	}
	w.email = ch[0].ID
	return w
}

// as runs an action as one of the people.
func (w *pworld) as(t *testing.T, who, name string, in any) (map[string]any, error) {
	t.Helper()
	role, _, _ := tenancy.NewStore(w.pool).MemberRole(context.Background(), w.pool, w.ws, w.users[who])
	raw, _ := json.Marshal(in)
	out, err := w.reg.Execute(context.Background(), name, actions.Call{Actor: actions.Actor{Kind: actions.ActorPerson, UserID: w.users[who],
		Label: who + "@example.com", Role: role}, WorkspaceID: w.ws, Input: raw})
	m, _ := out.(map[string]any)
	return m, err
}

// send queues a message on route r and delivers it, returning who got it.
func (w *pworld) send(t *testing.T, r notify.Route) []string {
	t.Helper()
	ctx := context.Background()
	if err := w.d.EnqueueFor(ctx, w.pool, &w.ws, notify.Message{Subject: "s"}, w.alertRow(t), "opened", r); err != nil {
		t.Fatal(err)
	}
	w.now = w.now.Add(time.Minute)
	if err := w.d.Deliver(ctx); err != nil {
		t.Fatal(err)
	}
	return w.mail.got()
}

// alertRow makes an open alert for messages to belong to.
func (w *pworld) alertRow(t *testing.T) uuid.UUID {
	t.Helper()
	id := uuid.New()
	if _, err := w.pool.Exec(context.Background(), `insert into alerts (id, workspace_id, kind, subject_kind, subject_id, name, severity, opened_at, title, what, matters, todo)
		values ($1, $2, 'stopped', 'service', $3, 'shop', 'outage', now(), 't', 'w', 'm', 'd')`, id, w.ws, uuid.New()); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestRoleDefaults(t *testing.T) {
	w := newPWorld(t)
	ctx := context.Background()
	for who, want := range map[string]notify.Choice{"owner": notify.All, "admin": notify.All, "dev": notify.Mine, "viewer": notify.Mine} {
		if got, err := notify.ChoiceOf(ctx, w.pool, &w.ws, w.users[who]); err != nil || got != want {
			t.Errorf("%s: %q, %v; want %q", who, got, err, want)
		}
	}
	if _, err := w.as(t, "owner", "notify.choice.set", map[string]any{"choice": "none"}); err != nil {
		t.Fatal(err)
	}
	if got, _ := notify.ChoiceOf(ctx, w.pool, &w.ws, w.users["owner"]); got != notify.None {
		t.Fatalf("stored none: got %q", got)
	}
	if _, err := w.as(t, "viewer", "notify.choice.set", map[string]any{"choice": "loud"}); err == nil {
		t.Fatal("an unknown choice was taken")
	}
}

func TestRecipientsByLevel(t *testing.T) {
	w := newPWorld(t)
	if _, err := w.as(t, "admin", "notify.choice.set", map[string]any{"choice": "wake"}); err != nil {
		t.Fatal(err)
	}
	if _, err := w.as(t, "viewer", "notify.choice.set", map[string]any{"choice": "none"}); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		r    notify.Route
		want []string
	}{
		{notify.Route{Level: notify.Wake}, []string{"admin@example.com", "owner@example.com"}},
		{notify.Route{Level: notify.Today}, []string{"owner@example.com"}},
		{notify.Route{Level: notify.Today, Mine: []uuid.UUID{w.users["dev"], w.users["viewer"], w.users["admin"]}},
			[]string{"admin@example.com", "dev@example.com", "owner@example.com"}},
		{notify.Route{Level: notify.Wake, Mine: []uuid.UUID{w.users["dev"]}}, []string{"admin@example.com", "dev@example.com", "owner@example.com"}},
		{notify.Route{Level: notify.Keep, Mine: []uuid.UUID{w.users["dev"]}}, nil},
	}
	for i, c := range cases {
		if got := w.send(t, c.r); strings.Join(got, ",") != strings.Join(c.want, ",") {
			t.Errorf("case %d (%s): sent to %v, want %v", i, c.r.Level, got, c.want)
		}
	}
}

func TestPersonWhoLeftGetsNothing(t *testing.T) {
	w := newPWorld(t)
	ctx := context.Background()
	if err := w.d.EnqueueFor(ctx, w.pool, &w.ws, notify.Message{Subject: "s"}, w.alertRow(t), "opened", notify.Route{Level: notify.Today}); err != nil {
		t.Fatal(err)
	}
	// Queued for owner and admin; then admin leaves and owner chooses
	// Only what wakes me.
	if err := tenancy.NewStore(w.pool).RemoveMember(ctx, w.pool, w.ws, w.users["admin"]); err != nil {
		t.Fatal(err)
	}
	if _, err := w.as(t, "owner", "notify.choice.set", map[string]any{"choice": "wake"}); err != nil {
		t.Fatal(err)
	}
	w.now = w.now.Add(time.Minute)
	if err := w.d.Deliver(ctx); err != nil {
		t.Fatal(err)
	}
	if got := w.mail.got(); len(got) != 0 {
		t.Fatalf("sent to %v, want nobody", got)
	}
	var dropped int
	_ = w.pool.QueryRow(ctx, `select count(*) from notification_outbox where dropped_at is not null`).Scan(&dropped)
	if dropped != 2 {
		t.Fatalf("%d rows dropped, want 2", dropped)
	}
}

func TestEmailChannelOthersByLevel(t *testing.T) {
	w := newPWorld(t)
	for _, who := range []string{"owner", "admin"} {
		if _, err := w.as(t, who, "notify.choice.set", map[string]any{"choice": "none"}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := w.exec(t, "notify.channel.save", map[string]any{"id": w.email, "kind": "email", "name": "Email", "others": "ops@example.com, oncall@example.com"}); err != nil {
		t.Fatal(err)
	}
	w.turnOn(t, w.email)
	w.mail.got()
	if err := w.setLevels(t, w.email, "wake"); err != nil {
		t.Fatal(err)
	}
	if got := w.send(t, notify.Route{Level: notify.Today, Mine: []uuid.UUID{w.users["dev"]}}); strings.Join(got, ",") != "dev@example.com" {
		t.Fatalf("today: sent to %v, want only dev (the others take wake only; people are not limited by it)", got)
	}
	if got := w.send(t, notify.Route{Level: notify.Wake}); strings.Join(got, ",") != "ops@example.com, oncall@example.com" {
		t.Fatalf("wake: sent to %v, want the others", got)
	}
}

func TestInstanceAlertsToInstanceAdmins(t *testing.T) {
	w := newPWorld(t)
	ctx := context.Background()
	store := tenancy.NewStore(w.pool)
	root, err := store.CreateUser(ctx, w.pool, "root@example.com", "x", true)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(map[string]any{"host": "localhost", "port": "25", "tls": "none", "from": "stackstead@example.com"})
	inst := actions.Actor{Kind: actions.ActorPerson, UserID: root.ID, Label: "root@example.com", InstanceAdmin: true}
	if _, err := w.reg.Execute(ctx, "notify.instance.mail.save", actions.Call{Actor: inst, Input: raw}); err != nil {
		t.Fatal(err)
	}
	if out, err := w.reg.Execute(ctx, "notify.instance.mail.test", actions.Call{Actor: inst, Input: []byte(`{}`)}); err != nil || out.(map[string]any)["ok"] != true {
		t.Fatalf("instance test: %v, %v", out, err)
	}
	w.mail.got()
	if err := w.d.Enqueue(ctx, w.pool, nil, notify.Message{Subject: "s"}, notify.Wake); err != nil {
		t.Fatal(err)
	}
	w.now = w.now.Add(time.Minute)
	if err := w.d.Deliver(ctx); err != nil {
		t.Fatal(err)
	}
	if got := w.mail.got(); strings.Join(got, ",") != "root@example.com" {
		t.Fatalf("installation alert went to %v, want the instance admin only", got)
	}
}

func TestAppSettingsAction(t *testing.T) {
	w := newPWorld(t)
	ctx := context.Background()
	server, project, prod, staging := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`insert into servers (id, workspace_id, name) values ($1, $2, 'edge-01')`, []any{server, w.ws}},
		{`insert into projects (id, workspace_id, name) values ($1, $2, 'Shop')`, []any{project, w.ws}},
		{`insert into environments (id, workspace_id, project_id, name, server_id) values ($1, $2, $3, 'production', $4)`, []any{prod, w.ws, project, server}},
		{`insert into environments (id, workspace_id, project_id, name, server_id) values ($1, $2, $3, 'staging', $4)`, []any{staging, w.ws, project, server}},
	} {
		if _, err := w.pool.Exec(ctx, q.sql, q.args...); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := w.as(t, "viewer", "project.notify.set", map[string]any{"projectId": project, "mattersLess": true}); err == nil {
		t.Fatal("a viewer changed what an app hears")
	}
	if _, err := w.as(t, "dev", "project.notify.set", map[string]any{"projectId": project, "mattersLess": true,
		"people": []uuid.UUID{w.users["viewer"]}, "productionEnvId": prod, "loudEnvIds": []uuid.UUID{prod}}); err != nil {
		t.Fatal(err)
	}
	// Moving production is an owner's call (#1306); resending it, as above, is not a move.
	if _, err := w.as(t, "dev", "project.notify.set", map[string]any{"projectId": project, "productionEnvId": staging}); err == nil {
		t.Fatal("a developer moved production")
	}
	// An owner moves it only through Move production, which lists what moves (#1351).
	if _, err := w.as(t, "owner", "project.notify.set", map[string]any{"projectId": project, "productionEnvId": staging}); err == nil ||
		!strings.Contains(err.Error(), "Move production") {
		t.Fatalf("an owner moved production without the list: %v", err)
	}
	if _, err := w.pool.Exec(ctx, `update projects set production_env_id = $2 where id = $1`, project, staging); err != nil {
		t.Fatal(err)
	}
	var less, loud bool
	var production uuid.UUID
	var people int
	_ = w.pool.QueryRow(ctx, `select matters_less, production_env_id from projects where id = $1`, project).Scan(&less, &production)
	_ = w.pool.QueryRow(ctx, `select loud from environments where id = $1`, prod).Scan(&loud)
	_ = w.pool.QueryRow(ctx, `select count(*) from project_people where project_id = $1 and user_id = $2`, project, w.users["viewer"]).Scan(&people)
	if !less || production != staging || !loud || people != 1 {
		t.Fatalf("matters less %v, production %v, loud %v, people %d", less, production, loud, people)
	}
	if _, err := w.as(t, "dev", "project.notify.set", map[string]any{"projectId": project, "people": []uuid.UUID{uuid.New()}}); err == nil {
		t.Fatal("someone outside the workspace was added to an app")
	}
	if _, err := w.as(t, "dev", "project.notify.set", map[string]any{"projectId": project, "productionEnvId": uuid.New()}); err == nil {
		t.Fatal("production was set to an environment of no app")
	}
}

// Today's email channels move onto one mail service: two channels with
// different recipients become one, still on, with both addresses, and the
// password still opens.
func TestEmailChannelsMoveOntoTheMailService(t *testing.T) {
	ctx := context.Background()
	pool, err := db.Open(ctx, dbtest.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := db.MigrateTo(ctx, pool, 40); err != nil {
		t.Fatal(err)
	}
	box, _ := secrets.LoadOrCreateKey(filepath.Join(t.TempDir(), "master.key"))
	ws, err := tenancy.NewStore(pool).CreateWorkspace(ctx, pool, "W")
	if err != nil {
		t.Fatal(err)
	}
	first, second := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	sealed, _ := box.Seal([]byte("mail-password"), "notification-channel:"+first.String())
	if _, err := pool.Exec(ctx, `insert into notification_channels (id, workspace_id, kind, name, config, secret_sealed, is_on, created_at) values
		($1, $3, 'email', 'Owner', '{"host":"smtp.example.com","port":"587","tls":"starttls","username":"a@example.com","from":"a@example.com","to":"owner@example.com"}', $4, true, now() - interval '1 day'),
		($2, $3, 'email', 'Ops', '{"host":"smtp.other.com","port":"465","tls":"tls","username":"b@example.com","from":"b@example.com","to":"ops@example.com, oncall@example.com"}', null, false, now())`,
		first, second, ws.ID, sealed); err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	chs, err := notify.Channels(ctx, pool, &ws.ID)
	if err != nil || len(chs) != 1 {
		t.Fatalf("channels = %+v, %v; want one", chs, err)
	}
	c := chs[0]
	if c.ID != first || !c.On || c.Config["others"] != "owner@example.com, ops@example.com, oncall@example.com" {
		t.Fatalf("email channel = %+v", c)
	}
	m, err := notify.GetMail(ctx, pool, &ws.ID)
	if err != nil || m == nil || m.Host != "smtp.example.com" || m.Port != 587 || m.From != "a@example.com" || !m.HasSecret {
		t.Fatalf("mail = %+v, %v", m, err)
	}
	mb := &passwordBox{}
	d := &notify.Deps{Pool: pool, Box: box, Senders: map[string]notify.Sender{"email": mb}}
	if err := d.Enqueue(ctx, pool, &ws.ID, notify.Message{Subject: "s"}, notify.Wake); err != nil {
		t.Fatal(err)
	}
	if err := d.Deliver(ctx); err != nil {
		t.Fatal(err)
	}
	if mb.secret != "mail-password" || mb.host != "smtp.example.com" {
		t.Fatalf("sent with %q through %q, want the moved password and server", mb.secret, mb.host)
	}
}

// passwordBox keeps the password and server an email went with.
type passwordBox struct{ secret, host string }

func (p *passwordBox) Send(_ context.Context, c notify.Channel, secret string, _ notify.Message) error {
	p.secret, p.host = secret, c.Config["host"]
	return nil
}

// A member who sees only some apps is emailed only about those (private
// security item, 2.0.5): an alert about another app, or one that names apps
// they cannot see, does not reach them; the rest of the workspace still hears.
func TestRecipientsOnlyOfAppsTheyCanSee(t *testing.T) {
	w := newPWorld(t)
	ctx := context.Background()
	if _, err := w.as(t, "dev", "notify.choice.set", map[string]any{"choice": "all"}); err != nil {
		t.Fatal(err)
	}
	mine, theirs := uuid.New(), uuid.New()
	for _, p := range []uuid.UUID{mine, theirs} {
		if _, err := w.pool.Exec(ctx, `insert into projects (id, workspace_id, name, slug) values ($1, $2, $3, $3)`, p, w.ws, "p-"+p.String()[:8]); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := w.pool.Exec(ctx, `update memberships set projects_limited = true where workspace_id = $1 and user_id = $2`, w.ws, w.users["dev"]); err != nil {
		t.Fatal(err)
	}
	if _, err := w.pool.Exec(ctx, `insert into member_projects (workspace_id, user_id, project_id) values ($1, $2, $3)`, w.ws, w.users["dev"], mine); err != nil {
		t.Fatal(err)
	}
	has := func(r notify.Route) bool { return slices.Contains(w.send(t, r), "dev@example.com") }
	if !has(notify.Route{Level: notify.Today, ProjectID: &mine}) {
		t.Error("the developer is not told about their own app")
	}
	if has(notify.Route{Level: notify.Today, ProjectID: &theirs}) {
		t.Error("the developer is told about an app they cannot see")
	}
	if has(notify.Route{Level: notify.Today, Apps: []uuid.UUID{mine, theirs}}) {
		t.Error("the developer is sent words that name an app they cannot see")
	}
	if !has(notify.Route{Level: notify.Today, Apps: []uuid.UUID{mine}}) {
		t.Error("the developer is not told about a server alert that names only their app")
	}
	if !slices.Contains(w.send(t, notify.Route{Level: notify.Wake, ProjectID: &theirs}), "owner@example.com") {
		t.Error("the owner is not told")
	}
}
