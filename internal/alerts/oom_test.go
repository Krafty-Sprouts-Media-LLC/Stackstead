package alerts_test

// Out-of-memory alerts (#306, design 0016): a part that lost processes, and a
// server that ran out of memory as a whole, from the kills each helper placed.

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/alerts"
)

// kill stores kills on the world's server now: svc nil and job "" is
// outside Stackstead's apps.
func (w *rworld) kill(t *testing.T, svc *uuid.UUID, job, process string, n int, atLimit bool) {
	t.Helper()
	var j *string
	if job != "" {
		j = &job
	}
	if _, err := w.pool.Exec(context.Background(), `insert into oom_kills (server_id, service_id, job, at, process, kills, at_limit, received_at)
		values ($1, $2, $3, $4, $5, $6, $7, $4)`, w.server, svc, j, w.now, process, n, atLimit); err != nil {
		t.Fatal(err)
	}
}

func (w *rworld) words(t *testing.T, kind string) (what, detail string) {
	t.Helper()
	_ = w.pool.QueryRow(context.Background(), `select what, detail from alerts where kind = $1 and state = 'open'`, kind).Scan(&what, &detail)
	return what, detail
}

func (w *rworld) limit(t *testing.T, bytes int64) {
	t.Helper()
	if _, err := w.pool.Exec(context.Background(), `update services set live_settings = live_settings || jsonb_build_object('memoryBytes', $2::bigint) where id = $1`,
		w.svc, bytes); err != nil {
		t.Fatal(err)
	}
}

func TestOOMKillAtItsLimitFiresAndClears(t *testing.T) {
	w := newRWorld(t)
	w.limit(t, 1<<30)
	w.tick(t, time.Minute)
	w.kill(t, &w.svc, "", "php-fpm", 23, true)
	w.tick(t, 30*time.Second)
	if w.open(t, alerts.KindOOMKill) != 1 {
		t.Fatal("23 kills at its limit opened nothing")
	}
	what, detail := w.words(t, alerts.KindOOMKill)
	if what != "shop-web hit its 1 GB memory limit and lost 23 processes to the out-of-memory killer in 5 minutes." || detail != "Processes killed: php-fpm ×23." {
		t.Fatalf("words: %q / %q", what, detail)
	}
	if w.open(t, alerts.KindServerOOM) != 0 {
		t.Fatal("a kill at a part's own limit opened Server out of memory")
	}
	w.tick(t, 20*time.Minute)
	if w.open(t, alerts.KindOOMKill) != 1 {
		t.Fatal("cleared before 30 minutes without a kill")
	}
	w.tick(t, 11*time.Minute)
	if w.open(t, alerts.KindOOMKill) != 0 {
		t.Fatal("still open after 30 minutes without a kill")
	}
}

func TestServerOOMNamesEachKill(t *testing.T) {
	w := newRWorld(t)
	w.tick(t, time.Minute)
	w.kill(t, &w.svc, "", "node", 2, false)
	w.kill(t, nil, "", "redis-server", 1, false)
	w.kill(t, nil, "", "worker", 4, true) // another program at its own cap: not counted
	w.tick(t, 30*time.Second)
	what, _ := w.words(t, alerts.KindOOMKill)
	if what != "shop-web lost 2 processes when edge-01 ran out of memory. It has no memory limit." {
		t.Fatalf("part: %q", what)
	}
	what, _ = w.words(t, alerts.KindServerOOM)
	if what != "edge-01 ran out of memory: the kernel killed 3 processes in 5 minutes: shop-web's node ×2 (no memory limit), redis-server ×1 outside Stackstead's apps." {
		t.Fatalf("server: %q", what)
	}
	var sev string
	_ = w.pool.QueryRow(context.Background(), `select severity from alerts where kind = $1`, alerts.KindServerOOM).Scan(&sev)
	if sev != alerts.Outage {
		t.Fatalf("severity %s, want outage", sev)
	}
	w.tick(t, 31*time.Minute)
	if w.open(t, alerts.KindServerOOM)+w.open(t, alerts.KindOOMKill) != 0 {
		t.Fatal("open after 30 minutes without a kill")
	}
}

func TestServerOOMWithoutNamesAndForAJob(t *testing.T) {
	w := newRWorld(t)
	w.limit(t, 512<<20)
	w.tick(t, time.Minute)
	w.kill(t, nil, "backup", "", 1, true) // the backup at its own cap: never the server's
	w.tick(t, 30*time.Second)
	if w.ever(t, alerts.KindServerOOM)+w.ever(t, alerts.KindOOMKill) != 0 {
		t.Fatal("a job at its cap raised an alert")
	}
	w.kill(t, nil, "backup", "", 1, false)
	w.kill(t, &w.svc, "", "", 1, false)
	w.tick(t, 30*time.Second)
	what, _ := w.words(t, alerts.KindServerOOM)
	if what != "edge-01 ran out of memory: the kernel killed 2 processes in 5 minutes." {
		t.Fatalf("no kernel log: %q", what)
	}
	what, _ = w.words(t, alerts.KindOOMKill)
	if what != "shop-web lost 1 process when edge-01 ran out of memory, before reaching its 512 MB limit." {
		t.Fatalf("part: %q", what)
	}
	w.kill(t, nil, "backup", "restic", 1, false)
	w.tick(t, 30*time.Second)
	what, _ = w.words(t, alerts.KindServerOOM)
	if !strings.Contains(what, "Stackstead's backup job (restic) ×1") {
		t.Fatalf("named job: %q", what)
	}
}

func TestOOMKillWaitsDuringADeploy(t *testing.T) {
	w := newRWorld(t)
	w.deploying = true
	w.tick(t, time.Minute)
	w.kill(t, &w.svc, "", "php-fpm", 3, true)
	w.tick(t, 30*time.Second)
	w.tick(t, 30*time.Second)
	if w.ever(t, alerts.KindOOMKill) != 0 {
		t.Fatal("Out of memory opened during a deploy")
	}
}

// oomDeath is a copy that died of memory now.
func (w *rworld) oomDeath(t *testing.T) {
	t.Helper()
	if _, err := w.pool.Exec(context.Background(), `insert into service_deaths (service_id, server_id, at, exit_code, container, oom_killed)
		values ($1, $2, $3, 137, $4, true)`, w.svc, w.server, w.now, uuid.NewString()); err != nil {
		t.Fatal(err)
	}
}

// A copy that died of memory is Crashing's: its kill is not told as Out of
// memory before Crashing opens, nor while it is open.
func TestCrashingTakesPrecedence(t *testing.T) {
	w := newRWorld(t)
	w.limit(t, 1<<30)
	w.tick(t, time.Minute)
	for range 3 {
		w.oomDeath(t)
		w.kill(t, &w.svc, "", "node", 1, true)
		w.tick(t, time.Minute)
	}
	if w.open(t, alerts.KindCrashing) != 1 {
		t.Fatal("three deaths did not open Crashing")
	}
	if w.ever(t, alerts.KindOOMKill) != 0 || w.ever(t, alerts.KindServerOOM) != 0 {
		t.Fatalf("kills told again while Crashing says them: %d %d", w.ever(t, alerts.KindOOMKill), w.ever(t, alerts.KindServerOOM))
	}
	// A part that keeps losing workers while Crashing is open stays quiet.
	w.kill(t, &w.svc, "", "php-fpm", 5, true)
	w.tick(t, 30*time.Second)
	if w.ever(t, alerts.KindOOMKill) != 0 {
		t.Fatal("Out of memory opened while Crashing is open")
	}
	// A server-wide kill in the crashing part alone is Crashing's too.
	w.kill(t, &w.svc, "", "node", 1, false)
	w.tick(t, 30*time.Second)
	if w.ever(t, alerts.KindServerOOM) != 0 {
		t.Fatal("Server out of memory for kills all in a crashing part")
	}
	// A kill outside the apps is not Crashing's: the server's alert opens.
	w.kill(t, nil, "", "redis-server", 1, false)
	w.tick(t, 30*time.Second)
	if w.open(t, alerts.KindServerOOM) != 1 {
		t.Fatal("a kill outside the apps did not open Server out of memory")
	}
}

// Kills a helper held while the control server was away raise the alert
// when they arrive, though they happened over 5 minutes ago.
func TestOOMKillFromAHeldSample(t *testing.T) {
	w := newRWorld(t)
	w.tick(t, time.Minute)
	if _, err := w.pool.Exec(context.Background(), `insert into oom_kills (server_id, service_id, at, process, kills, at_limit, received_at)
		values ($1, $2, $3, 'php-fpm', 4, true, $4)`, w.server, w.svc, w.now.Add(-12*time.Minute), w.now); err != nil {
		t.Fatal(err)
	}
	w.tick(t, 30*time.Second)
	if w.open(t, alerts.KindOOMKill) != 1 {
		t.Fatal("held kills raised nothing when they arrived")
	}
}

// A held sample's kill that ended a copy is Crashing's, though the death
// happened over 5 minutes before it arrived.
func TestOOMKillHeldDeathIsCrashings(t *testing.T) {
	w := newRWorld(t)
	w.tick(t, time.Minute)
	held := w.now.Add(-12 * time.Minute)
	if _, err := w.pool.Exec(context.Background(), `insert into service_deaths (service_id, server_id, at, exit_code, container, oom_killed)
		values ($1, $2, $3, 137, 'c-held', true)`, w.svc, w.server, held); err != nil {
		t.Fatal(err)
	}
	if _, err := w.pool.Exec(context.Background(), `insert into oom_kills (server_id, service_id, at, process, kills, at_limit, received_at)
		values ($1, $2, $3, 'node', 1, true, $4)`, w.server, w.svc, held, w.now); err != nil {
		t.Fatal(err)
	}
	w.tick(t, 30*time.Second)
	if w.ever(t, alerts.KindOOMKill) != 0 {
		t.Fatal("a held kill that ended a copy opened Out of memory")
	}
}

// A copy that died of memory during a deploy does not hide a kill after it.
func TestOOMKillAfterADeployIsNotHiddenByItsDeaths(t *testing.T) {
	w := newRWorld(t)
	w.tick(t, time.Minute)
	w.deploying = true
	w.oomDeath(t) // the old copy, during the deploy
	w.tick(t, 30*time.Second)
	w.deploying = false
	w.deployed(t)
	w.tick(t, 20*time.Second)
	w.kill(t, &w.svc, "", "php-fpm", 1, true)
	w.tick(t, 30*time.Second)
	if w.open(t, alerts.KindOOMKill) != 1 {
		t.Fatal("a kill after a deploy was hidden by a death during it")
	}
}

// A deploy after the last kill replaced the copies that lost processes (the
// owner raised the memory and deployed): the alert clears then, not 30
// minutes later still naming the old limit; a kill after it opens it again,
// with the new limit (#1705).
func TestOOMKillClearsAfterADeploy(t *testing.T) {
	w := newRWorld(t)
	w.limit(t, 256<<20)
	w.tick(t, time.Minute)
	w.kill(t, &w.svc, "", "php-fpm", 2, true)
	w.tick(t, 30*time.Second)
	if w.open(t, alerts.KindOOMKill) != 1 {
		t.Fatal("2 kills at its limit opened nothing")
	}
	w.limit(t, 512<<20)
	w.deployed(t)
	w.tick(t, 30*time.Second)
	if w.open(t, alerts.KindOOMKill) != 0 {
		what, _ := w.words(t, alerts.KindOOMKill)
		t.Fatalf("still open after a deploy with no kill since: %q", what)
	}
	w.tick(t, time.Minute)
	w.kill(t, &w.svc, "", "php-fpm", 1, true)
	w.tick(t, 30*time.Second)
	what, _ := w.words(t, alerts.KindOOMKill)
	if what != "shop-web hit its 512 MB memory limit and lost 1 process to the out-of-memory killer in 5 minutes." {
		t.Fatalf("after the deploy: %q", what)
	}
}

// A deploy that failed or was cancelled replaced nothing: the copies that
// lost processes still run, so the alert stays open (#1705 review).
func TestOOMKillStaysOpenAfterAFailedDeploy(t *testing.T) {
	for _, status := range []string{"failed", "cancelled"} {
		w := newRWorld(t)
		w.limit(t, 256<<20)
		w.tick(t, time.Minute)
		w.kill(t, &w.svc, "", "php-fpm", 2, true)
		w.tick(t, 30*time.Second)
		var env uuid.UUID
		ctx := context.Background()
		_ = w.pool.QueryRow(ctx, `select environment_id from services where id = $1`, w.svc).Scan(&env)
		if _, err := w.pool.Exec(ctx, `insert into deployments (id, workspace_id, environment_id, service_id, service_ids, trigger, status, finished_at)
			values ($1, $2, $3, $4, array[$4::uuid], 'dashboard', $5, $6)`, uuid.New(), w.ws, env, w.svc, status, w.now); err != nil {
			t.Fatal(err)
		}
		w.tick(t, 30*time.Second)
		if w.open(t, alerts.KindOOMKill) != 1 {
			t.Fatalf("a %s deploy cleared Out of memory", status)
		}
	}
}

// A kill after the deploy's start step began may be the new copy's, under
// the new limit: it keeps the alert. One during the build or pull, before
// it, is the old copies': the deploy still clears it (#1705 review).
func TestOOMKillAroundTheDeploysStart(t *testing.T) {
	for _, c := range []struct {
		name     string
		killFrom time.Duration // after the deploy began; the start step begins at 2 minutes
		open     int
	}{
		{"during the build", time.Minute, 0},
		{"after the start", 150 * time.Second, 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newRWorld(t)
			w.limit(t, 256<<20)
			w.tick(t, time.Minute)
			w.kill(t, &w.svc, "", "php-fpm", 2, true)
			w.tick(t, 30*time.Second)
			began := w.now
			w.tick(t, c.killFrom)
			w.kill(t, &w.svc, "", "php-fpm", 1, true)
			w.tick(t, 3*time.Minute-c.killFrom)
			var env uuid.UUID
			ctx := context.Background()
			_ = w.pool.QueryRow(ctx, `select environment_id from services where id = $1`, w.svc).Scan(&env)
			id := uuid.New()
			if _, err := w.pool.Exec(ctx, `insert into deployments (id, workspace_id, environment_id, service_id, service_ids, trigger, status, started_at, finished_at)
				values ($1, $2, $3, $4, array[$4::uuid], 'dashboard', 'succeeded', $5, $6)`, id, w.ws, env, w.svc, began, w.now); err != nil {
				t.Fatal(err)
			}
			if _, err := w.pool.Exec(ctx, `insert into deployment_steps (deployment_id, key, started_at) values ($1, 'start', $2)`, id, began.Add(2*time.Minute)); err != nil {
				t.Fatal(err)
			}
			w.tick(t, 30*time.Second)
			if got := w.open(t, alerts.KindOOMKill); got != c.open {
				t.Fatalf("open = %d, want %d", got, c.open)
			}
		})
	}
}

// A part a person stopped runs nothing: its memory alerts end with it
// instead of staying open for good (#2342).
func TestMemoryAlertsEndForAPartHeldStopped(t *testing.T) {
	w := newRWorld(t)
	ctx := context.Background()
	for _, k := range []string{alerts.KindOOMKill, alerts.KindMemoryGrowing} {
		if err := w.e.Raise(ctx, alerts.Alert{WorkspaceID: &w.ws, Kind: k, SubjectKind: "service", SubjectID: w.svc, Name: "shop-web",
			Severity: alerts.Action, Title: k, What: k}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := w.pool.Exec(ctx, `update services set live_settings = live_settings || '{"paused": true}' where id = $1`, w.svc); err != nil {
		t.Fatal(err)
	}
	w.tick(t, time.Minute)
	for _, k := range []string{alerts.KindOOMKill, alerts.KindMemoryGrowing} {
		if w.open(t, k) != 0 {
			t.Errorf("%s still open for a part held stopped", k)
		}
	}
}
