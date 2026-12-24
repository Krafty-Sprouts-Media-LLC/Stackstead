// Package registry reads image registries for the control server: whether an
// image exists and is built for a server's platform (a pre-deploy check),
// which tags a repository has, and what digest a tag points at (for watching
// a tag such as latest). It never pulls images; helpers do that.
package registry

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/google/go-containerregistry/pkg/authn"
	"github.com/google/go-containerregistry/pkg/name"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/google/go-containerregistry/pkg/v1/remote/transport"
	"golang.org/x/mod/semver"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/notify"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// Errors a registry check can end with.
var (
	ErrNotFound    = errors.New("image not found")
	ErrPlatform    = errors.New("image not built for this platform")
	ErrAuth        = errors.New("registry login refused")
	ErrRateLimited = errors.New("the registry asked us to slow down")
	// ErrRefused is a registry that refused in a way waiting will not change:
	// a request it rejects (a 4xx other than a login, a missing image or a
	// limit), or a certificate Stackstead does not trust (#1927).
	ErrRefused = errors.New("registry refused the request")
	// ErrPrivate is a registry host that resolved to a private, loopback,
	// link-local or unspecified address. The dialer refuses those so a typed
	// image name cannot probe the control server's network (issue 501),
	// unless the operator opted in (AllowPrivateEnv).
	ErrPrivate = errors.New("registry address is private")
)

// Problem is a registry error with a sentence for people; errors.Is
// matches its kind (ErrNotFound, ErrPlatform, ErrAuth).
type Problem struct {
	Kind    error
	Message string
}

func (p *Problem) Error() string { return p.Message }

// Is reports whether target is the problem's kind.
func (p *Problem) Is(target error) bool { return target == p.Kind }

func problem(kind error, format string, args ...any) error {
	return &Problem{Kind: kind, Message: fmt.Sprintf(format, args...)}
}

// Client talks to registries. Insecure allows plain HTTP (tests only).
// AllowPrivate lets the dialer reach private and local addresses: tests, and
// a control server whose operator opted in (ClientFromEnv) because their
// registry lives on a private network. A saved login never allows it (#93).
type Client struct {
	Insecure     bool
	AllowPrivate bool
}

// AllowPrivateEnv is the control server setting that lets registry checks
// reach private network addresses. Only the operator can set it.
const AllowPrivateEnv = "STACKSTEAD_REGISTRY_ALLOW_PRIVATE"

// ClientFromEnv is the Client the control server uses: public registries
// only, unless the operator set AllowPrivateEnv to 1.
func ClientFromEnv() Client {
	return Client{AllowPrivate: os.Getenv(AllowPrivateEnv) == "1"}
}

// privateMessage is what people are told when a registry address is refused.
const privateMessage = "Stackstead does not read registries on private network addresses. If your registry is on your own network, whoever runs the control server can allow it by setting " + AllowPrivateEnv + "=1 and restarting it (Install the control server, A registry on a private network)."

func (c Client) opts() []name.Option {
	if c.Insecure {
		return []name.Option{name.Insecure}
	}
	return nil
}

// RefusePrivateAddr reports ErrPrivate when address (host:port after DNS) is
// not on the public internet. Exported for tests.
func RefusePrivateAddr(address string) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return err
	}
	ip := net.ParseIP(host)
	if ip == nil || !notify.PublicIP(ip) {
		return ErrPrivate
	}
	return nil
}

func (c Client) transport(allowPrivate bool) http.RoundTripper {
	d := &net.Dialer{Timeout: 30 * time.Second}
	if !allowPrivate {
		d.Control = func(_, address string, _ syscall.RawConn) error {
			return RefusePrivateAddr(address)
		}
	}
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.DialContext = d.DialContext
	// A registry that accepts the connection and never answers must not hold
	// a check (or a deploy's image check) forever (#94).
	tr.ResponseHeaderTimeout = 30 * time.Second
	return tr
}

func (c Client) remoteOpts(ctx context.Context, auth *proto.RegistryAuth) []remote.Option {
	o := []remote.Option{
		remote.WithContext(ctx),
		remote.WithTransport(c.transport(c.AllowPrivate)),
	}
	if auth != nil {
		o = append(o, remote.WithAuth(authn.FromConfig(authn.AuthConfig{Username: auth.Username, Password: auth.Password})))
	}
	return o
}

// ServerOf names an image's registry the way people write it: docker.io for
// Docker Hub, otherwise the host (and port).
func ServerOf(image string) string {
	r, err := name.ParseReference(image)
	if err != nil {
		return ""
	}
	if s := r.Context().RegistryStr(); s != name.DefaultRegistry {
		return s
	}
	return "docker.io"
}

// classify turns a registry error into one of ours, with a plain message.
func classify(ref string, err error) error {
	if errors.Is(err, ErrPrivate) {
		return problem(ErrPrivate, "%s", privateMessage)
	}
	var te *transport.Error
	if errors.As(err, &te) {
		switch te.StatusCode {
		case http.StatusNotFound:
			return problem(ErrNotFound, "The image %s cannot be found. Check its name and tag.", ref)
		case http.StatusUnauthorized, http.StatusForbidden:
			return problem(ErrAuth, "%s refused to let Stackstead read %s. Add or fix the registry login in Settings, General, under Registry logins.", ServerOf(ref), ref)
		case http.StatusTooManyRequests:
			return ErrRateLimited
		}
		for _, d := range te.Errors {
			if d.Code == transport.ManifestUnknownErrorCode || d.Code == transport.NameUnknownErrorCode {
				return problem(ErrNotFound, "The image %s cannot be found. Check its name and tag.", ref)
			}
		}
		if te.StatusCode >= 400 && te.StatusCode < 500 {
			return problem(ErrRefused, "%s refused to show %s (it answered %d). Check the image's name.", ServerOf(ref), ref, te.StatusCode)
		}
	}
	// A registry host that does not exist is a mistyped name (#1927).
	var dns *net.DNSError
	if errors.As(err, &dns) && dns.IsNotFound {
		return problem(ErrNotFound, "There is no registry at %s. Check the image's name.", ServerOf(ref))
	}
	var unknownCA x509.UnknownAuthorityError
	var badHost x509.HostnameError
	var invalid x509.CertificateInvalidError
	var verify *tls.CertificateVerificationError
	var header tls.RecordHeaderError
	if errors.As(err, &unknownCA) || errors.As(err, &badHost) || errors.As(err, &invalid) || errors.As(err, &verify) || errors.As(err, &header) {
		return problem(ErrRefused, "%s answered with a certificate Stackstead does not trust, so it was not read. Check the registry's address.", ServerOf(ref))
	}
	return err
}

// Check says whether ref exists and is built for platform ("linux/amd64").
func (c Client) Check(ctx context.Context, ref string, auth *proto.RegistryAuth, platform string) error {
	r, err := name.ParseReference(ref, c.opts()...)
	if err != nil {
		return problem(ErrNotFound, "%q is not an image name.", ref)
	}
	want, err := v1.ParsePlatform(platform)
	if err != nil {
		return err
	}
	// A HEAD gives the digest without counting as a pull on Docker Hub; an
	// image already checked by that digest is answered from memory (#595).
	if head, err := remote.Head(r, c.remoteOpts(ctx, auth)...); err == nil {
		if have, ok := platformsSeen.Load(head.Digest.String()); ok {
			return platformAnswer(ref, have.([]string), want)
		}
	}
	desc, err := remote.Get(r, c.remoteOpts(ctx, auth)...)
	if err != nil {
		return classify(ref, err)
	}
	var have []string
	if desc.MediaType.IsIndex() {
		idx, err := desc.ImageIndex()
		if err != nil {
			return err
		}
		m, err := idx.IndexManifest()
		if err != nil {
			return err
		}
		for _, d := range m.Manifests {
			if d.Platform == nil || d.Platform.OS == "unknown" {
				continue // attestations
			}
			have = append(have, d.Platform.OS+"/"+d.Platform.Architecture)
		}
	} else {
		img, err := desc.Image()
		if err != nil {
			return err
		}
		cf, err := img.ConfigFile()
		if err != nil {
			return err
		}
		if cf.Architecture == "" {
			// A config that names no processor says nothing to check: it is
			// not refused as "built for  only" (#1960).
			return nil
		}
		have = append(have, cf.OS+"/"+cf.Architecture)
	}
	platformsSeen.Store(desc.Digest.String(), have)
	return platformAnswer(ref, have, want)
}

// platformsSeen keeps each checked image's platforms by digest: a digest
// never points at another image.
var platformsSeen sync.Map

// platformAnswer says whether an image built for have ("os/arch") runs on want.
func platformAnswer(ref string, have []string, want *v1.Platform) error {
	var arches []string
	for _, h := range have {
		os, arch, _ := strings.Cut(h, "/")
		if os == want.OS && arch == want.Architecture {
			return nil
		}
		arches = append(arches, arch)
	}
	slices.Sort(arches)
	arches = slices.Compact(arches)
	only := strings.Join(arches, ", ")
	if len(arches) == 1 {
		only += " only"
	}
	return problem(ErrPlatform, "The image %s is built for %s; this server is %s.", ref, only, want.Architecture)
}

// Tags lists a repository's tags.
func (c Client) Tags(ctx context.Context, repo string, auth *proto.RegistryAuth) ([]string, error) {
	r, err := name.NewRepository(repo, c.opts()...)
	if err != nil {
		return nil, problem(ErrNotFound, "%q is not a repository name.", repo)
	}
	tags, err := remote.List(r, c.remoteOpts(ctx, auth)...)
	if err != nil {
		return nil, classify(repo, err)
	}
	return tags, nil
}

// Digest returns what a tag points at now.
func (c Client) Digest(ctx context.Context, ref string, auth *proto.RegistryAuth) (string, error) {
	r, err := name.ParseReference(ref, c.opts()...)
	if err != nil {
		return "", problem(ErrNotFound, "%q is not an image name.", ref)
	}
	desc, err := remote.Head(r, c.remoteOpts(ctx, auth)...)
	if err != nil {
		return "", classify(ref, err)
	}
	return desc.Digest.String(), nil
}

// ImageConfig is what an image's registry says about it without a pull: the
// TCP ports it listens on (EXPOSE), the folders it keeps data in (VOLUME),
// the platforms it is built for, and its version label, when it has one.
type ImageConfig struct {
	Ports     []int    `json:"ports"`
	Volumes   []string `json:"volumes"`
	Platforms []string `json:"platforms"`
	Version   string   `json:"version,omitempty"`
}

// Config reads what ref's image says about itself, for platform
// ("linux/amd64"; empty reads whichever platform the image offers, linux/amd64
// first, because no server is chosen yet (#1924)): its ports, its VOLUME folders, the platforms it is built
// for and its version label. It reads the manifest and the config, never the
// layers, so it counts as a manifest read on Docker Hub and no more, and it
// never pulls (#192, issue 454).
func (c Client) Config(ctx context.Context, ref string, auth *proto.RegistryAuth, platform string) (ImageConfig, error) {
	r, err := name.ParseReference(ref, c.opts()...)
	if err != nil {
		return ImageConfig{}, problem(ErrNotFound, "%q is not an image name.", ref)
	}
	var want *v1.Platform
	if platform != "" {
		if want, err = v1.ParsePlatform(platform); err != nil {
			return ImageConfig{}, err
		}
	}
	desc, err := remote.Get(r, c.remoteOpts(ctx, auth)...)
	if err != nil {
		return ImageConfig{}, classify(ref, err)
	}
	var out ImageConfig
	var img v1.Image
	if desc.MediaType.IsIndex() {
		idx, err := desc.ImageIndex()
		if err != nil {
			return ImageConfig{}, err
		}
		m, err := idx.IndexManifest()
		if err != nil {
			return ImageConfig{}, err
		}
		var pick, first *v1.Descriptor
		for i, d := range m.Manifests {
			if d.Platform == nil || d.Platform.OS == "unknown" {
				continue // attestations
			}
			out.Platforms = append(out.Platforms, d.Platform.OS+"/"+d.Platform.Architecture)
			if want == nil {
				if first == nil {
					first = &m.Manifests[i]
				}
				if pick == nil && d.Platform.OS == "linux" && d.Platform.Architecture == "amd64" {
					pick = &m.Manifests[i]
				}
			} else if pick == nil && d.Platform.OS == want.OS && d.Platform.Architecture == want.Architecture {
				pick = &m.Manifests[i]
			}
		}
		if pick == nil {
			pick = first
		}
		if pick == nil {
			if want == nil {
				return ImageConfig{}, problem(ErrNotFound, "The image %s offers no build to read.", ref)
			}
			return ImageConfig{}, platformAnswer(ref, out.Platforms, want)
		}
		if img, err = idx.Image(pick.Digest); err != nil {
			return ImageConfig{}, classify(ref, err)
		}
	} else {
		if img, err = desc.Image(); err != nil {
			return ImageConfig{}, err
		}
	}
	cf, err := img.ConfigFile()
	if err != nil {
		return ImageConfig{}, classify(ref, err)
	}
	if want != nil && !desc.MediaType.IsIndex() && cf.Architecture != "" {
		// A plain image has the one platform its config names; one that
		// names none says nothing to check (#1960).
		if err := platformAnswer(ref, []string{cf.OS + "/" + cf.Architecture}, want); err != nil {
			return ImageConfig{}, err
		}
	}
	if len(out.Platforms) == 0 && cf.Architecture != "" {
		out.Platforms = []string{cf.OS + "/" + cf.Architecture}
	}
	out.Ports = exposedPorts(cf.Config.ExposedPorts)
	for v := range cf.Config.Volumes {
		out.Volumes = append(out.Volumes, v)
	}
	slices.Sort(out.Volumes)
	out.Version = cf.Config.Labels["org.opencontainers.image.version"]
	return out, nil
}

// Ports returns the TCP ports ref's image says it listens on (EXPOSE in its
// Dockerfile, ExposedPorts in its config), lowest first, read for platform
// ("linux/amd64", or empty for any the image offers; a single-platform image
// is read as it is). None when the
// image says nothing (issue 454).
func (c Client) Ports(ctx context.Context, ref string, auth *proto.RegistryAuth, platform string) ([]int, error) {
	cfg, err := c.Config(ctx, ref, auth, platform)
	if err != nil {
		return nil, err
	}
	return cfg.Ports, nil
}

// exposedPorts reads "80/tcp", "53/udp", "8080" keys: the TCP ones, sorted.
func exposedPorts(m map[string]struct{}) []int {
	var out []int
	for k := range m {
		port, proto, _ := strings.Cut(k, "/")
		if proto != "" && proto != "tcp" {
			continue
		}
		if n, err := strconv.Atoi(port); err == nil && n > 0 && n < 65536 {
			out = append(out, n)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func canonical(tag string) string {
	v := tag
	if !strings.HasPrefix(v, "v") {
		v = "v" + v
	}
	if !semver.IsValid(v) {
		return ""
	}
	return v
}

// PickNewer chooses, among tags matching pattern (a glob such as v* or v2.*),
// the highest release version newer than live. Pre-releases are skipped.
// ignored names the highest newer tag that does not match, for the trigger log.
func PickNewer(tags []string, pattern, live string) (pick, ignored string) {
	liveV := canonical(live)
	var best, bestIgnored string
	for _, t := range tags {
		v := canonical(t)
		if v == "" || semver.Prerelease(v) != "" {
			continue
		}
		if liveV != "" && semver.Compare(v, liveV) <= 0 {
			continue
		}
		if ok, _ := path.Match(pattern, t); ok {
			if best == "" || semver.Compare(v, canonical(best)) > 0 {
				best = t
			}
		} else if bestIgnored == "" || semver.Compare(v, canonical(bestIgnored)) > 0 {
			bestIgnored = t
		}
	}
	return best, bestIgnored
}

// CanPush checks that repo (host/path, no tag) takes a push with auth: the
// check made before the first build is pushed there.
func (c Client) CanPush(ctx context.Context, repo string, auth *proto.RegistryAuth) error {
	r, err := name.NewRepository(repo, c.opts()...)
	if err != nil {
		return problem(ErrNotFound, "%s is not a repository address, for example ghcr.io/harbourpine/booking-api.", repo)
	}
	kc := staticKeychain{authn.Anonymous}
	if auth != nil {
		kc = staticKeychain{authn.FromConfig(authn.AuthConfig{Username: auth.Username, Password: auth.Password})}
	}
	if err := remote.CheckPushPermission(r.Tag("stackstead-check"), kc, c.httpTransport(ctx, auth)); err != nil {
		return problem(ErrAuth, "%s does not exist or this login cannot push to it.", repo)
	}
	return nil
}

// staticKeychain answers every registry with one login.
type staticKeychain struct{ a authn.Authenticator }

func (k staticKeychain) Resolve(authn.Resource) (authn.Authenticator, error) { return k.a, nil }

// httpTransport is the dialer-checked transport, ended with ctx.
func (c Client) httpTransport(ctx context.Context, auth *proto.RegistryAuth) http.RoundTripper {
	return ctxTransport{ctx: ctx, rt: c.transport(c.AllowPrivate)}
}

type ctxTransport struct {
	ctx context.Context
	rt  http.RoundTripper
}

func (t ctxTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	return t.rt.RoundTrip(r.WithContext(t.ctx))
}
