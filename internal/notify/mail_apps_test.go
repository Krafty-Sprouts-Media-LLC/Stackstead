// Tests for the apps' mail login and the port test: the login is sealed
// under its own label, never returned, never Stackstead's own password; the
// test tries 587, then 465, and says when both are blocked.
package notify_test

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/notify"
)

func (w *nworld) saveMail(t *testing.T) {
	t.Helper()
	if _, err := w.exec(t, "notify.mail.save", map[string]any{"host": "smtp.zeptomail.com", "port": "587", "tls": "starttls",
		"username": "emailapikey", "secret": "stackstead-own-password", "from": "alerts@example.com"}); err != nil {
		t.Fatal(err)
	}
}

func TestAppsLoginIsItsOwn(t *testing.T) {
	w := newNWorld(t)
	ctx := context.Background()
	// No mail service: nothing to add a key to.
	if _, err := w.exec(t, "notify.mail.apps_key.set", map[string]any{"username": "apps", "secret": "x"}); err == nil {
		t.Fatal("an apps' key without a mail service")
	}
	w.saveMail(t)
	if _, ok, err := notify.GetAppsLogin(ctx, w.pool, w.d.Box, w.ws); ok || err != nil {
		t.Fatalf("a login for apps before one was set: %v %v", ok, err)
	}
	// A password is needed the first time.
	if _, err := w.exec(t, "notify.mail.apps_key.set", map[string]any{"username": "apps-key"}); err == nil {
		t.Fatal("an apps' key without a password")
	}
	if _, err := w.exec(t, "notify.mail.apps_key.set", map[string]any{"username": "apps-key", "secret": "apps-password", "from": "noreply@example.com"}); err != nil {
		t.Fatal(err)
	}
	l, ok, err := notify.GetAppsLogin(ctx, w.pool, w.d.Box, w.ws)
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	want := notify.AppsLogin{Host: "smtp.zeptomail.com", Port: 587, TLS: "starttls", Username: "apps-key", Password: "apps-password", From: "noreply@example.com"}
	if l != want {
		t.Fatalf("apps' login = %+v", l)
	}
	// Sealed under its own label: the mail service's label cannot open it,
	// and it is not the mail service's sealed password.
	var id, sealedApps, sealedOwn = "", []byte(nil), []byte(nil)
	if err := w.pool.QueryRow(ctx, `select id::text, apps_secret_sealed, secret_sealed from notification_mail where workspace_id = $1`, w.ws).
		Scan(&id, &sealedApps, &sealedOwn); err != nil {
		t.Fatal(err)
	}
	if _, err := w.d.Box.Open(sealedApps, "notification-mail:"+id); err == nil {
		t.Fatal("the apps' password opens under the mail service's label")
	}
	if b, err := w.d.Box.Open(sealedApps, "notification-mail-apps:"+id); err != nil || string(b) != "apps-password" {
		t.Fatalf("apps' label = %q %v", b, err)
	}
	// Saving the mail service again leaves the apps' login as it was.
	w.saveMail(t)
	if l2, ok, _ := notify.GetAppsLogin(ctx, w.pool, w.d.Box, w.ws); !ok || l2 != want {
		t.Fatalf("after saving the mail service = %+v %v", l2, ok)
	}
	// Changing the login without a password keeps the password.
	if _, err := w.exec(t, "notify.mail.apps_key.set", map[string]any{"username": "apps-key-2"}); err != nil {
		t.Fatal(err)
	}
	if l2, _, _ := notify.GetAppsLogin(ctx, w.pool, w.d.Box, w.ws); l2.Username != "apps-key-2" || l2.Password != "apps-password" || l2.From != "noreply@example.com" {
		t.Fatalf("kept password = %+v", l2)
	}
	// Neither password is in the dashboard's view of it.
	st, err := notify.GetAppsState(ctx, w.pool, w.ws)
	if err != nil || !st.Configured || st.Username != "apps-key-2" {
		t.Fatalf("state = %+v %v", st, err)
	}
	m, _ := notify.GetMail(ctx, w.pool, &w.ws)
	raw, _ := json.Marshal(map[string]any{"mail": m, "apps": st})
	if strings.Contains(string(raw), "apps-password") || strings.Contains(string(raw), "stackstead-own-password") {
		t.Fatalf("a password in %s", raw)
	}
	// Activity says it, without the password.
	var summary string
	if err := w.pool.QueryRow(ctx, `select summary from activity where action = 'notify.mail.apps_key.set' order by id desc limit 1`).Scan(&summary); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(summary, "mail key for apps") || strings.Contains(summary, "apps-password") {
		t.Fatalf("activity = %q", summary)
	}
	// Removed: no login for apps.
	if _, err := w.exec(t, "notify.mail.apps_key.set", map[string]any{"remove": true}); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := notify.GetAppsLogin(ctx, w.pool, w.d.Box, w.ws); ok {
		t.Fatal("a removed login for apps")
	}
}

func TestAppsLoginIsForOwnersAndAdmins(t *testing.T) {
	w := newPWorld(t)
	if _, err := w.as(t, "owner", "notify.mail.save", map[string]any{"host": "smtp.example.com", "port": "587", "tls": "starttls",
		"username": "u", "secret": "p", "from": "alerts@example.com"}); err != nil {
		t.Fatal(err)
	}
	if _, err := w.as(t, "developer", "notify.mail.apps_key.set", map[string]any{"username": "apps", "secret": "x"}); err == nil {
		t.Fatal("a developer set the apps' key")
	}
	if _, err := w.as(t, "admin", "notify.mail.apps_key.set", map[string]any{"username": "apps", "secret": "x"}); err != nil {
		t.Fatal(err)
	}
}

// fakeDial answers on the open ports and refuses the rest.
func fakeDial(open ...string) notify.Dialer {
	return func(_ context.Context, _, addr string) (net.Conn, error) {
		for _, o := range open {
			if strings.HasSuffix(addr, ":"+o) {
				a, b := net.Pipe()
				_ = b.Close()
				return a, nil
			}
		}
		return nil, errors.New("connection refused")
	}
}

func TestProbePorts(t *testing.T) {
	ctx := context.Background()
	if p, tls, err := notify.ProbePortsWith(ctx, fakeDial("587", "465"), "smtp.example.com"); err != nil || p != 587 || tls != "starttls" {
		t.Fatalf("both open = %d %s %v", p, tls, err)
	}
	// 587 blocked, 465 open (Review Focus 5).
	if p, tls, err := notify.ProbePortsWith(ctx, fakeDial("465"), "smtp.example.com"); err != nil || p != 465 || tls != "tls" {
		t.Fatalf("465 only = %d %s %v", p, tls, err)
	}
	_, _, err := notify.ProbePortsWith(ctx, fakeDial(), "smtp.example.com")
	if err == nil || err.Error() != "The server's provider may block outgoing mail on ports 587 and 465. Ask them to open it." {
		t.Fatalf("both blocked = %v", err)
	}
}

func TestMailTestSaysWhichPortWorked(t *testing.T) {
	w := newNWorld(t)
	w.saveMail(t)
	w.d.Probe = func(ctx context.Context, host string) (int, string, error) {
		if host != "smtp.zeptomail.com" {
			t.Errorf("probed %s", host)
		}
		return notify.ProbePortsWith(ctx, fakeDial("465"), host)
	}
	out, err := w.exec(t, "notify.mail.test", map[string]any{})
	if err != nil || out["ok"] != true || out["ports"] != "Port 465 (TLS) answers; the mail service is set to 587." {
		t.Fatalf("test = %v %v", out, err)
	}
	// Both blocked and the send failing: the test says the provider may block it.
	w.d.Probe = func(ctx context.Context, host string) (int, string, error) {
		return notify.ProbePortsWith(ctx, fakeDial(), host)
	}
	w.rec.err = errors.New("dial tcp: i/o timeout")
	out, err = w.exec(t, "notify.mail.test", map[string]any{})
	if err != nil || out["ok"] != false || !strings.Contains(out["ports"].(string), "may block outgoing mail on ports 587 and 465") {
		t.Fatalf("blocked = %v %v", out, err)
	}
}
