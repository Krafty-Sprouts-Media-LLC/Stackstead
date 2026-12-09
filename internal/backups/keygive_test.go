// #1629: when no server that holds the backup key is online, an owner gives a
// waiting server the key from the recovery kit. The browser wraps it to that
// server; the server opens every tested storage with it, open only, and the
// wrap is kept only then.
package backups_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/backups"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/keywrap"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

type giveWorld struct {
	*keyWorld
	waiting  uuid.UUID
	openOnly []bool
}

func newGiveWorld(t *testing.T) *giveWorld {
	t.Helper()
	k := newKeyWorld(t)
	g := &giveWorld{keyWorld: k, waiting: uuid.Must(uuid.NewV7())}
	ctx := context.Background()
	if _, err := k.pool.Exec(ctx, `insert into servers (id, workspace_id, name, agent_version) values ($1, $2, 'serverla', '1.11.3')`, g.waiting, k.ws); err != nil {
		t.Fatal(err)
	}
	k.f.join(t, k.world, g.waiting)
	// The only holder is gone, and the storage passed its test.
	k.f.mu.Lock()
	k.f.online[k.server] = false
	k.f.mu.Unlock()
	if _, err := k.pool.Exec(ctx, `update backup_storages set checked_at = now(), check_error = '' where id = $1`, k.st); err != nil {
		t.Fatal(err)
	}
	// A storage check opens the storage with the key it is given: only the
	// workspace's key opens it.
	plain := k.f.answer
	k.f.answer = func(server uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		if j.Kind != proto.JobStorageCheck {
			if plain != nil {
				return plain(server, j)
			}
			return proto.JobResult{}, false
		}
		g.openOnly = append(g.openOnly, j.Backup.OpenOnly)
		key, err := keywrap.Unwrap(k.f.keys[server], j.Backup.Wrapped)
		if err != nil || !bytes.Equal(key, k.gen1) {
			return proto.JobResult{ID: j.ID, Message: "Fatal: wrong password or no key found"}, true
		}
		return proto.JobResult{ID: j.ID, OK: true, Backup: &proto.BackupResult{}}, true
	}
	return g
}

// kit is the key wrapped, as the browser does, to the waiting server.
func (g *giveWorld) kit(t *testing.T, key []byte) string {
	t.Helper()
	w, err := keywrap.Wrap(g.f.keys[g.waiting].PublicKey(), key)
	if err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(w)
}

func (g *giveWorld) held(t *testing.T) bool {
	t.Helper()
	var n int
	if err := g.pool.QueryRow(context.Background(), `select count(*) from backup_key_wraps where server_id = $1`, g.waiting).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n > 0
}

func TestGiveKeyFromKit(t *testing.T) {
	g := newGiveWorld(t)
	in := map[string]any{"server": g.waiting, "wrapped": g.kit(t, g.gen1)}
	if _, err := g.execAs(t, ownerP, "backup.key.give", false, in); err == nil || !strings.Contains(err.Error(), "password again") {
		t.Fatalf("without the password again: %v", err)
	}
	if _, err := g.execAs(t, ownerP, "backup.key.give", true, in); err != nil {
		t.Fatal(err)
	}
	if !g.held(t) {
		t.Fatal("serverla does not hold the key")
	}
	if len(g.openOnly) != 1 || !g.openOnly[0] {
		t.Fatalf("the proof did not open the storage open only: %v", g.openOnly)
	}
	// The wrap kept opens on serverla to the workspace's key.
	var w []byte
	if err := g.pool.QueryRow(context.Background(), `select wrapped from backup_key_wraps where server_id = $1`, g.waiting).Scan(&w); err != nil {
		t.Fatal(err)
	}
	if got, err := keywrap.Unwrap(g.f.keys[g.waiting], w); err != nil || !bytes.Equal(got, g.gen1) {
		t.Fatal("the kept wrap does not open to the workspace's key")
	}
	if _, err := g.execAs(t, ownerP, "backup.key.give", true, in); err == nil || !strings.Contains(err.Error(), "holds the backup key already") {
		t.Fatalf("a second give: %v", err)
	}
}

func TestGiveKeyRefusesAWrongKit(t *testing.T) {
	g := newGiveWorld(t)
	wrong := bytes.Repeat([]byte{7}, 32)
	_, err := g.execAs(t, ownerP, "backup.key.give", true, map[string]any{"server": g.waiting, "wrapped": g.kit(t, wrong)})
	if err == nil || !strings.Contains(err.Error(), "does not open your backups") {
		t.Fatalf("a wrong kit: %v", err)
	}
	if g.held(t) {
		t.Fatal("a wrong kit was kept")
	}
}

func TestGiveKeyRefusals(t *testing.T) {
	g := newGiveWorld(t)
	ctx := context.Background()
	in := map[string]any{"server": g.waiting, "wrapped": g.kit(t, g.gen1)}
	// A holder online shares it: no kit is needed.
	g.f.mu.Lock()
	g.f.online[g.server] = true
	g.f.mu.Unlock()
	if _, err := g.execAs(t, ownerP, "backup.key.give", true, in); err == nil || !strings.Contains(err.Error(), "is online") {
		t.Fatalf("with a holder online: %v", err)
	}
	g.f.mu.Lock()
	g.f.online[g.server] = false
	g.f.online[g.waiting] = false
	g.f.mu.Unlock()
	if _, err := g.execAs(t, ownerP, "backup.key.give", true, in); err == nil || !strings.Contains(err.Error(), "must be online") {
		t.Fatalf("serverla offline: %v", err)
	}
	g.f.mu.Lock()
	g.f.online[g.waiting] = true
	g.f.mu.Unlock()
	if _, err := g.pool.Exec(ctx, `update servers set agent_version = '1.11.2' where id = $1`, g.waiting); err != nil {
		t.Fatal(err)
	}
	if _, err := g.execAs(t, ownerP, "backup.key.give", true, in); err == nil || !strings.Contains(err.Error(), "Update serverla") {
		t.Fatalf("an older helper: %v", err)
	}
	if _, err := g.pool.Exec(ctx, `update servers set agent_version = '1.11.3' where id = $1`, g.waiting); err != nil {
		t.Fatal(err)
	}
	if _, err := g.pool.Exec(ctx, `update backup_storages set checked_at = null`); err != nil {
		t.Fatal(err)
	}
	if _, err := g.execAs(t, ownerP, "backup.key.give", true, in); err == nil || !strings.Contains(err.Error(), "nothing to check the kit against") {
		t.Fatalf("no tested storage: %v", err)
	}
	if g.held(t) {
		t.Fatal("a refused give was kept")
	}
	// Only owners; never the assistant.
	if _, err := g.execAs(t, admin, "backup.key.give", true, in); err == nil {
		t.Fatal("an admin gave the key")
	}
}

// #1629: a run queued on a server not given the key says so at once, with
// the way out; after 10 minutes an alert opens, and it closes when the
// server is given the key from the kit.
func TestWaitingForTheKeyIsSaidThenAlertedThenClosed(t *testing.T) {
	g := newGiveWorld(t)
	ctx := context.Background()
	svc := g.service(t, "shop")
	if _, err := g.pool.Exec(ctx, `insert into backup_runs (id, workspace_id, service_id, storage_id, server_id, part, status, trigger, queued_at)
		values ($1, $2, $3, $4, $5, 'volumes', 'queued', 'schedule', $6)`, uuid.New(), g.ws, svc, g.st, g.waiting, g.getNow()); err != nil {
		t.Fatal(err)
	}
	cov, err := backups.Coverage(ctx, g.pool, g.ws, owner, g.getNow())
	if err != nil {
		t.Fatal(err)
	}
	var now *backups.BackupNow
	for _, c := range cov {
		if c.ServiceID == svc {
			now = c.Now
		}
	}
	if now == nil || now.State != "running" || !now.WaitingForKey ||
		!strings.Contains(now.Reason, "No server that holds the backup key is online") ||
		!strings.Contains(now.Reason, "recovery kit") {
		t.Fatalf("the run should say it waits for the key: %+v", now)
	}

	// Not yet 10 minutes: no alert.
	g.setNow(g.getNow().Add(9 * time.Minute))
	if err := g.s.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	if g.ev.has("key-waiting") {
		t.Fatalf("alerted before 10 minutes: %v", g.ev.list)
	}
	g.setNow(g.getNow().Add(2 * time.Minute))
	if err := g.s.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	if !g.ev.has("key-waiting serverla: No server that holds the backup key is online") {
		t.Fatalf("no waiting alert after 10 minutes: %v", g.ev.list)
	}

	if _, err := g.execAs(t, ownerP, "backup.key.give", true, map[string]any{"server": g.waiting, "wrapped": g.kit(t, g.gen1)}); err != nil {
		t.Fatal(err)
	}
	// The waiting set of each look: serverla is in it until it is given the
	// key, then out of it, which closes its alert (one owner, #1648 review).
	last := func() map[uuid.UUID]bool {
		g.ev.mu.Lock()
		defer g.ev.mu.Unlock()
		if len(g.ev.waits) == 0 {
			return nil
		}
		return g.ev.waits[len(g.ev.waits)-1]
	}
	if w := last(); w == nil || !w[g.waiting] {
		t.Fatalf("serverla is not in the waiting set: %v", w)
	}
	if err := g.s.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	if w := last(); w == nil || w[g.waiting] {
		t.Fatalf("serverla is still waiting after it was given the key: %v", w)
	}
}

// has says whether an event starting with prefix was heard.
func (e *events) has(prefix string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return slices.ContainsFunc(e.list, func(s string) bool { return strings.HasPrefix(s, prefix) })
}
