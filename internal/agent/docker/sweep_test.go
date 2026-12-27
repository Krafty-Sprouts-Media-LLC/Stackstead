// #2491: one-off containers left behind by a helper that stopped are removed.
package docker_test

import (
	"context"
	"testing"
	"time"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/client"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent/docker"
)

func TestSweepOneOffs(t *testing.T) {
	d, _, run := setup(t)
	ctx := context.Background()
	c, err := client.New(client.FromEnv)
	if err != nil {
		t.Fatal(err)
	}
	volume := "ss-test-sweep-" + run
	if err := d.EnsureVolume(ctx, volume, map[string]string{"stackstead.test": run}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = c.VolumeRemove(context.Background(), volume, client.VolumeRemoveOptions{Force: true}) })
	// made as Exec makes them, and left as a helper that stopped leaves them.
	leave := func(start bool, cmd []string, labels map[string]string) string {
		t.Helper()
		l := map[string]string{"stackstead.test": run, docker.LabelManaged: "true"}
		for k, v := range labels {
			l[k] = v
		}
		r, err := c.ContainerCreate(ctx, client.ContainerCreateOptions{
			Config:     &container.Config{Image: busybox, Cmd: cmd, Labels: l},
			HostConfig: &container.HostConfig{Binds: []string{volume + ":/data"}},
		})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			_, _ = c.ContainerRemove(context.Background(), r.ID, client.ContainerRemoveOptions{Force: true})
		})
		if start {
			if _, err := c.ContainerStart(ctx, r.ID, client.ContainerStartOptions{}); err != nil {
				t.Fatal(err)
			}
		}
		return r.ID
	}
	oneOff := map[string]string{docker.LabelOneOff: "true"}
	ended := leave(true, []string{"true"}, oneOff)
	running := leave(true, []string{"sleep", "300"}, oneOff)
	neverRan := leave(false, []string{"true"}, oneOff)
	sftp := leave(true, []string{"true"}, map[string]string{docker.LabelOneOff: "true", docker.LabelSFTP: "a1"})
	copyOf := leave(true, []string{"true"}, nil)
	there := func(id string) bool {
		_, err := c.ContainerInspect(ctx, id, client.ContainerInspectOptions{})
		return err == nil
	}
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(100 * time.Millisecond) {
		if in, err := c.ContainerInspect(ctx, ended, client.ContainerInspectOptions{}); err == nil && !in.Container.State.Running && in.Container.State.FinishedAt > "2000" {
			break
		}
	}

	// Just ended: whoever ran it may still be reading what it said.
	if _, err := d.SweepOneOffs(ctx, time.Now()); err != nil {
		t.Fatal(err)
	}
	if !there(ended) {
		t.Fatal("removed one that ended a moment ago")
	}
	if _, err := d.SweepOneOffs(ctx, time.Now().Add(docker.SweptAfter+time.Minute)); err != nil {
		t.Fatal(err)
	}
	if there(ended) {
		t.Error("one that ended long ago is still there, and still holds its volume")
	}
	if !there(running) || !there(sftp) || !there(copyOf) || !there(neverRan) {
		t.Errorf("removed what it must keep: running %v, sftp %v, a part's copy %v, just made %v", there(running), there(sftp), there(copyOf), there(neverRan))
	}
	if _, err := d.SweepOneOffs(ctx, time.Now().Add(2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if there(neverRan) {
		t.Error("one that never started is still there after two hours")
	}
	if _, err := c.VolumeInspect(ctx, volume, client.VolumeInspectOptions{}); err != nil {
		t.Errorf("the named volume went with them: %v", err)
	}
}
