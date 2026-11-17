// Tests for channels and the backups notifier: a channel is off until a test
// message arrives, its secret never comes back, three failures in a row mark
// it "not delivering", and a failing backup sends once a day, then "working
// again".
package notify_test

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/notify"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// recorder is a sender that keeps what it was asked to send.
type recorder struct {
	mu   sync.Mutex
	sent []notify.Message
	err  error
}

func (r *recorder) Send(_ context.Context, _ notify.Channel, _ string, m notify.Message) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.err != nil {
		return r.err
	}
	r.sent = append(r.sent, m)
	return nil
}

func (r *recorder) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.sent)
}

type nworld struct {
	pool *pgxpool.Pool
	reg  *actions.Registry
	ws   uuid.UUID
	d    *notify.Deps
	rec  *recorder
	now  time.Time
}

var admin = actions.Actor{Kind: actions.ActorPerson, Label: "a@example.com", Role: tenancy.RoleAdmin}

func newNWorld(t *testing.T) *nworld {
	t.Helper()
	ctx := context.Background()
	pool := dbtest.New(t)
	box, _ := secrets.LoadOrCreateKey(filepath.Join(t.TempDir(), "master.key"))
	ws, _ := tenancy.NewStore(pool).CreateWorkspace(ctx, pool, "W")
	w := &nworld{pool: pool, reg: actions.NewRegistry(pool), ws: ws.ID, rec: &recorder{}, now: time.Date(2026, 11, 17, 2, 0, 0, 0, time.UTC)}
	w.d = &notify.Deps{Pool: pool, Box: box, Senders: map[string]notify.Sender{"telegram": w.rec, "email": w.rec},
		Now: func() time.Time { return w.now }, Logf: t.Logf, PublicURL: "https://control.example.com"}
	notify.RegisterActions(w.reg, w.d)
	return w
}

func (w *nworld) exec(t *testing.T, name string, in any) (map[string]any, error) {
	t.Helper()
	raw, _ := json.Marshal(in)
	out, err := w.reg.Execute(context.Background(), name, actions.Call{Actor: admin, WorkspaceID: w.ws, Input: raw})
	m, _ := out.(map[string]any)
	return m, err
}

// telegram saves a Telegram channel and returns its ID.
func (w *nworld) telegram(t *testing.T) uuid.UUID {
	t.Helper()
	out, err := w.exec(t, "notify.channel.save", map[string]any{"kind": "telegram", "name": "Ops chat", "chatId": "-100123", "secret": "123:SECRET-TOKEN"})
	if err != nil {
		t.Fatal(err)
	}
	return out["id"].(uuid.UUID)
}

func (w *nworld) channel(t *testing.T, id uuid.UUID) notify.Channel {
	t.Helper()
	list, err := notify.Channels(context.Background(), w.pool, &w.ws)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range list {
		if c.ID == id {
			return c
		}
	}
	t.Fatalf("no channel %s", id)
	return notify.Channel{}
}

func TestChannelOffUntilTestPasses(t *testing.T) {
	w := newNWorld(t)
	id := w.telegram(t)
	if c := w.channel(t, id); c.On || c.Status() != "off" {
		t.Fatalf("new channel = %+v", c)
	}
	w.rec.err = errors.New("Bad Request: chat not found")
	out, err := w.exec(t, "notify.channel.test", map[string]any{"id": id})
	if err != nil || out["ok"] != false || !strings.Contains(out["message"].(string), "chat not found") {
		t.Fatalf("failing test = %v, %v", out, err)
	}
	if w.channel(t, id).On {
		t.Fatal("a failed test turned the channel on")
	}
	w.rec.err = nil
	if out, err := w.exec(t, "notify.channel.test", map[string]any{"id": id}); err != nil || out["ok"] != true {
		t.Fatalf("test = %v, %v", out, err)
	}
	if c := w.channel(t, id); !c.On || c.Status() != "on" {
		t.Fatalf("after a good test = %+v", c)
	}
	if w.rec.count() != 1 || w.rec.sent[0].Subject != "Test from Stackstead" {
		t.Fatalf("sent = %+v", w.rec.sent)
	}
}

func TestChannelSecretNeverReturned(t *testing.T) {
	w := newNWorld(t)
	out, err := w.exec(t, "notify.channel.save", map[string]any{"kind": "telegram", "name": "Ops", "chatId": "1", "secret": "123:SECRET-TOKEN"})
	if err != nil {
		t.Fatal(err)
	}
	list, _ := notify.Channels(context.Background(), w.pool, &w.ws)
	raw, _ := json.Marshal(map[string]any{"save": out, "list": list})
	if strings.Contains(string(raw), "SECRET-TOKEN") {
		t.Fatalf("the secret came back: %s", raw)
	}
	var sealed []byte
	_ = w.pool.QueryRow(context.Background(), `select secret_sealed from notification_channels`).Scan(&sealed)
	if strings.Contains(string(sealed), "SECRET-TOKEN") {
		t.Fatal("the secret is stored in plain form")
	}
}

func TestChannelInputChecked(t *testing.T) {
	w := newNWorld(t)
	for _, in := range []map[string]any{
		{"kind": "pager", "name": "x"},
		{"kind": "telegram", "name": "x", "secret": "t"},
		{"kind": "telegram", "name": "x", "chatId": "1"},
		{"kind": "email", "name": "x", "host": "smtp.example.com", "port": "70000", "tls": "starttls", "from": "a@example.com", "to": "b@example.com"},
		{"kind": "email", "name": "x", "host": "smtp.example.com", "port": "587", "tls": "maybe", "from": "a@example.com", "to": "b@example.com"},
		{"kind": "email", "name": "x", "host": "smtp.example.com", "port": "587", "tls": "starttls", "from": "a@example.com", "to": "not an address"},
	} {
		if _, err := w.exec(t, "notify.channel.save", in); err == nil {
			t.Fatalf("saved %v", in)
		}
	}
}

func (w *nworld) turnOn(t *testing.T, id uuid.UUID) {
	t.Helper()
	if out, err := w.exec(t, "notify.channel.test", map[string]any{"id": id}); err != nil || out["ok"] != true {
		t.Fatalf("test = %v, %v", out, err)
	}
	w.rec.mu.Lock()
	w.rec.sent = nil
	w.rec.mu.Unlock()
}

func TestThreeFailuresNotDelivering(t *testing.T) {
	w := newNWorld(t)
	ctx := context.Background()
	id := w.telegram(t)
	w.turnOn(t, id)
	w.rec.err = errors.New("connection refused")
	if err := w.d.Enqueue(ctx, w.pool, &w.ws, notify.Message{Subject: "s", What: "w"}); err != nil {
		t.Fatal(err)
	}
	for i := range 3 {
		w.now = w.now.Add(3 * time.Hour) // past any wait between tries
		if err := w.d.Deliver(ctx); err != nil {
			t.Fatal(err)
		}
		if c := w.channel(t, id); i < 2 && c.Status() != "on" {
			t.Fatalf("after %d failures = %s", i+1, c.Status())
		}
	}
	c := w.channel(t, id)
	if c.Status() != "not-delivering" || !strings.Contains(c.LastError, "connection refused") {
		t.Fatalf("after 3 failures = %+v (%s)", c, c.Status())
	}
	w.rec.err = nil
	w.now = w.now.Add(3 * time.Hour)
	if err := w.d.Deliver(ctx); err != nil {
		t.Fatal(err)
	}
	if w.rec.count() != 1 || w.channel(t, id).Status() != "on" {
		t.Fatalf("after it works again: sent %d, %s", w.rec.count(), w.channel(t, id).Status())
	}
}

func TestFailingOncePerDay(t *testing.T) {
	w := newNWorld(t)
	ctx := context.Background()
	w.turnOn(t, w.telegram(t))
	b := &notify.Backups{D: w.d}
	svc := uuid.New()
	for range 3 {
		b.Failing(ctx, w.ws, svc, "shop-web", "Access Denied.")
		w.now = w.now.Add(time.Hour)
	}
	_ = w.d.Deliver(ctx)
	if w.rec.count() != 1 {
		t.Fatalf("messages the first day = %d, want 1", w.rec.count())
	}
	w.now = w.now.Add(24 * time.Hour)
	b.Failing(ctx, w.ws, svc, "shop-web", "Access Denied.")
	_ = w.d.Deliver(ctx)
	if w.rec.count() != 2 {
		t.Fatalf("messages the next day = %d, want 2", w.rec.count())
	}
	b.Recovered(ctx, w.ws, svc, "shop-web")
	b.Recovered(ctx, w.ws, svc, "shop-web")
	_ = w.d.Deliver(ctx)
	if w.rec.count() != 3 || !strings.Contains(w.rec.sent[2].Subject, "working again") {
		t.Fatalf("sent = %+v", w.rec.sent)
	}
	var n int
	_ = w.pool.QueryRow(ctx, `select count(*) from activity where workspace_id = $1 and summary like '%shop-web%'`, w.ws).Scan(&n)
	if n != 3 {
		t.Fatalf("activity entries = %d, want 3", n)
	}
}

func TestOtherWorkspacesChannelsGetNothing(t *testing.T) {
	w := newNWorld(t)
	ctx := context.Background()
	w.turnOn(t, w.telegram(t))
	other := uuid.New()
	(&notify.Backups{D: w.d}).Failing(ctx, other, uuid.New(), "x", "y")
	_ = w.d.Deliver(ctx)
	if w.rec.count() != 0 {
		t.Fatal("another workspace's failure reached this workspace's channel")
	}
}

func TestMessagesHaveNoEmDash(t *testing.T) {
	when := time.Date(2026, 11, 16, 3, 4, 0, 0, time.UTC)
	for _, m := range notify.BackupMessages("https://control.example.com", uuid.New(), uuid.New(), "shop-web", "Access Denied.", &when) {
		for _, s := range []string{m.Subject, m.What, m.Matters, m.Todo, m.Detail, m.Text()} {
			if strings.Contains(s, "—") {
				t.Fatalf("em dash in %q", s)
			}
		}
		if m.What == "" || m.Matters == "" || m.Todo == "" {
			t.Fatalf("a field is empty: %+v", m)
		}
	}
}

func TestPlatformFailingGoesToInstanceChannels(t *testing.T) {
	w := newNWorld(t)
	ctx := context.Background()
	w.turnOn(t, w.telegram(t)) // a workspace's channel: hears nothing about the platform
	inst := instanceAdmin()
	raw, _ := json.Marshal(map[string]any{"kind": "email", "name": "Ops mail", "host": "smtp.example.com", "port": "587", "tls": "starttls",
		"from": "a@example.com", "to": "b@example.com"})
	out, err := w.reg.Execute(ctx, "notify.instance.channel.save", actions.Call{Actor: inst, Input: raw})
	if err != nil {
		t.Fatal(err)
	}
	id := out.(map[string]any)["id"].(uuid.UUID)
	raw, _ = json.Marshal(map[string]any{"id": id})
	if _, err := w.reg.Execute(ctx, "notify.instance.channel.test", actions.Call{Actor: inst, Input: raw}); err != nil {
		t.Fatal(err)
	}
	w.rec.mu.Lock()
	w.rec.sent = nil
	w.rec.mu.Unlock()
	b := &notify.Backups{D: w.d}
	b.PlatformFailing(ctx, "Access Denied.")
	b.PlatformFailing(ctx, "Access Denied.")
	_ = w.d.Deliver(ctx)
	if w.rec.count() != 1 || !strings.Contains(w.rec.sent[0].Subject, "Stackstead") {
		t.Fatalf("sent = %+v", w.rec.sent)
	}
	b.PlatformRecovered(ctx)
	_ = w.d.Deliver(ctx)
	if w.rec.count() != 2 {
		t.Fatalf("sent after recovery = %d", w.rec.count())
	}
}

func instanceAdmin() actions.Actor {
	return actions.Actor{Kind: actions.ActorPerson, Label: "root@example.com", Role: tenancy.RoleOwner, InstanceAdmin: true}
}
