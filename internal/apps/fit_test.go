// Tests for which servers an app fits on (Add an app, plan Task 3).
package apps

import (
	"context"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

const mb = int64(1 << 20)

func TestFits(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.New(t)
	ws, _ := tenancy.NewStore(pool).CreateWorkspace(ctx, pool, "W")
	server := func(name string, cpus int, memMB int64, limitsMB ...int64) uuid.UUID {
		id := uuid.New()
		if _, err := pool.Exec(ctx, `insert into servers (id, workspace_id, name, cpu_count, mem_total_bytes, last_seen_at) values ($1, $2, $3, $4, $5, now())`,
			id, ws.ID, name, cpus, memMB*mb); err != nil {
			t.Fatal(err)
		}
		proj, env := uuid.New(), uuid.New()
		_, _ = pool.Exec(ctx, `insert into projects (id, workspace_id, name) values ($1, $2, $3)`, proj, ws.ID, "p-"+name)
		_, _ = pool.Exec(ctx, `insert into environments (id, workspace_id, project_id, name, server_id) values ($1, $2, $3, 'production', $4)`, env, ws.ID, proj, id)
		for i, l := range limitsMB {
			settings := `{}`
			if l > 0 {
				settings = `{"memoryBytes": ` + itoa(l*mb) + `}`
			}
			if _, err := pool.Exec(ctx, `insert into services (id, workspace_id, environment_id, kind, name, image, settings, live_settings, status)
				values ($1, $2, $3, 'app', $4, 'x', '{}', $5, 'running')`, uuid.New(), ws.ID, env, "s"+itoa(int64(i)), settings); err != nil {
				t.Fatal(err)
			}
		}
		return id
	}
	telema := Proposal{Name: "Telema", Parts: []Part{{Name: "web", MemoryMB: 512}, {Name: "worker", MemoryMB: 512}, {Name: "api", MemoryMB: 512},
		{Name: "redis", MemoryMB: 128}, {Name: "db", MemoryMB: 256}, {Name: "proxy", Kind: KindLeftOut, MemoryMB: 64}}}

	// No server at all.
	if fs, err := Fits(ctx, pool, ws.ID, telema); err != nil || len(fs) != 0 {
		t.Fatalf("fits with no server = %+v, %v", fs, err)
	}
	// 1 GB is all margin (#1619): no part can reach its ceiling there.
	test := server("test-01", 1, 1024, 200)
	fs, _ := Fits(ctx, pool, ws.ID, telema)
	if len(fs) != 1 || fs[0].Fits || fs[0].Why != "Does not fit: web may use up to 0.5 GB, more than test-01 can give." || fs[0].ID != test {
		t.Fatalf("only test-01 = %+v", fs)
	}
	// 16 GB with an 11.25 GB part and one with no limit, both just added: the
	// server's measure does not include them yet, so their limits count (the
	// one with none, 1 GB) until it does (#2050).
	apps := server("apps-01", 8, 16*1024, 11*1024+512-256, 0)
	fs, _ = Fits(ctx, pool, ws.ID, telema)
	used := 11*1024 + 512 - 256 + 1024
	if len(fs) != 2 || fs[0].ID != apps || !fs[0].Fits || fs[0].Tight || fs[0].UsedMB != used || fs[0].MarginMB != 1638 ||
		fs[0].FreeMB != int((16<<30-16<<30/10-int64(used)<<20)>>20) || fs[0].Spec != "8 vCPU, 16 GB" || fs[0].NeedMB != 1920 || fs[0].CeilingMB != 1920 || fs[1].Fits {
		t.Fatalf("fits = %+v", fs)
	}
	if fs[0].Why != "Fits." {
		t.Fatalf("why = %q", fs[0].Why)
	}
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

// A server where builds are turned off says so, so Add an app can warn before
// Deploy that an app built from its repository cannot go there (#1014).
func TestFitsSaysWhenBuildsAreOff(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.New(t)
	ws, _ := tenancy.NewStore(pool).CreateWorkspace(ctx, pool, "W")
	for name, limits := range map[string]string{"quiet": `{"off": true}`, "busy": `{"slots": 2}`} {
		if _, err := pool.Exec(ctx, `insert into servers (id, workspace_id, name, cpu_count, mem_total_bytes, build_limits, last_seen_at)
			values ($1, $2, $3, 2, $4, $5::jsonb, now())`, uuid.New(), ws.ID, name, 4096*mb, limits); err != nil {
			t.Fatal(err)
		}
	}
	fs, err := Fits(ctx, pool, ws.ID, Proposal{Name: "A", Parts: []Part{{MemoryMB: 256}}})
	if err != nil || len(fs) != 2 {
		t.Fatalf("fits = %+v, %v", fs, err)
	}
	for _, f := range fs {
		if f.BuildsOff != (f.Name == "quiet") {
			t.Fatalf("%s: BuildsOff = %v", f.Name, f.BuildsOff)
		}
	}
}

// #2505: the control server's own machine takes an app only once an instance
// admin allowed it, and says so before anything is made.
func TestFitsSaysWhenAppsAreOff(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.New(t)
	ws, _ := tenancy.NewStore(pool).CreateWorkspace(ctx, pool, "W")
	id := uuid.New()
	if _, err := pool.Exec(ctx, `insert into servers (id, workspace_id, name, cpu_count, mem_total_bytes, last_seen_at, control_machine)
		values ($1, $2, 'main-01', 2, $3, now(), true)`, id, ws.ID, 4096*mb); err != nil {
		t.Fatal(err)
	}
	for _, allowed := range []bool{false, true} {
		if _, err := pool.Exec(ctx, `update servers set control_apps = $2 where id = $1`, id, allowed); err != nil {
			t.Fatal(err)
		}
		fs, err := Fits(ctx, pool, ws.ID, Proposal{Name: "A", Parts: []Part{{MemoryMB: 256}}})
		if err != nil || len(fs) != 1 || fs[0].Fits != allowed || fs[0].AppsOff == allowed || !allowed && !strings.Contains(fs[0].Why, "main-01's Settings") {
			t.Fatalf("allowed %v: %+v, %v", allowed, fs, err)
		}
	}
}

// #1005: each server says what follows the part's name in its address, so
// Add an app shows the real address; and the names already taken.
func TestFitsSayTheAddress(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.New(t)
	ws, _ := tenancy.NewStore(pool).CreateWorkspace(ctx, pool, "W")
	id, proj, env := uuid.New(), uuid.New(), uuid.New()
	if _, err := pool.Exec(ctx, `insert into servers (id, workspace_id, name, cpu_count, mem_total_bytes, public_ip) values ($1, $2, 'apps-01', 2, $3, '203.0.113.7')`, id, ws.ID, int64(4096)*mb); err != nil {
		t.Fatal(err)
	}
	_, _ = pool.Exec(ctx, `insert into projects (id, workspace_id, name) values ($1, $2, 'p')`, proj, ws.ID)
	_, _ = pool.Exec(ctx, `insert into environments (id, workspace_id, project_id, name, server_id) values ($1, $2, $3, 'production', $4)`, env, ws.ID, proj, id)
	// web has a port, so it has an address and its name is taken; worker
	// has none and takes no name (owner's review of #1370).
	if _, err := pool.Exec(ctx, `insert into services (id, workspace_id, environment_id, kind, name, image, settings, status) values ($1, $2, $3, 'app', 'web', 'x', '{"port":80}', 'running')`, uuid.New(), ws.ID, env); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `insert into services (id, workspace_id, environment_id, kind, name, image, settings, status) values ($1, $2, $3, 'app', 'worker', 'x', '{}', 'running')`, uuid.New(), ws.ID, env); err != nil {
		t.Fatal(err)
	}
	p := Proposal{Name: "Happy", Parts: []Part{{MemoryMB: 256}}}
	fs, err := Fits(ctx, pool, ws.ID, p)
	if err != nil || len(fs) != 1 || fs[0].AddressDomain != "203-0-113-7.sslip.io" {
		t.Fatalf("fits %+v, %v", fs, err)
	}
	if _, err := pool.Exec(ctx, `update workspaces set app_domain = 'apps.example.com' where id = $1`, ws.ID); err != nil {
		t.Fatal(err)
	}
	if fs, _ := Fits(ctx, pool, ws.ID, p); fs[0].AddressDomain != "apps.example.com" {
		t.Fatalf("with an app domain: %q", fs[0].AddressDomain)
	}
	if taken, err := TakenNames(ctx, pool, ws.ID); err != nil || len(taken) != 1 || taken[0] != "web" {
		t.Fatalf("taken %v, %v", taken, err)
	}
}

// #1617: a server that is not reporting comes last and says so, however much
// room it has; it is never the one that fits first.
func TestFitsRanksOfflineServersLast(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.New(t)
	ws, _ := tenancy.NewStore(pool).CreateWorkspace(ctx, pool, "W")
	add := func(name string, memMB int64, seen string) {
		if _, err := pool.Exec(ctx, `insert into servers (id, workspace_id, name, cpu_count, mem_total_bytes, last_seen_at)
			values ($1, $2, $3, 2, $4, `+seen+`)`, uuid.New(), ws.ID, name, memMB*mb); err != nil {
			t.Fatal(err)
		}
	}
	add("test001", 16*1024, "now() - interval '2 hours'")
	add("never", 32*1024, "null")
	add("serverla", 1228, "now()")
	p := Proposal{Name: "StacksteadPress", Parts: []Part{{MemoryMB: 4915}}}
	fs, err := Fits(ctx, pool, ws.ID, p)
	if err != nil || len(fs) != 3 {
		t.Fatalf("fits = %+v, %v", fs, err)
	}
	if fs[0].Name != "serverla" || !fs[0].Online || fs[0].Fits {
		t.Fatalf("first = %+v, want the online server that does not fit", fs[0])
	}
	for _, f := range fs[1:] {
		if f.Online || !f.Fits || !strings.HasPrefix(f.Why, "Offline") {
			t.Fatalf("%s = %+v, want offline and said so", f.Name, f)
		}
	}
}

// #1955: an image built for some processors only does not fit a server of
// another, and says why, so the server shown on Add an app can be chosen.
func TestFitsLeavesOutServersTheImageIsNotBuiltFor(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.New(t)
	ws, _ := tenancy.NewStore(pool).CreateWorkspace(ctx, pool, "W")
	for name, arch := range map[string]string{"intel": "amd64", "graviton": "arm64", "unknown": ""} {
		if _, err := pool.Exec(ctx, `insert into servers (id, workspace_id, name, cpu_count, mem_total_bytes, arch, last_seen_at)
			values ($1, $2, $3, 2, $4, nullif($5, ''), now())`, uuid.New(), ws.ID, name, 4096*mb, arch); err != nil {
			t.Fatal(err)
		}
	}
	p := Proposal{Name: "A", Parts: []Part{{MemoryMB: 256}}, platforms: []string{"linux/arm64"}}
	fs, err := Fits(ctx, pool, ws.ID, p)
	if err != nil || len(fs) != 3 {
		t.Fatalf("fits = %+v, %v", fs, err)
	}
	for _, f := range fs {
		switch f.Name {
		case "intel":
			if f.Fits || !strings.Contains(f.Why, "built for arm64 only") {
				t.Errorf("intel: %+v, want not fitting: built for arm64 only", f)
			}
		default: // arm64, and a server not yet known, which create reads for any platform
			if !f.Fits {
				t.Errorf("%s: %+v, want it to fit", f.Name, f)
			}
		}
	}
}
