// Tests for Stackstead's own logs in the dashboard (#880): the control
// server's log for instance admins only, a server's helper log for admins
// and owners of its workspace, and secrets hidden in both.
package api_test

import (
	"context"
	"encoding/hex"
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/api"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/backups"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/logkeep"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/notify"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// refusingJobs answers every job as a helper older than 1.6.1 does.
type refusingJobs struct{}

func (refusingJobs) RunJob(_ context.Context, _ uuid.UUID, j proto.Job, _ func(proto.JobLog)) (proto.JobResult, error) {
	return proto.JobResult{ID: j.ID, Step: string(j.Kind), Message: `This helper does not know the step "ownLogSearch". Update the helper.`}, nil
}

func ownRange() string {
	now := time.Now()
	return "?from=" + url.QueryEscape(now.Add(-time.Hour).Format(time.RFC3339)) + "&to=" + url.QueryEscape(now.Add(time.Hour).Format(time.RFC3339))
}

// lineTexts are the texts of a page's lines.
func lineTexts(out map[string]any) []string {
	var got []string
	lines, _ := out["lines"].([]any)
	for _, l := range lines {
		m, _ := l.(map[string]any)
		s, _ := m["text"].(string)
		got = append(got, s)
	}
	return got
}

func TestControlLog_InstanceAdminsOnlyAndMasked(t *testing.T) {
	own := logkeep.NewOwn(t.TempDir(), logkeep.ControlServer)
	e := newServerEnvChange(t, nil, func(d *api.Deps) {
		d.LogJobs = &fakeLogJobs{}
		d.OwnLog = own
		d.OwnSecrets = []string{"pg-password-123"}
	})
	c, ws := e.admin()
	_, envID, svc, _ := e.project(t, c, ws)
	e.do(c, "POST", "/api/v1/workspaces/"+ws+"/environments/"+envID+"/variables", map[string]any{"name": "STRIPE_KEY", "value": "sk_live_hidden_value", "secret": true, "serviceId": svc})
	_, _ = own.Write([]byte("Could not reach the database with password " + "pg-password-123" + "\n"))
	_, _ = own.Write([]byte("A deploy wrote sk_live_hidden_value in its error\n"))
	_, _ = own.Write([]byte("Stackstead control server v1.6.1 starting\n"))
	_ = own.Store.Flush()

	code, out := e.do(c, "GET", "/api/v1/admin/control/logs"+ownRange(), nil)
	got := strings.Join(lineTexts(out), "\n")
	if code != 200 || !strings.Contains(got, "starting") {
		t.Fatalf("control log = %d %v", code, out)
	}
	if strings.Contains(got, "pg-password-123") || strings.Contains(got, "sk_live_hidden_value") {
		t.Fatalf("a secret left the control server: %s", got)
	}
	if b, ok := out["buckets"].([]any); !ok || len(b) == 0 {
		t.Fatalf("no chart counts: %v", out["buckets"])
	}
	// Found by text, and the lines around one.
	code, out = e.do(c, "GET", "/api/v1/admin/control/logs"+ownRange()+"&q=deploy", nil)
	lines, _ := out["lines"].([]any)
	if code != 200 || len(lines) != 1 {
		t.Fatalf("find = %d %v", code, out)
	}
	cursor := lines[0].(map[string]any)["cursor"].(string)
	code, out = e.do(c, "GET", "/api/v1/admin/control/logs/around?cursor="+url.QueryEscape(cursor), nil)
	if around := lineTexts(out); code != 200 || len(around) != 3 || strings.Contains(strings.Join(around, ""), "sk_live_hidden_value") {
		t.Fatalf("around = %d %v", code, out)
	}

	// Someone who is not an instance admin, even a workspace owner, is refused.
	owner, _ := e.join(c, ws, "owner2@example.com", "owner")
	if code, _ := e.do(owner, "GET", "/api/v1/admin/control/logs"+ownRange(), nil); code != 403 {
		t.Fatalf("workspace owner read the control log: %d", code)
	}
}

func TestControlLog_NoneKept(t *testing.T) {
	e := newServerEnvChange(t, nil, nil)
	c, _ := e.admin()
	if code, out := e.do(c, "GET", "/api/v1/admin/control/logs"+ownRange(), nil); code != 503 {
		t.Fatalf("no log kept = %d %v, want 503", code, out)
	}
}

func TestHelperLog_AdminsSearchItMasked(t *testing.T) {
	jobs := &fakeLogJobs{}
	e := newLogSearchEnv(t, jobs)
	c, ws := e.admin()
	_, envID, svc, _ := e.project(t, c, ws)
	e.do(c, "POST", "/api/v1/workspaces/"+ws+"/environments/"+envID+"/variables", map[string]any{"name": "STRIPE_KEY", "value": "sk_live_hidden_value", "secret": true, "serviceId": svc})
	var server string
	if err := e.deps.Pool.QueryRow(context.Background(), `select server_id::text from environments where id = $1`, envID).Scan(&server); err != nil {
		t.Fatal(err)
	}
	jobs.mu.Lock()
	// A helper of 1.6.1's first builds kept its log where the control
	// server's was, and does not say whose its page is: it is refused (#1259).
	jobs.page = proto.LogPage{Lines: []proto.LogLine{{At: time.Now(), Text: "a control server line", Cursor: "2026-12-03.1"}}}
	jobs.mu.Unlock()
	base := "/api/v1/workspaces/" + ws + "/servers/" + server + "/logs"
	if code, out := e.do(c, "GET", base+ownRange(), nil); code != 422 || strings.Contains(fmt.Sprint(out), "a control server line") {
		t.Fatalf("an older helper's page = %d %v, want 422", code, out)
	}
	jobs.mu.Lock()
	jobs.page = proto.LogPage{Writer: "helper", Lines: []proto.LogLine{{At: time.Now(), Text: "Could not pull: the registry said sk_live_hidden_value is wrong", Cursor: "2026-12-03.4"}}}
	jobs.mu.Unlock()
	code, out := e.do(c, "GET", base+ownRange()+"&q=pull&min=warn", nil)
	got := strings.Join(lineTexts(out), "")
	if code != 200 || !strings.Contains(got, "Could not pull") || strings.Contains(got, "sk_live_hidden_value") {
		t.Fatalf("helper log = %d %v", code, out)
	}
	jobs.mu.Lock()
	j := jobs.last
	jobs.mu.Unlock()
	if j.Kind != proto.JobOwnLogSearch || j.Logs == nil || j.Logs.Text != "pull" || j.Logs.MinLevel != "warn" || j.Logs.Buckets == 0 {
		t.Fatalf("job = %+v %+v", j, j.Logs)
	}
	if code, _ := e.do(c, "GET", base+"/around?cursor=2026-12-03.4", nil); code != 200 {
		t.Fatalf("around = %d", code)
	}
	jobs.mu.Lock()
	j = jobs.last
	jobs.mu.Unlock()
	if j.Kind != proto.JobOwnLogAround || j.Logs.Around != "2026-12-03.4" {
		t.Fatalf("around job = %+v", j.Logs)
	}
	// Developers and viewers are refused; another workspace's server is not found.
	dev, _ := e.join(c, ws, "dev@example.com", "developer")
	if code, _ := e.do(dev, "GET", base+ownRange(), nil); code != 403 {
		t.Fatalf("developer = %d, want 403", code)
	}
	if code, _ := e.do(c, "GET", "/api/v1/workspaces/"+ws+"/servers/"+uuid.NewString()+"/logs"+ownRange(), nil); code != 404 {
		t.Fatalf("unknown server = %d, want 404", code)
	}
}

func TestHelperLog_OlderHelperSaysUpdate(t *testing.T) {
	e := newServerEnvChange(t, nil, func(d *api.Deps) { d.LogJobs = refusingJobs{} })
	c, ws := e.admin()
	srv := e.addServer(t, ws, "old-01", nil)
	code, out := e.do(c, "GET", "/api/v1/workspaces/"+ws+"/servers/"+srv.String()+"/logs"+ownRange(), nil)
	er, _ := out["error"].(map[string]any)
	if msg, _ := er["message"].(string); code != 422 || !strings.Contains(msg, "older than Stackstead 1.6.1") {
		t.Fatalf("older helper = %d %v", code, out)
	}
}

// r2Secret is a made-up storage key, built so the secrets check does not read it as one.
var r2Secret = strings.Join([]string{"r2", "secret", "key", "0123456789"}, "-")

// The control server's own secrets never show in its log (#1259): a backup
// storage's secret key, an alert channel's token and a registry password
// saved after the log is first read, and the ones it is started with.
func TestControlLog_MasksTheControlServersOwnSecrets(t *testing.T) {
	own := logkeep.NewOwn(t.TempDir(), logkeep.ControlServer)
	e := newServerEnvChange(t, nil, func(d *api.Deps) {
		d.LogJobs = &fakeLogJobs{}
		d.OwnLog = own
		d.OwnSecrets = []string{"pg-password-123", "\x01\x02master-key-bytes\x03"}
		d.Backups = &backups.Deps{Pool: d.Pool, Box: d.Box, Online: func(uuid.UUID) bool { return false }, Logf: t.Logf}
		d.Notify = &notify.Deps{Pool: d.Pool, Box: d.Box, Senders: map[string]notify.Sender{}, Logf: t.Logf}
	})
	c, ws := e.admin()
	if code, out := e.do(c, "POST", "/api/v1/workspaces/"+ws+"/backups/storages", map[string]any{"name": "R2", "endpoint": "r2.example.com",
		"bucket": "shop-backups", "accessKeyId": "AK1", "secretKey": r2Secret}); code != 200 {
		t.Fatalf("storage = %d %v", code, out)
	}
	if code, out := e.do(c, "POST", "/api/v1/workspaces/"+ws+"/notifications/channels", map[string]any{"kind": "telegram", "name": "Ops",
		"chatId": "-100123", "secret": "123:TELEGRAM-BOT-TOKEN"}); code != 200 {
		t.Fatalf("channel = %d %v", code, out)
	}
	if code, out := e.do(c, "POST", "/api/v1/workspaces/"+ws+"/integrations/registries", map[string]any{"server": "ghcr.io", "username": "bot", "token": "ghp_registrytoken0123"}); code != 200 {
		t.Fatalf("registry = %d %v", code, out)
	}
	for _, s := range []string{r2Secret, "123:TELEGRAM-BOT-TOKEN", "ghp_registrytoken0123", "pg-password-123", hex.EncodeToString([]byte("\x01\x02master-key-bytes\x03"))} {
		_, _ = own.Write([]byte("a line that leaks " + s + "\n"))
	}
	_ = own.Store.Flush()
	code, out := e.do(c, "GET", "/api/v1/admin/control/logs"+ownRange(), nil)
	got := strings.Join(lineTexts(out), "\n")
	if code != 200 || strings.Count(got, "a line that leaks") != 5 {
		t.Fatalf("control log = %d %v", code, out)
	}
	for _, s := range []string{"r2-secret", "TELEGRAM-BOT", "ghp_registry", "pg-password", "6d61737465"} {
		if strings.Contains(got, s) {
			t.Fatalf("%s left the control server: %s", s, got)
		}
	}
}

// The control log also hides DNS-01 certificates' keys, people's two-step
// secrets and the passwords of databases a move copies (#1273 review), and
// ignores secrets shorter than 8 characters: a workspace admin cannot blur
// a common word in the instance's log.
func TestControlLog_MasksCertKeysTOTPAndMovePasswords(t *testing.T) {
	own := logkeep.NewOwn(t.TempDir(), logkeep.ControlServer)
	var deps *api.Deps
	e := newServerEnvChange(t, nil, func(d *api.Deps) {
		d.LogJobs = &fakeLogJobs{}
		d.OwnLog = own
		// The control server's own secrets are hidden however short.
		d.OwnSecrets = []string{"pw5x"}
		deps = d
	})
	c, ws := e.admin()
	// A workspace admin sets a short secret that is a common word.
	if code, out := e.do(c, "POST", "/api/v1/workspaces/"+ws+"/integrations/registries", map[string]any{"server": "ghcr.io", "username": "bot", "token": "deploy"}); code != 200 {
		t.Fatalf("registry = %d %v", code, out)
	}
	ctx := context.Background()
	seal := func(v, aad string) []byte {
		b, err := deps.Box.Seal([]byte(v), aad)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	keyPEM := "-----BEGIN " + "EC PRIVATE KEY-----\n" + strings.Repeat("CertKeyLine", 6) + "\n-----END " + "EC PRIVATE KEY-----\n"
	certID, moveID := uuid.New(), uuid.New()
	if _, err := deps.Pool.Exec(ctx, `insert into certificates (id, workspace_id, hosts, key_sealed) values ($1, $2, '{shop.example}', $3)`,
		certID, ws, seal(keyPEM, "certificates:"+certID.String()+":key")); err != nil {
		t.Fatal(err)
	}
	totp := strings.Repeat("TOTPSEED", 4)
	var userID uuid.UUID
	if err := deps.Pool.QueryRow(ctx, `select id from users order by created_at limit 1`).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	if _, err := deps.Pool.Exec(ctx, `update users set totp_secret_sealed = $2 where id = $1`, userID, seal(totp, "totp:"+userID.String())); err != nil {
		t.Fatal(err)
	}
	movePW := strings.Join([]string{"moved", "db", "password", "42"}, "-")
	if _, err := deps.Pool.Exec(ctx, `insert into import_moves (id, workspace_id, dokploy_url, ssh_public) values ($1, $2, 'https://dokploy.example', '')`, moveID, ws); err != nil {
		t.Fatal(err)
	}
	if _, err := deps.Pool.Exec(ctx, `insert into import_items (id, move_id, key, kind, name, grade, secrets_sealed) values ($1, $2, 'postgres-1', 'postgres', 'shop-db', 'comes', $3)`,
		uuid.New(), moveID, seal(movePW, "import-item:"+moveID.String()+":postgres-1")); err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{strings.Repeat("CertKeyLine", 6), totp, movePW, "a deploy started", "the pw5x one"} {
		_, _ = own.Write([]byte("a line that leaks " + s + "\n"))
	}
	_ = own.Store.Flush()
	code, out := e.do(c, "GET", "/api/v1/admin/control/logs"+ownRange(), nil)
	got := strings.Join(lineTexts(out), "\n")
	if code != 200 || strings.Count(got, "a line that leaks") != 5 {
		t.Fatalf("control log = %d %v", code, out)
	}
	for _, s := range []string{"CertKeyLine", "TOTPSEED", "moved-db", "pw5x"} {
		if strings.Contains(got, s) {
			t.Fatalf("%s left the control server: %s", s, got)
		}
	}
	if !strings.Contains(got, "a deploy started") {
		t.Fatalf("a short secret blurred a word in the control log: %s", got)
	}
}
