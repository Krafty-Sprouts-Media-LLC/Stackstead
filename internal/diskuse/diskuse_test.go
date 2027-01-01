// Tests for the kept disk measures: one at a time however many look, a failed
// one keeps the last figures and says why, and the days tell what grew.
package diskuse_test

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/diskuse"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// helper answers once release lets it.
type helper struct {
	asked   atomic.Int32
	release chan struct{}
	res     proto.JobResult
}

func (h *helper) RunJob(ctx context.Context, _ uuid.UUID, _ proto.Job, _ func(proto.JobLog)) (proto.JobResult, error) {
	h.asked.Add(1)
	if h.release != nil {
		select {
		case <-h.release:
		case <-ctx.Done():
			return proto.JobResult{}, ctx.Err()
		}
	}
	return h.res, nil
}

func addServer(t *testing.T, pool *pgxpool.Pool) uuid.UUID {
	t.Helper()
	ws, id := uuid.New(), uuid.New()
	if _, err := pool.Exec(t.Context(), `insert into workspaces (id, name) values ($1, 'Acme')`, ws); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(t.Context(), `insert into servers (id, workspace_id, name) values ($1, $2, 'apps-01')`, id, ws); err != nil {
		t.Fatal(err)
	}
	return id
}

func data(env uuid.UUID, bytes int64) proto.JobResult {
	return proto.JobResult{OK: true, Disk: &proto.DiskReport{AppsData: bytes, Data: []proto.DiskData{{Volume: "ss-vol-a-web", Environment: env.String(), Bytes: bytes}}}}
}

func TestKeeper(t *testing.T) {
	pool := dbtest.New(t)
	ctx := t.Context()
	server, env := addServer(t, pool), uuid.New()
	now := time.Date(2027, 1, 10, 12, 0, 0, 0, time.UTC)
	h := &helper{release: make(chan struct{}), res: data(env, 10<<30)}
	k := &diskuse.Keeper{Pool: pool, Jobs: h, Now: func() time.Time { return now }}

	// Two who look at once share one measure.
	a, _ := k.Start(server)
	b, errOf := k.Start(server)
	if !k.Measuring(server) {
		t.Fatal("not measuring")
	}
	close(h.release)
	<-a
	<-b
	if errOf() != nil || h.asked.Load() != 1 || k.Measuring(server) {
		t.Fatalf("asked %d times, %v", h.asked.Load(), errOf())
	}

	// Measured today: the daily round leaves it. A week on it measures, and the growth is known.
	if err := k.Daily(ctx); err != nil || h.asked.Load() != 1 {
		t.Fatalf("measured again the same day: %d, %v", h.asked.Load(), err)
	}
	now = now.AddDate(0, 0, 7)
	h.res = data(env, 50<<30)
	if err := k.Daily(ctx); err != nil || h.asked.Load() != 2 {
		t.Fatalf("daily round = %d, %v", h.asked.Load(), err)
	}
	before, err := diskuse.ReadBefore(ctx, pool, server, now)
	if err != nil {
		t.Fatal(err)
	}
	g := before.Of("volume:ss-vol-a-web", 50<<30)
	if g.Week == nil || *g.Week != 40<<30 || g.Day != nil || g.Month != nil {
		t.Fatalf("grew = %+v", g)
	}

	// A measure with a volume missing is shown, and is no day of history.
	now = now.AddDate(0, 0, 1)
	h.res = proto.JobResult{OK: true, Disk: &proto.DiskReport{Partial: "One volume could not be measured."}}
	done, _ := k.Start(server)
	<-done
	var days int
	if err := pool.QueryRow(ctx, `select count(distinct day) from disk_days`).Scan(&days); err != nil || days != 2 {
		t.Fatalf("days kept = %d, %v", days, err)
	}

	// One that fails keeps the last figures, says why, and is not tried again at once.
	h.res = data(env, 50<<30)
	done, _ = k.Start(server)
	<-done
	now = now.Add(25 * time.Hour)
	h.res = proto.JobResult{Message: "Docker did not answer."}
	n := h.asked.Load()
	if err := k.Daily(ctx); err != nil {
		t.Fatal(err)
	}
	if err := k.Daily(ctx); err != nil || h.asked.Load() != n+1 {
		t.Fatalf("tried %d times, %v", h.asked.Load()-n, err)
	}
	last, _, err := diskuse.Read(ctx, pool, server)
	if err != nil || last.Error != "Docker did not answer." || last.Report.AppsData != 50<<30 || last.At == nil {
		t.Fatalf("after a failure = %+v, %v", last, err)
	}
}

// A server that is away is not asked.
func TestDailySkipsAway(t *testing.T) {
	pool := dbtest.New(t)
	addServer(t, pool)
	h := &helper{}
	k := &diskuse.Keeper{Pool: pool, Jobs: h, Connected: func(uuid.UUID) bool { return false }}
	if err := k.Daily(t.Context()); err != nil || h.asked.Load() != 0 {
		t.Fatalf("asked %d, %v", h.asked.Load(), err)
	}
}
