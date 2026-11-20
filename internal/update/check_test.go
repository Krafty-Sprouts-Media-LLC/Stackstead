// Tests for the release source and the hourly check: a newer signed
// version on the channel is offered, anything unsigned or unreachable is
// said plainly and offers nothing, and the bucket key is kept sealed.
package update_test

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/update"
)

// bucket is a fake release bucket.
type bucket struct {
	files map[string][]byte
	err   error
	got   struct{ endpoint, bucket, keyID, secret string }
}

func (b *bucket) Get(_ context.Context, path string) ([]byte, error) {
	if b.err != nil {
		return nil, b.err
	}
	f, ok := b.files[path]
	if !ok {
		return nil, errors.New("not found")
	}
	return f, nil
}

type checkWorld struct {
	pool *pgxpool.Pool
	reg  *actions.Registry
	box  *secrets.Box
	priv ed25519.PrivateKey
	pub  ed25519.PublicKey
	b    *bucket
	c    *update.Checker
}

var admin = actions.Actor{Kind: actions.ActorPerson, UserID: uuid.New(), Label: "ada@example.com", InstanceAdmin: true}

func newCheckWorld(t *testing.T, running string) *checkWorld {
	t.Helper()
	pool := dbtest.New(t)
	box, err := secrets.LoadOrCreateKey(filepath.Join(t.TempDir(), "k"))
	if err != nil {
		t.Fatal(err)
	}
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	w := &checkWorld{pool: pool, reg: actions.NewRegistry(pool), box: box, priv: priv, pub: pub, b: &bucket{files: map[string][]byte{}}}
	update.RegisterActions(w.reg, box)
	w.c = &update.Checker{Pool: pool, Box: box, Running: running, Keys: []ed25519.PublicKey{pub}, Now: time.Now,
		NewSource: func(endpoint, bucketName, keyID, secret string) update.Source {
			w.b.got.endpoint, w.b.got.bucket, w.b.got.keyID, w.b.got.secret = endpoint, bucketName, keyID, secret
			return w.b
		}}
	return w
}

func (w *checkWorld) exec(t *testing.T, a actions.Actor, name string, in any) error {
	t.Helper()
	raw, _ := json.Marshal(in)
	_, err := w.reg.Execute(context.Background(), name, actions.Call{Actor: a, Input: raw})
	return err
}

func (w *checkWorld) setSource(t *testing.T) {
	t.Helper()
	if err := w.exec(t, admin, "platform.set_release_source", map[string]any{"endpoint": "https://r2.example", "bucket": "releases", "keyId": "id1", "secret": "read-only-secret"}); err != nil {
		t.Fatal(err)
	}
}

// publish puts a signed release and channel index in the fake bucket.
func (w *checkWorld) publish(t *testing.T, channel string, versions ...string) {
	t.Helper()
	idx := update.Index{}
	for _, v := range versions {
		idx.Versions = append(idx.Versions, update.Entry{Version: v, Date: "2026-11-22"})
		m, _ := json.Marshal(update.Manifest{Version: v, Channel: channel, Date: "2026-11-22", Changelog: "Fixed one thing.",
			Files: []update.File{{Name: "install-control.sh", Size: 3, SHA256: "abc"}}})
		w.b.files["releases/"+v+"/manifest.json"] = m
		w.b.files["releases/"+v+"/manifest.sig"] = ed25519.Sign(w.priv, m)
	}
	ib, _ := json.Marshal(idx)
	w.b.files["channels/"+channel+".json"] = ib
	w.b.files["channels/"+channel+".sig"] = ed25519.Sign(w.priv, ib)
}

func TestCheckOffersNewerOnChannel(t *testing.T) {
	w := newCheckWorld(t, "v0.3.0-rc.1")
	w.setSource(t)
	w.publish(t, "rc", "v0.3.0-rc.1", "v0.3.0-rc.2")
	st, err := w.c.Check(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if st.Channel != "rc" || st.Offer == nil || st.Offer.Version != "v0.3.0-rc.2" || st.Offer.Changelog != "Fixed one thing." || st.CheckError != "" || st.CheckedAt == nil {
		t.Fatalf("state = %+v", st)
	}
	if w.b.got.secret != "read-only-secret" || w.b.got.bucket != "releases" {
		t.Fatalf("the source was opened with %+v", w.b.got)
	}
	again, _ := update.LoadState(context.Background(), w.pool)
	if again.Offer == nil || again.Offer.Version != "v0.3.0-rc.2" {
		t.Fatalf("the offer was not kept: %+v", again)
	}
}

func TestCheckUntrustedSaysWhy(t *testing.T) {
	w := newCheckWorld(t, "v0.3.0-rc.1")
	w.setSource(t)
	w.publish(t, "rc", "v0.3.0-rc.2")
	w.b.files["channels/rc.json"] = []byte(`{"versions":[{"version":"v9.9.9"}]}`)
	st, _ := w.c.Check(context.Background())
	if st.Offer != nil || st.CheckError != "The last check could not be trusted." {
		t.Fatalf("state = %+v", st)
	}
	// A good index but a release manifest signed by someone else.
	w.publish(t, "rc", "v0.3.0-rc.2")
	_, other, _ := ed25519.GenerateKey(rand.Reader)
	w.b.files["releases/v0.3.0-rc.2/manifest.sig"] = ed25519.Sign(other, w.b.files["releases/v0.3.0-rc.2/manifest.json"])
	if st, _ := w.c.Check(context.Background()); st.Offer != nil || st.CheckError != "The last check could not be trusted." {
		t.Fatalf("a manifest signed by another key: %+v", st)
	}
}

func TestCheckUnreachable(t *testing.T) {
	w := newCheckWorld(t, "v0.3.0-rc.1")
	w.setSource(t)
	w.b.err = errors.New("dial tcp: no route to host")
	st, _ := w.c.Check(context.Background())
	if st.Offer != nil || !strings.HasPrefix(st.CheckError, "Could not reach the release bucket") {
		t.Fatalf("state = %+v", st)
	}
}

func TestCheckNoSourceSet(t *testing.T) {
	w := newCheckWorld(t, "v0.3.0-rc.1")
	st, err := w.c.Check(context.Background())
	if err != nil || st.SourceSet || st.CheckedAt != nil || w.b.got.bucket != "" {
		t.Fatalf("state = %+v, %v", st, err)
	}
}

func TestCheckDevelopmentBuild(t *testing.T) {
	w := newCheckWorld(t, "dev")
	w.setSource(t)
	w.publish(t, "rc", "v0.3.0-rc.2")
	st, _ := w.c.Check(context.Background())
	if st.Offer != nil || st.CheckError != "This is a development build; it does not update itself." {
		t.Fatalf("state = %+v", st)
	}
}

func TestReleaseKeySealedNeverReturned(t *testing.T) {
	w := newCheckWorld(t, "v0.3.0-rc.1")
	w.setSource(t)
	var sealed []byte
	if err := w.pool.QueryRow(context.Background(), `select release_key_sealed from instance where id = 1`).Scan(&sealed); err != nil {
		t.Fatal(err)
	}
	if len(sealed) == 0 || strings.Contains(string(sealed), "read-only-secret") {
		t.Fatal("the key is not sealed")
	}
	st, _ := update.LoadState(context.Background(), w.pool)
	raw, _ := json.Marshal(st)
	if strings.Contains(string(raw), "read-only-secret") || !st.SourceSet || st.KeyID != "id1" {
		t.Fatalf("state = %s", raw)
	}
	// Saving again without a secret keeps the one there.
	if err := w.exec(t, admin, "platform.set_release_source", map[string]any{"endpoint": "https://r2.example", "bucket": "releases2", "keyId": "id1"}); err != nil {
		t.Fatal(err)
	}
	w.publish(t, "rc", "v0.3.0-rc.2")
	if _, _ = w.c.Check(context.Background()); w.b.got.secret != "read-only-secret" || w.b.got.bucket != "releases2" {
		t.Fatalf("after saving without a secret: %+v", w.b.got)
	}
}

func TestUpdateActionsInstanceAdminOnly(t *testing.T) {
	w := newCheckWorld(t, "v0.3.0-rc.1")
	person := admin
	person.InstanceAdmin = false
	for name, in := range map[string]any{
		"platform.set_release_source": map[string]any{"endpoint": "https://r2.example", "bucket": "b", "keyId": "i", "secret": "s"},
		"platform.set_updates":        map[string]any{"channel": "final", "auto": true, "hour": 3, "days": []int{1, 2}},
	} {
		if err := w.exec(t, person, name, in); !errors.Is(err, actions.ErrForbidden) {
			t.Errorf("%s by a member = %v", name, err)
		}
	}
	if err := w.exec(t, admin, "platform.set_updates", map[string]any{"channel": "final", "auto": true, "hour": 25, "days": []int{1}}); err == nil {
		t.Error("hour 25 was accepted")
	}
	if err := w.exec(t, admin, "platform.set_updates", map[string]any{"channel": "final", "auto": true, "hour": 3, "days": []int{1, 2}}); err != nil {
		t.Fatal(err)
	}
	if st, _ := update.LoadState(context.Background(), w.pool); st.Channel != "final" || !st.Auto || st.Hour != 3 || len(st.Days) != 2 {
		t.Fatalf("settings = %+v", st)
	}
}

// An offer that is not newer than what runs (it was just installed) is not
// shown (final review Critical 1).
func TestStateDropsOfferNotNewer(t *testing.T) {
	w := newCheckWorld(t, "v0.3.0-rc.1")
	w.setSource(t)
	w.publish(t, "rc", "v0.3.0-rc.2")
	if _, err := w.c.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	w.c.Running = "v0.3.0-rc.2" // the update went through and the server restarted
	if st, _ := w.c.State(context.Background()); st.Offer != nil {
		t.Fatalf("still offering %s while running it", st.Offer.Version)
	}
}

// The automatic window's time zone is a setting (final review 4).
func TestSetUpdatesTimeZone(t *testing.T) {
	w := newCheckWorld(t, "v0.3.0-rc.1")
	if err := w.exec(t, admin, "platform.set_updates", map[string]any{"channel": "", "auto": false, "hour": 3, "days": []int{1}, "timeZone": "Europe/Helsinki"}); err != nil {
		t.Fatal(err)
	}
	if st, _ := update.LoadState(context.Background(), w.pool); st.TimeZone != "Europe/Helsinki" {
		t.Fatalf("time zone = %q", st.TimeZone)
	}
	if err := w.exec(t, admin, "platform.set_updates", map[string]any{"channel": "", "auto": false, "hour": 3, "days": []int{1}, "timeZone": "Mars/Base"}); err == nil {
		t.Fatal("an unknown time zone was accepted")
	}
}

// How the last update ended is shown until an admin dismisses it (final
// review 7, design sections 7.6 and 9).
func TestLastResultShownUntilDismissed(t *testing.T) {
	w := newCheckWorld(t, "v0.3.0-rc.1")
	path := filepath.Join(t.TempDir(), "result.json")
	b, _ := json.Marshal(update.Result{Version: "v0.3.0-rc.2", From: "v0.3.0-rc.1", Outcome: "refused", Output: "The release was not signed by Stackstead.", At: time.Now()})
	_ = os.WriteFile(path, b, 0o644)
	if err := update.ReportResult(context.Background(), w.pool, path, ""); err != nil {
		t.Fatal(err)
	}
	st, _ := update.LoadState(context.Background(), w.pool)
	if st.Last == nil || st.Last.Outcome != "refused" || st.Last.Version != "v0.3.0-rc.2" || !strings.Contains(st.Last.Output, "not signed") {
		t.Fatalf("last = %+v", st.Last)
	}
	if err := w.exec(t, admin, "platform.dismiss_update_result", map[string]any{}); err != nil {
		t.Fatal(err)
	}
	if st, _ := update.LoadState(context.Background(), w.pool); st.Last != nil {
		t.Fatalf("still shown after dismissing: %+v", st.Last)
	}
}

// A check that lands while a release is uploading its channel file and
// signature can see one without the other; it asks once more before saying
// it could not be trusted (final review minor 11).
func TestCheckRetriesAMismatchOnce(t *testing.T) {
	w := newCheckWorld(t, "v0.3.0-rc.1")
	w.setSource(t)
	w.publish(t, "rc", "v0.3.0-rc.2")
	good := w.b.files["channels/rc.sig"]
	w.b.files["channels/rc.sig"] = []byte("half-uploaded")
	w.c.Retry = func() { w.b.files["channels/rc.sig"] = good } // the upload finishes while it waits
	st, _ := w.c.Check(context.Background())
	if st.Offer == nil || st.CheckError != "" {
		t.Fatalf("state = %+v", st)
	}
}
