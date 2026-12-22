package databases_test

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent/docker"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// realJobs hands the control server's jobs to a real helper.
type realJobs struct{ r *agent.Reconciler }

func (j realJobs) RunJob(ctx context.Context, _ uuid.UUID, job proto.Job, logs func(proto.JobLog)) (proto.JobResult, error) {
	return j.r.RunJobWith(ctx, job, nil), nil
}

// TestClickHouseFirstDeployReal is #2086 on the real image, as Countlytics'
// first deploy: a new ClickHouse, and jobs and web linked to it sharing the
// database countlytics. Each part's variables are read as the deploy's plan
// reads them, its user is made as the deploy makes it (MakeForApp, through a
// real helper), and it then signs in from its network over HTTP with exactly
// those variables. It needs Docker and the image, so it runs only when asked:
//
//	STACKSTEAD_CLICKHOUSE_IMAGE=clickhouse/clickhouse-server:26.8 go test ./internal/databases -run TestClickHouseFirstDeployReal -v
func TestClickHouseFirstDeployReal(t *testing.T) {
	image := os.Getenv("STACKSTEAD_CLICKHOUSE_IMAGE")
	if image == "" {
		t.Skip("set STACKSTEAD_CLICKHOUSE_IMAGE to run against the real image")
	}
	ctx := context.Background()
	d, err := docker.New()
	if err != nil || d.Ping(ctx) != nil {
		t.Skip("Docker is not available")
	}
	f := setup(t)
	ch := f.db(t, "clickhouse", "clickhouse", "26.8", nil)
	jobs := f.must(t, admin, "service.create", map[string]any{"environmentId": f.env, "name": "jobs", "image": "nginx", "tag": "1"})["id"].(uuid.UUID)
	f.must(t, admin, "database.link", map[string]any{"databaseId": ch, "serviceIds": []uuid.UUID{f.web}})
	f.must(t, admin, "database.link", map[string]any{"databaseId": ch, "serviceIds": []uuid.UUID{jobs}})
	if err := databases.ShareNamed(ctx, f.pool, ch, map[uuid.UUID]string{f.web: "countlytics", jobs: "countlytics"}); err != nil {
		t.Fatal(err)
	}

	// The ClickHouse, with its own variables placed as a deploy places them.
	s, err := services.Get(ctx, f.pool, admin, f.ws, ch)
	if err != nil {
		t.Fatal(err)
	}
	res, err := variables.Resolve(ctx, f.pool, f.box, f.ws, ch, nil, variables.Next)
	if err != nil {
		t.Fatal(err)
	}
	stamp := strings.ReplaceAll(time.Now().Format("150405.000"), ".", "")
	net := "ss-chd-net-" + stamp
	if err := d.EnsureNetwork(ctx, net, nil); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.RemoveNetwork(context.Background(), net) })
	part := proto.DesiredService{ID: ch.String(), Name: "ss-chd-" + stamp, Image: image, Network: net, Aliases: []string{"clickhouse"},
		MemoryBytes: s.Settings.MemoryBytes, Env: res.Env}
	for _, fl := range res.Files {
		part.Files = append(part.Files, proto.File{Path: fl.Path, Content: fl.Content, Mode: 0o444})
	}
	id, err := d.Start(ctx, part, part.Name)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.RemoveWithVolumes(context.Background(), id) })
	if err := d.Health(ctx, id, proto.HealthCheck{Kind: "exec", Command: s.Settings.Health.Command, Timeout: 5 * time.Second}, 4*time.Minute); err != nil {
		t.Fatal(err)
	}
	r, err := agent.NewReconciler(d, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	u := &databases.Users{Pool: f.pool, Box: f.box, Reg: f.reg, Jobs: realJobs{r}}

	signIn := func(env map[string]variables.Automatic, q string) (string, int) {
		probe := proto.DesiredService{ID: "it", Name: "ss-chd-app", Network: net, MemoryBytes: 256 << 20}
		out, code, err := d.Exec(ctx, image, probe, []string{"wget", "-qO-",
			"--header=X-ClickHouse-User: " + env["CLICKHOUSE_USER"].Value, "--header=X-ClickHouse-Key: " + env["CLICKHOUSE_PASSWORD"].Value,
			"--header=X-ClickHouse-Database: " + env["CLICKHOUSE_DATABASE"].Value, "--post-data=" + q, env["CLICKHOUSE_URL"].Value}, time.Minute)
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(out), code
	}
	// jobs first, which makes the tables, then web, which reads them.
	for _, p := range []struct {
		app     uuid.UUID
		queries [][2]string
	}{
		{jobs, [][2]string{{"SELECT currentDatabase()", "countlytics"}, {"CREATE TABLE visits (n UInt8) ENGINE = MergeTree ORDER BY n", ""}, {"INSERT INTO visits VALUES (1), (2)", ""}}},
		{f.web, [][2]string{{"SELECT currentDatabase()", "countlytics"}, {"SELECT count() FROM visits", "2"}}},
	} {
		app, _ := services.Get(ctx, f.pool, admin, f.ws, p.app)
		env, err := databases.Automatic(f.box)(ctx, f.pool, app)
		if err != nil {
			t.Fatal(err)
		}
		if out, code := signIn(env, "SELECT 1"); code == 0 {
			t.Fatalf("%s signed in before its user was made: %s", app.Name, out)
		}
		if _, err := u.MakeForApp(ctx, f.ws, p.app, ch, f.web, jobs); err != nil {
			t.Fatalf("%s: %v", app.Name, err)
		}
		for _, q := range p.queries {
			if out, code := signIn(env, q[0]); code != 0 || out != q[1] {
				t.Fatalf("%s as %s: %q = %q (%d), want %q", app.Name, env["CLICKHOUSE_USER"].Value, q[0], out, code, q[1])
			}
		}
	}
}
