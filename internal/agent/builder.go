// The builder: one BuildKit container per server that every image build runs
// in. The container holds the server's build limits (CPUs, memory, and a
// cache that cleans itself), so a build can never take the server away from
// the apps it runs. Builds take turns in slots; recreating the container,
// the nightly clean-up and clearing the cache each wait until no build runs.
package agent

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"

	"github.com/moby/buildkit/client"
	"github.com/shirou/gopsutil/v4/disk"
)

const (
	// BuilderName is the builder's container name and its service id. The
	// reconciler never heals, reports or removes it.
	BuilderName = "stackstead-builder"
	// BuildkitImage is the BuildKit the builder runs. Renovate proposes
	// newer releases once they are 7 days old.
	BuildkitImage = "moby/buildkit:v0.34.1"
	// LabelBuilderSpec is the container label that says which image, limits
	// and settings a builder was made with.
	LabelBuilderSpec = "stackstead.spec"

	builderVolume     = "stackstead-buildkit" // BuildKit's state: the build cache
	builderStatePath  = "/var/lib/buildkit"
	builderConfigPath = "/etc/buildkit/buildkitd.toml"

	// cacheKeep is how long an unused layer stays in the build cache.
	cacheKeep = 14 * 24 * time.Hour
	// minFreeForBuild is the free disk a build needs, or a tenth of the disk
	// when that is less.
	minFreeForBuild = 2 * bytesPerGB
	bytesPerGB      = int64(1) << 30

	builderStopGrace = 10 * time.Second
	builderStartWait = 30 * time.Second
	pruneHour        = 4 // the nightly clean-up runs at 04:00
)

// BuilderDriver is what the builder needs from Docker on top of Driver. The
// builder is the one privileged container Stackstead runs, so it has its own
// way in: nothing in a desired state can ask for one.
type BuilderDriver interface {
	Driver
	// StartBuilder creates and starts the builder container: privileged,
	// with s.CPU and s.MemoryBytes as hard limits, no swap beyond its
	// memory, a low share of CPU and disk when the server is busy, and no
	// restart policy (the helper restarts it).
	StartBuilder(ctx context.Context, s proto.DesiredService, name string) (string, error)
	// BuilderState reads the container's state by name. A container that
	// does not exist is not an error.
	BuilderState(ctx context.Context, name string) (proto.BuilderState, error)
	// Dial runs cmd inside the container and returns its input and output
	// as a connection.
	Dial(ctx context.Context, name string, cmd []string) (net.Conn, error)
	// LoadImage adds the images in a docker save archive to Docker, with
	// their tags.
	LoadImage(ctx context.Context, archive io.Reader) error
	// ImageID is the ID of the image a tag names.
	ImageID(ctx context.Context, ref string) (string, error)
	// SaveImage, TagImage and LayerChains copy images between servers (ImageStore).
	SaveImage(ctx context.Context, ref string) (io.ReadCloser, error)
	TagImage(ctx context.Context, id, tag string) error
	LayerChains(ctx context.Context) ([]string, error)
	// PushImage pushes the image local to a registry as remote, with auth
	// for that push only. A tag already in the registry, or :latest, is refused.
	PushImage(ctx context.Context, local, remote string, auth proto.RegistryAuth) error
}

// Kit is the part of BuildKit the builder's clean-ups use.
type Kit interface {
	// Used is the size of the build cache in bytes.
	Used(ctx context.Context) (int64, error)
	// Prune removes build cache nothing used for olderThan (0 means all of
	// it) and returns the bytes freed. It never removes an image.
	Prune(ctx context.Context, olderThan time.Duration) (int64, error)
	Close() error
}

// Builder runs and guards the server's builder container.
type Builder struct {
	Driver BuilderDriver
	Limits proto.BuildLimits // what builds may use; no memory or cache means this server does not build
	Server string            // the server's name, for messages
	// Disk measures the disk Docker stores its data on. The default reads
	// the system disk.
	Disk func() (free, total int64, err error)
	// Kit opens BuildKit in the running builder. The default goes through Client.
	Kit  func(ctx context.Context) (Kit, error)
	Logf func(string, ...any)
	// OldDocker is true on Docker 27 and older, where the helper also
	// removes layers unused for 14 days every night at 04:00.
	OldDocker bool
	// WorkDir is where checkouts go while they build; the system's temporary
	// folder when empty.
	WorkDir string
	// Railpack builds apps without a Dockerfile; nil keeps it under WorkDir.
	Railpack *Railpack
	// Solve builds an image from a checkout and adds it to Docker under its
	// tag, writing progress lines to line. The default runs BuildKit in the
	// builder container.
	Solve func(ctx context.Context, req ImageBuild, line func(string)) error
	// Name and Volume are the builder container's name and the volume of its
	// cache: BuilderName and stackstead-buildkit when empty. Tests set them
	// so they leave a real builder alone.
	Name, Volume string
	// Network, when set, makes this the preview builder (#1306, decision
	// 0019 "Builds"): its container is only on this preview network, made
	// IPv4-only and walled off like a preview's before it starts, with the
	// pinned resolvers; its cache volume is a preview's. NewPreviewBuilder
	// sets it.
	Network string
	// MeasureBackoff is how long the cache measurement waits after one that
	// failed (the builder not running, BuildKit not answering): five minutes
	// when zero. Without it every metrics tick opens BuildKit again (#957).
	MeasureBackoff time.Duration

	mu           sync.Mutex
	wake         chan struct{} // closed, and replaced, each time a build or a clean-up ends
	running      int           // builds holding a slot
	excl         bool          // a recreate or a clean-up has the builder to itself
	exclWaiting  int           // recreates and clean-ups waiting for the builds to end
	tainted      bool          // the container ran out of memory: recreate it before the next build
	kicking      bool          // a background Ensure runs
	off          bool          // builds are turned off on this server (#780)
	kickAgain    bool          // and another was asked for meanwhile
	measuring    bool          // a background cache measurement runs
	used         int64         // the build cache's size when last measured
	measured     bool          // the cache was measured and no build has ended since; false at start, so a restarted helper measures once (#929)
	gen          int           // counts builds and clean-ups that changed the cache; a measurement started before one is out of date (#957)
	retryAt      time.Time     // no new measurement before this, after one failed
	lastPruneDay string        // the day of the last nightly clean-up
	dirty        bool          // the cache may hold an outside build's (or a helper before this one's): emptied before the next preview build
	walled       bool          // the preview builder's network was walled since this helper started: Heal keeps it so
}

// sentence is an error that is already a plain sentence for the person
// reading it.
type sentence string

func (s sentence) Error() string { return string(s) }

// Set gives the builder the limits and the server name the control server
// sent. Nil limits mean this server does not build. The container follows at
// the next Ensure, once no build runs.
func (b *Builder) Set(limits *proto.BuildLimits, server string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if limits == nil {
		b.Limits = proto.BuildLimits{}
	} else {
		b.Limits = *limits
	}
	if server != "" {
		b.Server = server
	}
}

func (b *Builder) settings() (proto.BuildLimits, string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	server := b.Server
	if server == "" {
		server = "This server"
	}
	return b.Limits, server
}

// buildsOn reports whether limits let a server build at all.
func buildsOn(l proto.BuildLimits) bool { return l.MemoryBytes > 0 && l.CacheBytes > 0 }

// notBuilding is what a build is refused with on a server where builds are
// turned off (#780).
func notBuilding(server string) error {
	return sentence(server + " does not build images: builds are turned off here. Build the image elsewhere, with GitHub Actions or on another server, and deploy that, or turn builds on in this server's Settings.")
}

// refused is why a build cannot run now: builds are off, or the server's
// limits have not arrived yet. The caller has seen !buildsOn(limits).
func (b *Builder) refused(server string) error {
	b.mu.Lock()
	off := b.off
	b.mu.Unlock()
	if off {
		return notBuilding(server)
	}
	return notSetUp(server)
}

// SetOff says whether builds are turned off on this server (#780). Like Set,
// it takes effect at the next Ensure.
func (b *Builder) SetOff(off bool) {
	b.mu.Lock()
	b.off = off
	b.mu.Unlock()
}

// Off says whether builds are turned off on this server (#780).
func (b *Builder) Off() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.off
}

// dropVolume removes the build cache's volume (#2057): with builds turned
// off nothing builds from it again, so the cache only holds disk. Turning
// builds on again starts from an empty cache. A volume already gone is done.
func (b *Builder) dropVolume(ctx context.Context) error {
	rv, ok := b.Driver.(interface {
		RemoveVolume(ctx context.Context, name string) error
	})
	if !ok {
		return nil
	}
	return rv.RemoveVolume(ctx, b.volume())
}

func notSetUp(server string) error {
	return sentence(server + " is not set up for builds yet. Try again in a minute; the control server sends its build limits when the helper connects.")
}

func (b *Builder) logf(format string, args ...any) {
	if b.Logf != nil {
		b.Logf(format, args...)
	}
}

// builderConfig writes BuildKit's settings file for limits: clean-up on,
// first whatever nothing used for 14 days, then the oldest layers until the
// cache fits its cap and a fifth of the disk is free. CPUs, memory and slots
// are not BuildKit settings; the container and the helper hold those.
func builderConfig(l proto.BuildLimits) string {
	return "# Written by the Stackstead helper. Changes here are overwritten.\n" +
		"[worker.oci]\n" +
		"  gc = true\n" +
		"\n" +
		"  [[worker.oci.gcpolicy]]\n" +
		"    all = true\n" +
		"    keepDuration = \"" + strconv.Itoa(int(cacheKeep/time.Hour)) + "h\"\n" +
		"\n" +
		"  [[worker.oci.gcpolicy]]\n" +
		"    all = true\n" +
		"    maxUsedSpace = \"" + strconv.FormatInt(l.CacheBytes, 10) + "\"\n" +
		"    minFreeSpace = \"20%\"\n"
}

// sizeWords writes a number of bytes the way the dashboard does: 12 GB, 1.4 GB.
func sizeWords(bytes int64) string {
	gb := float64(bytes) / float64(bytesPerGB)
	return strconv.FormatFloat(float64(int64(gb*10+0.5))/10, 'f', -1, 64) + " GB"
}

// BuilderSpec is the builder container for limits: the image, the hard
// limits, the settings file and the volume its cache lives in. Its spec label changes with the
// image, the CPUs, the memory and the settings file, and with nothing else:
// the number of slots is the helper's own business.
func BuilderSpec(l proto.BuildLimits) proto.DesiredService {
	config := builderConfig(l)
	sum := sha256.Sum256([]byte(BuildkitImage + "\n" + strconv.FormatFloat(l.CPU, 'f', -1, 64) + "\n" + strconv.FormatInt(l.MemoryBytes, 10) + "\n" + config))
	return proto.DesiredService{
		ID: BuilderName, Name: BuilderName, Image: BuildkitImage, Replicas: 1,
		CPU: l.CPU, MemoryBytes: l.MemoryBytes,
		Files:   []proto.File{{Path: builderConfigPath, Content: []byte(config), Mode: 0o444}},
		Volumes: []proto.Mount{{Volume: builderVolume, Path: builderStatePath}},
		Labels:  map[string]string{LabelBuilderSpec: hex.EncodeToString(sum[:8])},
	}
}

// name is the builder container's name.
func (b *Builder) name() string { return cmp.Or(b.Name, BuilderName) }

// volume is the volume the build cache lives in.
func (b *Builder) volume() string { return cmp.Or(b.Volume, builderVolume) }

// spec is BuilderSpec with this builder's volume (and, for the preview
// builder, its network).
func (b *Builder) spec(l proto.BuildLimits) proto.DesiredService {
	s := BuilderSpec(l)
	s.Volumes[0].Volume = b.volume()
	if b.Network != "" {
		s.Network, s.PreviewBuilder = b.Network, true
	}
	return s
}

// The preview builder's container, cache volume and network (#1306).
const (
	PreviewBuilderName    = "stackstead-buildkit-previews"
	PreviewBuilderNetwork = "stackstead-previews-build"
)

// NewPreviewBuilder is the server's preview builder: its own BuildKit
// container and cache, never shared with the app builder, on its own
// walled network. Its limits follow the app builder's (PreviewLimits).
func NewPreviewBuilder(d BuilderDriver, logf func(string, ...any)) *Builder {
	// Dirty from the start: the cache outlives the helper, and a helper
	// that stopped during or after an outside build can't know it was
	// emptied, so the first preview build empties it.
	return &Builder{Driver: d, Logf: logf, Name: PreviewBuilderName, Volume: PreviewBuilderName, Network: PreviewBuilderNetwork, dirty: true}
}

// PreviewLimits are the preview builder's limits on a server whose app
// builder has l: one build at a time, at most 1 GB and one CPU, a 5 GB
// cache. A server that doesn't build builds no preview either.
func PreviewLimits(l *proto.BuildLimits) *proto.BuildLimits {
	if l == nil || !buildsOn(*l) {
		return nil
	}
	return &proto.BuildLimits{CPU: min(cmp.Or(l.CPU, 1), 1), MemoryBytes: min(l.MemoryBytes, proto.PreviewBuilderMemoryBytes),
		CacheBytes: min(l.CacheBytes, proto.PreviewBuilderCacheBytes), Slots: 1}
}

// signal wakes everyone waiting for a build or a clean-up to end. The caller
// holds b.mu.
func (b *Builder) signal() {
	if b.wake != nil {
		close(b.wake)
	}
	b.wake = make(chan struct{})
}

// waiter is the channel the next signal closes. The caller holds b.mu.
func (b *Builder) waiter() <-chan struct{} {
	if b.wake == nil {
		b.wake = make(chan struct{})
	}
	return b.wake
}

// exclusive waits until no build runs and nothing else has the builder to
// itself, then takes it. Builds that arrive meanwhile wait behind it, so a
// busy server cannot put a clean-up off for ever.
func (b *Builder) exclusive(ctx context.Context) (func(), error) {
	b.mu.Lock()
	b.exclWaiting++
	for b.excl || b.running > 0 {
		ch := b.waiter()
		b.mu.Unlock()
		select {
		case <-ch:
		case <-ctx.Done():
			b.mu.Lock()
			b.exclWaiting--
			b.signal()
			b.mu.Unlock()
			return nil, ctx.Err()
		}
		b.mu.Lock()
	}
	b.exclWaiting--
	b.excl = true
	b.mu.Unlock()
	return func() {
		b.mu.Lock()
		b.excl = false
		b.signal()
		b.mu.Unlock()
	}, nil
}

// current reports whether the builder container is the one spec asks for:
// there, running, made with the same limits and not out of memory.
func (b *Builder) current(ctx context.Context, spec proto.DesiredService) (bool, proto.BuilderState, error) {
	st, err := b.Driver.BuilderState(ctx, b.name())
	if err != nil {
		return false, st, err
	}
	b.mu.Lock()
	if st.Exists && st.OutOfMemory {
		b.tainted = true
	}
	tainted := b.tainted
	b.mu.Unlock()
	return st.Exists && st.Running && !tainted && st.Spec == spec.Labels[LabelBuilderSpec], st, nil
}

// Ensure makes the builder container match the limits: it creates it,
// recreates it after a limit change or after it ran out of memory, and
// removes it on a server that does not build. Anything that replaces the
// container waits until no build runs.
func (b *Builder) Ensure(ctx context.Context) error {
	limits, server := b.settings()
	if b.Network != "" && buildsOn(limits) {
		// The preview builder's walls are checked again before each build,
		// and put back if something removed them.
		if err := b.wall(ctx); err != nil {
			return fmt.Errorf("the preview builder on %s can't be closed off: %w", server, err)
		}
	}
	if buildsOn(limits) {
		if ok, _, err := b.current(ctx, b.spec(limits)); err != nil || ok {
			return err
		}
	} else if st, err := b.Driver.BuilderState(ctx, b.name()); err != nil || !st.Exists {
		if err == nil && b.Off() {
			// No builder, and builds are off: no cache is left behind (#2057).
			return b.dropVolume(ctx)
		}
		return err
	}
	release, err := b.exclusive(ctx)
	if err != nil {
		return err
	}
	defer release()
	return b.settle(ctx)
}

// settle does Ensure's work. The caller has the builder to itself.
func (b *Builder) settle(ctx context.Context) error {
	limits, server := b.settings() // again: they may have changed while waiting
	if !buildsOn(limits) {
		st, err := b.Driver.BuilderState(ctx, b.name())
		if err != nil {
			return err
		}
		if st.Exists {
			if err := b.discard(ctx); err != nil {
				return err
			}
		}
		if b.Off() {
			// Turned off, not only waiting for its limits: its cache goes too (#2057).
			return b.dropVolume(ctx)
		}
		return nil
	}
	spec := b.spec(limits)
	ok, st, err := b.current(ctx, spec)
	if err != nil || ok {
		return err
	}
	if st.Exists {
		if err := b.discard(ctx); err != nil {
			return err
		}
	}
	var labels map[string]string
	if b.Network != "" {
		// Walls first: the preview builder never starts without them.
		labels = map[string]string{proto.LabelPreview: "true"}
		if err := b.wall(ctx); err != nil {
			return fmt.Errorf("the preview builder on %s can't be closed off: %w", server, err)
		}
	}
	if err := b.Driver.EnsureVolume(ctx, b.volume(), labels); err != nil {
		return err
	}
	if _, err := b.Driver.StartBuilder(ctx, spec, b.name()); err != nil {
		// Usually the image is missing: fetch it, then try once more.
		if perr := b.Driver.Pull(ctx, BuildkitImage, nil); perr != nil {
			return fmt.Errorf("could not start the builder on %s: %w", server, perr)
		}
		if _, err := b.Driver.StartBuilder(ctx, spec, b.name()); err != nil {
			return fmt.Errorf("could not start the builder on %s: %w", server, err)
		}
	}
	b.mu.Lock()
	b.tainted = false
	b.mu.Unlock()

	// BuildKit takes a moment to listen. Its first answer is the cache size.
	deadline := time.Now().Add(builderStartWait)
	for {
		gen := b.generation()
		used, err := b.measure(ctx)
		if err == nil {
			b.remember(used, gen)
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("the builder on %s did not answer within %s: %w", server, builderStartWait, err)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
	}
}

// wall makes the preview builder's network and its walls, or puts the walls
// back.
func (b *Builder) wall(ctx context.Context) error {
	if err := b.Driver.EnsureNetwork(ctx, b.Network, map[string]string{proto.LabelPreview: "true"}); err != nil {
		return err
	}
	b.mu.Lock()
	b.walled = true
	b.mu.Unlock()
	return nil
}

// Rewall is Heal's check of the preview builder (owner's review of #1401,
// 2): once its network has been walled, or its container is there from an
// earlier run of the helper, every heal (and so every lost wall,
// such as a firewalld reload) puts the walls back. When they can't be, the
// builder container is stopped and removed, with any build in it: it never
// keeps running unwalled. The next preview build makes it again, walls
// first, or is refused.
func (b *Builder) Rewall(ctx context.Context) error {
	b.mu.Lock()
	walled := b.walled
	b.mu.Unlock()
	if b.Network == "" {
		return nil
	}
	if !walled {
		// A builder container left by an earlier run of the helper is
		// walled now, at the first heal, not at the next preview build
		// (owner's review of #1403, 4).
		st, err := b.Driver.BuilderState(ctx, b.name())
		if err != nil {
			return fmt.Errorf("could not check the preview builder: %w", err)
		}
		if !st.Exists {
			return nil
		}
	}
	err := b.wall(ctx)
	if err == nil {
		return nil
	}
	if st, serr := b.Driver.BuilderState(ctx, b.name()); serr != nil || st.Exists {
		if derr := b.discard(ctx); derr != nil {
			err = errors.Join(err, derr)
		}
	}
	return fmt.Errorf("the preview builder's walls can't be put back, so it was stopped: %w", err)
}

// discard stops and removes the builder container. Its cache stays in the
// volume.
func (b *Builder) discard(ctx context.Context) error {
	_ = b.Driver.Stop(ctx, b.name(), builderStopGrace)
	return b.Driver.Remove(ctx, b.name())
}

// Kick runs Ensure in the background, one at a time, so healing never waits
// for a build to finish.
func (b *Builder) Kick(ctx context.Context) {
	b.mu.Lock()
	if b.kicking {
		b.kickAgain = true
		b.mu.Unlock()
		return
	}
	b.kicking = true
	b.mu.Unlock()
	go func() {
		for {
			if err := b.Ensure(ctx); err != nil && ctx.Err() == nil {
				b.logf("Could not get the builder ready: %v", err)
			}
			b.mu.Lock()
			if !b.kickAgain {
				b.kicking = false
				b.mu.Unlock()
				return
			}
			b.kickAgain = false
			b.mu.Unlock()
		}
	}()
}

// Slot waits for a free build slot, with the builder ready and enough free
// disk, and returns the function that gives the slot back. At most
// Limits.Slots builds hold one at a time. A build is refused, without
// keeping a slot, when the server does not build or its disk is nearly full.
func (b *Builder) Slot(ctx context.Context) (func(), error) {
	for {
		limits, server := b.settings()
		if !buildsOn(limits) {
			return nil, b.refused(server)
		}
		if err := b.Ensure(ctx); err != nil {
			return nil, err
		}
		b.mu.Lock()
		if !b.excl && b.exclWaiting == 0 && !b.tainted && b.running < max(b.Limits.Slots, 1) {
			b.running++
			b.mu.Unlock()
			break
		}
		ch := b.waiter()
		b.mu.Unlock()
		select {
		case <-ch:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	var once sync.Once
	release := func() {
		once.Do(func() {
			b.mu.Lock()
			b.running--
			b.measured = false      // a build changed the cache: measure it again
			b.retryAt = time.Time{} // and a build that ends clears a failed measurement's wait, so a new size is not held for minutes
			b.gen++
			b.signal()
			b.mu.Unlock()
		})
	}
	if err := b.FreeSpaceOK(); err != nil {
		release()
		return nil, err
	}
	return release, nil
}

// FreeSpaceOK refuses a build when the disk has less than 2 GiB free, or
// less than a tenth of a small disk. A disk that cannot be measured does not
// stop builds.
func (b *Builder) FreeSpaceOK() error {
	_, server := b.settings()
	measure := b.Disk
	if measure == nil {
		measure = systemDisk
	}
	free, total, err := measure()
	if err != nil {
		b.logf("Could not measure free disk space before a build: %v", err)
		return nil
	}
	need := min(minFreeForBuild, total/10)
	if free >= need {
		return nil
	}
	return sentence(server + " has " + sizeWords(free) + " free; builds need at least " + sizeWords(need) +
		". Clear the build cache from the server's page, or free space.")
}

// systemDisk measures the system disk, where Docker keeps its data unless
// someone moved it.
func systemDisk() (free, total int64, err error) {
	du, err := disk.Usage("/")
	if err != nil {
		return 0, 0, err
	}
	return int64(du.Free), int64(du.Total), nil
}

// Explain turns a failed build's error into the plain reason when the
// builder ran out of memory: every build running at that moment failed for
// it, whatever its own error says. Other errors come back unchanged. The
// builder is replaced before the next build starts.
func (b *Builder) Explain(ctx context.Context, err error) error {
	if err == nil {
		return nil
	}
	limits, server := b.settings()
	b.mu.Lock()
	tainted := b.tainted
	b.mu.Unlock()
	if !tainted {
		// The build's own context may be over already.
		sctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		st, serr := b.Driver.BuilderState(sctx, b.name())
		cancel()
		if serr != nil || !st.Exists || !st.OutOfMemory {
			return err
		}
		b.mu.Lock()
		b.tainted = true
		b.mu.Unlock()
	}
	return sentence("The build ran out of memory (" + sizeWords(limits.MemoryBytes) + " for builds on " + server +
		"). Raise build memory in the server's settings, or build fewer images at once.")
}

// PruneByAge removes build cache nothing used for 14 days. It waits until no
// build runs, and does nothing when the builder is not running.
func (b *Builder) PruneByAge(ctx context.Context) error {
	release, err := b.exclusive(ctx)
	if err != nil {
		return err
	}
	defer release()
	st, err := b.Driver.BuilderState(ctx, b.name())
	if err != nil || !st.Running {
		return err
	}
	_, err = b.prune(ctx, cacheKeep)
	return err
}

// Tick starts the nightly clean-up when it is due: at 04:00 on Docker 27 and
// older, once a night. The reconciler's loop calls it every second.
func (b *Builder) Tick(ctx context.Context, now time.Time) {
	if !b.OldDocker || now.Hour() != pruneHour {
		return
	}
	day := now.Format(time.DateOnly)
	b.mu.Lock()
	due := b.lastPruneDay != day
	b.lastPruneDay = day
	b.mu.Unlock()
	if !due {
		return
	}
	go func() {
		if err := b.PruneByAge(ctx); err != nil && ctx.Err() == nil {
			b.logf("Could not clean up the build cache: %v", err)
		}
	}()
}

// Clear empties the build cache and returns the bytes freed. It waits for
// running builds to finish, keeps the builder container, and removes no
// image. With builds turned off there is no builder: it removes the cache's
// volume, if one was left, and returns 0 (the caller knows its size, #2057).
func (b *Builder) Clear(ctx context.Context) (int64, error) {
	limits, server := b.settings()
	if !buildsOn(limits) {
		if b.Off() {
			return 0, b.dropVolume(ctx)
		}
		return 0, b.refused(server)
	}
	release, err := b.exclusive(ctx)
	if err != nil {
		return 0, err
	}
	defer release()
	if err := b.settle(ctx); err != nil {
		return 0, err
	}
	return b.prune(ctx, 0)
}

// dropCache empties the build cache after an outside pull request's build
// (#1306), so nothing it wrote is read by another. The caller holds the
// preview builder's one slot, so no other build is using the cache.
func (b *Builder) dropCache(ctx context.Context, line func(string)) {
	if _, err := b.prune(ctx, 0); err != nil {
		b.logf("Could not empty the preview builder's cache: %v", err)
		line("Warning: the preview builder's cache could not be emptied; it is emptied before the next preview build.")
		b.mu.Lock()
		b.dirty = true
		b.mu.Unlock()
	}
}

// markDirty makes the next clean empty the cache.
func (b *Builder) markDirty() {
	b.mu.Lock()
	b.dirty = true
	b.mu.Unlock()
}

// clean empties the cache when it may hold what another build must not
// read (an outside build's, or anything from before the helper started),
// before the next build. The caller holds the one slot.
func (b *Builder) clean(ctx context.Context) error {
	b.mu.Lock()
	dirty := b.dirty
	b.mu.Unlock()
	if !dirty {
		return nil
	}
	if _, err := b.prune(ctx, 0); err != nil {
		return sentence("The preview builder's cache holds an outside pull request's build and could not be emptied, so nothing builds from it: " + err.Error())
	}
	b.mu.Lock()
	b.dirty = false
	b.mu.Unlock()
	return nil
}

// prune removes build cache older than olderThan and measures what is left.
// The caller has the builder to itself.
func (b *Builder) prune(ctx context.Context, olderThan time.Duration) (int64, error) {
	k, err := b.kit(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = k.Close() }()
	freed, err := k.Prune(ctx, olderThan)
	if err != nil {
		return freed, err
	}
	if used, err := k.Used(ctx); err == nil {
		b.mu.Lock()
		b.gen++ // a measurement that began before this clean-up is out of date
		b.used, b.measured, b.retryAt = used, true, time.Time{}
		b.mu.Unlock()
	}
	return freed, nil
}

// measure asks BuildKit for the size of the build cache.
func (b *Builder) measure(ctx context.Context) (int64, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	k, err := b.kit(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = k.Close() }()
	return k.Used(ctx)
}

// generation is the count that a measurement is tied to.
func (b *Builder) generation() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.gen
}

// remember keeps a measurement made at generation gen. If a build or a
// clean-up ended since, the size is from before it: it is dropped, and the
// cache stays unmeasured so the next answer measures again (#957).
func (b *Builder) remember(used int64, gen int) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if gen != b.gen {
		return
	}
	b.used, b.measured, b.retryAt = used, true, time.Time{}
}

// backOff holds measuring off after a failed one.
func (b *Builder) backOff() {
	d := b.MeasureBackoff
	if d == 0 {
		d = 5 * time.Minute
	}
	b.mu.Lock()
	b.retryAt = time.Now().Add(d)
	b.mu.Unlock()
}

// Used is the size of the build cache when last measured. The cache only
// changes after a build or a prune, so it is measured again, in the
// background, only after a build ended since the last measurement (or once
// after the helper starts, so a restart never reports an empty cache
// while a full one sits there): reporting
// the server's state never waits for BuildKit, and a server that never
// builds never opens it (#889). Every opening used to leave an "exec attach
// failed" line in Docker's log.
func (b *Builder) Used(ctx context.Context) int64 {
	b.mu.Lock()
	used := b.used
	refresh := buildsOn(b.Limits) && !b.measuring && !b.measured && !time.Now().Before(b.retryAt)
	gen := b.gen
	if refresh {
		b.measuring = true
	}
	b.mu.Unlock()
	if refresh {
		go func() {
			defer func() {
				b.mu.Lock()
				b.measuring = false
				b.mu.Unlock()
			}()
			bg := context.WithoutCancel(ctx)
			st, err := b.Driver.BuilderState(bg, b.name())
			if err != nil || !st.Running {
				b.backOff()
				return
			}
			if n, err := b.measure(bg); err == nil {
				b.remember(n, gen)
			} else {
				b.backOff()
			}
		}()
	}
	return used
}

// Client opens BuildKit in the running builder container. The connection
// goes through Docker (buildctl dial-stdio inside the container), so
// BuildKit listens on no port and no socket outside its container. Close it
// when done.
func (b *Builder) Client(ctx context.Context) (*client.Client, error) {
	return client.New(ctx, "", client.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
		return b.Driver.Dial(ctx, b.name(), []string{"buildctl", "dial-stdio"})
	}))
}

func (b *Builder) kit(ctx context.Context) (Kit, error) {
	if b.Kit != nil {
		return b.Kit(ctx)
	}
	c, err := b.Client(ctx)
	if err != nil {
		return nil, err
	}
	return buildkit{c}, nil
}

// buildkit is Kit over a BuildKit client.
type buildkit struct{ c *client.Client }

func (k buildkit) Used(ctx context.Context) (int64, error) {
	du, err := k.c.DiskUsage(ctx)
	if err != nil {
		return 0, err
	}
	var n int64
	for _, u := range du {
		n += u.Size
	}
	return n, nil
}

// Prune asks BuildKit to remove build cache. It never passes "all", which
// would also take BuildKit's own records, and BuildKit has no images of the
// server's to remove.
func (k buildkit) Prune(ctx context.Context, olderThan time.Duration) (int64, error) {
	ch := make(chan client.UsageInfo)
	var freed int64
	done := make(chan struct{})
	go func() {
		defer close(done)
		for u := range ch {
			freed += u.Size
		}
	}()
	var opts []client.PruneOption
	if olderThan > 0 {
		opts = append(opts, client.WithKeepOpt(olderThan, 0, 0, 0))
	}
	err := k.c.Prune(ctx, ch, opts...)
	close(ch)
	<-done
	return freed, err
}

func (k buildkit) Close() error { return k.c.Close() }

// PreviewDocker reports whether Docker version runs previews: 26 or newer
// (owner's review of #1401, 4). Before 26 a container gets an IPv6
// link-local address even on an IPv4-only network, a path the walls don't
// cover.
func PreviewDocker(version string) bool {
	major, _, _ := strings.Cut(version, ".")
	n, err := strconv.Atoi(major)
	return err == nil && n >= 26
}

// NoPreviewsWhy is why a server with Docker version runs no preview, or ""
// when it does.
func NoPreviewsWhy(version string) string {
	if PreviewDocker(version) {
		return ""
	}
	return "This server's Docker (" + cmp.Or(version, "version unknown") + ") is older than 26, which gives containers an IPv6 link-local address the walls don't cover, so no preview runs here. Update Docker to 26 or newer"
}

// OldDocker reports whether a Docker version is 27 or older, where the helper
// also removes old build cache every night. A version it cannot read counts
// as old: the extra clean-up does no harm.
func OldDocker(version string) bool {
	major, _, _ := strings.Cut(version, ".")
	n, err := strconv.Atoi(major)
	return err != nil || n <= 27
}
