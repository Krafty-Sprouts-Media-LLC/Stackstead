// Integration tests for the builder container: a real BuildKit, started the
// way the helper starts it, holds the limits it was given, reads the
// settings file, answers through Docker, and shows when it ran out of memory.
package docker_test

import (
	"context"
	"io"
	"net"
	"testing"
	"time"

	bkclient "github.com/moby/buildkit/client"
	"github.com/moby/moby/client"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func TestBuilder_RealContainerHasLimits(t *testing.T) {
	d, _, run := setup(t)
	ctx := context.Background()
	const mib = int64(1) << 20
	limits := proto.BuildLimits{CPU: 1.5, MemoryBytes: 512 * mib, CacheBytes: 3072 * mib, Slots: 2}

	// The spec the helper uses, under names of this test's own, so a real
	// builder on this machine is left alone.
	spec := agent.BuilderSpec(limits)
	name, vol := "ss-test-builder-"+run, "ss-test-buildkit-"+run
	spec.Volumes[0].Volume = vol
	spec.Labels["stackstead.test"] = run

	raw, err := client.New(client.FromEnv)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = raw.ContainerRemove(ctx, name, client.ContainerRemoveOptions{Force: true, RemoveVolumes: true})
		_, _ = raw.VolumeRemove(ctx, vol, client.VolumeRemoveOptions{Force: true})
		_ = raw.Close()
	})

	// No builder yet is an answer, not an error.
	if st, err := d.BuilderState(ctx, name); err != nil || st.Exists {
		t.Fatalf("before the builder exists: %+v, %v", st, err)
	}

	if err := d.Pull(ctx, agent.BuildkitImage, nil); err != nil {
		t.Fatal(err)
	}
	if err := d.EnsureVolume(ctx, vol, map[string]string{"stackstead.test": run}); err != nil {
		t.Fatal(err)
	}
	id, err := d.StartBuilder(ctx, spec, name)
	if err != nil {
		t.Fatal(err)
	}

	in, err := raw.ContainerInspect(ctx, id, client.ContainerInspectOptions{})
	if err != nil {
		t.Fatal(err)
	}
	hc, cfg := in.Container.HostConfig, in.Container.Config
	if !hc.Privileged {
		t.Error("the builder is not privileged, so BuildKit cannot run build steps")
	}
	if hc.Memory != 512*mib {
		t.Errorf("memory limit %d, want %d", hc.Memory, 512*mib)
	}
	if hc.NanoCPUs != 1_500_000_000 {
		t.Errorf("CPU limit %d, want 1.5 CPUs", hc.NanoCPUs)
	}
	if hc.CPUShares != 256 {
		t.Errorf("CPU shares %d, want 256 (a quarter of an app's weight when the server is busy)", hc.CPUShares)
	}
	// Swap and disk weight depend on what the kernel offers: Docker drops
	// them, with a warning, where it cannot hold them.
	if hc.MemorySwap != hc.Memory && hc.MemorySwap != -1 {
		t.Errorf("memory plus swap %d, want the memory limit %d (no swap for builds)", hc.MemorySwap, hc.Memory)
	}
	if hc.BlkioWeight != 100 && hc.BlkioWeight != 0 {
		t.Errorf("disk weight %d, want 100", hc.BlkioWeight)
	}
	if n := hc.RestartPolicy.Name; n != "" && n != "no" {
		t.Errorf("restart policy %q: the helper restarts the builder, so a restart cannot hide that it ran out of memory", n)
	}
	if cfg.Labels["stackstead.managed"] != "true" || cfg.Labels["stackstead.service"] != agent.BuilderName {
		t.Errorf("labels %v", cfg.Labels)
	}
	if len(hc.Mounts) != 1 || hc.Mounts[0].Source != vol || hc.Mounts[0].Target != "/var/lib/buildkit" {
		t.Errorf("mounts %+v", hc.Mounts)
	}

	st, err := d.BuilderState(ctx, name)
	if err != nil {
		t.Fatal(err)
	}
	if !st.Exists || !st.Running || st.OutOfMemory || st.Spec == "" || st.Spec != spec.Labels[agent.LabelBuilderSpec] {
		t.Fatalf("state %+v, want running with spec %s", st, spec.Labels[agent.LabelBuilderSpec])
	}

	// BuildKit answers through Docker, with no port and no socket outside
	// its container, and it read the clean-up rules from the settings file.
	bk, err := bkclient.New(ctx, "", bkclient.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
		return d.Dial(ctx, name, []string{"buildctl", "dial-stdio"})
	}))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = bk.Close() }()
	var workers []*bkclient.WorkerInfo
	deadline := time.Now().Add(30 * time.Second)
	for {
		wctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		workers, err = bk.ListWorkers(wctx)
		cancel()
		if err == nil && len(workers) > 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("BuildKit did not answer through the builder container: %v (%d workers)", err, len(workers))
		}
		time.Sleep(300 * time.Millisecond)
	}
	gc := workers[0].GCPolicy
	if len(gc) != 2 {
		t.Fatalf("clean-up rules %+v, want two", gc)
	}
	if !gc[0].All || gc[0].KeepDuration != 14*24*time.Hour || gc[0].MaxUsedSpace != 0 {
		t.Errorf("first rule %+v, want everything unused for 14 days", gc[0])
	}
	if !gc[1].All || gc[1].MaxUsedSpace != 3072*mib || gc[1].MinFreeSpace <= 0 {
		t.Errorf("second rule %+v, want a cap of %d bytes and a fifth of the disk kept free", gc[1], 3072*mib)
	}
	if _, err := bk.DiskUsage(ctx); err != nil {
		t.Fatalf("could not measure the build cache: %v", err)
	}

	// Something inside takes more memory than builds may use. The kernel
	// kills it, the builder keeps running, and its state says what happened.
	hog, err := d.Dial(ctx, name, []string{"sh", "-c", "tail /dev/zero"})
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = io.Copy(io.Discard, hog)
	}()
	select {
	case <-done:
	case <-time.After(60 * time.Second):
		t.Fatal("a process that took all the build memory was not stopped within a minute")
	}
	_ = hog.Close()
	deadline = time.Now().Add(10 * time.Second)
	for {
		st, err = d.BuilderState(ctx, name)
		if err != nil {
			t.Fatal(err)
		}
		if st.OutOfMemory {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the builder ran out of memory and its state does not say so: %+v", st)
		}
		time.Sleep(200 * time.Millisecond)
	}
	if !st.Running {
		t.Errorf("the builder stopped when one process ran out of memory: %+v", st)
	}
}
