// A command run inside a container ends when its caller gives up (#1957): a
// cancelled backup or query leaves no pg_dump or psql behind, holding locks.
package docker_test

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/client"
)

func TestExecInStopsTheCommandWhenCancelled(t *testing.T) {
	d, _, run := setup(t)
	ctx := context.Background()
	c, err := client.New(client.FromEnv)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	res, err := c.ContainerCreate(ctx, client.ContainerCreateOptions{
		Name:   "ss-test-execin-" + run,
		Config: &container.Config{Image: busybox, Cmd: []string{"sleep", "300"}, Labels: map[string]string{"stackstead.test": run}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.ContainerStart(ctx, res.ID, client.ContainerStartOptions{}); err != nil {
		t.Fatal(err)
	}
	cctx, cancel := context.WithTimeout(ctx, 700*time.Millisecond)
	defer cancel()
	if _, err := d.ExecIn(cctx, res.ID, []string{"sleep", "600"}, nil, &bytes.Buffer{}); err == nil {
		t.Fatal("ExecIn ended without an error although its context ended")
	}
	deadline := time.Now().Add(20 * time.Second)
	for {
		var ps bytes.Buffer
		if _, err := d.ExecIn(ctx, res.ID, []string{"ps"}, nil, &ps); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(ps.String(), "sleep 600") {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("the cancelled command still runs:\n%s", ps.String())
		}
		time.Sleep(500 * time.Millisecond)
	}
}
