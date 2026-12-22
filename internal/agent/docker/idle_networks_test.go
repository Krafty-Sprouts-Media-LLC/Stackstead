package docker_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/moby/moby/client"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// #2026: an environment's or a restore's network nothing uses any more goes;
// one that is kept, has a container on it, is new, is a preview's, or isn't
// one of those kinds stays.
func TestRemoveIdleNetworks(t *testing.T) {
	d, netName, run := setup(t)
	ctx := context.Background()
	c, err := client.New(client.FromEnv)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	// Whatever this machine already has is never this test's to remove.
	keep := map[string]bool{}
	all, err := c.NetworkList(ctx, client.NetworkListOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range all.Items {
		keep[n.Name] = true
	}
	mk := func(name string, labels map[string]string) string {
		t.Helper()
		l := map[string]string{"stackstead.test": run}
		for k, v := range labels {
			l[k] = v
		}
		if err := d.EnsureNetwork(ctx, name, l); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _, _ = c.NetworkRemove(context.Background(), name, client.NetworkRemoveOptions{}) })
		return name
	}
	restore := mk("ss-net-restore-"+run, map[string]string{"stackstead.restore": run})
	env := mk("ss-env-"+run, nil)
	kept := mk("ss-env-kept-"+run, nil)
	keep[kept] = true
	// A preview's network, made directly: its walls need root here.
	preview := "ss-env-pv-" + run
	if _, err := c.NetworkCreate(ctx, preview, client.NetworkCreateOptions{Driver: "bridge", Labels: map[string]string{
		"stackstead.managed": "true", proto.LabelPreview: "true", "stackstead.test": run}}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = c.NetworkRemove(context.Background(), preview, client.NetworkRemoveOptions{}) })
	busy := mk("ss-net-restore-busy-"+run, nil)
	t.Cleanup(func() { cleanup(run, busy) })
	s := service("svc-idle-"+run, busybox, busy, run)
	s.Command = []string{"sleep", "300"}
	if _, err := d.Start(ctx, s, "ss-test-idle-"+run); err != nil {
		t.Fatal(err)
	}

	// Just made: nothing goes yet, so a job between making its network and
	// starting its container is never split.
	removed, err := d.RemoveIdleNetworks(ctx, keep, time.Now())
	if err != nil || len(removed) != 0 {
		t.Fatalf("new networks: removed %v, %v", removed, err)
	}
	removed, err = d.RemoveIdleNetworks(ctx, keep, time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(removed)
	if want := []string{env, restore}; !slices.Equal(removed, want) {
		t.Fatalf("removed %v, want %v", removed, want)
	}
	for _, n := range []string{kept, preview, busy, netName} {
		if _, err := c.NetworkInspect(ctx, n, client.NetworkInspectOptions{}); err != nil {
			t.Errorf("%s was removed", n)
		}
	}
	for _, n := range []string{env, restore} {
		if _, err := c.NetworkInspect(ctx, n, client.NetworkInspectOptions{}); err == nil {
			t.Errorf("%s is still there", n)
		}
	}
}
