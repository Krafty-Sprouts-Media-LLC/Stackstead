// Changing the backup key (#251 part 2): steps 1 to 5b, cancel, and the
// refusals. A fake fleet plays restic repositories that hold several keys.
package backups_test

import (
	"bytes"
	"context"
	"crypto/ecdh"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/backups"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/keywrap"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/notify"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// keyRepos plays the storages' restic repositories: the plain keys each
// holds, by repository address.
type keyRepos struct {
	mu        sync.Mutex
	keys      map[string][][]byte
	ids       map[string][]string
	adds      int // keys actually added
	down      map[string]bool
	lostAdd   map[string]bool // the add goes through, its answer is lost
	proveFail map[string]bool
	proved    []string // what each prove opened with, hex
}

type keyWorld struct {
	*sched
	r       *keyRepos
	told    []notify.Message
	toldMu  sync.Mutex
	gen1    []byte
	browser *ecdh.PrivateKey
	highest map[string]int
	lists   int
	listErr error
	plat    bool // a platform backup succeeds when asked
}

var ownerP = actions.Actor{Kind: actions.ActorPerson, Label: "o@example.com", Role: tenancy.RoleOwner, UserID: uuid.Must(uuid.NewV7())}

func newKeyWorld(t *testing.T) *keyWorld {
	t.Helper()
	x := newSched(t)
	k := &keyWorld{sched: x, r: &keyRepos{keys: map[string][][]byte{}, ids: map[string][]string{}, down: map[string]bool{},
		lostAdd: map[string]bool{}, proveFail: map[string]bool{}}, highest: map[string]int{}, plat: true}
	ctx := context.Background()
	if _, err := x.pool.Exec(ctx, `insert into users (id, email, password_hash) values ($1, 'o@example.com', 'x')`, ownerP.UserID); err != nil {
		t.Fatal(err)
	}
	k.gen1 = x.f.plain[0]
	k.platformOn(t, true)
	x.d.HighestKeyGen = func(_ context.Context, repo proto.Repo) (int, error) {
		k.r.mu.Lock()
		defer k.r.mu.Unlock()
		k.lists++
		if k.listErr != nil {
			return 0, k.listErr
		}
		if n, ok := k.highest[repo.URL]; ok {
			return n, nil
		}
		return 1, nil
	}
	x.d.TellOwners = func(_ context.Context, _ db.Querier, _ uuid.UUID, m notify.Message) error {
		k.toldMu.Lock()
		defer k.toldMu.Unlock()
		k.told = append(k.told, m)
		return nil
	}
	x.d.PlatformBackUp = func(ctx context.Context) error {
		if !k.plat {
			return errors.New("the database backup failed: pg_dump: connection refused")
		}
		r := backups.Run{StorageID: x.st, Part: backups.PartDatabase, Trigger: "key-change", Status: backups.RunRunning, QueuedAt: x.getNow()}
		if _, err := backups.QueueRun(ctx, x.pool, &r); err != nil {
			return err
		}
		return backups.FinishRunAt(ctx, x.pool, r.ID, backups.RunSucceeded, "", "abcd1234", 1, x.getNow())
	}
	k.answerKeys()
	b, err := keywrap.NewPair()
	if err != nil {
		t.Fatal(err)
	}
	k.browser = b
	return k
}

// answerKeys puts the key jobs in front of whatever the fleet answers now.
func (k *keyWorld) answerKeys() {
	plain := k.f.answer
	k.f.answer = func(server uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		if r, ok := k.answerKey(server, j); ok {
			return r, true
		}
		if plain != nil {
			return plain(server, j)
		}
		return proto.JobResult{}, false
	}
}

func (k *keyWorld) platformOn(t *testing.T, on bool) {
	t.Helper()
	if _, err := k.pool.Exec(context.Background(), `insert into instance_backup (id, storage_id, key_sealed, enabled) values (1, $1, 'sealed', $2)
		on conflict (id) do update set storage_id = $1, key_sealed = 'sealed', enabled = $2`, k.st, on); err != nil {
		t.Fatal(err)
	}
}

// repo is the repository's key list, made with the first key on first use.
func (r *keyRepos) repo(url string, first []byte) [][]byte {
	if _, ok := r.keys[url]; !ok {
		r.keys[url] = [][]byte{first}
		r.ids[url] = []string{strings.Repeat("a", 64)}
	}
	return r.keys[url]
}

func (r *keyRepos) has(url string, key []byte) int {
	for i, k := range r.keys[url] {
		if bytes.Equal(k, key) {
			return i
		}
	}
	return -1
}

// answerKey plays the key jobs (called with the fleet's lock held).
func (k *keyWorld) answerKey(server uuid.UUID, j proto.Job) (proto.JobResult, bool) {
	switch j.Kind {
	case proto.JobKeySame, proto.JobKeyAdd, proto.JobKeyProve, proto.JobKeyRemove:
	default:
		return proto.JobResult{}, false
	}
	priv := k.f.keys[server]
	open := func(w []byte) []byte { p, _ := keywrap.Unwrap(priv, w); return p }
	res := proto.JobResult{ID: j.ID, OK: true, Backup: &proto.BackupResult{Key: &proto.KeyResult{}}}
	fail := func(msg string) (proto.JobResult, bool) {
		res.OK, res.Message = false, msg
		return res, true
	}
	b := j.Backup
	key := open(b.Wrapped)
	if key == nil {
		return fail("Could not open the backup key on this server")
	}
	if j.Kind == proto.JobKeySame {
		res.Backup.Key.Same = bytes.Equal(open(b.Candidate), key)
		return res, true
	}
	r := k.r
	r.mu.Lock()
	defer r.mu.Unlock()
	url := b.Repo.URL
	r.repo(url, k.gen1)
	if r.down[url] {
		res.Backup = nil
		return fail("dial tcp: i/o timeout")
	}
	at := r.has(url, key)
	switch j.Kind {
	case proto.JobKeyAdd:
		if at < 0 {
			return fail("Fatal: wrong password or no key found")
		}
		nk := open(b.NewWrapped)
		res.Backup.Key.OldID = r.ids[url][at]
		if i := r.has(url, nk); i >= 0 {
			res.Backup.Key.Already, res.Backup.Key.NewID = true, r.ids[url][i]
			return res, true
		}
		r.keys[url] = append(r.keys[url], nk)
		r.ids[url] = append(r.ids[url], fmt.Sprintf("%064x", 0xb0+len(r.ids[url])))
		r.adds++
		res.Backup.Key.NewID = r.ids[url][len(r.ids[url])-1]
		if r.lostAdd[url] {
			r.lostAdd[url] = false
			res.Backup = nil
			return fail("Could not reach the server: the connection was lost")
		}
		return res, true
	case proto.JobKeyProve:
		r.proved = append(r.proved, hexString(key))
		if at < 0 {
			res.Backup.Key.Refused = true
			return fail("The new key does not open this storage.")
		}
		if r.proveFail[url] {
			res.Backup.Key.Refused = true
			return fail("The newest database point (12345678) did not read back with the new key: pack 1a2b not found")
		}
		res.Backup.Key.Read = []string{"database 12345678 from 1 Dec 01:00 UTC"}
		return res, true
	case proto.JobKeyRemove:
		if at < 0 {
			return fail("Fatal: wrong password or no key found")
		}
		var target int
		if b.KeyID == "" {
			target = r.has(url, open(b.NewWrapped))
		} else {
			target = slices.Index(r.ids[url], b.KeyID)
		}
		if target < 0 {
			res.Backup.Key.Gone = true
			return res, true
		}
		if target == at {
			return fail("That is the key this storage was opened with, so it is not removed.")
		}
		r.keys[url] = slices.Delete(r.keys[url], target, target+1)
		r.ids[url] = slices.Delete(r.ids[url], target, target+1)
		return res, true
	}
	return proto.JobResult{}, false
}

func (k *keyWorld) execAs(t *testing.T, a actions.Actor, name string, reauth bool, in any) (map[string]any, error) {
	t.Helper()
	raw, _ := json.Marshal(in)
	ctx := context.Background()
	if reauth {
		ctx = backups.WithReauth(ctx)
	}
	out, err := k.reg.Execute(ctx, name, actions.Call{Actor: a, WorkspaceID: k.ws, Input: raw})
	m, _ := out.(map[string]any)
	return m, err
}

func (k *keyWorld) publicKey() string {
	return base64.StdEncoding.EncodeToString(k.browser.PublicKey().Bytes())
}

// start runs step 1 and returns the new key, opened as the browser does.
func (k *keyWorld) start(t *testing.T) (map[string]any, []byte) {
	t.Helper()
	out, err := k.execAs(t, ownerP, "backup.key.change.start", true, map[string]any{"publicKey": k.publicKey()})
	if err != nil {
		t.Fatal(err)
	}
	newKey, err := keywrap.Unwrap(k.browser, out["wrapped"].([]byte))
	if err != nil {
		t.Fatal(err)
	}
	return out, newKey
}

// confirm uploads the kit again: the browser wraps the key it read to the
// server that checks it.
func (k *keyWorld) confirm(t *testing.T, out map[string]any, key []byte) error {
	t.Helper()
	pub, _ := keywrap.ParsePublic(out["checkPublicKey"].([]byte))
	w, _ := keywrap.Wrap(pub, key)
	_, err := k.execAs(t, ownerP, "backup.key.change.confirm", false, map[string]any{"server": out["checkServer"], "candidate": base64.StdEncoding.EncodeToString(w)})
	return err
}

func (k *keyWorld) change(t *testing.T) *backups.KeyChange {
	t.Helper()
	c, err := backups.LatestKeyChange(context.Background(), k.pool, k.ws)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func (k *keyWorld) repoURL(t *testing.T) string {
	t.Helper()
	s, err := backups.GetStorage(context.Background(), k.pool, k.ws, k.st)
	if err != nil {
		t.Fatal(err)
	}
	return backups.RepoFor(s, k.ws, "").URL
}

// run ticks a minute apart until the change reaches state, or fails.
func (k *keyWorld) run(t *testing.T, from time.Time, state string) time.Time {
	t.Helper()
	at := from
	for range 12 {
		k.tick(t, at)
		if c := k.change(t); c.State == state {
			return at
		}
		at = at.Add(time.Minute)
	}
	t.Fatalf("the change is %q, not %q: %+v", k.change(t).State, state, k.change(t))
	return at
}

func (k *keyWorld) noKeyLeaked(t *testing.T) {
	t.Helper()
	c := k.change(t)
	raw, _ := json.Marshal(c)
	if k.f.leaked(raw) {
		t.Fatal("a plain key is in the change's record")
	}
	rows, _ := k.pool.Query(context.Background(), `select summary from activity where workspace_id = $1`, k.ws)
	sums, _ := collectStrings(rows)
	for _, s := range sums {
		if k.f.leaked([]byte(s)) {
			t.Fatalf("a plain key is in Activity: %q", s)
		}
	}
	k.toldMu.Lock()
	defer k.toldMu.Unlock()
	for _, m := range k.told {
		raw, _ := json.Marshal(m)
		if k.f.leaked(raw) {
			t.Fatal("a plain key is in a notice")
		}
	}
}

func collectStrings(rows interface {
	Next() bool
	Scan(...any) error
	Close()
}) ([]string, error) {
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, nil
}

// The whole change, steps 1 to 5b: points made under the old key are
// readable with the new key after step 3, the old key still opens them,
// every server holds the new key from step 1, backups use it after the
// switch, and the control server is backed up after it.
func TestKeyChangeStepsOneToFiveB(t *testing.T) {
	k := newKeyWorld(t)
	ctx := context.Background()
	url := k.repoURL(t)
	// A second server, offline for the whole change, still gets the key.
	edge := uuid.Must(uuid.NewV7())
	if _, err := k.pool.Exec(ctx, `insert into servers (id, workspace_id, name) values ($1, $2, 'edge-02')`, edge, k.ws); err != nil {
		t.Fatal(err)
	}
	k.f.join(t, k.world, edge)
	if err := k.d.ShareKey(ctx); err != nil {
		t.Fatal(err)
	}
	k.f.mu.Lock()
	k.f.online[edge] = false
	k.f.mu.Unlock()

	out, newKey := k.start(t)
	if out["generation"] != 2 {
		t.Fatalf("generation = %v", out["generation"])
	}
	kit, _ := out["kit"].(string)
	if !strings.Contains(kit, "<YOUR KEY>") || !strings.Contains(kit, "generation 2") || !strings.Contains(kit, "previous kit") {
		t.Fatalf("kit = %s", kit)
	}
	for _, s := range []uuid.UUID{k.server, edge} {
		w, err := k.d.WrappedFor(ctx, k.ws, s, 2)
		if err != nil {
			t.Fatalf("server %s has no generation 2 wrap: %v", s, err)
		}
		if got, _ := keywrap.Unwrap(k.f.keys[s], w); !bytes.Equal(got, newKey) {
			t.Fatal("a server's wrap is not the new key")
		}
	}
	if len(k.told) != 1 || k.told[0].Subject != "Backup key change started" {
		t.Fatalf("told = %+v", k.told)
	}
	// Nothing reaches a storage before the kit is uploaded again.
	k.tick(t, day(17, 3, 0))
	if c := k.change(t); c.State != backups.KeyMaking || len(k.r.keys[url]) > 1 {
		t.Fatalf("before the kit: %+v, keys %d", c, len(k.r.keys[url]))
	}
	if err := k.confirm(t, out, bytes.Repeat([]byte{1}, 32)); err == nil || !strings.Contains(err.Error(), "not the kit") {
		t.Fatalf("a wrong kit: %v", err)
	}
	if err := k.confirm(t, out, newKey); err != nil {
		t.Fatal(err)
	}
	at := k.run(t, day(17, 3, 1), backups.KeyProving)
	k.r.mu.Lock()
	if k.r.has(url, k.gen1) < 0 || k.r.has(url, newKey) < 0 {
		t.Fatal("after step 3 the repository does not hold both keys")
	}
	k.r.mu.Unlock()
	if gen, _ := backups.KeyGeneration(ctx, k.pool, k.ws); gen != 1 {
		t.Fatalf("the current generation changed before the switch: %d", gen)
	}
	at = k.run(t, at, backups.KeyPlatform)
	k.r.mu.Lock()
	if len(k.r.proved) == 0 || k.r.proved[0] != hexString(newKey) {
		t.Fatal("step 4 did not open the storage with the new key alone")
	}
	k.r.mu.Unlock()
	if c := k.change(t); c.Storages[0].Status != "proven" || !strings.Contains(c.Storages[0].Proof, "new key alone") {
		t.Fatalf("storage = %+v", c.Storages[0])
	}
	var gen, earlier int
	if err := k.pool.QueryRow(ctx, `select backup_key_generation, backup_key_earlier from workspaces where id = $1`, k.ws).Scan(&gen, &earlier); err != nil || gen != 2 || earlier != 1 {
		t.Fatalf("generation %d, earlier %d, %v", gen, earlier, err)
	}
	// Step 5b: the control server is backed up after the switch.
	k.run(t, at.Add(time.Minute), backups.KeyPlatform)
	k.tick(t, at.Add(2*time.Minute))
	if c := k.change(t); c.PlatformAt == nil {
		t.Fatalf("step 5b did not pass: %+v", c)
	}
	// Step 6 and the end: the old key leaves the storage, opened with the
	// new key alone, and the owners are told.
	k.run(t, at.Add(3*time.Minute), backups.KeyDone)
	k.r.mu.Lock()
	if k.r.has(url, k.gen1) >= 0 || k.r.has(url, newKey) < 0 {
		t.Fatal("after the change the repository does not hold the new key alone")
	}
	k.r.mu.Unlock()
	if c := k.change(t); c.Storages[0].Status != "removed" || c.FinishedAt == nil || !strings.Contains(c.Message, "old kit no longer opens") {
		t.Fatalf("done: %+v", c)
	}
	if k.told[len(k.told)-1].Subject != "Backup key changed" {
		t.Fatalf("told = %+v", k.told[len(k.told)-1])
	}
	var until *time.Time
	if err := k.pool.QueryRow(ctx, `select backup_key_earlier_until from workspaces where id = $1`, k.ws).Scan(&until); err != nil || until == nil {
		t.Fatalf("the earlier key has no end: %v", err)
	}
	// #1641 N1: the scheduler's earlier-key step waits only a moment for the
	// workspace's row. Held (a kit give checking its storages), it is tried
	// again next tick instead of stalling every workspace's tick.
	if _, err := k.pool.Exec(ctx, `update workspaces set backup_key_earlier_until = null where id = $1`, k.ws); err != nil {
		t.Fatal(err)
	}
	hold, err := k.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := hold.Exec(ctx, `select 1 from workspaces where id = $1 for no key update`, k.ws); err != nil {
		t.Fatal(err)
	}
	began := time.Now()
	k.tick(t, at.Add(4*time.Minute))
	if waited := time.Since(began); waited > 20*time.Second {
		t.Fatalf("the tick waited %s for a held workspace row", waited)
	}
	_ = hold.Rollback(ctx)
	k.tick(t, at.Add(5*time.Minute))
	if err := k.pool.QueryRow(ctx, `select backup_key_earlier_until from workspaces where id = $1`, k.ws).Scan(&until); err != nil || until == nil {
		t.Fatalf("the earlier key was not settled once the row was free: %v", err)
	}
	// Restic jobs now use the new key: a storage check opens with it.
	if _, err := k.exec(t, admin, "backup.storage.test", map[string]any{"id": k.st}); err != nil {
		t.Fatal(err)
	}
	last := k.f.sent[len(k.f.sent)-1]
	// The next change waits until the earlier key is no longer needed,
	// even once this one has ended.
	if _, err := k.pool.Exec(ctx, `update backup_key_changes set state = 'done' where workspace_id = $1`, k.ws); err != nil {
		t.Fatal(err)
	}
	if _, err := k.execAs(t, ownerP, "backup.key.change.start", true, map[string]any{"publicKey": k.publicKey()}); err == nil ||
		!strings.Contains(err.Error(), "still needed") {
		t.Fatalf("a next change while the earlier key is kept: %v", err)
	}
	if got, _ := keywrap.Unwrap(k.f.keys[k.server], last.Backup.Wrapped); last.Kind != proto.JobStorageCheck || !bytes.Equal(got, newKey) {
		t.Fatal("the storage check after the switch did not use the new key")
	}
	k.noKeyLeaked(t)
}

// After a restart in step 3 (the add went through, its answer was lost),
// the new key is tried first: it is not added a second time.
func TestKeyChangeRestartNeverAddsTwice(t *testing.T) {
	k := newKeyWorld(t)
	url := k.repoURL(t)
	out, newKey := k.start(t)
	k.r.lostAdd[url] = true
	if err := k.confirm(t, out, newKey); err != nil {
		t.Fatal(err)
	}
	k.tick(t, day(17, 3, 0))
	if c := k.change(t); c.State != backups.KeyAdding || c.Storages[0].Status != "waiting" || c.Storages[0].Waiting == "" {
		t.Fatalf("after a lost answer: %+v", c)
	}
	// Within 10 minutes it is not tried again.
	k.tick(t, day(17, 3, 5))
	if k.r.adds != 1 {
		t.Fatalf("adds = %d", k.r.adds)
	}
	k.run(t, day(17, 3, 11), backups.KeyProving)
	if k.r.adds != 1 || len(k.r.keys[url]) != 2 {
		t.Fatalf("adds %d, keys %d: the new key was added twice", k.r.adds, len(k.r.keys[url]))
	}
}

// A restore-test failure in step 4 stops the change: the new key is taken
// out again, its wraps go, and the old key opens everything as before.
func TestKeyChangeProveFailureTakesTheKeyOut(t *testing.T) {
	k := newKeyWorld(t)
	ctx := context.Background()
	url := k.repoURL(t)
	out, newKey := k.start(t)
	k.r.proveFail[url] = true
	if err := k.confirm(t, out, newKey); err != nil {
		t.Fatal(err)
	}
	k.run(t, day(17, 3, 0), backups.KeyFailed)
	c := k.change(t)
	if !strings.Contains(c.FailedReason, "did not read back") || !c.Storages[0].Removed {
		t.Fatalf("change = %+v", c)
	}
	k.r.mu.Lock()
	if len(k.r.keys[url]) != 1 || !bytes.Equal(k.r.keys[url][0], k.gen1) {
		t.Fatal("the repository does not hold only the old key")
	}
	k.r.mu.Unlock()
	if _, err := k.d.WrappedFor(ctx, k.ws, k.server, 2); !errors.Is(err, backups.ErrNoWrap) {
		t.Fatalf("the new key's wrap is kept: %v", err)
	}
	if gen, _ := backups.KeyGeneration(ctx, k.pool, k.ws); gen != 1 {
		t.Fatalf("generation = %d", gen)
	}
	if k.told[len(k.told)-1].Subject != "Backup key change stopped" {
		t.Fatalf("told = %+v", k.told)
	}
	// A new change may start.
	if _, err := k.execAs(t, ownerP, "backup.key.change.start", true, map[string]any{"publicKey": k.publicKey()}); err != nil {
		t.Fatal(err)
	}
}

// A storage down in step 3 waits and is tried every 10 minutes; backups
// keep running under the current key; owners are told once after 24 hours.
// Cancelling while it is down keeps the new key's wraps until the key is
// confirmed out of it.
func TestKeyChangeStorageDownWaitsAndCancelKeepsWraps(t *testing.T) {
	k := newKeyWorld(t)
	ctx := context.Background()
	url := k.repoURL(t)
	out, newKey := k.start(t)
	k.r.down[url] = true
	if err := k.confirm(t, out, newKey); err != nil {
		t.Fatal(err)
	}
	k.tick(t, day(17, 3, 0))
	c := k.change(t)
	if c.State != backups.KeyAdding || !strings.Contains(c.Storages[0].Waiting, "Trying again every 10 minutes") {
		t.Fatalf("change = %+v", c.Storages)
	}
	// Backups go on, with the current key.
	if _, err := k.exec(t, developer, "backup.run", map[string]any{"serviceId": k.app}); err != nil {
		t.Fatal(err)
	}
	k.tick(t, day(17, 3, 2))
	var backed bool
	for _, j := range k.f.sent {
		if j.Kind == proto.JobBackup {
			got, _ := keywrap.Unwrap(k.f.keys[k.server], j.Backup.Wrapped)
			backed = bytes.Equal(got, k.gen1)
		}
	}
	if !backed {
		t.Fatal("no backup ran with the current key while a storage was down")
	}
	k.tick(t, day(18, 3, 30))
	k.tick(t, day(18, 3, 45))
	n := 0
	for _, m := range k.told {
		if strings.HasPrefix(m.Subject, "Backup key change waiting for") {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("told about the storage %d times", n)
	}
	// It came back long enough to take the key, then went down again.
	k.r.down[url] = false
	k.tick(t, day(18, 4, 0))
	k.r.down[url] = true
	if _, err := k.execAs(t, ownerP, "backup.key.change.cancel", false, map[string]any{}); err != nil {
		t.Fatal(err)
	}
	k.tick(t, day(18, 4, 20))
	if c := k.change(t); c.State != backups.KeyCancelling {
		t.Fatalf("change = %+v", c)
	}
	if _, err := k.d.WrappedFor(ctx, k.ws, k.server, 2); err != nil {
		t.Fatalf("the new key's wraps went while a storage may still hold it: %v", err)
	}
	k.r.down[url] = false
	k.run(t, day(18, 4, 31), backups.KeyCancelled)
	if _, err := k.d.WrappedFor(ctx, k.ws, k.server, 2); !errors.Is(err, backups.ErrNoWrap) {
		t.Fatalf("wraps kept after the key was out: %v", err)
	}
	if len(k.r.keys[url]) != 1 {
		t.Fatal("the new key is still in the storage")
	}
	k.noKeyLeaked(t)
}

// Who may change the key, and what is refused meanwhile.
func TestKeyChangeRefusals(t *testing.T) {
	k := newKeyWorld(t)
	in := map[string]any{"publicKey": k.publicKey()}
	if _, err := k.execAs(t, admin, "backup.key.change.start", true, in); !errors.Is(err, actions.ErrForbidden) {
		t.Fatalf("an admin: %v", err)
	}
	ai := ownerP
	ai.Kind = actions.ActorAssistant
	if _, err := k.execAs(t, ai, "backup.key.change.start", true, in); err == nil {
		t.Fatal("the assistant started a key change")
	}
	if _, err := k.execAs(t, ownerP, "backup.key.change.start", false, in); err == nil || !strings.Contains(err.Error(), "password") {
		t.Fatalf("without the password again: %v", err)
	}
	k.platformOn(t, false)
	if _, err := k.execAs(t, ownerP, "backup.key.change.start", true, in); err == nil || !strings.Contains(err.Error(), "control server's own backup") {
		t.Fatalf("with the control server backup off: %v", err)
	}
	k.platformOn(t, true)
	k.listErr = errors.New("dial tcp: i/o timeout")
	if _, err := k.execAs(t, ownerP, "backup.key.change.start", true, in); err == nil || !strings.Contains(err.Error(), "Waiting for") {
		t.Fatalf("with a storage down: %v", err)
	}
	k.listErr = nil
	if _, err := k.execAs(t, ownerP, "backup.key.change.start", true, in); err != nil {
		t.Fatal(err)
	}
	if _, err := k.execAs(t, ownerP, "backup.key.change.start", true, in); err == nil || !strings.Contains(err.Error(), "already") {
		t.Fatalf("a second change: %v", err)
	}
	if _, err := k.exec(t, admin, "backup.storage.save", map[string]any{"name": "B2", "endpoint": "https://s3.eu.example.com", "bucket": "bucket-two",
		"accessKeyId": "AKIA2", "secretKey": "s"}); err == nil || !strings.Contains(err.Error(), "key change") {
		t.Fatalf("adding a storage: %v", err)
	}
	if _, err := k.exec(t, admin, "backup.storage.delete", map[string]any{"id": k.st}); err == nil || !strings.Contains(err.Error(), "key change") {
		t.Fatalf("removing a storage: %v", err)
	}
}

// The new generation is one more than the highest found anywhere, in
// storage too: a control server rebuilt from nothing does not reuse one.
func TestKeyChangeNumberFromStorage(t *testing.T) {
	k := newKeyWorld(t)
	k.highest[k.repoURL(t)] = 4
	out, _ := k.start(t)
	if out["generation"] != 5 {
		t.Fatalf("generation = %v", out["generation"])
	}
	if k.lists == 0 {
		t.Fatal("no storage was listed")
	}
}

// A server that joins during a change gets both generations.
func TestKeyChangeJoiningServerGetsBoth(t *testing.T) {
	k := newKeyWorld(t)
	ctx := context.Background()
	_, newKey := k.start(t)
	edge := uuid.Must(uuid.NewV7())
	if _, err := k.pool.Exec(ctx, `insert into servers (id, workspace_id, name) values ($1, $2, 'edge-02')`, edge, k.ws); err != nil {
		t.Fatal(err)
	}
	k.f.join(t, k.world, edge)
	if err := k.d.ShareKey(ctx); err != nil {
		t.Fatal(err)
	}
	for gen, want := range map[int][]byte{1: k.gen1, 2: newKey} {
		w, err := k.d.WrappedFor(ctx, k.ws, edge, gen)
		if err != nil {
			t.Fatalf("generation %d: %v", gen, err)
		}
		if got, _ := keywrap.Unwrap(k.f.keys[edge], w); !bytes.Equal(got, want) {
			t.Fatalf("generation %d opens to another key", gen)
		}
	}
}

// Step 5b waits while the control server's own backup is off, and while
// its backup fails; it passes on the first one after the switch.
func TestKeyChangeWaitsForControlServerBackup(t *testing.T) {
	k := newKeyWorld(t)
	out, newKey := k.start(t)
	if err := k.confirm(t, out, newKey); err != nil {
		t.Fatal(err)
	}
	k.platformOn(t, false)
	at := k.run(t, day(17, 3, 0), backups.KeyPlatform)
	k.tick(t, at.Add(time.Minute))
	c := k.change(t)
	if c.PlatformAt != nil || !strings.Contains(c.Message, "own backup is off") {
		t.Fatalf("change = %+v", c)
	}
	k.platformOn(t, true)
	k.plat = false
	k.tick(t, at.Add(2*time.Minute))
	if c := k.change(t); c.PlatformAt != nil || !strings.Contains(c.Message, "failed") {
		t.Fatalf("change = %+v", c)
	}
	// Asked again only after an hour.
	k.plat = true
	k.tick(t, at.Add(30*time.Minute))
	if c := k.change(t); c.PlatformAt != nil {
		t.Fatal("asked again within the hour")
	}
	k.tick(t, at.Add(63*time.Minute))
	k.tick(t, at.Add(64*time.Minute))
	if c := k.change(t); c.PlatformAt == nil {
		t.Fatalf("change = %+v", c)
	}
}

// At the switch, each database that keeps every change ends its generation
// and starts one written with the new key (/g2); its base backup there
// waits until its server says it sends there, so WAL moves first.
func TestKeyChangeSwitchMovesWALFirstThenBase(t *testing.T) {
	k := newKeyWorld(t)
	ctx := context.Background()
	pf := k.answerPITR()
	k.answerKeys()
	db := k.archivingDatabase(t, "orders-db", "0a1")
	k.cover(t, db)
	k.tick(t, day(17, 2, 30))
	old := k.gens(t, db)
	if len(old) != 1 {
		t.Fatalf("gens = %+v", old)
	}
	out, newKey := k.start(t)
	if err := k.confirm(t, out, newKey); err != nil {
		t.Fatal(err)
	}
	at := k.run(t, day(17, 3, 0), backups.KeyPlatform)
	gens := k.gens(t, db)
	if len(gens) != 2 || gens[1].EndReason != backups.GenEndKey || gens[0].StartReason != backups.GenStartKey ||
		gens[0].Prefix != old[0].Prefix[:strings.LastIndex(old[0].Prefix, "/")+1]+gens[0].ID.String()+"/g2" || gens[0].Timeline != old[0].Timeline {
		t.Fatalf("gens = %+v", gens)
	}
	if c := k.change(t); len(c.Databases) != 1 || c.Databases[0].ServiceID != db {
		t.Fatalf("databases = %+v", c.Databases)
	}
	// The new place is sent with the new key.
	s := k.get(t, db)
	arch, _ := k.d.ArchiveFor(ctx, k.pool, k.server, s)
	if got, _ := keywrap.Unwrap(k.f.keys[k.server], arch[0].Wrapped); arch[0].Prefix != gens[0].Prefix || !bytes.Equal(got, newKey) {
		t.Fatalf("archive = %+v", arch[0])
	}
	k.tick(t, at.Add(time.Minute))
	if n := len(pf.of(proto.JobPITRBase)); n != 0 {
		t.Fatalf("a base backup started before the server sent to the new place: %d", n)
	}
	if _, err := k.pool.Exec(ctx, `update pitr_generations set reported_at = $2 where id = $1`, gens[0].ID, at.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	k.settle(t, at.Add(2*time.Minute))
	bases := pf.of(proto.JobPITRBase)
	// The first base backup after the switch is the new place's, with the
	// new key (a nightly one may follow it within these minutes).
	if len(bases) == 0 || bases[0].Backup.PITR.Prefix != gens[0].Prefix {
		t.Fatalf("bases = %+v; recorded %+v; runs %+v", bases, k.bases(t, gens[0].ID), k.runs(t, db))
	}
	if got, _ := keywrap.Unwrap(k.f.keys[k.server], bases[0].Backup.Wrapped); !bytes.Equal(got, newKey) {
		t.Fatal("the new base backup was not taken with the new key")
	}
	k.tick(t, at.Add(7*time.Minute))
	if c := k.change(t); c.Databases[0].BaseAt == nil {
		t.Fatalf("base not recorded: %+v", c.Databases)
	}
	// A restart does not switch it twice.
	k.tick(t, at.Add(8*time.Minute))
	if n := len(k.gens(t, db)); n != 2 {
		t.Fatalf("gens = %d", n)
	}
}

// Backups wait while a change switches, and run again after.
func TestKeyChangeBackupsPauseOnlyDuringTheSwitch(t *testing.T) {
	k := newKeyWorld(t)
	ctx := context.Background()
	out, newKey := k.start(t)
	if err := k.confirm(t, out, newKey); err != nil {
		t.Fatal(err)
	}
	k.run(t, day(17, 3, 0), backups.KeyProving)
	// Held in the switch by a running backup.
	r := backups.Run{WorkspaceID: k.ws, ServiceID: k.app, StorageID: k.st, ServerID: k.server, Part: "volumes", Trigger: "manual", Status: backups.RunRunning, QueuedAt: day(17, 3, 0)}
	if _, err := backups.QueueRun(ctx, k.pool, &r); err != nil {
		t.Fatal(err)
	}
	k.run(t, day(17, 3, 1), backups.KeySwitching)
	k.tick(t, day(17, 3, 10))
	if c := k.change(t); c.State != backups.KeySwitching || !strings.Contains(c.Message, "waiting for 1 running backup") {
		t.Fatalf("change = %+v", c)
	}
	before := k.f.backups.Load()
	if _, err := k.exec(t, developer, "backup.run", map[string]any{"serviceId": k.app}); err == nil {
		k.tick(t, day(17, 3, 11))
	}
	if k.f.backups.Load() != before {
		t.Fatal("a backup started during the switch")
	}
	if err := backups.FinishRunAt(ctx, k.pool, r.ID, backups.RunSucceeded, "", "abcd1234", 1, day(17, 3, 12)); err != nil {
		t.Fatal(err)
	}
	k.run(t, day(17, 3, 13), backups.KeyPlatform)
	k.tick(t, day(17, 3, 15))
	if k.f.backups.Load() == before {
		t.Fatal("backups did not resume after the switch")
	}
}

// Step 6 waits for the control server backup with the new wraps: before
// it, the old key stays in every storage. A storage that does not answer
// is tried again, shown, and the owners are told after 24 hours; the old
// key leaves once it answers.
func TestKeyChangeRemovesOldKeyOnlyAfterControlServerBackup(t *testing.T) {
	k := newKeyWorld(t)
	url := k.repoURL(t)
	out, newKey := k.start(t)
	if err := k.confirm(t, out, newKey); err != nil {
		t.Fatal(err)
	}
	k.platformOn(t, false)
	at := k.run(t, day(17, 3, 0), backups.KeyPlatform)
	for i := range 3 {
		k.tick(t, at.Add(time.Duration(i+1)*time.Minute))
	}
	k.r.mu.Lock()
	if k.r.has(url, k.gen1) < 0 {
		t.Fatal("the old key was removed before the control server was backed up")
	}
	k.r.down[url] = true
	k.r.mu.Unlock()
	k.platformOn(t, true)
	at = k.run(t, at.Add(5*time.Minute), backups.KeyRemoving)
	k.tick(t, at.Add(time.Minute))
	c := k.change(t)
	if c.State != backups.KeyRemoving || c.Storages[0].Waiting == "" {
		t.Fatalf("a storage down in step 6: %+v", c)
	}
	k.tick(t, at.Add(25*time.Hour))
	if s := k.told[len(k.told)-1].Subject; !strings.Contains(s, "waiting for") {
		t.Fatalf("not told after 24 hours: %q", s)
	}
	k.r.mu.Lock()
	k.r.down[url] = false
	k.r.mu.Unlock()
	k.run(t, at.Add(26*time.Hour), backups.KeyDone)
	k.r.mu.Lock()
	defer k.r.mu.Unlock()
	if k.r.has(url, k.gen1) >= 0 || k.r.has(url, newKey) < 0 {
		t.Fatal("the old key is still there")
	}
	k.noKeyLeaked(t)
}
