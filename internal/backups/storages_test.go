// Tests for storages and the backup key on the control server: the key is
// made on a helper before the first check, the first good storage brings the
// default policy, new servers wait for a wrap and then get one, and the key
// never appears in plain form anywhere the control server keeps or sends.
package backups_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/backups"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/keywrap"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

var (
	admin  = actions.Actor{Kind: actions.ActorPerson, Label: "a@example.com", Role: tenancy.RoleAdmin}
	viewer = actions.Actor{Kind: actions.ActorPerson, Label: "v@example.com", Role: tenancy.RoleViewer}
)

func storageInput() map[string]any {
	return map[string]any{"name": "B2 main", "endpoint": "s3.eu-central-003.backblazeb2.com", "bucket": "shop-backups",
		"region": "eu-central-003", "accessKeyId": "0031a", "secretKey": "K003-very-secret"}
}

// addStorage saves a storage and returns its ID. The first is storageInput
// as it is; each further one gets its own bucket, as one bucket and folder
// can belong to one storage only (#1678).
func (w *world) addStorage(t *testing.T) uuid.UUID {
	t.Helper()
	in := storageInput()
	var n int
	if err := w.pool.QueryRow(context.Background(), `select count(*) from backup_storages where workspace_id = $1`, w.ws).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n > 0 {
		in["bucket"] = fmt.Sprintf("%s-%d", in["bucket"], n+1)
	}
	out, err := w.exec(t, admin, "backup.storage.save", in)
	if err != nil {
		t.Fatal(err)
	}
	return out["id"].(uuid.UUID)
}

func TestStorageTestMakesKeyThenChecks(t *testing.T) {
	w := newWorld(t)
	f := newFleet()
	f.join(t, w, w.server)
	w.withBackups(t, f)
	id := w.addStorage(t)
	out, err := w.exec(t, admin, "backup.storage.test", map[string]any{"id": id})
	if err != nil {
		t.Fatal(err)
	}
	if out["ok"] != true {
		t.Fatalf("test = %v", out)
	}
	if len(f.order) != 2 || f.order[0] != proto.JobKeyMake || f.order[1] != proto.JobStorageCheck {
		t.Fatalf("jobs = %v, want keyMake then storageCheck", f.order)
	}
	var n int
	_ = w.pool.QueryRow(context.Background(), `select count(*) from backup_key_wraps where workspace_id = $1`, w.ws).Scan(&n)
	if n != 1 {
		t.Fatalf("wraps = %d, want 1", n)
	}
	st, _ := backups.GetStorage(context.Background(), w.pool, w.ws, id)
	if st.CheckedAt == nil || st.UsedBytes != 4096 || st.CheckError != "" {
		t.Fatalf("storage after test = %+v", st)
	}
	check := f.sent[1].Backup.Repo
	if check.URL != "s3:https://s3.eu-central-003.backblazeb2.com/shop-backups/stackstead/"+w.ws.String() || check.SecretKey != "K003-very-secret" {
		t.Fatalf("repo = %+v", check)
	}
}

func TestStorageTestFailureSaysWhy(t *testing.T) {
	w := newWorld(t)
	f := newFleet()
	f.checkOK = false
	f.join(t, w, w.server)
	w.withBackups(t, f)
	id := w.addStorage(t)
	out, err := w.exec(t, admin, "backup.storage.test", map[string]any{"id": id})
	if err != nil {
		t.Fatal(err)
	}
	if out["ok"] != false || !strings.Contains(fmt.Sprint(out["message"]), "Access Key Id") {
		t.Fatalf("test = %v", out)
	}
	if ps, _ := backups.Policies(context.Background(), w.pool, w.ws); len(ps) != 0 {
		t.Fatal("a failing storage made a policy")
	}
}

func TestFirstPassingStorageMakesDefaultPolicy(t *testing.T) {
	w := newWorld(t)
	f := newFleet()
	f.join(t, w, w.server)
	w.withBackups(t, f)
	id := w.addStorage(t)
	if _, err := w.exec(t, admin, "backup.storage.test", map[string]any{"id": id}); err != nil {
		t.Fatal(err)
	}
	ps, _ := backups.Policies(context.Background(), w.pool, w.ws)
	if len(ps) != 1 {
		t.Fatalf("policies = %d", len(ps))
	}
	p := ps[0]
	if p.Name != "Daily" || p.Every != "day" || p.At != "03:00" || p.KeepDaily != 7 || p.KeepWeekly != 4 || p.KeepMonthly != 6 ||
		p.KeepHourly != 0 || !p.IsDefault || len(p.StorageIDs) != 1 || p.StorageIDs[0] != id {
		t.Fatalf("default policy = %+v", p)
	}
	at, _ := backups.AttachmentOf(context.Background(), w.pool, w.app)
	if at == nil || at.PolicyID != p.ID || strings.Join(at.Parts, ",") != "volumes,settings" {
		t.Fatalf("app attachment = %+v (an app backs up whatever volumes it has, and its settings)", at)
	}
	// A second passing storage (another bucket: the same one is refused,
	// #1678) does not make another default.
	second := storageInput()
	second["name"], second["bucket"] = "B2 second", "shop-backups-2"
	out2, err := w.exec(t, admin, "backup.storage.save", second)
	if err != nil {
		t.Fatal(err)
	}
	id2 := out2["id"].(uuid.UUID)
	if _, err := w.exec(t, admin, "backup.storage.test", map[string]any{"id": id2}); err != nil {
		t.Fatal(err)
	}
	if ps, _ := backups.Policies(context.Background(), w.pool, w.ws); len(ps) != 1 {
		t.Fatalf("policies after a second storage = %d", len(ps))
	}
}

func TestNoServerOnlineToMakeKey(t *testing.T) {
	w := newWorld(t)
	f := newFleet()
	f.join(t, w, w.server)
	f.online[w.server] = false
	w.withBackups(t, f)
	id := w.addStorage(t)
	out, err := w.exec(t, admin, "backup.storage.test", map[string]any{"id": id})
	if err != nil {
		t.Fatal(err)
	}
	if out["ok"] != false || !strings.Contains(fmt.Sprint(out["message"]), "online") {
		t.Fatalf("test = %v", out)
	}
}

func TestNewServerWaitsThenGetsWrap(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	f := newFleet()
	f.join(t, w, w.server)
	d := w.withBackups(t, f)
	id := w.addStorage(t)
	if _, err := w.exec(t, admin, "backup.storage.test", map[string]any{"id": id}); err != nil {
		t.Fatal(err)
	}
	second := uuid.Must(uuid.NewV7())
	if _, err := w.pool.Exec(ctx, `insert into servers (id, workspace_id, name) values ($1, $2, 'edge-02')`, second, w.ws); err != nil {
		t.Fatal(err)
	}
	f.join(t, w, second)
	_, err := d.WrappedFor(ctx, w.ws, second, 1)
	if !errors.Is(err, backups.ErrNoWrap) || !strings.Contains(err.Error(), "Waiting for another server to share the backup key") {
		t.Fatalf("WrappedFor before sharing = %v", err)
	}
	if err := d.ShareKey(ctx); err != nil {
		t.Fatal(err)
	}
	wrapped, err := d.WrappedFor(ctx, w.ws, second, 1)
	if err != nil {
		t.Fatal(err)
	}
	got, err := keywrap.Unwrap(f.keys[second], wrapped)
	if err != nil || !bytes.Equal(got, f.plain[0]) {
		t.Fatalf("the new server's wrap opens to %x, %v", got, err)
	}
}

func TestControlServerNeverSeesKey(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	f := newFleet()
	f.join(t, w, w.server)
	var logs bytes.Buffer
	d := w.withBackups(t, f)
	d.Logf = func(format string, args ...any) { fmt.Fprintf(&logs, format+"\n", args...) }
	id := w.addStorage(t)
	if _, err := w.exec(t, admin, "backup.storage.test", map[string]any{"id": id}); err != nil {
		t.Fatal(err)
	}
	second := uuid.Must(uuid.NewV7())
	_, _ = w.pool.Exec(ctx, `insert into servers (id, workspace_id, name) values ($1, $2, 'edge-02')`, second, w.ws)
	f.join(t, w, second)
	if err := d.ShareKey(ctx); err != nil {
		t.Fatal(err)
	}
	if len(f.plain) == 0 {
		t.Fatal("no key was made")
	}
	for _, table := range []string{"backup_key_wraps", "backup_storages", "backup_policies", "activity", "helper_backup_keys"} {
		var dump string
		if err := w.pool.QueryRow(ctx, `select coalesce(string_agg(t::text, E'\n'), '') from `+table+` t`).Scan(&dump); err != nil {
			t.Fatal(err)
		}
		if f.leaked([]byte(dump)) {
			t.Fatalf("table %s holds the plain key", table)
		}
	}
	sent, _ := json.Marshal(f.sent)
	if f.leaked(sent) {
		t.Fatal("a job carried the plain key")
	}
	if f.leaked(logs.Bytes()) {
		t.Fatal("a log line carried the plain key")
	}
}

func TestStorageSecretSealedAndNotReturned(t *testing.T) {
	w := newWorld(t)
	f := newFleet()
	w.withBackups(t, f)
	out, err := w.exec(t, admin, "backup.storage.save", storageInput())
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(out)
	if strings.Contains(string(raw), "K003-very-secret") {
		t.Fatalf("save answered the secret: %s", raw)
	}
	var sealed []byte
	_ = w.pool.QueryRow(context.Background(), `select secret_sealed from backup_storages`).Scan(&sealed)
	if bytes.Contains(sealed, []byte("K003-very-secret")) {
		t.Fatal("the secret is stored in plain form")
	}
	// Saving again without a secret keeps the old one.
	in := storageInput()
	in["id"], in["secretKey"], in["name"] = out["id"], "", "B2 renamed"
	if _, err := w.exec(t, admin, "backup.storage.save", in); err != nil {
		t.Fatal(err)
	}
	var again []byte
	_ = w.pool.QueryRow(context.Background(), `select secret_sealed from backup_storages`).Scan(&again)
	if !bytes.Equal(again, sealed) {
		t.Fatal("an empty secret replaced the saved one")
	}
}

func TestViewerCannotSaveStorage(t *testing.T) {
	w := newWorld(t)
	w.withBackups(t, newFleet())
	if _, err := w.exec(t, viewer, "backup.storage.save", storageInput()); err == nil {
		t.Fatal("a viewer saved a storage")
	}
}

func TestStorageInUseCannotBeDeleted(t *testing.T) {
	w := newWorld(t)
	f := newFleet()
	f.join(t, w, w.server)
	w.withBackups(t, f)
	id := w.addStorage(t)
	if _, err := w.exec(t, admin, "backup.storage.test", map[string]any{"id": id}); err != nil {
		t.Fatal(err)
	}
	_, err := w.exec(t, admin, "backup.storage.delete", map[string]any{"id": id})
	if err == nil || !strings.Contains(err.Error(), "policy") {
		t.Fatalf("delete of a storage in use = %v", err)
	}
}

// The storage test reports what the bucket's expiry rules would do to
// stackstead/ (#777): a rule on it is a warning kept on the storage, not a
// failure; a rule elsewhere or no rules says nothing; a provider that cannot
// say is told to check by hand.
func TestStorageTestWarnsAboutBucketExpiry(t *testing.T) {
	cases := []struct {
		name      string
		expiry    *proto.ExpiryCheck
		state     string
		mustSay   []string
		wantAlert bool
	}{
		{"a rule on stackstead/", &proto.ExpiryCheck{State: proto.ExpiryRules, Rules: []string{"tidy-old"}, Prefix: "stackstead/"},
			proto.ExpiryRules, []string{"tidy-old", "stackstead/", "cannot be restored"}, true},
		{"a rule elsewhere, or none", &proto.ExpiryCheck{State: proto.ExpiryNone}, proto.ExpiryNone, nil, false},
		{"a provider that cannot say", &proto.ExpiryCheck{State: proto.ExpiryUnchecked, Reason: "this storage does not offer a way to read its expiry rules"},
			proto.ExpiryUnchecked, []string{"Could not check expiry rules: check by hand that nothing deletes stackstead/"}, true},
		{"an older helper that did not read them", nil, "", nil, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld(t)
			f := newFleet()
			f.expiry = c.expiry
			f.join(t, w, w.server)
			w.withBackups(t, f)
			id := w.addStorage(t)
			out, err := w.exec(t, admin, "backup.storage.test", map[string]any{"id": id})
			if err != nil {
				t.Fatal(err)
			}
			if out["ok"] != true {
				t.Fatalf("a bucket rule must warn, not fail the test: %v", out)
			}
			warning, _ := out["warning"].(string)
			if (warning != "") != c.wantAlert {
				t.Fatalf("warning = %q, want one: %v", warning, c.wantAlert)
			}
			st, _ := backups.GetStorage(context.Background(), w.pool, w.ws, id)
			if st.ExpiryState != c.state || st.ExpiryNote != warning {
				t.Fatalf("storage kept state %q note %q, want %q and %q", st.ExpiryState, st.ExpiryNote, c.state, warning)
			}
			for _, s := range c.mustSay {
				if !strings.Contains(st.ExpiryNote, s) {
					t.Fatalf("the note %q does not say %q", st.ExpiryNote, s)
				}
			}
			// Moving the storage to another bucket clears what was found.
			if c.wantAlert {
				in := storageInput()
				in["id"], in["bucket"] = id, "another-bucket"
				if _, err := w.exec(t, admin, "backup.storage.save", in); err != nil {
					t.Fatal(err)
				}
				st, _ = backups.GetStorage(context.Background(), w.pool, w.ws, id)
				if st.ExpiryState != "" || st.ExpiryNote != "" {
					t.Fatalf("after the bucket changed: %+v", st)
				}
			}
		})
	}
}

// The sentences for the three answers, with a storage folder prefix (#777).
func TestExpiryNote(t *testing.T) {
	state, note := backups.ExpiryNote(&proto.ExpiryCheck{State: proto.ExpiryRules, Rules: []string{"a", "b"}, Prefix: "team/stackstead/"})
	if state != proto.ExpiryRules || !strings.Contains(note, "(a, b)") || !strings.Contains(note, "team/stackstead/") {
		t.Fatalf("rules: %q %q", state, note)
	}
	state, note = backups.ExpiryNote(&proto.ExpiryCheck{State: proto.ExpiryUnchecked})
	if state != proto.ExpiryUnchecked || note != "Could not check expiry rules: check by hand that nothing deletes stackstead/." {
		t.Fatalf("unchecked: %q %q", state, note)
	}
	// R2 says where to look in Cloudflare (#1036).
	_, note = backups.ExpiryNote(&proto.ExpiryCheck{State: proto.ExpiryUnchecked, Reason: "why", Hint: "Check in Cloudflare: R2."})
	if !strings.HasSuffix(note, "(why). Check in Cloudflare: R2.") {
		t.Fatalf("hint: %q", note)
	}
	if state, note = backups.ExpiryNote(&proto.ExpiryCheck{State: proto.ExpiryNone}); state != proto.ExpiryNone || note != "" {
		t.Fatalf("none: %q %q", state, note)
	}
	if state, note = backups.ExpiryNote(nil); state != "" || note != "" {
		t.Fatalf("nil: %q %q", state, note)
	}
}

// #1678: a second new storage on the same bucket and folder is refused,
// whatever the spelling, so two storages never prune the same backups.
// Editing the one there is still works, and another folder is another storage.
func TestStorageSameBucketAndFolderRefused(t *testing.T) {
	w := newWorld(t)
	w.withBackups(t, newFleet())
	first := w.addStorage(t)
	again := storageInput()
	again["name"] = "B2 again"
	again["endpoint"] = strings.ToUpper(again["endpoint"].(string)) + "/"
	if _, err := w.exec(t, admin, "backup.storage.save", again); err == nil || !strings.Contains(err.Error(), "already uses this bucket and folder") {
		t.Fatalf("a second storage on the same place = %v", err)
	}
	var n int
	_ = w.pool.QueryRow(context.Background(), `select count(*) from backup_storages`).Scan(&n)
	if n != 1 {
		t.Fatalf("storages = %d, want 1", n)
	}
	edit := storageInput()
	edit["id"], edit["secretKey"], edit["name"] = first, "", "B2 renamed"
	if _, err := w.exec(t, admin, "backup.storage.save", edit); err != nil {
		t.Fatalf("editing the storage itself = %v", err)
	}
	other := storageInput()
	other["name"], other["prefix"] = "B2 other folder", "elsewhere"
	if _, err := w.exec(t, admin, "backup.storage.save", other); err != nil {
		t.Fatalf("another folder in the same bucket = %v", err)
	}
}
