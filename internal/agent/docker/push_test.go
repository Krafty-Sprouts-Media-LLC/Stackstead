// Integration test for pushing a built image to a registry: a local
// registry:3 takes the image under its own tag and nothing else (no
// :latest), a tag already there is never pushed over, and the login is
// passed per push and never written to disk.
package docker_test

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/network"
	"github.com/moby/moby/client"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func TestRegistryPush_ImmutableTagNoLatestNoPasswordOnDisk(t *testing.T) {
	d, _, run := setup(t)
	ctx := context.Background()
	raw, err := client.New(client.FromEnv)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = raw.Close() })

	// A local registry on a free port.
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	_ = l.Close()
	if err := d.Pull(ctx, "registry:3", nil); err != nil {
		t.Fatal(err)
	}
	name := "ss-test-registry-" + run
	hostPort := strconv.Itoa(port)
	p5000, _ := network.PortFrom(5000, network.TCP)
	created, err := raw.ContainerCreate(ctx, client.ContainerCreateOptions{
		Name:       name,
		Config:     &container.Config{Image: "registry:3", ExposedPorts: network.PortSet{p5000: {}}},
		HostConfig: &container.HostConfig{PortBindings: network.PortMap{p5000: {{HostIP: netip.MustParseAddr("127.0.0.1"), HostPort: hostPort}}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = raw.ContainerRemove(ctx, name, client.ContainerRemoveOptions{Force: true, RemoveVolumes: true})
	})
	if _, err := raw.ContainerStart(ctx, created.ID, client.ContainerStartOptions{}); err != nil {
		t.Fatal(err)
	}
	host := "127.0.0.1:" + hostPort
	for end := time.Now().Add(20 * time.Second); ; time.Sleep(200 * time.Millisecond) {
		if res, err := http.Get("http://" + host + "/v2/"); err == nil {
			_ = res.Body.Close()
			break
		}
		if time.Now().After(end) {
			t.Fatal("the registry did not start")
		}
	}

	local := "stackstead/" + run + ":4f677ce0-aaaaaaa-d6bac6f9"
	if err := d.TagImage(ctx, busybox, local); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = raw.ImageRemove(ctx, local, client.ImageRemoveOptions{}) })
	remote := host + "/harbourpine/stackstead:" + run + "-4f677ce0-aaaaaaa-d6bac6f9"
	password := "push-s3cret-" + run
	auth := proto.RegistryAuth{Server: host, Username: "kofi", Password: password}
	home, _ := os.UserHomeDir()
	before, _ := os.ReadFile(filepath.Join(home, ".docker", "config.json"))

	if err := d.PushImage(ctx, local, remote, auth); err != nil {
		t.Fatalf("push: %v", err)
	}
	res, err := http.Get("http://" + host + "/v2/harbourpine/stackstead/tags/list")
	if err != nil {
		t.Fatal(err)
	}
	var tags struct{ Tags []string }
	_ = json.NewDecoder(res.Body).Decode(&tags)
	_ = res.Body.Close()
	if len(tags.Tags) != 1 || tags.Tags[0] != run+"-4f677ce0-aaaaaaa-d6bac6f9" {
		t.Fatalf("tags in the registry: %v, want only the build's own", tags.Tags)
	}
	// The registry's name for it is not left on the server.
	if _, err := raw.ImageInspect(ctx, remote); err == nil {
		t.Fatal("the pushed name was left on the server")
	}

	// Tags never change once pushed, and :latest is never used.
	if err := d.PushImage(ctx, local, remote, auth); err == nil || !strings.Contains(err.Error(), "already") {
		t.Fatalf("pushing the same tag again: %v", err)
	}
	for _, bad := range []string{host + "/harbourpine/stackstead:latest", host + "/harbourpine/stackstead"} {
		if err := d.PushImage(ctx, local, bad, auth); err == nil {
			t.Fatalf("pushed %s", bad)
		}
	}

	// The login went with the push only: Docker's own config is as it was,
	// and holds no password.
	after, _ := os.ReadFile(filepath.Join(home, ".docker", "config.json"))
	if string(after) != string(before) || strings.Contains(string(after), password) {
		t.Fatal("the login was written to Docker's config")
	}
}
