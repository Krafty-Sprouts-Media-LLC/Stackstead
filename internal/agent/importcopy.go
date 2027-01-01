package agent

// Copying a Dokploy service's data straight to this server (Phase 6 design,
// section 7), over the move's SSH login. Postgres goes one database at a
// time from pg_dump into pg_restore; Redis is saved fresh, then its files
// copied; files go with rsync in a pinned image (tar when the Dokploy host
// has no rsync); images go from docker save into docker load. Every Dokploy
// value is checked (SafeName, SafePath) and quoted.

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/ssh/knownhosts"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent/docker"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// importCopyTimeout is how long a copy may run when the job sets no limit.
const importCopyTimeout = 12 * time.Hour

// redisSavePoll is how often a Redis save is checked for being done.
var redisSavePoll = 200 * time.Millisecond

// redisSaveWait is how long a Redis save may take.
const redisSaveWait = 30 * time.Minute

// Inside the rsync container: the move's key and the pinned host key.
const (
	importKeyFile   = "/run/stackstead/key"
	importHostsFile = "/run/stackstead/known_hosts"
)

// importDriver is what copying needs from this server's Docker.
type importDriver interface {
	RunOnce(ctx context.Context, o docker.OneShot, stdin io.Reader, stdout io.Writer) (string, error)
	HasImage(ctx context.Context, ref string) bool
	Pull(ctx context.Context, image string, auth *proto.RegistryAuth) error
	ExecIn(ctx context.Context, name string, cmd []string, stdin io.Reader, stdout io.Writer) (string, error)
	LoadImage(ctx context.Context, archive io.Reader) error
}

// copier copies items over one login.
type copier struct {
	r      *Reconciler
	l      *dokployLogin
	d      importDriver
	ij     *proto.ImportJob
	jobID  string
	logs   func(proto.JobLog) error
	rsync  *bool // the Dokploy host has rsync; nil until asked
	pulled bool
}

func (r *Reconciler) copier(l *dokployLogin, ij *proto.ImportJob, jobID string, logs func(proto.JobLog) error) (*copier, error) {
	d, ok := r.Driver.(importDriver)
	if !ok {
		return nil, errors.New("this helper cannot copy data yet: update the helper")
	}
	return &copier{r: r, l: l, d: d, ij: ij, jobID: jobID, logs: logs}, nil
}

func (c *copier) log(line string) {
	if c.logs != nil {
		_ = c.logs(proto.JobLog{JobID: c.jobID, StepKey: string(proto.JobImportCopy), Lines: []string{line}, At: time.Now()})
	}
}

var safeImageRef = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.:/@-]{0,254}$`)

// copy copies one item.
func (c *copier) copy(ctx context.Context, it proto.ImportItem) (proto.CopyStat, error) {
	start := time.Now()
	var st proto.CopyStat
	var err error
	switch it.Kind {
	case "volume":
		if err = errors.Join(SafeName(it.Name), SafeName(it.Into)); err == nil {
			st, err = c.files(ctx, dockerVolumes+it.Name+"/_data", it.Into)
		}
	case "bind":
		if err = errors.Join(SafePath(it.Name, "/"), SafeName(it.Into)); err == nil {
			st, err = c.files(ctx, it.Name, it.Into)
		}
	case "compose-volume":
		var src string
		if src, err = c.composeVolume(ctx, it); err == nil {
			st, err = c.files(ctx, src, it.Into)
		}
		// A stack that runs must have data in its volume; an empty copy from
		// a running stack is refused, not reported as copied.
		if err == nil && st.Bytes == 0 {
			var running bool
			if running, err = c.stackRunning(ctx, it.Project); err == nil && running {
				err = fmt.Errorf("the volume %s is empty while %s runs; nothing was copied as a success", it.Name, it.Project)
			}
		}
	case "redis":
		if err = errors.Join(SafeName(it.Container), SafeName(it.Name), SafeName(it.Into)); err == nil {
			if err = c.redisSave(ctx, it); err == nil {
				st, err = c.files(ctx, dockerVolumes+it.Name+"/_data", it.Into)
			}
		}
	case "postgres":
		if err = errors.Join(SafeName(it.Container), SafeName(it.User), SafeName(it.DBName)); err == nil {
			st, err = c.postgres(ctx, it)
		}
	case "image":
		if !safeImageRef.MatchString(it.Name) || strings.Contains(it.Name, "..") {
			err = errors.New("the image name " + ShellQuote(it.Name) + " has characters Stackstead does not use in commands")
		} else {
			st, err = c.image(ctx, it.Name)
		}
	default:
		err = errors.New("Stackstead does not copy a " + it.Kind) //nolint:staticcheck // a sentence for people
	}
	if err != nil {
		return st, fmt.Errorf("copying %s: %w", it.Name, err)
	}
	st.ID, st.Seconds = it.ID, time.Since(start).Seconds()
	return st, nil
}

// counter counts the bytes written through it.
type counter struct {
	w io.Writer
	n int64
}

func (c *counter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.n += int64(n)
	return n, err
}

// pipeFrom runs cmd on the Dokploy host and gives what it prints as a
// reader. end is called with how the reading side ended: it gives the two
// sides' errors, the command's (there) only when it failed by itself. A
// reader that stopped early ends the command too, which otherwise waits for
// ever to hand over the rest, and its own reason is the one to say (#2278).
func (c *copier) pipeFrom(ctx context.Context, cmd string) (r io.Reader, n *counter, end func(error) (there, here error)) {
	pr, pw := io.Pipe()
	n = &counter{w: pw}
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan error, 1)
	go func() {
		err := c.l.stream(ctx, cmd, nil, n)
		_ = pw.CloseWithError(err)
		done <- err
	}()
	return pr, n, func(here error) (error, error) {
		defer cancel()
		_ = pr.Close()
		if here == nil {
			return <-done, nil
		}
		cancel()
		there := <-done
		if errors.Is(there, io.ErrClosedPipe) || errors.Is(there, context.Canceled) {
			there = nil // ended because the reader did
		}
		return there, here
	}
}

// hasRsync asks the Dokploy host once whether it has rsync.
func (c *copier) hasRsync(ctx context.Context) bool {
	if c.rsync == nil {
		_, err := c.l.run(ctx, "command -v rsync")
		ok := err == nil
		c.rsync = &ok
	}
	return *c.rsync
}

func (c *copier) image0(ctx context.Context) error {
	if c.pulled || c.d.HasImage(ctx, RsyncImage) {
		c.pulled = true
		return nil
	}
	if err := c.d.Pull(ctx, RsyncImage, nil); err != nil {
		return fmt.Errorf("could not download the copy tool (%s): %w", RsyncImage, err)
	}
	c.pulled = true
	return nil
}

// progress logs rsync's progress lines and keeps everything it printed.
type progress struct {
	c    *copier
	all  bytes.Buffer
	line []byte
}

func (p *progress) Write(b []byte) (int, error) {
	p.all.Write(b)
	for _, ch := range b {
		if ch == '\r' || ch == '\n' {
			if s := strings.TrimSpace(string(p.line)); strings.Contains(s, "%") {
				p.c.log(s)
			}
			p.line = p.line[:0]
			continue
		}
		p.line = append(p.line, ch)
	}
	return len(b), nil
}

var (
	statFiles = regexp.MustCompile(`Number of files: ([\d,]+)`)
	statBytes = regexp.MustCompile(`Total file size: ([\d,]+) bytes`)
)

func statNumber(re *regexp.Regexp, s string) int64 {
	m := re.FindStringSubmatch(s)
	if m == nil {
		return 0
	}
	n, _ := strconv.ParseInt(strings.ReplaceAll(m[1], ",", ""), 10, 64)
	return n
}

// files copies the folder src on the Dokploy host into the volume into,
// leaving the volume exactly as the folder is.
func (c *copier) files(ctx context.Context, src, into string) (proto.CopyStat, error) {
	if err := c.image0(ctx); err != nil {
		return proto.CopyStat{}, err
	}
	mounts := []docker.Mount{{Volume: into, Target: "/data"}}
	if !c.hasRsync(ctx) {
		c.log("The Dokploy server has no rsync, so the files go across with tar.")
		r, n, end := c.pipeFrom(ctx, "tar -C "+ShellQuote(src)+" -cf - .")
		stderr, err := c.d.RunOnce(ctx, docker.OneShot{Image: RsyncImage, Entrypoint: []string{"/bin/sh", "-c"},
			Cmd: []string{"find /data -mindepth 1 -delete && tar -xpf - -C /data --numeric-owner"}, Mounts: mounts}, r, io.Discard)
		rerr, err := end(err)
		if rerr != nil {
			return proto.CopyStat{}, fmt.Errorf("reading the files: %w", rerr)
		}
		if err != nil {
			return proto.CopyStat{}, fmt.Errorf("writing the files: %s %w", strings.TrimSpace(stderr), err)
		}
		return proto.CopyStat{Bytes: n.n}, nil
	}
	host, port, err := net.SplitHostPort(c.l.address)
	if err != nil {
		return proto.CopyStat{}, err
	}
	known := knownhosts.Line([]string{knownhosts.Normalize(c.l.address)}, c.l.hostKey) + "\n"
	sshCmd := "ssh -i " + importKeyFile + " -p " + port + " -o UserKnownHostsFile=" + importHostsFile +
		" -o StrictHostKeyChecking=yes -o BatchMode=yes -o ConnectTimeout=15"
	p := &progress{c: c}
	stderr, err := c.d.RunOnce(ctx, docker.OneShot{
		Image:      RsyncImage,
		Entrypoint: []string{"rsync"},
		Cmd: []string{"-a", "--delete", "--numeric-ids", "--info=progress2", "--stats", "-s", "-e", sshCmd, "--rsync-path=rsync",
			"root@" + host + ":" + src + "/", "/data/"},
		Files:  map[string][]byte{importKeyFile: c.ij.PrivateKey, importHostsFile: []byte(known)},
		Mounts: mounts,
	}, nil, p)
	if err != nil {
		return proto.CopyStat{}, fmt.Errorf("rsync: %s %w", strings.TrimSpace(stderr), err)
	}
	out := p.all.String()
	return proto.CopyStat{Bytes: statNumber(statBytes, out), Files: statNumber(statFiles, out)}, nil
}

// redisSave has the Dokploy Redis save its data now, and waits until the
// save is done. The password goes on standard input, never in a command.
func (c *copier) redisSave(ctx context.Context, it proto.ImportItem) error {
	cli := func(arg string) (string, error) {
		var out bytes.Buffer
		cmd := "docker exec -i " + ShellQuote(it.Container) + " sh -c " + ShellQuote("read -r REDISCLI_AUTH; export REDISCLI_AUTH; redis-cli "+arg)
		err := c.l.stream(ctx, cmd, strings.NewReader(it.Password+"\n"), &out)
		return strings.TrimSpace(out.String()), err
	}
	before, err := cli("LASTSAVE")
	if err != nil {
		return fmt.Errorf("asking Redis when it last saved: %w", err)
	}
	if _, err := cli("BGSAVE"); err != nil {
		return fmt.Errorf("asking Redis to save: %w", err)
	}
	c.log("Redis is saving its data.")
	deadline := time.Now().Add(redisSaveWait)
	for time.Now().Before(deadline) {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(redisSavePoll):
		}
		now, err := cli("LASTSAVE")
		if err != nil {
			return fmt.Errorf("asking Redis when it last saved: %w", err)
		}
		if now != before {
			c.log("Redis saved its data.")
			return nil
		}
	}
	return errors.New("redis did not finish saving in 30 minutes")
}

// KeepGlobals is pg_dumpall --globals-only without any statement about
// user, the new database's own user: its CREATE ROLE, and its ALTER ROLE,
// which carries Dokploy's password and would replace the one the app's
// DATABASE_URL holds, so the app couldn't connect at the switch (#573).
func KeepGlobals(globals, user string) []string {
	var keep []string
	sc := bufio.NewScanner(strings.NewReader(globals))
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		l := strings.TrimSpace(sc.Text())
		if aboutRole(l, user) {
			continue
		}
		keep = append(keep, sc.Text())
	}
	return keep
}

// aboutRole reports whether a statement creates or changes role user.
func aboutRole(l, user string) bool {
	for _, verb := range []string{"CREATE ROLE ", "ALTER ROLE "} {
		rest, ok := strings.CutPrefix(l, verb)
		if !ok {
			continue
		}
		for _, name := range []string{user, `"` + user + `"`} {
			if r, ok := strings.CutPrefix(rest, name); ok && (r == "" || r[0] == ' ' || r[0] == ';') {
				return true
			}
		}
	}
	return false
}

// postgres copies every database of a Dokploy Postgres into the new one:
// the roles first (without the one the new database already has), then
// each database from pg_dump into pg_restore.
func (c *copier) postgres(ctx context.Context, it proto.ImportItem) (proto.CopyStat, error) {
	local, err := c.r.runningContainer(ctx, it.Into)
	if err != nil {
		return proto.CopyStat{}, errors.New("the new database is not running on this server")
	}
	ctr, user := ShellQuote(it.Container), ShellQuote(it.User)
	globals, err := c.l.run(ctx, "docker exec "+ctr+" pg_dumpall --globals-only -U "+user)
	if err != nil {
		return proto.CopyStat{}, fmt.Errorf("reading the roles: %w", err)
	}
	keep := KeepGlobals(globals, it.User)
	if _, err := c.d.ExecIn(ctx, local, []string{"psql", "-U", it.User, "-d", it.DBName, "-f", "-"}, strings.NewReader(strings.Join(keep, "\n")+"\n"), io.Discard); err != nil {
		return proto.CopyStat{}, fmt.Errorf("adding the roles: %w", err)
	}
	list, err := c.l.run(ctx, "docker exec "+ctr+" psql -U "+user+" -d "+ShellQuote(it.DBName)+" -Atc "+ShellQuote("select datname from pg_database where not datistemplate"))
	if err != nil {
		return proto.CopyStat{}, fmt.Errorf("listing the databases: %w", err)
	}
	var total int64
	for _, name := range strings.Fields(list) {
		if err := SafeName(name); err != nil {
			return proto.CopyStat{}, err
		}
		if name != it.DBName {
			var out bytes.Buffer
			_, _ = c.d.ExecIn(ctx, local, []string{"psql", "-U", it.User, "-d", it.DBName, "-Atc", "select 1 from pg_database where datname = '" + name + "'"}, nil, &out)
			if strings.TrimSpace(out.String()) != "1" {
				if stderr, err := c.d.ExecIn(ctx, local, []string{"psql", "-U", it.User, "-d", it.DBName, "-c", `create database "` + name + `"`}, nil, io.Discard); err != nil {
					return proto.CopyStat{}, fmt.Errorf("creating the database %s: %s %w", name, strings.TrimSpace(stderr), err)
				}
			}
		}
		// Owners are kept (no --no-owner): the roles came over first, so a
		// table a second role owned stays that role's and its migrations
		// keep working (#580).
		c.log("Copying the database " + name + ".")
		r, n, end := c.pipeFrom(ctx, "docker exec "+ctr+" pg_dump -Fc -U "+user+" -d "+ShellQuote(name))
		stderr, err := c.d.ExecIn(ctx, local, []string{"pg_restore", "--clean", "--if-exists", "--exit-on-error", "-U", it.User, "-d", name}, r, io.Discard)
		derr, err := end(err)
		if derr != nil {
			return proto.CopyStat{}, fmt.Errorf("dumping the database %s: %w", name, derr)
		}
		if err != nil {
			return proto.CopyStat{}, fmt.Errorf("loading the database %s: %s %w", name, strings.TrimSpace(stderr), err)
		}
		total += n.n
	}
	return proto.CopyStat{Bytes: total}, nil
}

// image copies an image from the Dokploy host's Docker into this one's.
func (c *copier) image(ctx context.Context, ref string) (proto.CopyStat, error) {
	c.log("Copying the image " + ref + ".")
	r, n, end := c.pipeFrom(ctx, "docker save "+ShellQuote(ref))
	serr, err := end(c.d.LoadImage(ctx, r))
	if serr != nil {
		return proto.CopyStat{}, fmt.Errorf("saving the image: %w", serr)
	}
	if err != nil {
		return proto.CopyStat{}, fmt.Errorf("loading the image: %w", err)
	}
	return proto.CopyStat{Bytes: n.n}, nil
}
