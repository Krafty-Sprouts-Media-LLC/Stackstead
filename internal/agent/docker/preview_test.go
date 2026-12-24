// A preview's walls against real Docker and iptables (#1306, decision 0019
// "Previews can't reach the server").
package docker_test

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/network"
	"github.com/moby/moby/client"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent/docker"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// previewNet makes a walled preview network, removed with its rules when
// the test ends. It needs root and Docker's DOCKER-USER chain.
func previewNet(t *testing.T, d *docker.Driver, run string) string {
	t.Helper()
	if os.Geteuid() != 0 {
		t.Skip("preview walls need root")
	}
	if _, err := exec.LookPath("iptables-restore"); err != nil {
		t.Skip("no iptables")
	}
	if _, err := agent.ExecCommand(context.Background(), "iptables", "-w", "-S", "DOCKER-USER"); err != nil {
		t.Skip("no DOCKER-USER chain")
	}
	w := &agent.Walls{Run: agent.ExecCommand, Restore: agent.IptablesRestore}
	d.Walls = w
	name := "ss-pv-test-" + run
	t.Cleanup(func() {
		c, err := client.New(client.FromEnv)
		if err == nil {
			_, _ = c.NetworkRemove(context.Background(), name, client.NetworkRemoveOptions{})
			_ = c.Close()
		}
		w.Remove(context.Background(), proto.PreviewBridge(name))
	})
	if err := d.EnsureNetwork(context.Background(), name, map[string]string{"stackstead.test": run, proto.LabelPreview: "true"}); err != nil {
		t.Fatal(err)
	}
	return name
}

func inspectNet(t *testing.T, name string) client.NetworkInspectResult {
	t.Helper()
	c, err := client.New(client.FromEnv)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	in, err := c.NetworkInspect(context.Background(), name, client.NetworkInspectOptions{})
	if err != nil {
		t.Fatal(err)
	}
	return in
}

func TestPreviewNetwork_IPv4OnlyAndWalled(t *testing.T) {
	d, _, run := setup(t)
	name := previewNet(t, d, run)
	n := inspectNet(t, name).Network
	bridge := proto.PreviewBridge(name)
	if n.EnableIPv6 || n.Options["com.docker.network.bridge.name"] != bridge {
		t.Fatalf("network: ipv6=%v options=%v", n.EnableIPv6, n.Options)
	}
	for _, c := range n.IPAM.Config {
		if c.Subnet.Addr().Is6() {
			t.Fatalf("IPv6 subnet %v", c.Subnet)
		}
	}
	id := strings.TrimPrefix(bridge, "ss-pv-")
	for _, chain := range []string{"SS-PV-" + id, "SS-PVI-" + id} {
		if _, err := agent.ExecCommand(context.Background(), "iptables", "-w", "-S", chain); err != nil {
			t.Fatalf("chain %s: %v", chain, err)
		}
	}
	// Checking again leaves it as it is.
	if err := d.EnsureNetwork(context.Background(), name, map[string]string{"stackstead.test": run, proto.LabelPreview: "true"}); err != nil {
		t.Fatal(err)
	}
}

func TestPreviewContainers_PinnedResolvers(t *testing.T) {
	d, _, run := setup(t)
	name := previewNet(t, d, run)
	s := service("svc-pv-"+run, busybox, name, run)
	s.Preview = true
	s.Command = []string{"sleep", "300"}
	s.MemoryBytes = 4 << 30 // above the cap: lowered
	id, err := d.Start(context.Background(), s, "ss-test-pv-"+run)
	if err != nil {
		t.Fatal(err)
	}
	c, err := client.New(client.FromEnv)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	in, err := c.ContainerInspect(context.Background(), id, client.ContainerInspectOptions{})
	if err != nil {
		t.Fatal(err)
	}
	hc := in.Container.HostConfig
	var dns []string
	for _, a := range hc.DNS {
		dns = append(dns, a.String())
	}
	if !slices.Equal(dns, proto.PreviewResolvers) {
		t.Errorf("DNS = %v, want %v", dns, proto.PreviewResolvers)
	}
	if hc.PidsLimit == nil || *hc.PidsLimit != proto.PreviewPids {
		t.Errorf("PidsLimit = %v", hc.PidsLimit)
	}
	if hc.Memory != proto.PreviewMemoryBytes || hc.NanoCPUs != int64(proto.PreviewCPU*1e9) {
		t.Errorf("memory %d, cpu %d", hc.Memory, hc.NanoCPUs)
	}
	if in.Container.Config.Labels[proto.LabelPreview] != "true" {
		t.Errorf("labels %v", in.Container.Config.Labels)
	}
	// Docker never starts it by itself (a reboot, before the walls are back).
	if hc.RestartPolicy.Name != container.RestartPolicyDisabled {
		t.Errorf("restart policy %q", hc.RestartPolicy.Name)
	}
	// Restarted only behind its walls.
	d.Walls = nil
	if err := d.Restart(context.Background(), id, time.Second); !errors.Is(err, docker.ErrPreviewUnwalled) {
		t.Errorf("restart without walls = %v", err)
	}
}

// What the walls are for: from a preview, the server itself and other
// apps' private addresses can't be reached; the open internet is not
// tested here (the machine may have none).
func TestPreviewWalls_BlockServerAndOtherApps(t *testing.T) {
	d, netName, run := setup(t)
	name := previewNet(t, d, run)
	ctx := context.Background()

	// Another app, on an ordinary network.
	app := service("svc-app-"+run, whoami, netName, run)
	appID, err := d.Start(ctx, app, "ss-test-app-"+run)
	if err != nil {
		t.Fatal(err)
	}
	c, err := client.New(client.FromEnv)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	ai, err := c.ContainerInspect(ctx, appID, client.ContainerInspectOptions{})
	if err != nil {
		t.Fatal(err)
	}
	appIP := ai.Container.NetworkSettings.Networks[netName].IPAddress.String()

	// Something listening on the server, on every address.
	l, err := net.Listen("tcp4", "0.0.0.0:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			_, _ = conn.Write([]byte("HTTP/1.0 200 OK\r\n\r\nhost\n"))
			_ = conn.Close()
		}
	}()
	port := l.Addr().(*net.TCPAddr).Port
	var gw string
	for _, cfg := range inspectNet(t, name).Network.IPAM.Config {
		if cfg.Gateway.Is4() {
			gw = cfg.Gateway.String()
		}
	}
	if gw == "" {
		t.Fatal("no gateway")
	}

	// The same reach from an ordinary network works, so a failure below is
	// the walls and not the test.
	probe := service("svc-probe-"+run, busybox, netName, run)
	out, code, err := d.Exec(ctx, busybox, probe, []string{"wget", "-q", "-T", "3", "-O", "-", "http://" + appIP + "/"}, 20*time.Second)
	if err != nil || code != 0 {
		t.Fatalf("control reach to the app failed: %d %v %s", code, err, out)
	}

	pv := service("svc-pv-"+run, busybox, name, run)
	pv.Preview = true
	for _, target := range []string{
		"http://" + appIP + "/",                // another app's private address
		fmt.Sprintf("http://%s:%d/", gw, port), // the server, through the gateway
		"http://169.254.169.254/",              // cloud metadata
	} {
		out, code, err := d.Exec(ctx, busybox, pv, []string{"wget", "-q", "-T", "3", "-O", "-", target}, 20*time.Second)
		if err != nil {
			t.Fatal(err)
		}
		if code == 0 {
			t.Errorf("preview reached %s: %q", target, out)
		}
	}
}

func TestPreview_RefusedWithoutWalls(t *testing.T) {
	d, netName, run := setup(t)
	ctx := context.Background()
	// No walls: the preview network isn't made usable, nothing starts.
	name := "ss-pv-test-" + run
	t.Cleanup(func() {
		c, err := client.New(client.FromEnv)
		if err == nil {
			_, _ = c.NetworkRemove(context.Background(), name, client.NetworkRemoveOptions{})
			_ = c.Close()
		}
	})
	err := d.EnsureNetwork(ctx, name, map[string]string{"stackstead.test": run, proto.LabelPreview: "true"})
	if !errors.Is(err, docker.ErrPreviewUnwalled) {
		t.Fatalf("EnsureNetwork without walls = %v", err)
	}
	s := service("svc-pv-"+run, busybox, name, run)
	s.Command = []string{"sleep", "300"}
	if _, err := d.Start(ctx, s, "ss-test-pv-"+run); !errors.Is(err, docker.ErrPreviewUnwalled) {
		t.Fatalf("Start on an unwalled preview network = %v", err)
	}
	// Marked a preview but on an ordinary network: the network has no walls.
	s = service("svc-pv2-"+run, busybox, netName, run)
	s.Preview = true
	if _, err := d.Start(ctx, s, "ss-test-pv2-"+run); err == nil {
		t.Fatal("a preview started on an ordinary network")
	}
	s.Network = "host"
	if _, err := d.Start(ctx, s, "ss-test-pv3-"+run); !errors.Is(err, docker.ErrPreviewUnwalled) {
		t.Fatalf("a preview on the host network = %v", err)
	}
	if list, _ := d.List(ctx, "svc-pv-"+run); len(list) != 0 {
		t.Fatalf("containers made: %+v", list)
	}
}

func TestPreview_RefusesPorts(t *testing.T) {
	d, _, run := setup(t)
	name := previewNet(t, d, run)
	s := service("svc-pv-"+run, busybox, name, run)
	s.Preview = true
	s.Ports = []proto.PublishedPort{{Container: 80, Host: 18080}}
	if _, err := d.Start(context.Background(), s, "ss-test-pv-"+run); err == nil {
		t.Fatal("a preview published a port")
	}
}

// A deleted preview's network (with its rules) and volumes go; what is
// kept, what isn't a preview's, and a network a container is still on
// stay.
func TestRemovePreviews(t *testing.T) {
	d, netName, run := setup(t)
	ctx := context.Background()
	gone := previewNet(t, d, run)
	c, err := client.New(client.FromEnv)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	vol := func(name string, preview bool) {
		labels := map[string]string{"stackstead.test": run}
		if preview {
			labels[proto.LabelPreview] = "true"
		}
		if err := d.EnsureVolume(ctx, name, labels); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _, _ = c.VolumeRemove(context.Background(), name, client.VolumeRemoveOptions{Force: true}) })
	}
	vol("ss-test-pvvol-"+run, true)
	vol("ss-test-pvkeep-"+run, true)
	vol("ss-test-vol-"+run, false)
	// A live preview's volume this state doesn't list (its database is
	// stopped): kept by its environment.
	if err := d.EnsureVolume(ctx, "ss-test-pvstopped-"+run, map[string]string{"stackstead.test": run, proto.LabelPreview: "true", proto.LabelEnvironment: "env-" + run}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = c.VolumeRemove(context.Background(), "ss-test-pvstopped-"+run, client.VolumeRemoveOptions{Force: true})
	})

	// A second preview network, still with a container on it.
	busy := "ss-pv-busy-" + run
	if err := d.EnsureNetwork(ctx, busy, map[string]string{"stackstead.test": run, proto.LabelPreview: "true"}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanup(run, busy) // its container first, then it
		d.Walls.Remove(context.Background(), proto.PreviewBridge(busy))
	})
	s := service("svc-busy-"+run, busybox, busy, run)
	s.Preview = true
	s.Command = []string{"sleep", "300"}
	if _, err := d.Start(ctx, s, "ss-test-busy-"+run); err != nil {
		t.Fatal(err)
	}

	if err := d.RemovePreviews(ctx, map[string]bool{netName: true}, map[string]bool{"ss-test-pvkeep-" + run: true}, map[string]bool{"env-" + run: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.NetworkInspect(ctx, gone, client.NetworkInspectOptions{}); err == nil {
		t.Fatal("the deleted preview's network is still there")
	}
	id := strings.TrimPrefix(proto.PreviewBridge(gone), "ss-pv-")
	if _, err := agent.ExecCommand(ctx, "iptables", "-w", "-S", "SS-PV-"+id); err == nil {
		t.Fatal("the deleted preview's firewall rules are still there")
	}
	if _, err := c.NetworkInspect(ctx, busy, client.NetworkInspectOptions{}); err != nil {
		t.Fatal("a preview network with a container on it was removed")
	}
	if _, err := c.NetworkInspect(ctx, netName, client.NetworkInspectOptions{}); err != nil {
		t.Fatal("an ordinary network was removed")
	}
	if _, err := c.VolumeInspect(ctx, "ss-test-pvvol-"+run, client.VolumeInspectOptions{}); err == nil {
		t.Fatal("the deleted preview's volume is still there")
	}
	for _, v := range []string{"ss-test-pvkeep-" + run, "ss-test-vol-" + run, "ss-test-pvstopped-" + run} {
		if _, err := c.VolumeInspect(ctx, v, client.VolumeInspectOptions{}); err != nil {
			t.Fatalf("volume %s was removed", v)
		}
	}
}

// A preview mounts only volumes made for a preview: never another part's
// (an adopted one, #227, or an ordinary copy's).
func TestPreview_MountsOnlyPreviewVolumes(t *testing.T) {
	d, _, run := setup(t)
	name := previewNet(t, d, run)
	ctx := context.Background()
	c, err := client.New(client.FromEnv)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	other := "ss-test-other-" + run
	if _, err := c.VolumeCreate(ctx, client.VolumeCreateOptions{Name: other, Labels: map[string]string{"stackstead.test": run}}); err != nil {
		t.Fatal(err)
	}
	own := "ss-test-own-" + run
	if err := d.EnsureVolume(ctx, own, map[string]string{"stackstead.test": run, proto.LabelPreview: "true"}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for _, v := range []string{other, own} {
			_, _ = c.VolumeRemove(context.Background(), v, client.VolumeRemoveOptions{Force: true})
		}
	})
	s := service("svc-pv-"+run, busybox, name, run)
	s.Preview = true
	s.Command = []string{"sleep", "300"}
	s.Volumes = []proto.Mount{{Volume: other, Path: "/data"}}
	if _, err := d.Start(ctx, s, "ss-test-pv-"+run); err == nil {
		t.Fatal("a preview mounted a volume that is not a preview's")
	}
	s.Volumes = []proto.Mount{{Volume: own, Path: "/data"}}
	if _, err := d.Start(ctx, s, "ss-test-pv2-"+run); err != nil {
		t.Fatal(err)
	}
}

// The preview builder (decision 0019, "Builds", addition 1): its own
// BuildKit container and cache, only on its own walled, IPv4-only
// network, with the pinned resolvers, and never restarted by Docker.
func TestPreviewBuilder_ClosedOffLikeAPreview(t *testing.T) {
	d, _, run := setup(t)
	ctx := context.Background()
	previewNet(t, d, run) // the walls are available here (or the test is skipped)
	b := agent.NewPreviewBuilder(d, t.Logf)
	b.Name, b.Volume, b.Network = "ss-test-pvb-"+run, "ss-test-pvb-"+run, "ss-pv-test-build-"+run
	c, err := client.New(client.FromEnv)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = c.ContainerRemove(context.Background(), b.Name, client.ContainerRemoveOptions{Force: true, RemoveVolumes: true})
		_, _ = c.VolumeRemove(context.Background(), b.Volume, client.VolumeRemoveOptions{Force: true})
		_, _ = c.NetworkRemove(context.Background(), b.Network, client.NetworkRemoveOptions{})
		(&agent.Walls{Run: agent.ExecCommand, Restore: agent.IptablesRestore}).Remove(context.Background(), proto.PreviewBridge(b.Network))
		_ = c.Close()
	})
	b.Set(agent.PreviewLimits(&proto.BuildLimits{CPU: 4, MemoryBytes: 8 << 30, CacheBytes: 40 << 30, Slots: 3}), "test")
	if err := b.Ensure(ctx); err != nil {
		t.Fatal(err)
	}
	in, err := c.ContainerInspect(ctx, b.Name, client.ContainerInspectOptions{})
	if err != nil {
		t.Fatal(err)
	}
	hc := in.Container.HostConfig
	if string(hc.NetworkMode) != b.Network || len(in.Container.NetworkSettings.Networks) != 1 {
		t.Fatalf("network mode %q, networks %v", hc.NetworkMode, in.Container.NetworkSettings.Networks)
	}
	var dns []string
	for _, a := range hc.DNS {
		dns = append(dns, a.String())
	}
	if !slices.Equal(dns, proto.PreviewResolvers) || hc.RestartPolicy.Name != container.RestartPolicyDisabled ||
		hc.Memory != proto.PreviewBuilderMemoryBytes || hc.MemorySwap != hc.Memory || len(hc.PortBindings) != 0 {
		t.Fatalf("dns %v restart %q memory %d swap %d ports %v", dns, hc.RestartPolicy.Name, hc.Memory, hc.MemorySwap, hc.PortBindings)
	}
	id := strings.TrimPrefix(proto.PreviewBridge(b.Network), "ss-pv-")
	for _, chain := range []string{"SS-PV-" + id, "SS-PVI-" + id} {
		if _, err := agent.ExecCommand(ctx, "iptables", "-w", "-S", chain); err != nil {
			t.Fatalf("the builder's network has no %s: %v", chain, err)
		}
	}
	v, err := c.VolumeInspect(ctx, b.Volume, client.VolumeInspectOptions{})
	if err != nil || v.Volume.Labels[proto.LabelPreview] != "true" {
		t.Fatalf("cache volume %+v %v", v.Volume.Labels, err)
	}
	// BuildKit is granted no entitlement: no step gets the host's network.
	for _, f := range agent.BuilderSpec(*agent.PreviewLimits(&proto.BuildLimits{CPU: 1, MemoryBytes: 1 << 30, CacheBytes: 1 << 30})).Files {
		if strings.Contains(string(f.Content), "entitlement") {
			t.Fatalf("the builder's settings grant an entitlement: %s", f.Content)
		}
	}
}

// Without walls the preview builder doesn't start.
func TestPreviewBuilder_RefusedWithoutWalls(t *testing.T) {
	d, _, run := setup(t)
	ctx := context.Background()
	b := agent.NewPreviewBuilder(d, t.Logf)
	b.Name, b.Volume, b.Network = "ss-test-pvb-"+run, "ss-test-pvb-"+run, "ss-pv-test-build-"+run
	c, err := client.New(client.FromEnv)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = c.ContainerRemove(context.Background(), b.Name, client.ContainerRemoveOptions{Force: true, RemoveVolumes: true})
		_, _ = c.VolumeRemove(context.Background(), b.Volume, client.VolumeRemoveOptions{Force: true})
		_, _ = c.NetworkRemove(context.Background(), b.Network, client.NetworkRemoveOptions{})
		_ = c.Close()
	})
	b.Set(agent.PreviewLimits(&proto.BuildLimits{CPU: 1, MemoryBytes: 2 << 30, CacheBytes: 10 << 30, Slots: 1}), "test")
	if err := b.Ensure(ctx); err == nil {
		t.Fatal("the preview builder started without walls")
	}
	if _, err := c.ContainerInspect(ctx, b.Name, client.ContainerInspectOptions{}); err == nil {
		t.Fatal("a preview builder container was made")
	}
}

// Owner's review of #1401, 3: Docker's networks outside the private
// ranges are dropped from a preview too.
func TestPreviewWalls_DockerNetworksOutsidePrivateRanges(t *testing.T) {
	d, _, run := setup(t)
	ctx := context.Background()
	c, err := client.New(client.FromEnv)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	public := "ss-test-public-" + run
	sub := netip.MustParsePrefix("203.0.113.0/24")
	if _, err := c.NetworkCreate(ctx, public, client.NetworkCreateOptions{Driver: "bridge", Labels: map[string]string{"stackstead.test": run},
		IPAM: &network.IPAM{Config: []network.IPAMConfig{{Subnet: sub}}}}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = c.NetworkRemove(context.Background(), public, client.NetworkRemoveOptions{}) })
	name := previewNet(t, d, run)
	id := strings.TrimPrefix(proto.PreviewBridge(name), "ss-pv-")
	out, err := agent.ExecCommand(ctx, "iptables", "-w", "-S", "SS-PV-"+id)
	if err != nil || !strings.Contains(out, "-d 203.0.113.0/24 -j DROP") {
		t.Fatalf("the preview can reach a Docker network outside the private ranges:\n%s %v", out, err)
	}
}

// Owner's review of #1401, 4: a server whose Docker is too old says why
// and runs no preview.
func TestPreview_RefusedOnOldDocker(t *testing.T) {
	d, _, run := setup(t)
	d.Walls = &agent.Walls{Run: agent.ExecCommand, Restore: agent.IptablesRestore}
	d.NoPreviews = agent.NoPreviewsWhy("25.0.5")
	name := "ss-pv-test-" + run
	t.Cleanup(func() {
		c, err := client.New(client.FromEnv)
		if err == nil {
			_, _ = c.NetworkRemove(context.Background(), name, client.NetworkRemoveOptions{})
			_ = c.Close()
		}
	})
	err := d.EnsureNetwork(context.Background(), name, map[string]string{"stackstead.test": run, proto.LabelPreview: "true"})
	if !errors.Is(err, docker.ErrPreviewUnwalled) || !strings.Contains(err.Error(), "older than 26") {
		t.Fatalf("on Docker 25: %v", err)
	}
}

// A folder a preview's image keeps (VOLUME) gets a volume labelled as the
// preview's, not an unlabelled anonymous one: it goes with the preview
// (#1400, 7), and a folder a mount covers gets none.
func TestPreview_ImageVolumesAreThePreviews(t *testing.T) {
	d, _, run := setup(t)
	name := previewNet(t, d, run)
	ctx := context.Background()
	c, err := client.New(client.FromEnv)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	// An image with two VOLUME folders, made here (nothing is pulled).
	base, err := c.ContainerCreate(ctx, client.ContainerCreateOptions{Name: "ss-test-volimg-" + run, Config: &container.Config{Image: busybox}})
	if err != nil {
		t.Fatal(err)
	}
	image := "ss-test-volimg:" + run
	_, err = c.ContainerCommit(ctx, base.ID, client.ContainerCommitOptions{Reference: image, Changes: []string{"VOLUME /data /cache"}})
	_, _ = c.ContainerRemove(ctx, base.ID, client.ContainerRemoveOptions{Force: true, RemoveVolumes: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = c.ImageRemove(context.Background(), image, client.ImageRemoveOptions{Force: true}) })
	own := "ss-test-pvdata-" + run
	if err := d.EnsureVolume(ctx, own, map[string]string{"stackstead.test": run, proto.LabelPreview: "true"}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = c.VolumeRemove(context.Background(), own, client.VolumeRemoveOptions{Force: true}) })

	s := service("svc-pvimg-"+run, image, name, run)
	s.Preview = true
	s.Command = []string{"sleep", "300"}
	s.Volumes = []proto.Mount{{Volume: own, Path: "/data"}}
	id, err := d.Start(ctx, s, "ss-test-pvimg-"+run)
	if err != nil {
		t.Fatal(err)
	}
	in, err := c.ContainerInspect(ctx, id, client.ContainerInspectOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var cache string
	for _, m := range in.Container.Mounts {
		switch m.Destination {
		case "/data":
			if m.Name != own {
				t.Fatalf("/data got %q, not the preview's volume", m.Name)
			}
		case "/cache":
			cache = m.Name
		}
	}
	if cache == "" {
		t.Fatalf("no volume for /cache: %+v", in.Container.Mounts)
	}
	t.Cleanup(func() { _, _ = c.VolumeRemove(context.Background(), cache, client.VolumeRemoveOptions{Force: true}) })
	v, err := c.VolumeInspect(ctx, cache, client.VolumeInspectOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if v.Volume.Labels[proto.LabelPreview] != "true" || v.Volume.Labels[docker.LabelManaged] != "true" {
		t.Fatalf("the image's /cache volume is not labelled the preview's: %v", v.Volume.Labels)
	}
}
