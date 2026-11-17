// Tests for test copies made by a restore: a copy runs what the live service
// runs, on a network of its own with the live service's address on it, with
// new volumes, no schedule and no published ports; and a server's desired
// state carries the copies.
package deploys_test

import (
	"context"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func TestTestCopySpec(t *testing.T) {
	live := proto.DesiredService{ID: "live-1", Name: "shop-db", Image: "postgres:18", Network: "ss-env-abc", Aliases: []string{"shop-db"},
		Env: map[string]string{"POSTGRES_PASSWORD": "same"}, Volumes: []proto.Mount{{Volume: "ss-vol-abc-data", Path: "/var/lib/postgresql/data"}},
		Ports: []proto.PublishedPort{{Host: 5432, Container: 5432}}, Schedule: "0 * * * *", Replicas: 3}
	restore := uuid.MustParse("01934b2c-0000-7000-8000-000000000001")
	c := deploys.TestCopy(live, "copy-1", "shop-db-restore-abcdef", restore, map[string]string{"ss-vol-abc-data": "ss-vol-abc-data-rabcdef"})
	if c.ID != "copy-1" || c.Name != "shop-db-restore-abcdef" || c.Network != deploys.RestoreNetwork(restore) || c.Network == live.Network {
		t.Fatalf("copy = %+v", c)
	}
	if !slices.Equal(c.Aliases, []string{"shop-db"}) || c.Env["POSTGRES_PASSWORD"] != "same" {
		t.Fatalf("aliases %v env %v", c.Aliases, c.Env)
	}
	if len(c.Volumes) != 1 || c.Volumes[0].Volume != "ss-vol-abc-data-rabcdef" || c.Volumes[0].Path != "/var/lib/postgresql/data" {
		t.Fatalf("volumes = %+v", c.Volumes)
	}
	if c.Schedule != "" || len(c.Ports) != 0 || c.Replicas != 1 || c.Labels["stackstead.restore"] != restore.String() {
		t.Fatalf("copy = %+v", c)
	}
	if live.Volumes[0].Volume != "ss-vol-abc-data" || live.Aliases[0] != "shop-db" {
		t.Fatal("the live spec was changed")
	}
}

func TestDesiredCarriesTestCopies(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	e, h := newEngine(t, f)
	var server uuid.UUID
	if err := f.pool.QueryRow(ctx, `select server_id from environments where id = $1`, f.env).Scan(&server); err != nil {
		t.Fatal(err)
	}
	restore := uuid.Must(uuid.NewV7())
	cp := uuid.Must(uuid.NewV7())
	if _, err := f.pool.Exec(ctx, `insert into services (id, workspace_id, environment_id, kind, name, image, tag, settings, restore_of)
		values ($1, $2, $3, 'app', 'web-restore-abcdef', 'x', 'y', '{}', $4)`, cp, f.ws, f.env, f.web); err != nil {
		t.Fatal(err)
	}
	ds := deploys.TestCopy(proto.DesiredService{ID: f.web.String(), Name: "web", Image: "img:1", Network: "n", Aliases: []string{"web"},
		Volumes: []proto.Mount{{Volume: "ss-vol-x-up", Path: "/up"}}}, cp.String(), "web-restore-abcdef", restore, map[string]string{"ss-vol-x-up": "ss-vol-x-up-rabcdef"})
	if err := deploys.SaveRunning(ctx, f.pool, f.box, f.ws, cp, ds); err != nil {
		t.Fatal(err)
	}
	if err := e.PushDesired(ctx, server, nil); err != nil {
		t.Fatal(err)
	}
	d := h.lastDesired()
	found := false
	for _, s := range d.Services {
		if s.ID == cp.String() {
			found = true
		}
	}
	nets := map[string]bool{}
	for _, n := range d.Networks {
		nets[n.Name] = true
	}
	vols := map[string]bool{}
	for _, v := range d.Volumes {
		vols[v.Name] = true
	}
	if !found || !nets[deploys.RestoreNetwork(restore)] || !vols["ss-vol-x-up-rabcdef"] {
		t.Fatalf("desired = services %d, networks %v, volumes %v", len(d.Services), nets, vols)
	}
}
