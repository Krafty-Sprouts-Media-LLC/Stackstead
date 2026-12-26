// Package docker runs services as Docker containers for the helper. It talks
// to the Docker Engine API (never the docker command) and only ever changes
// objects labelled stackstead.managed=true, so other containers on the server
// are left alone (decision 0009).
package docker

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	cerrdefs "github.com/containerd/errdefs"
	"github.com/moby/moby/api/pkg/stdcopy"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/mount"
	"github.com/moby/moby/api/types/network"
	"github.com/moby/moby/api/types/registry"
	"github.com/moby/moby/client"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// Labels Stackstead puts on everything it creates.
const (
	LabelManaged = "stackstead.managed"
	LabelService = "stackstead.service"
	LabelOneOff  = "stackstead.oneoff" // release steps and scheduled runs
	// LabelJob names which of Stackstead's own jobs a one-off is (#306):
	// "backup", "base-backup", "restore" or "files".
	LabelJob = "stackstead.job"
)

// StaysUpFor is how long a copy must keep running when no health check is set.
const StaysUpFor = 10 * time.Second

// ErrNotManaged means the object was not created by Stackstead, so the driver
// refuses to change it.
var ErrNotManaged = errors.New("not created by Stackstead")

// Driver runs containers through the local Docker Engine.
type Driver struct {
	c *client.Client
	// WALSpoolRoot is, on the server, where databases' spool folders are
	// (one per database, by id). A database that sends its changes gets its
	// own, and nothing else of the helper's.
	WALSpoolRoot string

	// Walls closes a preview network's bridge off from the server
	// (agent.Walls). Without it no preview runs here (#1306).
	Walls interface {
		Ensure(ctx context.Context, bridge, subnet string, others []string) error
		Remove(ctx context.Context, bridge string)
	}
	// NoPreviews, when set, is why no preview runs on this server (its
	// Docker is too old, say); it is said instead of building any walls.
	NoPreviews string

	// ooms is when Docker last said each container ran out of memory, so a
	// one-off already gone can still say why it failed (#306).
	oomMu sync.Mutex
	ooms  map[string]time.Time
}

// New connects to Docker using the usual environment (DOCKER_HOST, or the
// local socket).
func New() (*Driver, error) {
	c, err := client.New(client.FromEnv)
	if err != nil {
		return nil, err
	}
	return &Driver{c: c}, nil
}

// Close releases the connection.
func (d *Driver) Close() error { return d.c.Close() }

// Ping checks that Docker answers.
func (d *Driver) Ping(ctx context.Context) error {
	_, err := d.c.Ping(ctx, client.PingOptions{})
	return err
}

// Version returns the Docker Engine version.
func (d *Driver) Version(ctx context.Context) (string, error) {
	v, err := d.c.ServerVersion(ctx, client.ServerVersionOptions{})
	return v.Version, err
}

func encodeAuth(a *proto.RegistryAuth) string {
	if a == nil {
		return ""
	}
	b, _ := json.Marshal(registry.AuthConfig{Username: a.Username, Password: a.Password, ServerAddress: a.Server})
	return base64.URLEncoding.EncodeToString(b)
}

// Pull downloads an image, signing in when auth is set.
func (d *Driver) Pull(ctx context.Context, image string, auth *proto.RegistryAuth) error {
	resp, err := d.c.ImagePull(ctx, image, client.ImagePullOptions{RegistryAuth: encodeAuth(auth)})
	if err != nil {
		return fmt.Errorf("could not download %s: %w", image, err)
	}
	for msg, err := range resp.JSONMessages(ctx) {
		if err != nil {
			return fmt.Errorf("could not download %s: %w", image, err)
		}
		if msg.Error != nil {
			return fmt.Errorf("could not download %s: %s", image, msg.Error.Message)
		}
	}
	return nil
}

// Platforms lists the platforms (os/arch[/variant]) a remote image is built for.
func (d *Driver) Platforms(ctx context.Context, image string, auth *proto.RegistryAuth) ([]string, error) {
	res, err := d.c.DistributionInspect(ctx, image, client.DistributionInspectOptions{EncodedRegistryAuth: encodeAuth(auth)})
	if err != nil {
		return nil, err
	}
	var out []string
	for _, p := range res.Platforms {
		s := p.OS + "/" + p.Architecture
		if p.Variant != "" {
			s += "/" + p.Variant
		}
		out = append(out, s)
	}
	return out, nil
}

// RemoveImage deletes an image that no container uses. Docker refuses images
// in use, which is what we want.
func (d *Driver) RemoveImage(ctx context.Context, image string) error {
	_, err := d.c.ImageRemove(ctx, image, client.ImageRemoveOptions{})
	if cerrdefs.IsNotFound(err) {
		return nil
	}
	return err
}

func managedLabels(extra map[string]string) map[string]string {
	l := map[string]string{LabelManaged: "true"}
	for k, v := range extra {
		l[k] = v
	}
	return l
}

// EnsureNetwork creates a private network unless it exists. An existing
// network of that name that Stackstead did not create is refused.
func (d *Driver) EnsureNetwork(ctx context.Context, name string, labels map[string]string) error {
	preview := labels[proto.LabelPreview] == "true"
	in, err := d.c.NetworkInspect(ctx, name, client.NetworkInspectOptions{})
	if err == nil {
		if in.Network.Labels[LabelManaged] != "true" {
			return fmt.Errorf("network %s: %w", name, ErrNotManaged)
		}
		if preview || in.Network.Labels[proto.LabelPreview] == "true" {
			return d.previewWalls(ctx, name)
		}
		return nil
	}
	if !cerrdefs.IsNotFound(err) {
		return err
	}
	opts := client.NetworkCreateOptions{Driver: "bridge", Labels: managedLabels(labels)}
	if preview {
		// IPv4 only, whatever the daemon's defaults: the walls are IPv4
		// rules (decision 0019, addition 2). Its bridge has a name the
		// rules can match.
		no := false
		opts.EnableIPv6 = &no
		opts.Options = map[string]string{"com.docker.network.bridge.name": proto.PreviewBridge(name), "com.docker.network.enable_ipv6": "false"}
	}
	_, err = d.c.NetworkCreate(ctx, name, opts)
	if poolsFull(err) {
		err = d.createSmall(ctx, name, opts)
	}
	if err != nil {
		return poolsWords(err)
	}
	if preview {
		return d.previewWalls(ctx, name)
	}
	return nil
}

// poolsWords says what Docker's "all predefined address pools have been
// fully subnetted" means and what to do (#2026).
func poolsWords(err error) error {
	if !poolsFull(err) {
		return err
	}
	return fmt.Errorf("%w. This server has used all of Docker's address ranges for networks. Stackstead now removes networks nothing uses within a few minutes; to free them at once, run sudo docker network prune on the server, then deploy again", err)
}

// ErrPreviewUnwalled says a preview would run without its walls, so it doesn't.
var ErrPreviewUnwalled = errors.New("the server's firewall can't close previews off, so none run here")

// previewWalls checks that preview network name is IPv4 only, on its own
// bridge, and closed off; a network with IPv6 is removed. Nothing of a
// preview starts unless it passes.
func (d *Driver) previewWalls(ctx context.Context, name string) error {
	in, err := d.c.NetworkInspect(ctx, name, client.NetworkInspectOptions{})
	if err != nil {
		return err
	}
	n := in.Network
	if n.Labels[LabelManaged] != "true" || n.Labels[proto.LabelPreview] != "true" {
		return fmt.Errorf("network %s is not a preview's: %w", name, ErrPreviewUnwalled)
	}
	bridge := proto.PreviewBridge(name)
	if n.Driver != "bridge" || n.Options["com.docker.network.bridge.name"] != bridge {
		return fmt.Errorf("network %s is not on its own bridge: %w", name, ErrPreviewUnwalled)
	}
	var subnet string
	for _, c := range n.IPAM.Config {
		if c.Subnet.Addr().Is6() || c.Gateway.Is6() {
			_, _ = d.c.NetworkRemove(ctx, name, client.NetworkRemoveOptions{})
			return fmt.Errorf("network %s has IPv6, which the walls don't cover; it was removed: %w", name, ErrPreviewUnwalled)
		}
		if c.Subnet.IsValid() && subnet == "" {
			subnet = c.Subnet.String()
		}
	}
	if n.EnableIPv6 {
		_, _ = d.c.NetworkRemove(ctx, name, client.NetworkRemoveOptions{})
		return fmt.Errorf("network %s has IPv6, which the walls don't cover; it was removed: %w", name, ErrPreviewUnwalled)
	}
	if d.NoPreviews != "" {
		return fmt.Errorf("%s: %w", d.NoPreviews, ErrPreviewUnwalled)
	}
	if subnet == "" || d.Walls == nil {
		return fmt.Errorf("network %s: %w", name, ErrPreviewUnwalled)
	}
	others, err := d.otherRanges(ctx, name)
	if err != nil {
		return fmt.Errorf("%w: Docker's other networks could not be read: %v", ErrPreviewUnwalled, err)
	}
	if err := d.Walls.Ensure(ctx, bridge, subnet, others); err != nil {
		return fmt.Errorf("%w: %v", ErrPreviewUnwalled, err)
	}
	return nil
}

// EnsureVolume creates a named volume unless it exists. An existing volume of
// that name that Stackstead did not create is refused.
func (d *Driver) EnsureVolume(ctx context.Context, name string, labels map[string]string) error {
	in, err := d.c.VolumeInspect(ctx, name, client.VolumeInspectOptions{})
	if err == nil {
		if in.Volume.Labels[LabelManaged] != "true" {
			return fmt.Errorf("volume %s: %w", name, ErrNotManaged)
		}
		return nil
	}
	if !cerrdefs.IsNotFound(err) {
		return err
	}
	_, err = d.c.VolumeCreate(ctx, client.VolumeCreateOptions{Name: name, Labels: managedLabels(labels)})
	return err
}

func envList(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k, v := range m {
		out = append(out, k+"="+v)
	}
	slices.Sort(out)
	return out
}

// ArchiveMounts is what a database that sends its changes gets: its own
// spool folder at proto.WALSpoolDir, where archive_command copies each WAL
// file for the helper to send. No key and no storage secret is in it.
// Anything else, a test copy included (archiving off), gets none.
func ArchiveMounts(s proto.DesiredService, spoolRoot string) []mount.Mount {
	if !proto.Archives(s.Command) || spoolRoot == "" || s.ID == "" || strings.ContainsAny(s.ID, `/\.`) {
		return nil
	}
	return []mount.Mount{
		{Type: mount.TypeBind, Source: path.Join(spoolRoot, s.ID), Target: proto.WALSpoolDir},
	}
}

// PostgresUID is the postgres user in the official Debian PostgreSQL images
// (and pgvector's, built on them): archive_command runs as it.
const PostgresUID = 999

// MakeSpoolDir makes dir (and any parent missing) for the database's
// postgres user alone (0700), so archive_command can write there and no
// other user on the server can read the changes.
func MakeSpoolDir(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if os.Geteuid() == 0 {
		if err := os.Chown(dir, PostgresUID, PostgresUID); err != nil {
			return err
		}
	}
	return os.Chmod(dir, 0o700)
}

// MakeSpoolFolders makes a database's spool folder (the mount's source) and
// the timeline's folder inside it, which is what archive_command writes to.
// Without the inner one the first start's WAL files fail to copy and
// PostgreSQL keeps them all (#903).
func MakeSpoolFolders(s proto.DesiredService, source string) error {
	if err := MakeSpoolDir(source); err != nil {
		return err
	}
	if tl := proto.ArchiveTimeline(s.Command); tl != "" {
		return MakeSpoolDir(path.Join(source, tl))
	}
	return nil
}

// create makes (but does not start) a container for s, with its files copied in.
func (d *Driver) create(ctx context.Context, s proto.DesiredService, name string, cmd []string, extraLabels map[string]string, restart bool) (string, error) {
	return d.createWith(ctx, s, name, cmd, extraLabels, restart, nil)
}

// createWith is create with a last word on the container's host settings,
// for the builder: nothing a service's own spec says can set them.
func (d *Driver) createWith(ctx context.Context, s proto.DesiredService, name string, cmd []string, extraLabels map[string]string, restart bool, tune func(*container.HostConfig)) (string, error) {
	labels := managedLabels(s.Labels)
	labels[LabelService] = s.ID
	for k, v := range extraLabels {
		labels[k] = v
	}
	preview, err := d.isPreview(ctx, s)
	if err != nil {
		return "", err
	}
	if preview {
		labels[proto.LabelPreview] = "true"
	}
	if err := d.ownAdopted(ctx, s); err != nil {
		return "", err
	}
	cfg := &container.Config{Image: s.Image, Env: envList(s.Env), Labels: labels, User: s.User}
	if len(cmd) > 0 {
		cfg.Cmd = cmd
	}
	switch {
	case s.NoEntrypoint:
		cfg.Entrypoint = []string{""} // Docker's way to clear the image's
	case len(s.Entrypoint) > 0:
		cfg.Entrypoint = s.Entrypoint
	}
	hc := &container.HostConfig{}
	if restart {
		hc.RestartPolicy = container.RestartPolicy{Name: container.RestartPolicyUnlessStopped}
	}
	hc.NanoCPUs = int64(s.CPU * 1e9)
	hc.Memory = s.MemoryBytes
	hc.ShmSize = s.ShmBytes // 0 keeps Docker's 64 MB (#761)
	for _, m := range s.Volumes {
		hc.Mounts = append(hc.Mounts, mount.Mount{Type: mount.TypeVolume, Source: m.Volume, Target: m.Path, ReadOnly: m.ReadOnly})
	}
	if ms := ArchiveMounts(s, d.WALSpoolRoot); len(ms) > 0 {
		// The helper makes it as it heals; made here too so a bind of a
		// missing folder never stops the database from starting.
		if err := MakeSpoolFolders(s, ms[0].Source); err != nil {
			return "", fmt.Errorf("could not make the database's spool folder: %w", err)
		}
		hc.Mounts = append(hc.Mounts, ms...)
	}
	if len(s.Ports) > 0 {
		cfg.ExposedPorts = network.PortSet{}
		hc.PortBindings = network.PortMap{}
		for _, p := range s.Ports {
			proto := p.Proto
			if proto == "" {
				proto = "tcp"
			}
			port, ok := network.PortFrom(uint16(p.Container), network.IPProtocol(proto))
			if !ok {
				return "", fmt.Errorf("published port %d/%s is not valid", p.Container, proto)
			}
			cfg.ExposedPorts[port] = struct{}{}
			hc.PortBindings[port] = append(hc.PortBindings[port], network.PortBinding{HostPort: strconv.Itoa(p.Host)})
		}
	}
	var nc *network.NetworkingConfig
	switch s.Network {
	case "":
	case "host":
		hc.NetworkMode = "host"
	default:
		hc.NetworkMode = container.NetworkMode(s.Network)
		nc = &network.NetworkingConfig{EndpointsConfig: map[string]*network.EndpointSettings{s.Network: {Aliases: s.Aliases}}}
	}
	if tune != nil {
		tune(hc)
	}
	switch {
	case s.PreviewBuilder:
		// The preview builder (decision 0019, addition 1): privileged as
		// the app builder is, but only on its walled network.
		if !preview {
			return "", fmt.Errorf("the preview builder runs only on a walled preview network: %w", ErrPreviewUnwalled)
		}
		previewBuilderHost(hc)
	case preview:
		// Last, so nothing above or a tune lifts them (decision 0019).
		previewHost(hc)
		if err := d.previewImageVolumes(ctx, s.Image, labels, hc); err != nil {
			return "", err
		}
	}
	res, err := d.c.ContainerCreate(ctx, client.ContainerCreateOptions{Name: name, Config: cfg, HostConfig: hc, NetworkingConfig: nc})
	if err != nil {
		return "", fmt.Errorf("could not create %s: %w", name, err)
	}
	if len(s.Files) > 0 {
		if err := d.copyFiles(ctx, res.ID, s.Files); err != nil {
			// A copy that never ran: its anonymous volumes are new and empty (#227).
			_, _ = d.c.ContainerRemove(ctx, res.ID, client.ContainerRemoveOptions{Force: true, RemoveVolumes: true})
			return "", err
		}
	}
	return res.ID, nil
}

// isPreview says whether s runs as a preview: it says so, or its network
// is a preview's. A preview runs only on its own walled network, with no
// published port; anything else is refused before a container is made.
func (d *Driver) isPreview(ctx context.Context, s proto.DesiredService) (bool, error) {
	onPreview := false
	if s.Network != "" && s.Network != "host" {
		in, err := d.c.NetworkInspect(ctx, s.Network, client.NetworkInspectOptions{})
		if err != nil && !cerrdefs.IsNotFound(err) {
			return false, err
		}
		onPreview = err == nil && in.Network.Labels[proto.LabelPreview] == "true"
	}
	if !s.Preview && !onPreview {
		return false, nil
	}
	switch {
	case s.Network == "" || s.Network == "host":
		return true, fmt.Errorf("a preview runs only on its own network: %w", ErrPreviewUnwalled)
	case len(s.Ports) > 0:
		return true, errors.New("a preview publishes no port on the server")
	}
	if err := d.previewWalls(ctx, s.Network); err != nil {
		return true, err
	}
	// Only its own volumes: none of another part's (an adopted one, #227),
	// no folder of the server's.
	if len(ArchiveMounts(s, d.WALSpoolRoot)) > 0 {
		return true, errors.New("a preview mounts no folder of the server")
	}
	for _, m := range s.Volumes {
		in, err := d.c.VolumeInspect(ctx, m.Volume, client.VolumeInspectOptions{})
		if err != nil {
			return true, fmt.Errorf("a preview's volume %s: %w", m.Volume, err)
		}
		if in.Volume.Labels[LabelManaged] != "true" || in.Volume.Labels[proto.LabelPreview] != "true" {
			return true, fmt.Errorf("volume %s is not a preview's, so a preview doesn't mount it", m.Volume)
		}
	}
	return true, nil
}

// ownAdopted refuses a volume s mounts as adopted (#227) that a container
// of another environment, or of software other than Stackstead, holds:
// a copy of the environment on the same server never mounts it while its
// source's containers hold it (#1399). Docker records nothing on an
// anonymous volume, so this goes by who holds it, not who adopted it.
func (d *Driver) ownAdopted(ctx context.Context, s proto.DesiredService) error {
	for _, m := range s.Volumes {
		if !m.Adopted {
			continue
		}
		res, err := d.c.ContainerList(ctx, client.ContainerListOptions{All: true, Filters: client.Filters{}.Add("volume", m.Volume)})
		if err != nil {
			return fmt.Errorf("could not check who holds volume %s: %w", m.Volume, err)
		}
		holders := make([]map[string]string, 0, len(res.Items))
		for _, c := range res.Items {
			holders = append(holders, c.Labels)
		}
		if err := adoptedHeldElsewhere(m.Volume, s.Labels[proto.LabelEnvironment], holders); err != nil {
			return err
		}
	}
	return nil
}

// adoptedHeldElsewhere says why a part of environment env may not mount
// adopted volume name, given the labels of every container that holds
// it: one is another environment's, or not Stackstead's. The helper's own
// short-lived containers (a backup, the Files browser, a restore) carry no
// environment and mount the part's volume for it, so they never refuse it.
func adoptedHeldElsewhere(name, env string, holders []map[string]string) error {
	for _, l := range holders {
		if e := l[proto.LabelEnvironment]; l[LabelManaged] != "true" || (e != "" && e != env) {
			return fmt.Errorf("volume %s belongs to another environment or other software, so this part doesn't mount it", name)
		}
	}
	return nil
}

// otherRanges are the IPv4 ranges of Docker's networks other than name,
// and of its address pools (which can be set outside the private ranges):
// a preview is closed off from all of them (owner's review of #1401, 3).
func (d *Driver) otherRanges(ctx context.Context, name string) ([]string, error) {
	info, err := d.c.Info(ctx, client.InfoOptions{})
	if err != nil {
		return nil, err
	}
	var out []string
	for _, p := range info.Info.DefaultAddressPools {
		if p.Base.IsValid() {
			out = append(out, p.Base.String())
		}
	}
	nets, err := d.c.NetworkList(ctx, client.NetworkListOptions{})
	if err != nil {
		return nil, err
	}
	for _, n := range nets.Items {
		if n.Name == name {
			continue
		}
		for _, c := range n.IPAM.Config {
			if c.Subnet.IsValid() && c.Subnet.Addr().Is4() {
				out = append(out, c.Subnet.String())
			}
		}
	}
	return out, nil
}

// previewHost caps a preview container's host settings: its processes,
// memory and CPU (or lower ones it has), the pinned public resolvers, no
// published port, no added privilege.
func previewHost(hc *container.HostConfig) {
	// Docker never starts a preview by itself (after a reboot, before the
	// helper has put the walls back): the helper makes a new one, through
	// the checks above.
	hc.RestartPolicy = container.RestartPolicy{Name: container.RestartPolicyDisabled}
	pids := int64(proto.PreviewPids)
	if hc.PidsLimit == nil || *hc.PidsLimit <= 0 || *hc.PidsLimit > pids {
		hc.PidsLimit = &pids
	}
	if hc.Memory <= 0 || hc.Memory > proto.PreviewMemoryBytes {
		hc.Memory = proto.PreviewMemoryBytes
	}
	if cpu := int64(proto.PreviewCPU * 1e9); hc.NanoCPUs <= 0 || hc.NanoCPUs > cpu {
		hc.NanoCPUs = cpu
	}
	hc.DNS = nil
	for _, r := range proto.PreviewResolvers {
		hc.DNS = append(hc.DNS, netip.MustParseAddr(r))
	}
	hc.PortBindings = nil
	hc.PublishAllPorts = false
	hc.Privileged = false
	hc.CapAdd = nil
	hc.Devices = nil
}

// previewBuilderHost is previewHost for the preview builder: the pinned
// resolvers, no published port, no added capability or device, no
// restart by Docker. It keeps its privilege (BuildKit needs it, as the app
// builder does; build steps get no entitlement) and its own memory limit.
func previewBuilderHost(hc *container.HostConfig) {
	pids := int64(proto.PreviewBuilderPids)
	if hc.PidsLimit == nil || *hc.PidsLimit <= 0 || *hc.PidsLimit > pids {
		hc.PidsLimit = &pids
	}
	if hc.Memory <= 0 || hc.Memory > proto.PreviewBuilderMemoryBytes {
		hc.Memory = proto.PreviewBuilderMemoryBytes
	}
	hc.MemorySwap = hc.Memory
	hc.RestartPolicy = container.RestartPolicy{Name: container.RestartPolicyDisabled}
	hc.DNS = nil
	for _, r := range proto.PreviewResolvers {
		hc.DNS = append(hc.DNS, netip.MustParseAddr(r))
	}
	hc.PortBindings = nil
	hc.PublishAllPorts = false
	hc.CapAdd = nil
	hc.Devices = nil
}

// copyFiles puts variables mounted as files into the container before it
// starts. They live in the container's own layer (Docker's root-only storage)
// and go away with it; they never appear in its environment. Missing parent
// folders are created; existing ones keep their permissions.
func (d *Driver) copyFiles(ctx context.Context, id string, files []proto.File) error {
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	made := map[string]bool{}
	for _, f := range files {
		p := path.Clean("/" + f.Path)
		var parents []string
		for dir := path.Dir(p); dir != "/"; dir = path.Dir(dir) {
			parents = append([]string{dir}, parents...)
		}
		for _, dir := range parents {
			if made[dir] {
				continue
			}
			made[dir] = true
			if _, err := d.c.ContainerStatPath(ctx, id, client.ContainerStatPathOptions{Path: dir}); err == nil {
				continue
			}
			if err := tw.WriteHeader(&tar.Header{Typeflag: tar.TypeDir, Name: strings.TrimPrefix(dir, "/") + "/", Mode: 0o755}); err != nil {
				return err
			}
		}
		mode := int64(f.Mode)
		if mode == 0 {
			mode = 0o444
		}
		if err := tw.WriteHeader(&tar.Header{Typeflag: tar.TypeReg, Name: strings.TrimPrefix(p, "/"), Mode: mode, Size: int64(len(f.Content))}); err != nil {
			return err
		}
		if _, err := tw.Write(f.Content); err != nil {
			return err
		}
	}
	if err := tw.Close(); err != nil {
		return err
	}
	_, err := d.c.CopyToContainer(ctx, id, client.CopyToContainerOptions{DestinationPath: "/", Content: &buf})
	if err != nil {
		return fmt.Errorf("could not put files in the container: %w", err)
	}
	return nil
}

// Start creates and starts one copy of s, named name. Docker restarts it if
// it stops, unless Stackstead stopped it.
func (d *Driver) Start(ctx context.Context, s proto.DesiredService, name string) (string, error) {
	id, err := d.create(ctx, s, name, s.Command, nil, true)
	if err != nil {
		return "", err
	}
	if _, err := d.c.ContainerStart(ctx, id, client.ContainerStartOptions{}); err != nil {
		_, _ = d.c.ContainerRemove(ctx, id, client.ContainerRemoveOptions{Force: true, RemoveVolumes: true})
		return "", fmt.Errorf("could not start %s: %w", name, err)
	}
	return id, nil
}

// inspectManaged inspects a container and refuses ones Stackstead did not create.
func (d *Driver) inspectManaged(ctx context.Context, id string) (container.InspectResponse, error) {
	in, err := d.c.ContainerInspect(ctx, id, client.ContainerInspectOptions{})
	if err != nil {
		return container.InspectResponse{}, err
	}
	if in.Container.Config == nil || in.Container.Config.Labels[LabelManaged] != "true" {
		return container.InspectResponse{}, fmt.Errorf("container %s: %w", strings.TrimPrefix(in.Container.Name, "/"), ErrNotManaged)
	}
	return in.Container, nil
}

// Stop sends the stop signal, waits up to grace, then kills the copy.
func (d *Driver) Stop(ctx context.Context, id string, grace time.Duration) error {
	if _, err := d.inspectManaged(ctx, id); err != nil {
		return err
	}
	secs := int((grace + time.Second - 1) / time.Second)
	_, err := d.c.ContainerStop(ctx, id, client.ContainerStopOptions{Timeout: &secs})
	return err
}

// Restart stops the copy (stop signal, up to grace, then kill) and starts the
// same container again, so its files are kept.
func (d *Driver) Restart(ctx context.Context, id string, grace time.Duration) error {
	in, err := d.inspectManaged(ctx, id)
	if err != nil {
		return err
	}
	if in.Config.Labels[proto.LabelPreview] == "true" {
		// A preview starts again only behind its walls, checked now.
		net := ""
		if in.HostConfig != nil {
			net = string(in.HostConfig.NetworkMode)
		}
		if net == "" || net == "host" || net == "default" || net == "bridge" {
			return fmt.Errorf("a preview runs only on its own network: %w", ErrPreviewUnwalled)
		}
		if err := d.previewWalls(ctx, net); err != nil {
			return err
		}
	}
	secs := int((grace + time.Second - 1) / time.Second)
	_, err = d.c.ContainerRestart(ctx, id, client.ContainerRestartOptions{Timeout: &secs})
	return err
}

// previewImageVolumes gives each folder a preview's image keeps (its
// VOLUME lines) that no mount covers a volume labelled as the preview's,
// rather than the unlabelled one Docker would make: it goes when the
// preview is deleted, and is never offered as another part's data (#1400,
// 7).
func (d *Driver) previewImageVolumes(ctx context.Context, image string, labels map[string]string, hc *container.HostConfig) error {
	in, err := d.c.ImageInspect(ctx, image)
	if err != nil {
		return fmt.Errorf("could not read the preview's image %s: %w", image, err)
	}
	if in.Config == nil {
		return nil
	}
	folders := make([]string, 0, len(in.Config.Volumes))
	for f := range in.Config.Volumes {
		folders = append(folders, f)
	}
	slices.Sort(folders)
	vl := map[string]string{LabelManaged: "true", proto.LabelPreview: "true"}
	if env := labels[proto.LabelEnvironment]; env != "" {
		vl[proto.LabelEnvironment] = env
	}
	for _, f := range folders {
		if slices.ContainsFunc(hc.Mounts, func(m mount.Mount) bool { return path.Clean(m.Target) == path.Clean(f) }) {
			continue
		}
		hc.Mounts = append(hc.Mounts, mount.Mount{Type: mount.TypeVolume, Target: f, VolumeOptions: &mount.VolumeOptions{Labels: maps.Clone(vl)}})
	}
	return nil
}

// RemoveWithVolumes deletes a copy and its anonymous volumes (docker rm
// -v). Named volumes are never removed by it (#227).
func (d *Driver) RemoveWithVolumes(ctx context.Context, id string) error {
	if _, err := d.inspectManaged(ctx, id); err != nil {
		return err
	}
	_, err := d.c.ContainerRemove(ctx, id, client.ContainerRemoveOptions{Force: true, RemoveVolumes: true})
	if cerrdefs.IsNotFound(err) {
		return nil
	}
	return err
}

// Remove deletes a stopped (or running) copy. Its volumes are kept.
func (d *Driver) Remove(ctx context.Context, id string) error {
	if _, err := d.inspectManaged(ctx, id); err != nil {
		return err
	}
	_, err := d.c.ContainerRemove(ctx, id, client.ContainerRemoveOptions{Force: true})
	if cerrdefs.IsNotFound(err) {
		return nil
	}
	return err
}

// RemoveNetwork deletes a network Stackstead made. One that is gone already is fine.
func (d *Driver) RemoveNetwork(ctx context.Context, name string) error {
	in, err := d.c.NetworkInspect(ctx, name, client.NetworkInspectOptions{})
	if cerrdefs.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if in.Network.Labels[LabelManaged] != "true" {
		return fmt.Errorf("network %s: %w", name, ErrNotManaged)
	}
	_, err = d.c.NetworkRemove(ctx, name, client.NetworkRemoveOptions{})
	return err
}

// RemovePreviews removes what deleted previews left on the server (#1306):
// each preview network not in keepNetworks that no container is on, with
// its firewall rules, and each preview volume not in keepVolumes (Docker
// refuses one a container still uses). Nothing of a preview environment in
// keepEnvironments goes, even unlisted (a stopped database's volume). Only what Stackstead made for a
// preview is ever touched: both labels are checked.
func (d *Driver) RemovePreviews(ctx context.Context, keepNetworks, keepVolumes, keepEnvironments map[string]bool) error {
	f := client.Filters{}.Add("label", LabelManaged+"=true").Add("label", proto.LabelPreview+"=true")
	var errs []error
	nets, err := d.c.NetworkList(ctx, client.NetworkListOptions{Filters: f})
	if err != nil {
		return err
	}
	for _, n := range nets.Items {
		if keepNetworks[n.Name] || keepEnvironments[n.Labels[proto.LabelEnvironment]] || n.Labels[LabelManaged] != "true" || n.Labels[proto.LabelPreview] != "true" {
			continue
		}
		in, err := d.c.NetworkInspect(ctx, n.Name, client.NetworkInspectOptions{})
		if err != nil {
			if !cerrdefs.IsNotFound(err) {
				errs = append(errs, err)
			}
			continue
		}
		if len(in.Network.Containers) > 0 {
			continue // its containers go first; the next heal takes it
		}
		if _, err := d.c.NetworkRemove(ctx, n.Name, client.NetworkRemoveOptions{}); err != nil && !cerrdefs.IsNotFound(err) {
			errs = append(errs, fmt.Errorf("could not remove preview network %s: %w", n.Name, err))
			continue
		}
		if d.Walls != nil {
			d.Walls.Remove(ctx, proto.PreviewBridge(n.Name))
		}
	}
	vols, err := d.c.VolumeList(ctx, client.VolumeListOptions{Filters: f})
	if err != nil {
		return errors.Join(append(errs, err)...)
	}
	for _, v := range vols.Items {
		if keepVolumes[v.Name] || keepEnvironments[v.Labels[proto.LabelEnvironment]] || v.Labels[LabelManaged] != "true" || v.Labels[proto.LabelPreview] != "true" {
			continue
		}
		if _, err := d.c.VolumeRemove(ctx, v.Name, client.VolumeRemoveOptions{}); err != nil && !cerrdefs.IsNotFound(err) && !cerrdefs.IsConflict(err) {
			errs = append(errs, fmt.Errorf("could not remove preview volume %s: %w", v.Name, err))
		}
	}
	return errors.Join(errs...)
}

// IdleNetworkAge is how old a network with no container must be before
// RemoveIdleNetworks takes it: a job makes a network, then starts its
// container on it, and the two must never be split by a clean-up.
const IdleNetworkAge = 10 * time.Minute

// RemoveIdleNetworks removes the networks Stackstead made for an app's
// environment (ss-env-) or for a restore's copies (ss-net-restore-) that are
// not in keep, have no container on them and are older than IdleNetworkAge
// (#2026). Each takes one of Docker's address pools, and a restore test's
// network was never removed: a server with daily restore tests ran out
// within weeks ("all predefined address pools have been fully subnetted").
// A preview's network is RemovePreviews' to take, and any other network is
// left alone. An environment's network is made again by its next start.
func (d *Driver) RemoveIdleNetworks(ctx context.Context, keep map[string]bool, now time.Time) (removed []string, err error) {
	nets, err := d.c.NetworkList(ctx, client.NetworkListOptions{Filters: client.Filters{}.Add("label", LabelManaged+"=true")})
	if err != nil {
		return nil, err
	}
	var errs []error
	for _, n := range nets.Items {
		if keep[n.Name] || n.Labels[LabelManaged] != "true" || n.Labels[proto.LabelPreview] == "true" ||
			!strings.HasPrefix(n.Name, "ss-env-") && !strings.HasPrefix(n.Name, "ss-net-restore-") {
			continue
		}
		in, err := d.c.NetworkInspect(ctx, n.Name, client.NetworkInspectOptions{})
		if err != nil {
			if !cerrdefs.IsNotFound(err) {
				errs = append(errs, err)
			}
			continue
		}
		if len(in.Network.Containers) > 0 || now.Sub(in.Network.Created) < IdleNetworkAge {
			continue
		}
		if _, err := d.c.NetworkRemove(ctx, n.Name, client.NetworkRemoveOptions{}); err != nil {
			// A container joined meanwhile: it stays, and the next pass looks again.
			if !cerrdefs.IsNotFound(err) && !cerrdefs.IsConflict(err) && !cerrdefs.IsPermissionDenied(err) {
				errs = append(errs, fmt.Errorf("could not remove unused network %s: %w", n.Name, err))
			}
			continue
		}
		removed = append(removed, n.Name)
	}
	return removed, errors.Join(errs...)
}

// Resolve returns the addresses of the running copies of one version (an
// upstream alias ss-<service>-<version>). It matches the copies' own names,
// which only Stackstead sets, never network aliases, which a service name can
// copy (#85). The web proxy runs on the host network, where Docker's DNS does
// not reach, so it needs this.
func (d *Driver) Resolve(ctx context.Context, alias string) ([]string, error) {
	res, err := d.c.ContainerList(ctx, client.ContainerListOptions{Filters: client.Filters{}.Add("label", LabelManaged+"=true")})
	if err != nil {
		return nil, err
	}
	var out []string
	for _, s := range res.Items {
		name := ""
		if len(s.Names) > 0 {
			name = strings.TrimPrefix(s.Names[0], "/")
		}
		rest, ok := strings.CutPrefix(name, alias+"-")
		if !ok || strings.Contains(rest, "-") || s.Labels[LabelOneOff] == "true" {
			continue
		}
		if _, _, ok := proto.ParseContainerName(name); !ok {
			continue
		}
		in, err := d.c.ContainerInspect(ctx, s.ID, client.ContainerInspectOptions{})
		if err != nil || in.Container.NetworkSettings == nil {
			continue
		}
		for _, ep := range in.Container.NetworkSettings.Networks {
			if ep != nil && ep.IPAddress.IsValid() {
				out = append(out, ep.IPAddress.String())
			}
		}
	}
	slices.Sort(out)
	return slices.Compact(out), nil
}

// List returns a service's copies (one-off runs excluded), or every managed
// copy when serviceID is empty.
func (d *Driver) List(ctx context.Context, serviceID string) ([]proto.ContainerState, error) {
	f := client.Filters{}.Add("label", LabelManaged+"=true")
	if serviceID != "" {
		f = f.Add("label", LabelService+"="+serviceID)
	}
	res, err := d.c.ContainerList(ctx, client.ContainerListOptions{All: true, Filters: f})
	if err != nil {
		return nil, err
	}
	var out []proto.ContainerState
	for _, s := range res.Items {
		if s.Labels[LabelOneOff] == "true" {
			continue
		}
		cs := proto.ContainerState{Image: s.Image, State: string(s.State), ServiceID: s.Labels[LabelService], CreatedAt: time.Unix(s.Created, 0)}
		if len(s.Names) > 0 {
			cs.Name = strings.TrimPrefix(s.Names[0], "/")
		}
		if in, err := d.c.ContainerInspect(ctx, s.ID, client.ContainerInspectOptions{}); err == nil {
			cs.Restarts = in.Container.RestartCount
			cs.AnonVolumes = anonMounts(in.Container.Mounts)
			if st := in.Container.State; st != nil {
				cs.ExitCode = st.ExitCode
				cs.StartedAt, _ = time.Parse(time.RFC3339Nano, st.StartedAt)
				if st.Health != nil {
					cs.Health = string(st.Health.Status)
					// The failing check's first line only (#1340).
					if st.Health.Status == container.Unhealthy && len(st.Health.Log) > 0 && st.Health.Log[len(st.Health.Log)-1] != nil {
						cs.HealthOutput = proto.HealthLine(st.Health.Log[len(st.Health.Log)-1].Output)
					}
				}
			}
		}
		out = append(out, cs)
	}
	slices.SortFunc(out, func(a, b proto.ContainerState) int { return strings.Compare(a.Name, b.Name) })
	return out, nil
}

// anonMounts are a container's anonymous volumes, by folder.
func anonMounts(ms []container.MountPoint) []proto.AnonMount {
	var out []proto.AnonMount
	for _, m := range ms {
		if m.Type == mount.TypeVolume && proto.IsAnonVolume(m.Name) {
			out = append(out, proto.AnonMount{Folder: m.Destination, Volume: m.Name})
		}
	}
	return out
}

// Usage returns a copy's CPU use (percent of one core) and memory in bytes,
// the way `docker stats` counts them.
func (d *Driver) Usage(ctx context.Context, id string) (float64, int64, error) {
	res, err := d.c.ContainerStats(ctx, id, client.ContainerStatsOptions{Stream: false, IncludePreviousSample: true})
	if err != nil {
		return 0, 0, err
	}
	defer func() { _ = res.Body.Close() }()
	var st container.StatsResponse
	if err := json.NewDecoder(res.Body).Decode(&st); err != nil {
		return 0, 0, err
	}
	var cpu float64
	cpuDelta := float64(st.CPUStats.CPUUsage.TotalUsage) - float64(st.PreCPUStats.CPUUsage.TotalUsage)
	sysDelta := float64(st.CPUStats.SystemUsage) - float64(st.PreCPUStats.SystemUsage)
	if cpuDelta > 0 && sysDelta > 0 {
		cpu = cpuDelta / sysDelta * float64(st.CPUStats.OnlineCPUs) * 100
	}
	mem := int64(st.MemoryStats.Usage) - int64(st.MemoryStats.Stats["inactive_file"])
	if mem < 0 {
		mem = int64(st.MemoryStats.Usage)
	}
	return cpu, mem, nil
}

// Stats reads a copy's use once: CPU as a share of the whole server, memory
// and its limit, and network and disk byte totals since the copy started.
func (d *Driver) Stats(ctx context.Context, id string) (proto.ContainerStats, error) {
	res, err := d.c.ContainerStats(ctx, id, client.ContainerStatsOptions{Stream: false, IncludePreviousSample: true})
	if err != nil {
		return proto.ContainerStats{}, err
	}
	defer func() { _ = res.Body.Close() }()
	var st container.StatsResponse
	if err := json.NewDecoder(res.Body).Decode(&st); err != nil {
		return proto.ContainerStats{}, err
	}
	var out proto.ContainerStats
	cpuDelta := float64(st.CPUStats.CPUUsage.TotalUsage) - float64(st.PreCPUStats.CPUUsage.TotalUsage)
	sysDelta := float64(st.CPUStats.SystemUsage) - float64(st.PreCPUStats.SystemUsage)
	if cpuDelta > 0 && sysDelta > 0 {
		out.CPUPct = cpuDelta / sysDelta * 100
	}
	out.MemBytes = int64(st.MemoryStats.Usage) - int64(st.MemoryStats.Stats["inactive_file"])
	if out.MemBytes < 0 {
		out.MemBytes = int64(st.MemoryStats.Usage)
	}
	out.MemLimitBytes = int64(st.MemoryStats.Limit)
	for _, n := range st.Networks {
		out.NetRxBytes += n.RxBytes
		out.NetTxBytes += n.TxBytes
	}
	for _, e := range st.BlkioStats.IoServiceBytesRecursive {
		switch strings.ToLower(e.Op) {
		case "read":
			out.DiskReadBytes += e.Value
		case "write":
			out.DiskWriteBytes += e.Value
		}
	}
	return out, nil
}

// address returns the copy's address on its first network.
func address(in container.InspectResponse) string {
	if in.NetworkSettings == nil {
		return ""
	}
	names := make([]string, 0, len(in.NetworkSettings.Networks))
	for n := range in.NetworkSettings.Networks {
		names = append(names, n)
	}
	slices.Sort(names)
	for _, n := range names {
		if ep := in.NetworkSettings.Networks[n]; ep != nil && ep.IPAddress.IsValid() {
			return ep.IPAddress.String()
		}
	}
	return ""
}

// Health waits until the copy passes hc, or fails when timeout passes or the
// copy stops. A zero timeout uses hc.Timeout, or 5 minutes.
func (d *Driver) Health(ctx context.Context, id string, hc proto.HealthCheck, timeout time.Duration) error {
	if timeout <= 0 {
		timeout = hc.Timeout
	}
	if timeout <= 0 {
		timeout = 5 * time.Minute
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	// A copy that exits (even one Docker restarts) fails the check at once.
	exited := make(chan int64, 1)
	go func() {
		w := d.c.ContainerWait(ctx, id, client.ContainerWaitOptions{Condition: container.WaitConditionNextExit})
		select {
		case r := <-w.Result:
			exited <- r.StatusCode
		case err := <-w.Error:
			// The inspect loop below still catches a copy that stopped.
			_ = err
		case <-ctx.Done():
		}
	}()

	httpc := &http.Client{Timeout: 2 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	var lastErr string
	for {
		in, err := d.inspectManaged(ctx, id)
		if err != nil && ctx.Err() == nil {
			return err
		}
		if err == nil {
			st := in.State
			if st == nil || !st.Running || st.Restarting {
				code := 0
				if st != nil {
					code = st.ExitCode
				}
				return fmt.Errorf("the copy stopped (exit code %d) before it was ready", code)
			}
			ok, why := d.probe(ctx, httpc, in, hc)
			if ok {
				return nil
			}
			lastErr = why
		}
		select {
		case code := <-exited:
			return fmt.Errorf("the copy stopped (exit code %d) before it was ready", code)
		case <-ctx.Done():
			return fmt.Errorf("%s within %s", healthFailure(hc, lastErr), timeout)
		case <-time.After(500 * time.Millisecond):
		}
	}
}

// healthFailure says plainly what did not happen.
func healthFailure(hc proto.HealthCheck, last string) string {
	var s string
	switch hc.Kind {
	case "http":
		s = fmt.Sprintf("did not answer on port %d at %s", hc.Port, hcPath(hc))
	case "tcp":
		s = fmt.Sprintf("did not accept connections on port %d", hc.Port)
	case "exec":
		s = fmt.Sprintf("health command %q did not succeed", strings.Join(hc.Command, " "))
	case "image":
		s = "the image's own health check did not pass"
	default:
		s = fmt.Sprintf("did not keep running for %s", StaysUpFor)
	}
	if last != "" {
		s += " (" + last + ")"
	}
	return s
}

func hcPath(hc proto.HealthCheck) string {
	if hc.Path == "" {
		return "/"
	}
	return hc.Path
}

// probe runs one health check attempt.
func (d *Driver) probe(ctx context.Context, httpc *http.Client, in container.InspectResponse, hc proto.HealthCheck) (bool, string) {
	switch hc.Kind {
	case "http", "tcp":
		ip := address(in)
		if ip == "" {
			return false, "the copy has no network address"
		}
		hostPort := net.JoinHostPort(ip, strconv.Itoa(hc.Port))
		if hc.Kind == "tcp" {
			c, err := (&net.Dialer{Timeout: 2 * time.Second}).DialContext(ctx, "tcp", hostPort)
			if err != nil {
				return false, ""
			}
			_ = c.Close()
			return true, ""
		}
		// The URL is built from parts, so nothing in the path can change the host (#84).
		p, query, _ := strings.Cut(hcPath(hc), "?")
		u := url.URL{Scheme: "http", Host: hostPort, Path: "/" + strings.TrimPrefix(p, "/"), RawQuery: query}
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
		// Host is localhost, not the copy's address: apps that answer only
		// their own names (Laravel's trusted hosts) also answer localhost (#727).
		req.Host = "localhost"
		resp, err := httpc.Do(req)
		if err != nil {
			return false, ""
		}
		_ = resp.Body.Close()
		if resp.StatusCode >= 200 && resp.StatusCode < 400 {
			return true, ""
		}
		return false, fmt.Sprintf("last answer was %d", resp.StatusCode)
	case "exec":
		code, err := d.execIn(ctx, in.ID, hc.Command)
		if err != nil || code != 0 {
			return false, ""
		}
		return true, ""
	case "image":
		if in.State.Health == nil {
			return d.staysUp(in)
		}
		return in.State.Health.Status == container.Healthy, ""
	default:
		return d.staysUp(in)
	}
}

func (d *Driver) staysUp(in container.InspectResponse) (bool, string) {
	started, err := time.Parse(time.RFC3339Nano, in.State.StartedAt)
	return err == nil && time.Since(started) >= StaysUpFor, ""
}

// execIn runs a command inside a running copy and returns its exit code.
func (d *Driver) execIn(ctx context.Context, id string, cmd []string) (int, error) {
	ex, err := d.c.ExecCreate(ctx, id, client.ExecCreateOptions{Cmd: cmd})
	if err != nil {
		return -1, err
	}
	if _, err := d.c.ExecStart(ctx, ex.ID, client.ExecStartOptions{Detach: true}); err != nil {
		return -1, err
	}
	for {
		st, err := d.c.ExecInspect(ctx, ex.ID, client.ExecInspectOptions{})
		if err != nil {
			return -1, err
		}
		if !st.Running {
			return st.ExitCode, nil
		}
		select {
		case <-ctx.Done():
			return -1, ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
	}
}

// Exec runs cmd once in a new copy of image with s's variables, files,
// network and volumes, then removes it. It returns the combined output and
// the exit code. Release steps and scheduled jobs use it.
func (d *Driver) Exec(ctx context.Context, image string, s proto.DesiredService, cmd []string, timeout time.Duration) (string, int, error) {
	s.Image = image
	s.Ports = nil // a one-off copy never takes the service's published ports
	id, err := d.create(ctx, s, "", cmd, map[string]string{LabelOneOff: "true"}, false)
	if err != nil {
		return "", -1, err
	}
	defer func() {
		// Its anonymous volumes go with it (#227); named volumes stay.
		_, _ = d.c.ContainerRemove(context.WithoutCancel(ctx), id, client.ContainerRemoveOptions{Force: true, RemoveVolumes: true})
	}()

	wctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	w := d.c.ContainerWait(wctx, id, client.ContainerWaitOptions{Condition: container.WaitConditionNextExit})
	if _, err := d.c.ContainerStart(ctx, id, client.ContainerStartOptions{}); err != nil {
		return "", -1, fmt.Errorf("could not start the command: %w", err)
	}
	code := -1
	var waitErr error
	select {
	case r := <-w.Result:
		code = int(r.StatusCode)
	case err := <-w.Error:
		waitErr = err
	case <-wctx.Done():
		waitErr = wctx.Err()
	}
	out := d.output(context.WithoutCancel(ctx), id)
	if waitErr != nil {
		if wctx.Err() != nil && ctx.Err() == nil {
			return out, -1, fmt.Errorf("the command did not finish within %s", timeout)
		}
		return out, -1, waitErr
	}
	// Killed for memory is said as that, with its cap, not as a bare exit
	// code (#1976).
	if code != 0 && d.killedForMemory(ctx, id, code, s.MemoryBytes > 0) {
		return out, code, &ExitError{Code: code, OutOfMemory: true, Memory: s.MemoryBytes}
	}
	return out, code, nil
}

// output reads everything a stopped copy wrote, stdout and stderr together.
// Lines keep their order within each stream; Docker does not fix the order
// between the two.
func (d *Driver) output(ctx context.Context, id string) string {
	r, err := d.c.ContainerLogs(ctx, id, client.ContainerLogsOptions{ShowStdout: true, ShowStderr: true})
	if err != nil {
		return ""
	}
	defer func() { _ = r.Close() }()
	var buf bytes.Buffer
	var mu sync.Mutex
	w := lockedWriter{&buf, &mu}
	_, _ = stdcopy.StdCopy(w, w, r)
	return buf.String()
}

type lockedWriter struct {
	w  io.Writer
	mu *sync.Mutex
}

func (l lockedWriter) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.w.Write(p)
}

// Logs streams a copy's output from since (all of it when zero). With
// follow, the channel stays open until ctx ends or the copy is removed.
func (d *Driver) Logs(ctx context.Context, id string, since time.Time, follow bool) (<-chan proto.LogLine, error) {
	return d.logs(ctx, id, since, follow, "")
}

// LogsTail streams only the last n lines of a copy's output: what a copy
// that stopped is remembered by (#960), without reading a long log whole.
func (d *Driver) LogsTail(ctx context.Context, id string, n int) (<-chan proto.LogLine, error) {
	return d.logs(ctx, id, time.Time{}, false, strconv.Itoa(n))
}

func (d *Driver) logs(ctx context.Context, id string, since time.Time, follow bool, tail string) (<-chan proto.LogLine, error) {
	in, err := d.inspectManaged(ctx, id)
	if err != nil {
		return nil, err
	}
	name := strings.TrimPrefix(in.Name, "/")
	opts := client.ContainerLogsOptions{ShowStdout: true, ShowStderr: true, Timestamps: true, Follow: follow}
	if tail != "" {
		opts.Tail = tail
	}
	if !since.IsZero() {
		opts.Since = fmt.Sprintf("%d.%09d", since.Unix(), since.Nanosecond())
	}
	r, err := d.c.ContainerLogs(ctx, id, opts)
	if err != nil {
		return nil, err
	}
	out := make(chan proto.LogLine, 64)
	outR, outW := io.Pipe()
	errR, errW := io.Pipe()
	go func() {
		_, err := stdcopy.StdCopy(outW, errW, r)
		_ = outW.CloseWithError(err)
		_ = errW.CloseWithError(err)
		_ = r.Close()
	}()
	var wg sync.WaitGroup
	scan := func(stream string, src io.Reader) {
		defer wg.Done()
		readLines(src, stream, name, func(line proto.LogLine) bool {
			select {
			case out <- line:
				return true
			case <-ctx.Done():
				return false
			}
		})
	}
	wg.Add(2)
	go scan("stdout", outR)
	go scan("stderr", errR)
	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(out)
		close(done)
	}()
	go func() {
		select {
		case <-ctx.Done():
		case <-done:
		}
		_ = r.Close()
		// Unblock the scanners if they are still reading.
		_ = outR.Close()
		_ = errR.Close()
	}()
	return out, nil
}

// Address returns a copy's address on its network.
func (d *Driver) Address(ctx context.Context, id string) (string, error) {
	in, err := d.inspectManaged(ctx, id)
	if err != nil {
		return "", err
	}
	return address(in), nil
}

// Listening returns the TCP ports a copy's process listens on, read from the
// host's /proc for the copy's main process (so it works for any image, with
// no tools inside it). The helper runs as root on the host, where this works.
func (d *Driver) Listening(ctx context.Context, id string) ([]int, error) {
	in, err := d.inspectManaged(ctx, id)
	if err != nil {
		return nil, err
	}
	if in.State == nil || in.State.Pid == 0 {
		return nil, errors.New("the copy is not running")
	}
	var ports []int
	for _, f := range []string{"tcp", "tcp6"} {
		b, err := os.ReadFile(fmt.Sprintf("/proc/%d/net/%s", in.State.Pid, f))
		if err != nil {
			continue
		}
		ports = append(ports, listenPorts(string(b))...)
	}
	slices.Sort(ports)
	return slices.Compact(ports), nil
}

// listenPorts reads the listening ports from a /proc/net/tcp table.
func listenPorts(table string) []int {
	var out []int
	for _, line := range strings.Split(table, "\n")[1:] {
		f := strings.Fields(line)
		if len(f) < 4 || f[3] != "0A" { // 0A is LISTEN
			continue
		}
		_, port, ok := strings.Cut(f[1], ":")
		if !ok {
			continue
		}
		if n, err := strconv.ParseUint(port, 16, 16); err == nil {
			out = append(out, int(n))
		}
	}
	return out
}
