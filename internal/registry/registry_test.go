// Tests for registry checks and watching, against an in-process registry.
package registry_test

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/go-containerregistry/pkg/name"
	ggcr "github.com/google/go-containerregistry/pkg/registry"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/empty"
	"github.com/google/go-containerregistry/pkg/v1/mutate"
	"github.com/google/go-containerregistry/pkg/v1/random"
	"github.com/google/go-containerregistry/pkg/v1/remote"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/registry"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// testRegistry is an empty registry on a local port; repo is host/org/app.
func testRegistry(t *testing.T) (host string) {
	t.Helper()
	srv := httptest.NewServer(ggcr.New())
	t.Cleanup(srv.Close)
	return strings.TrimPrefix(srv.URL, "http://")
}

// push puts a random image built for platform at ref.
func push(t *testing.T, ref, platform string) {
	t.Helper()
	img, err := random.Image(64, 1)
	if err != nil {
		t.Fatal(err)
	}
	cf, _ := img.ConfigFile()
	p, _ := v1.ParsePlatform(platform)
	cf.OS, cf.Architecture = p.OS, p.Architecture
	img, _ = mutate.ConfigFile(img, cf)
	r, _ := name.ParseReference(ref, name.Insecure)
	if err := remote.Write(r, img); err != nil {
		t.Fatal(err)
	}
}

// pushIndex puts a multi-platform image at ref.
func pushIndex(t *testing.T, ref string, platforms ...string) {
	t.Helper()
	var idx v1.ImageIndex = empty.Index
	for _, pl := range platforms {
		img, _ := random.Image(64, 1)
		p, _ := v1.ParsePlatform(pl)
		idx = mutate.AppendManifests(idx, mutate.IndexAddendum{Add: img, Descriptor: v1.Descriptor{Platform: p}})
	}
	r, _ := name.ParseReference(ref, name.Insecure)
	if err := remote.WriteIndex(r, idx); err != nil {
		t.Fatal(err)
	}
}

func TestCheck_PlatformMismatchMessage(t *testing.T) {
	host := testRegistry(t)
	c := registry.Client{Insecure: true, AllowPrivate: true}
	ctx := context.Background()
	push(t, host+"/org/app:v2", "linux/amd64")
	err := c.Check(ctx, host+"/org/app:v2", nil, "linux/arm64")
	if !errors.Is(err, registry.ErrPlatform) || err.Error() != "The image "+host+"/org/app:v2 is built for amd64 only; this server is arm64." {
		t.Fatalf("Check = %v", err)
	}
	if err := c.Check(ctx, host+"/org/app:v2", nil, "linux/amd64"); err != nil {
		t.Fatalf("matching platform = %v", err)
	}
	pushIndex(t, host+"/org/multi:v1", "linux/amd64", "linux/arm64")
	if err := c.Check(ctx, host+"/org/multi:v1", nil, "linux/arm64"); err != nil {
		t.Fatalf("multi-platform image = %v", err)
	}
	if err := c.Check(ctx, host+"/org/app:nope", nil, "linux/amd64"); !errors.Is(err, registry.ErrNotFound) {
		t.Fatalf("missing tag = %v, want not found", err)
	}
}

func TestPickNewer(t *testing.T) {
	tags := []string{"latest", "v1.9.0", "v2.0.0", "v2.3.1", "v2.10.0", "v3.0.0-rc.1", "v3.0.0", "nightly"}
	for _, tc := range []struct {
		pattern, live, want, ignored string
	}{
		{"v2.*", "v2.3.1", "v2.10.0", "v3.0.0"}, // highest matching, by version not by text
		{"v*", "v2.10.0", "v3.0.0", ""},         // pre-releases are not picked
		{"v2.*", "v2.10.0", "", "v3.0.0"},       // nothing newer that matches: the newer one is ignored
		{"v1.*", "v1.9.0", "", "v3.0.0"},
	} {
		got, ignored := registry.PickNewer(tags, tc.pattern, tc.live)
		if got != tc.want || ignored != tc.ignored {
			t.Errorf("PickNewer(%s, live %s) = %q ignoring %q, want %q ignoring %q", tc.pattern, tc.live, got, ignored, tc.want, tc.ignored)
		}
	}
}

func TestTagsAndDigest(t *testing.T) {
	host := testRegistry(t)
	c := registry.Client{Insecure: true, AllowPrivate: true}
	ctx := context.Background()
	push(t, host+"/org/app:latest", "linux/amd64")
	push(t, host+"/org/app:v1.0.0", "linux/amd64")
	tags, err := c.Tags(ctx, host+"/org/app", nil)
	if err != nil || len(tags) != 2 {
		t.Fatalf("Tags = %v %v", tags, err)
	}
	d1, err := c.Digest(ctx, host+"/org/app:latest", nil)
	if err != nil || !strings.HasPrefix(d1, "sha256:") {
		t.Fatalf("Digest = %q %v", d1, err)
	}
	push(t, host+"/org/app:latest", "linux/amd64") // a new image under the same tag
	if d2, _ := c.Digest(ctx, host+"/org/app:latest", nil); d2 == d1 {
		t.Fatal("a re-pushed latest kept its digest")
	}
}

func TestServerOf(t *testing.T) {
	for in, want := range map[string]string{
		"nginx":                       "docker.io",
		"redis:8":                     "docker.io",
		"ghcr.io/org/app:v2":          "ghcr.io",
		"registry.example.com:5000/x": "registry.example.com:5000",
	} {
		if got := registry.ServerOf(in); got != want {
			t.Errorf("ServerOf(%q) = %q, want %q", in, got, want)
		}
	}
}

// A registry that builds are pushed to is checked before the first push:
// the repository must take a push with the login given.
func TestCanPush_RepositoryCheckedFirst(t *testing.T) {
	host := testRegistry(t)
	c := registry.Client{Insecure: true, AllowPrivate: true}
	if err := c.CanPush(context.Background(), host+"/harbourpine/booking-api", nil); err != nil {
		t.Fatalf("an open registry: %v", err)
	}
	closed := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	t.Cleanup(closed.Close)
	repo := strings.TrimPrefix(closed.URL, "http://") + "/harbourpine/booking-api"
	err := c.CanPush(context.Background(), repo, &proto.RegistryAuth{Username: "kofi", Password: "nope"})
	if err == nil || err.Error() != repo+" does not exist or this login cannot push to it." {
		t.Fatalf("a refusing registry: %v", err)
	}
}

// pushPorts puts an image whose config exposes ports at ref.
func pushPorts(t *testing.T, ref string, ports ...string) {
	t.Helper()
	img, _ := random.Image(64, 1)
	cf, _ := img.ConfigFile()
	cf.OS, cf.Architecture = "linux", "amd64"
	cf.Config.ExposedPorts = map[string]struct{}{}
	for _, p := range ports {
		cf.Config.ExposedPorts[p] = struct{}{}
	}
	img, _ = mutate.ConfigFile(img, cf)
	r, _ := name.ParseReference(ref, name.Insecure)
	if err := remote.Write(r, img); err != nil {
		t.Fatal(err)
	}
}

// Add an app proposes the image's own port (issue 454): nginx says 80.
func TestPorts_FromTheImageConfig(t *testing.T) {
	host := testRegistry(t)
	c := registry.Client{Insecure: true, AllowPrivate: true}
	pushPorts(t, host+"/lib/nginx:latest", "80/tcp")
	pushPorts(t, host+"/lib/multi:1", "8080/tcp", "53/udp", "443")
	pushPorts(t, host+"/lib/silent:1")
	cases := map[string][]int{"/lib/nginx:latest": {80}, "/lib/multi:1": {443, 8080}, "/lib/silent:1": nil}
	for ref, want := range cases {
		got, err := c.Ports(context.Background(), host+ref, nil, "linux/amd64")
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("%s: %v, %v, want %v", ref, got, err, want)
		}
	}
	if _, err := c.Ports(context.Background(), host+"/lib/missing:1", nil, "linux/amd64"); !errors.Is(err, registry.ErrNotFound) {
		t.Fatalf("missing image: %v", err)
	}
}

// Private, loopback and link-local registry hosts are refused after DNS, in
// the dialer, so a typed address cannot probe the control server's network
// (issue 501). No request is made.
func TestPorts_RefusesPrivateHosts(t *testing.T) {
	hit := make(chan struct{}, 1)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			hit <- struct{}{}
			_ = c.Close()
		}
	}()
	local := ln.Addr().String() // 127.0.0.1:port
	c := registry.Client{Insecure: true}
	ctx := context.Background()
	for _, ref := range []string{local + "/x", "localhost:" + portOf(t, local) + "/x", "169.254.169.254/x"} {
		ports, err := c.Ports(ctx, ref, nil, "linux/amd64")
		if !errors.Is(err, registry.ErrPrivate) || ports != nil {
			t.Fatalf("%s: ports=%v err=%v, want ErrPrivate", ref, ports, err)
		}
	}
	select {
	case <-hit:
		t.Fatal("a request reached a private address")
	case <-time.After(50 * time.Millisecond):
	}
}

func portOf(t *testing.T, hostport string) string {
	t.Helper()
	_, port, err := net.SplitHostPort(hostport)
	if err != nil {
		t.Fatal(err)
	}
	return port
}

// A saved login does not make a private address reachable: only the
// operator's opt-in does (issue 93). Otherwise any admin could point a login
// at the metadata address and have the control server call it.
func TestPorts_SavedLoginDoesNotAllowPrivate(t *testing.T) {
	host := testRegistry(t)
	pushPorts(t, host+"/lib/app:1", "8080/tcp")
	auth := &proto.RegistryAuth{Server: host, Username: "u", Password: "p"}
	_, err := registry.Client{Insecure: true}.Ports(context.Background(), host+"/lib/app:1", auth, "linux/amd64")
	if !errors.Is(err, registry.ErrPrivate) {
		t.Fatalf("login on a private address: %v, want ErrPrivate", err)
	}
	var p *registry.Problem
	if !errors.As(err, &p) || p.Message != privateText {
		t.Fatalf("message = %q, want the plain refusal", err)
	}
	got, err := registry.Client{Insecure: true, AllowPrivate: true}.Ports(context.Background(), host+"/lib/app:1", auth, "linux/amd64")
	if err != nil || !slices.Equal(got, []int{8080}) {
		t.Fatalf("opted-in private registry: %v %v", got, err)
	}
}

// The operator's opt-in is an environment variable of the control server.
func TestClientFromEnv(t *testing.T) {
	t.Setenv("STACKSTEAD_REGISTRY_ALLOW_PRIVATE", "")
	if registry.ClientFromEnv().AllowPrivate {
		t.Fatal("private addresses must be off by default")
	}
	t.Setenv("STACKSTEAD_REGISTRY_ALLOW_PRIVATE", "1")
	if !registry.ClientFromEnv().AllowPrivate {
		t.Fatal("STACKSTEAD_REGISTRY_ALLOW_PRIVATE=1 must allow private registries")
	}
}

// Public registry hosts (Docker Hub's address space) are not blocked by the
// private-address check (issue 501).
func TestRefusePrivateAddr(t *testing.T) {
	for _, tc := range []struct {
		addr string
		ok   bool
	}{
		{"127.0.0.1:5000", false},
		{"[::1]:5000", false},
		{"10.0.0.5:2375", false},
		{"192.168.1.10:5000", false},
		{"169.254.169.254:80", false},
		{"0.0.0.0:443", false},
		{"8.8.8.8:443", true},
		{"1.1.1.1:443", true},
	} {
		err := registry.RefusePrivateAddr(tc.addr)
		if tc.ok && err != nil {
			t.Errorf("%s: %v, want allowed", tc.addr, err)
		}
		if !tc.ok && !errors.Is(err, registry.ErrPrivate) {
			t.Errorf("%s: %v, want ErrPrivate", tc.addr, err)
		}
	}
}

// privateText is what a person sees when a registry on a private network is
// refused: it says what to set (#1157).
const privateText = "Stackstead does not read registries on private network addresses. If your registry is on your own network, whoever runs the control server can allow it by setting STACKSTEAD_REGISTRY_ALLOW_PRIVATE=1 and restarting it (Install the control server, A registry on a private network)."

// pushConfig puts an image whose config exposes ports, keeps data in volumes
// and carries labels at ref.
func pushConfig(t *testing.T, ref string, ports, volumes []string, labels map[string]string) {
	t.Helper()
	img, _ := random.Image(64, 1)
	cf, _ := img.ConfigFile()
	cf.OS, cf.Architecture = "linux", "amd64"
	cf.Config.ExposedPorts = map[string]struct{}{}
	for _, p := range ports {
		cf.Config.ExposedPorts[p] = struct{}{}
	}
	cf.Config.Volumes = map[string]struct{}{}
	for _, v := range volumes {
		cf.Config.Volumes[v] = struct{}{}
	}
	cf.Config.Labels = labels
	img, _ = mutate.ConfigFile(img, cf)
	r, _ := name.ParseReference(ref, name.Insecure)
	if err := remote.Write(r, img); err != nil {
		t.Fatal(err)
	}
}

// Add an app from an image (#192): the registry's config gives the port, the
// VOLUME folders (sorted), the platforms and the version label, without a pull.
func TestConfigReadsVolumes(t *testing.T) {
	host := testRegistry(t)
	c := registry.Client{Insecure: true, AllowPrivate: true}
	pushConfig(t, host+"/louislam/uptime-kuma:1", []string{"3001/tcp"}, []string{"/app/data", "/app/cache"},
		map[string]string{"org.opencontainers.image.version": "1.23.16"})
	got, err := c.Config(context.Background(), host+"/louislam/uptime-kuma:1", nil, "linux/amd64")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got.Ports, []int{3001}) || !slices.Equal(got.Volumes, []string{"/app/cache", "/app/data"}) ||
		!slices.Equal(got.Platforms, []string{"linux/amd64"}) || got.Version != "1.23.16" {
		t.Fatalf("config = %+v", got)
	}
	// An image that keeps nothing says so with empty lists, and Ports is as before.
	pushConfig(t, host+"/lib/plain:1", nil, nil, nil)
	got, err = c.Config(context.Background(), host+"/lib/plain:1", nil, "linux/amd64")
	if err != nil || len(got.Ports) != 0 || len(got.Volumes) != 0 || got.Version != "" {
		t.Fatalf("plain = %+v, %v", got, err)
	}
	if _, err := c.Config(context.Background(), host+"/lib/missing:1", nil, "linux/amd64"); !errors.Is(err, registry.ErrNotFound) {
		t.Fatalf("missing image: %v", err)
	}
}

// An index of several platforms lists them all and reads the one asked for;
// one without it says which it is built for.
func TestConfigReadsAnIndexAndItsPlatforms(t *testing.T) {
	host := testRegistry(t)
	c := registry.Client{Insecure: true, AllowPrivate: true}
	pushIndex(t, host+"/lib/both:1", "linux/amd64", "linux/arm64")
	got, err := c.Config(context.Background(), host+"/lib/both:1", nil, "linux/amd64")
	if err != nil || !slices.Equal(got.Platforms, []string{"linux/amd64", "linux/arm64"}) {
		t.Fatalf("both = %+v, %v", got, err)
	}
	pushIndex(t, host+"/lib/arm:1", "linux/arm64")
	if _, err := c.Config(context.Background(), host+"/lib/arm:1", nil, "linux/amd64"); !errors.Is(err, registry.ErrPlatform) {
		t.Fatalf("arm only: %v", err)
	}
}

// With no server chosen yet (no platform), an image built only for arm64 is
// read as it is, and one built for both is read for amd64 (#1924).
func TestConfig_NoPlatformReadsWhateverTheImageOffers(t *testing.T) {
	host := testRegistry(t)
	c := registry.Client{Insecure: true, AllowPrivate: true}
	pushIndex(t, host+"/lib/arm:2", "linux/arm64")
	got, err := c.Config(context.Background(), host+"/lib/arm:2", nil, "")
	if err != nil || !slices.Equal(got.Platforms, []string{"linux/arm64"}) {
		t.Fatalf("arm only, no server: %+v, %v", got, err)
	}
	if got, err := c.Config(context.Background(), host+"/lib/arm:2", nil, "linux/arm64"); err != nil || len(got.Platforms) != 1 {
		t.Fatalf("arm only, arm server: %+v, %v", got, err)
	}
	if _, err := c.Config(context.Background(), host+"/lib/arm:2", nil, "linux/amd64"); !errors.Is(err, registry.ErrPlatform) {
		t.Fatalf("arm only, amd server: %v", err)
	}
	pushIndex(t, host+"/lib/both:2", "linux/amd64", "linux/arm64")
	if got, err := c.Config(context.Background(), host+"/lib/both:2", nil, ""); err != nil || len(got.Platforms) != 2 {
		t.Fatalf("both, no server: %+v, %v", got, err)
	}
}

// A plain image has one platform: asked for another, it is refused (#1924).
func TestConfig_PlainImageIsRefusedForAnotherPlatform(t *testing.T) {
	host := testRegistry(t)
	c := registry.Client{Insecure: true, AllowPrivate: true}
	pushConfig(t, host+"/lib/plain:2", []string{"80/tcp"}, nil, nil) // linux/amd64
	if _, err := c.Config(context.Background(), host+"/lib/plain:2", nil, "linux/arm64"); !errors.Is(err, registry.ErrPlatform) {
		t.Fatalf("amd64 image, arm64 server: %v", err)
	}
	if _, err := c.Config(context.Background(), host+"/lib/plain:2", nil, "linux/amd64"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Config(context.Background(), host+"/lib/plain:2", nil, ""); err != nil {
		t.Fatal(err)
	}
}

// With no server chosen, the amd64 build of an index is the one read.
func TestConfig_NoPlatformPrefersAmd64(t *testing.T) {
	host := testRegistry(t)
	c := registry.Client{Insecure: true, AllowPrivate: true}
	var idx v1.ImageIndex = empty.Index
	for _, e := range []struct{ platform, port string }{{"linux/arm64", "9001/tcp"}, {"linux/amd64", "9002/tcp"}} {
		img, _ := random.Image(64, 1)
		cf, _ := img.ConfigFile()
		cf.Config.ExposedPorts = map[string]struct{}{e.port: {}}
		img, _ = mutate.ConfigFile(img, cf)
		p, _ := v1.ParsePlatform(e.platform)
		idx = mutate.AppendManifests(idx, mutate.IndexAddendum{Add: img, Descriptor: v1.Descriptor{Platform: p}})
	}
	r, _ := name.ParseReference(host+"/lib/ports:1", name.Insecure)
	if err := remote.WriteIndex(r, idx); err != nil {
		t.Fatal(err)
	}
	got, err := c.Config(context.Background(), host+"/lib/ports:1", nil, "")
	if err != nil || !slices.Equal(got.Ports, []int{9002}) {
		t.Fatalf("no server: %+v, %v (amd64's port is 9002)", got, err)
	}
	got, err = c.Config(context.Background(), host+"/lib/ports:1", nil, "linux/arm64")
	if err != nil || !slices.Equal(got.Ports, []int{9001}) {
		t.Fatalf("arm64 server: %+v, %v", got, err)
	}
}

// Errors that waiting will not change are said as such (#1927): a registry
// host that does not exist is "not found", and a refusal that is neither a
// login nor a limit, or a certificate Stackstead does not trust, is
// ErrRefused, never a bare error that reads as "try again later".
func TestConfig_PermanentErrorsAreClassified(t *testing.T) {
	c := registry.Client{Insecure: true, AllowPrivate: true}
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
	}))
	t.Cleanup(bad.Close)
	if _, err := c.Config(context.Background(), strings.TrimPrefix(bad.URL, "http://")+"/lib/app:1", nil, "linux/amd64"); !errors.Is(err, registry.ErrRefused) {
		t.Fatalf("a 400: %v", err)
	}
	if _, err := c.Config(context.Background(), "registry.invalid/lib/app:1", nil, "linux/amd64"); !errors.Is(err, registry.ErrNotFound) {
		t.Fatalf("no such host: %v", err)
	}
	tlsSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	t.Cleanup(tlsSrv.Close)
	secure := registry.Client{AllowPrivate: true}
	if _, err := secure.Config(context.Background(), strings.TrimPrefix(tlsSrv.URL, "https://")+"/lib/app:1", nil, "linux/amd64"); !errors.Is(err, registry.ErrRefused) {
		t.Fatalf("an untrusted certificate: %v", err)
	}
}
