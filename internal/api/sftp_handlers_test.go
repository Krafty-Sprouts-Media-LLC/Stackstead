// SFTP to one volume (#815, decision 0021): owners and admins turn it on
// for one volume, which shows its sign-in once and keeps only its public
// half; the server is sent it; turning it off, or its 7 days, ends it; and
// what the server says is recorded in Activity.
package api_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
	"golang.org/x/crypto/ssh"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/sftpaccess"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func sftpServer(t *testing.T, e *env, svc string) uuid.UUID {
	t.Helper()
	var server uuid.UUID
	if err := e.deps.Pool.QueryRow(context.Background(), `select e.server_id from services s join environments e on e.id = s.environment_id where s.id = $1`, svc).Scan(&server); err != nil {
		t.Fatal(err)
	}
	return server
}

func forServer(t *testing.T, e *env, server uuid.UUID) []proto.SFTPAccess {
	t.Helper()
	got, err := sftpaccess.ForServer(context.Background(), e.deps.Pool, e.deps.Box, server, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func activityLike(t *testing.T, e *env, like string) []string {
	t.Helper()
	rows, err := e.deps.Pool.Query(context.Background(), `select summary from activity where summary like $1 order by id`, like)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		out = append(out, s)
	}
	return out
}

func TestSFTP_KeyIsShownOnceAndOnlyItsPublicHalfKept(t *testing.T) {
	e, _, owner, ws, svc := newFilesEnv(t)
	ctx := context.Background()
	server := sftpServer(t, e, svc)
	code, out := e.do(owner, "GET", filesPath(ws, svc, "/sftp?volume=data"), nil)
	if code != 200 || out["on"] != false || out["canTurn"] != true || out["helper"] != true {
		t.Fatalf("off: %d %v", code, out)
	}
	code, out = e.do(owner, "POST", filesPath(ws, svc, "/sftp?volume=data"), nil)
	if code != 201 {
		t.Fatalf("turn on = %d %v", code, out)
	}
	priv, _ := out["privateKey"].(string)
	if !strings.HasPrefix(priv, "-----BEGIN OPENSSH PRIVATE KEY-----") || out["password"] != nil {
		t.Fatalf("answer %v", out)
	}
	card, _ := out["sftp"].(map[string]any)
	if card["on"] != true || card["port"] != float64(2222) || card["user"] != "web-data" || card["auth"] != "key" ||
		!strings.HasPrefix(card["hostKey"].(string), "SHA256:") || card["until"] == "" {
		t.Fatalf("card %v", card)
	}
	signer, err := ssh.ParsePrivateKey([]byte(priv))
	if err != nil {
		t.Fatal(err)
	}
	// Never again: the card shows no key.
	if raw := e.raw(owner, filesPath(ws, svc, "/sftp?volume=data")); strings.Contains(raw, "PRIVATE KEY") || !strings.Contains(raw, `"on":true`) {
		t.Fatalf("card again: %s", raw)
	}
	// Kept: the public key only.
	var pub, hash string
	var sealed []byte
	if err := e.deps.Pool.QueryRow(ctx, `select public_key, password_hash, host_key_sealed from sftp_access where service_id = $1`, svc).Scan(&pub, &hash, &sealed); err != nil {
		t.Fatal(err)
	}
	want := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(signer.PublicKey())))
	if pub != want || hash != "" || strings.Contains(string(sealed), "PRIVATE KEY") {
		t.Fatalf("kept %q %q", pub, hash)
	}
	// The server is told: the key's public half, its own host key, 7 days.
	as := forServer(t, e, server)
	if len(as) != 1 || as[0].AuthorizedKey != want || as[0].Volume == "" || as[0].ReadOnly || as[0].Port != 2222 ||
		!strings.Contains(as[0].HostKey, "PRIVATE KEY") || as[0].PasswordHash != "" {
		t.Fatalf("for server %+v", as)
	}
	if left := time.Until(time.Unix(as[0].Until, 0)); left < 7*24*time.Hour-time.Minute || left > 7*24*time.Hour {
		t.Fatalf("ends in %s", left)
	}
	host, err := ssh.ParsePrivateKey([]byte(as[0].HostKey))
	if err != nil || ssh.FingerprintSHA256(host.PublicKey()) != card["hostKey"] {
		t.Fatalf("the host key does not match its fingerprint: %v", err)
	}
	if got := activityLike(t, e, "Turned on SFTP for volume data of web%"); len(got) != 1 {
		t.Fatalf("activity %v", got)
	}

	// Turning on again makes a new sign-in; the old one stops working.
	_, out = e.do(owner, "POST", filesPath(ws, svc, "/sftp?volume=data"), nil)
	priv2, _ := out["privateKey"].(string)
	if priv2 == "" || priv2 == priv {
		t.Fatal("no new key")
	}
	if as := forServer(t, e, server); len(as) != 1 || as[0].AuthorizedKey == want {
		t.Fatalf("the old key still signs in: %+v", as)
	}

	// Turned off: the server is told to run none.
	if code, out := e.do(owner, "DELETE", filesPath(ws, svc, "/sftp?volume=data"), nil); code != 200 {
		t.Fatalf("off = %d %v", code, out)
	}
	if as := forServer(t, e, server); len(as) != 0 {
		t.Fatalf("still sent after off: %+v", as)
	}
	if _, out := e.do(owner, "GET", filesPath(ws, svc, "/sftp?volume=data"), nil); out["on"] != false {
		t.Fatalf("card after off: %v", out)
	}
	if got := activityLike(t, e, "Turned off SFTP for volume data of web"); len(got) != 1 {
		t.Fatalf("activity %v", got)
	}
}

func TestSFTP_PasswordIsShownOnceAndKeptHashed(t *testing.T) {
	e, _, owner, ws, svc := newFilesEnv(t)
	code, out := e.do(owner, "POST", filesPath(ws, svc, "/sftp?volume=ro"), map[string]any{"auth": "password"})
	pw, _ := out["password"].(string)
	if code != 201 || len(pw) != 24 || out["privateKey"] != nil {
		t.Fatalf("turn on = %d %v", code, out)
	}
	var hash string
	if err := e.deps.Pool.QueryRow(context.Background(), `select password_hash from sftp_access where service_id = $1`, svc).Scan(&hash); err != nil {
		t.Fatal(err)
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(pw)) != nil {
		t.Fatal("the kept hash is not the password's")
	}
	as := forServer(t, e, sftpServer(t, e, svc))
	// A read-only volume stays read-only over SFTP.
	if len(as) != 1 || !as[0].ReadOnly || as[0].PasswordHash != hash || as[0].AuthorizedKey != "" {
		t.Fatalf("for server %+v", as)
	}
	// A second volume gets the next port.
	_, out = e.do(owner, "POST", filesPath(ws, svc, "/sftp?volume=data"), nil)
	if card, _ := out["sftp"].(map[string]any); card["port"] != float64(2223) {
		t.Fatalf("second port %v", out)
	}
}

func TestSFTP_OnlyOwnersAndAdminsTurnIt(t *testing.T) {
	e, f, owner, ws, svc := newFilesEnv(t)
	developer, _ := e.join(owner, ws, "dev@example.com", "developer")
	if code, _ := e.do(developer, "POST", filesPath(ws, svc, "/sftp?volume=data"), nil); code != 403 {
		t.Fatalf("developer turns on = %d", code)
	}
	if _, out := e.do(developer, "GET", filesPath(ws, svc, "/sftp?volume=data"), nil); out["canTurn"] != false {
		t.Fatalf("developer card %v", out)
	}
	admin, _ := e.join(owner, ws, "admin@example.com", "admin")
	if code, out := e.do(admin, "POST", filesPath(ws, svc, "/sftp?volume=data"), nil); code != 201 {
		t.Fatalf("admin turns on = %d %v", code, out)
	}
	if code, _ := e.do(developer, "DELETE", filesPath(ws, svc, "/sftp?volume=data"), nil); code != 403 {
		t.Fatalf("developer turns off = %d", code)
	}
	// A helper from before SFTP: refused, saying to update it.
	f.noSFTP = true
	code, out := e.do(owner, "POST", filesPath(ws, svc, "/sftp?volume=ro"), nil)
	er, _ := out["error"].(map[string]any)
	if msg, _ := er["message"].(string); code != 422 || !strings.Contains(msg, "Update this server's helper") {
		t.Fatalf("old helper = %d %v", code, out)
	}
	if code, _ := e.do(owner, "POST", filesPath(ws, svc, "/sftp?volume=nope"), nil); code != 422 {
		t.Fatalf("unknown volume = %d", code)
	}
}

func TestSFTP_EndsAfterSevenDays(t *testing.T) {
	e, _, owner, ws, svc := newFilesEnv(t)
	ctx := context.Background()
	if code, out := e.do(owner, "POST", filesPath(ws, svc, "/sftp?volume=data"), nil); code != 201 {
		t.Fatalf("on = %d %v", code, out)
	}
	server := sftpServer(t, e, svc)
	var pushed []uuid.UUID
	push := func(_ context.Context, s uuid.UUID) { pushed = append(pushed, s) }
	if got, err := sftpaccess.Ends(ctx, e.deps.Pool, push, time.Now()); err != nil || len(got) != 0 {
		t.Fatalf("ended early: %v %v", got, err)
	}
	later := time.Now().Add(sftpaccess.Lasts + time.Minute)
	// The server is no longer told, even before Ends runs.
	if as, _ := sftpaccess.ForServer(ctx, e.deps.Pool, e.deps.Box, server, later); len(as) != 0 {
		t.Fatalf("sent after its time: %+v", as)
	}
	if _, err := sftpaccess.Ends(ctx, e.deps.Pool, push, later); err != nil {
		t.Fatal(err)
	}
	if len(pushed) != 1 || pushed[0] != server {
		t.Fatalf("pushed %v", pushed)
	}
	if got := activityLike(t, e, "SFTP for volume data of web ended by itself after 7 days"); len(got) != 1 {
		t.Fatalf("activity %v", got)
	}
	if _, out := e.do(owner, "GET", filesPath(ws, svc, "/sftp?volume=data"), nil); out["on"] != false {
		t.Fatalf("card %v", out)
	}
}

func TestSFTP_ActivityRecordsWhatTheServerSays(t *testing.T) {
	e, _, owner, ws, svc := newFilesEnv(t)
	ctx := context.Background()
	e.do(owner, "POST", filesPath(ws, svc, "/sftp?volume=data"), nil)
	server := sftpServer(t, e, svc)
	var id string
	if err := e.deps.Pool.QueryRow(ctx, `select id::text from sftp_access where service_id = $1`, svc).Scan(&id); err != nil {
		t.Fatal(err)
	}
	rec := &sftpaccess.Recorder{Pool: e.deps.Pool, Logf: t.Logf}
	now := time.Now().Unix()
	for _, ev := range []proto.SFTPEvent{
		{AccessID: id, Kind: "signin", Remote: "203.0.113.9", At: now},
		{AccessID: id, Kind: "change", Op: "write", Path: "/site/index.html", At: now},
		{AccessID: id, Kind: "change", Op: "rename", Path: "/a", To: "/b", At: now},
		{AccessID: id, Kind: "refused", Remote: "198.51.100.7", At: now},
		{AccessID: id, Kind: "refused", Remote: "198.51.100.7", At: now},
		{AccessID: id, Kind: "refused", Remote: "198.51.100.8", At: now},
	} {
		if err := rec.Record(ctx, server, ev); err != nil {
			t.Fatal(err)
		}
	}
	// Another server can't write this volume's Activity.
	if err := rec.Record(ctx, uuid.New(), proto.SFTPEvent{AccessID: id, Kind: "signin", Remote: "192.0.2.1", At: now}); err != nil {
		t.Fatal(err)
	}
	if got := activityLike(t, e, "Signed in to SFTP%"); len(got) != 1 || got[0] != "Signed in to SFTP for volume data of web from 203.0.113.9" {
		t.Fatalf("sign-ins %v", got)
	}
	if got := activityLike(t, e, "%over SFTP"); len(got) != 2 || got[0] != "Uploaded or changed /site/index.html in volume data of web over SFTP" ||
		got[1] != "Renamed /a to /b in volume data of web over SFTP" {
		t.Fatalf("changes %v", got)
	}
	// Refused sign-ins: none until the minute's entry, then one with the count.
	if got := activityLike(t, e, "Refused%"); len(got) != 0 {
		t.Fatalf("refused before Flush %v", got)
	}
	rec.Flush(ctx)
	rec.Flush(ctx)
	if got := activityLike(t, e, "Refused%"); len(got) != 1 || got[0] != "Refused 3 sign-ins to SFTP for volume data of web from 198.51.100.7, 198.51.100.8" {
		t.Fatalf("refused %v", got)
	}
}

func TestSFTP_OffSaysWhenTheServerMayStillAnswer(t *testing.T) {
	e, f, owner, ws, svc := newFilesEnv(t)
	if code, out := e.do(owner, "POST", filesPath(ws, svc, "/sftp?volume=data"), nil); code != 201 {
		t.Fatalf("on = %d %v", code, out)
	}
	// The helper is away: turning off is recorded, and the card says the
	// server may still answer until it is back.
	f.away = true
	code, out := e.do(owner, "DELETE", filesPath(ws, svc, "/sftp?volume=data"), nil)
	card, _ := out["sftp"].(map[string]any)
	if msg, _ := card["closing"].(string); code != 200 || card["on"] != false || !strings.Contains(msg, "not connected") {
		t.Fatalf("off = %d %v", code, out)
	}
	f.away = false
	if _, out := e.do(owner, "GET", filesPath(ws, svc, "/sftp?volume=data"), nil); out["closing"] != nil {
		t.Fatalf("closing with the helper back and not running it: %v", out)
	}
}

func TestSFTP_AVolumeMadeReadOnlyIsServedReadOnly(t *testing.T) {
	e, _, owner, ws, svc := newFilesEnv(t)
	if code, out := e.do(owner, "POST", filesPath(ws, svc, "/sftp?volume=data"), nil); code != 201 {
		t.Fatalf("on = %d %v", code, out)
	}
	server := sftpServer(t, e, svc)
	if as := forServer(t, e, server); len(as) != 1 || as[0].ReadOnly {
		t.Fatalf("before %+v", as)
	}
	code, out := e.do(owner, "PATCH", "/api/v1/workspaces/"+ws+"/services/"+svc+"/settings", map[string]any{"Settings": map[string]any{"volumes": []map[string]any{
		{"name": "data", "path": "/data", "readOnly": true}, {"name": "ro", "path": "/ro", "readOnly": true}}}})
	if code != 200 {
		t.Fatalf("settings = %d %v", code, out)
	}
	if as := forServer(t, e, server); len(as) != 1 || !as[0].ReadOnly {
		t.Fatalf("a volume made read-only is still served writable: %+v", as)
	}
	// A volume taken off the part is no longer served.
	e.do(owner, "PATCH", "/api/v1/workspaces/"+ws+"/services/"+svc+"/settings", map[string]any{"Settings": map[string]any{"volumes": []map[string]any{
		{"name": "ro", "path": "/ro", "readOnly": true}}}})
	if as := forServer(t, e, server); len(as) != 0 {
		t.Fatalf("a volume taken off is still served: %+v", as)
	}
}

// A part held stopped has no SFTP running on its server: the card says so
// rather than showing it on and ready.
func TestSFTP_APartHeldStoppedSaysSFTPDoesNotAnswer(t *testing.T) {
	e, _, owner, ws, svc := newFilesEnv(t)
	if code, out := e.do(owner, "POST", filesPath(ws, svc, "/sftp?volume=data"), nil); code != 201 {
		t.Fatalf("on = %d %v", code, out)
	}
	if _, err := e.deps.Pool.Exec(context.Background(),
		`update services set live_settings = jsonb_set(coalesce(live_settings, settings), '{paused}', 'true') where id = $1`, svc); err != nil {
		t.Fatal(err)
	}
	_, out := e.do(owner, "GET", filesPath(ws, svc, "/sftp?volume=data"), nil)
	if msg, _ := out["problem"].(string); out["on"] != true || out["running"] != false || !strings.Contains(msg, "part is stopped") {
		t.Fatalf("card %v", out)
	}
}

// #1493: the SFTP access an admin turned on ends when they stop being an
// admin, or leave the workspace: the key they were given must not outlive
// their access.
func TestSFTP_EndsWithTheAdminWhoTurnedItOn(t *testing.T) {
	e, _, owner, ws, svc := newFilesEnv(t)
	server := sftpServer(t, e, svc)
	admin, adminID := e.join(owner, ws, "admin@example.com", "admin")
	if code, out := e.do(admin, "POST", filesPath(ws, svc, "/sftp?volume=data"), nil); code != 201 {
		t.Fatalf("admin turns on = %d %v", code, out)
	}
	if got := forServer(t, e, server); len(got) != 1 {
		t.Fatalf("on: %d accesses", len(got))
	}
	if code, out := e.do(owner, "PATCH", "/api/v1/workspaces/"+ws+"/members/"+adminID, map[string]any{"role": "developer"}); code != 200 {
		t.Fatalf("demote = %d %v", code, out)
	}
	if got := forServer(t, e, server); len(got) != 0 {
		t.Fatalf("after the admin became a developer: %d accesses", len(got))
	}

	admin2, admin2ID := e.join(owner, ws, "admin2@example.com", "admin")
	if code, out := e.do(admin2, "POST", filesPath(ws, svc, "/sftp?volume=data"), nil); code != 201 {
		t.Fatalf("admin2 turns on = %d %v", code, out)
	}
	if code, out := e.do(owner, "DELETE", "/api/v1/workspaces/"+ws+"/members/"+admin2ID, nil); code != 200 {
		t.Fatalf("remove = %d %v", code, out)
	}
	if got := forServer(t, e, server); len(got) != 0 {
		t.Fatalf("after the admin was removed: %d accesses", len(got))
	}

	// Who ended it is kept, and Activity says so (#1493 review).
	ctx := context.Background()
	var byOwner int
	_ = e.deps.Pool.QueryRow(ctx, `select count(*) from sftp_access where workspace_id = $1 and turned_off_by is not null and turned_off_by <> created_by`, ws).Scan(&byOwner)
	if byOwner != 2 {
		t.Fatalf("%d ended accesses name who ended them, want 2", byOwner)
	}
	var said int
	_ = e.deps.Pool.QueryRow(ctx, `select count(*) from activity where workspace_id = $1 and action in ('member.set_role', 'member.remove')
		and summary like '%SFTP access they turned on ended%'`, ws).Scan(&said)
	if said != 2 {
		t.Fatalf("%d Activity lines say the SFTP access ended, want 2", said)
	}

	// Leaving the workspace ends it too.
	admin3, _ := e.join(owner, ws, "admin3@example.com", "admin")
	if code, out := e.do(admin3, "POST", filesPath(ws, svc, "/sftp?volume=data"), nil); code != 201 {
		t.Fatalf("admin3 turns on = %d %v", code, out)
	}
	if code, out := e.do(admin3, "POST", "/api/v1/workspaces/"+ws+"/leave", nil); code != 200 {
		t.Fatalf("leave = %d %v", code, out)
	}
	if got := forServer(t, e, server); len(got) != 0 {
		t.Fatalf("after the admin left: %d accesses", len(got))
	}
}

// #1493 review: an admin demoted while turning SFTP on cannot keep an
// access: sftp.on reads the role again in its own transaction.
func TestSFTP_OnRefusedOnceNoLongerAdmin(t *testing.T) {
	e, _, owner, ws, svc := newFilesEnv(t)
	sftpServer(t, e, svc)
	admin, adminID := e.join(owner, ws, "admin@example.com", "admin")
	// The role in the membership changes under a session that still says
	// admin (as a demotion racing the request would).
	if _, err := e.deps.Pool.Exec(context.Background(), `update memberships set role = 'developer' where workspace_id = $1 and user_id = $2`, ws, adminID); err != nil {
		t.Fatal(err)
	}
	if code, out := e.do(admin, "POST", filesPath(ws, svc, "/sftp?volume=data"), nil); code == 201 {
		t.Fatalf("a developer turned SFTP on: %d %v", code, out)
	}
	// Removed meanwhile (the row gone): refused too (review of #1537).
	admin2, admin2ID := e.join(owner, ws, "admin2@example.com", "admin")
	if _, err := e.deps.Pool.Exec(context.Background(), `delete from memberships where workspace_id = $1 and user_id = $2`, ws, admin2ID); err != nil {
		t.Fatal(err)
	}
	if code, out := e.do(admin2, "POST", filesPath(ws, svc, "/sftp?volume=data"), nil); code == 201 {
		t.Fatalf("a removed admin turned SFTP on: %d %v", code, out)
	}
}
