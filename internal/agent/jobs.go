// Deploy steps the control server asks for, one job at a time: pull, release
// step, start the new copies (holding the service so healing leaves both
// versions alone until the switch), health checks (saying which port the app
// really listens on), and stop (either the new copies after a failure, or
// every older copy after a switch).
package agent

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent/docker"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// DeployHold is how long a start job keeps healing away from a service's
// other versions. A deploy switches well within it; if the control server
// stops mid-deploy, the hold ends and the unfinished copies are removed.
const DeployHold = 30 * time.Minute

// filesGrace is how long a Files job may run past its own time limit, so the
// control server's own limit ends it first.
var filesGrace = time.Minute

// RunJob carries out one deploy step and reports how it went.
func (r *Reconciler) RunJob(ctx context.Context, j proto.Job) proto.JobResult {
	res := proto.JobResult{ID: j.ID, Step: string(j.Kind), OK: true}
	fail := func(format string, args ...any) proto.JobResult {
		res.OK, res.Message = false, fmt.Sprintf(format, args...)
		return res
	}
	s := j.Service
	timeout := j.Timeout
	if timeout <= 0 {
		timeout = 5 * time.Minute
	}
	switch j.Kind {
	case proto.JobPull:
		if err := r.pullImage(ctx, s.Image, j.Auth); err != nil {
			return fail("%v", err)
		}
	case proto.JobRelease:
		// A database started for this deploy waits held through the step,
		// which may take its whole time limit (#1942).
		r.RenewAll(timeout + DeployHold)
		if err := r.previewGuard(s); err != nil {
			return fail("%v", err)
		}
		if s.Network != "" && s.Network != "host" {
			// The release step runs on the service's network, made here
			// when it is the first thing to reach it: a preview's first
			// deploy (walled), or an app's first deploy from GitHub whose
			// ready-made parts have not started (#1842).
			if err := r.Driver.EnsureNetwork(ctx, s.Network, s.Labels); err != nil {
				return fail("The release step did not start: %v. Nothing was changed.", err)
			}
		}
		// The step mounts the app's volumes, and Docker would make a missing
		// one itself with no labels, which the start then refuses (#1902).
		// Made here, labelled, an unlabelled one that exists is still refused.
		for _, m := range s.Volumes {
			if err := r.ensureVolume(ctx, m.Volume, s.Labels, m.Adopted); err != nil {
				return fail("The release step did not start: %v. Nothing was changed.", err)
			}
		}
		out, code, err := r.Driver.Exec(ctx, s.Image, Prepare(s), s.Command, timeout)
		res.Output = out
		// What the step ran before it stopped (a database migration, say) is
		// not undone, and on a first deploy nothing ran before: neither is
		// "nothing was changed" (#1976).
		const after = " The new version did not start; what was running before keeps running. What the step did before it stopped, such as a database migration, is not undone."
		if m := docker.OutOfMemoryAs(err, "The release step"); m != "" {
			return fail("%s Give %s a higher memory limit in its settings, then deploy again.%s", m, s.Name, after)
		}
		if err != nil {
			return fail("The release step did not finish: %v.%s", err, after)
		}
		if code != 0 {
			return fail("The release step exited with code %d.%s", code, after)
		}
	case proto.JobStart:
		names, err := r.startCopies(ctx, s)
		res.Containers = names
		if err != nil {
			return fail("%s could not start: %v", s.Name, err)
		}
	case proto.JobHealth:
		r.Renew(s.ID, DeployHold)
		for _, name := range j.Old {
			if err := r.Driver.Health(ctx, name, s.Health, s.Health.Timeout); err != nil {
				// What the copy itself said is the reason; "exit code 1" alone is not (#896).
				res.Output = r.copyTail(ctx, name, healthTailLines)
				return fail("%s", r.healthMessage(ctx, s, name, err, res.Output))
			}
		}
	case proto.JobSwitch:
		// The switch is the desired state push; nothing to do here.
	case proto.JobStop:
		// After a switch, old copies stop only once the web proxy sends
		// requests to the new ones. Should the switch never arrive, stop
		// anyway after a while, as before.
		if j.AfterRevision > 0 && !r.WaitApplied(ctx, j.AfterRevision, min(timeout, 2*time.Minute)) {
			r.Logf("The switch to revision %d was not applied in time; stopping the old copies of %s anyway.", j.AfterRevision, s.Name)
		}
		if left := r.stopCopies(ctx, s, j.Old); len(left) > 0 {
			return fail("These copies did not stop: %s. The server keeps trying.", strings.Join(left, ", "))
		}
	case proto.JobRestart:
		if msg := r.restartCopies(ctx, s.ID); msg != "" {
			return fail("%s", msg)
		}
	case proto.JobLogSearch, proto.JobLogAround:
		if r.Logs == nil || j.Logs == nil {
			return fail("This server keeps no app output yet.")
		}
		var page proto.LogPage
		var err error
		if j.Kind == proto.JobLogSearch {
			page, err = r.Logs.Search(ctx, *j.Logs)
		} else {
			page, err = r.Logs.Around(ctx, j.Logs.ServiceID, j.Logs.Around)
		}
		if err != nil {
			return fail("%v", err)
		}
		res.Logs = &page
	case proto.JobDiskReport:
		rep, err := r.DiskReport(ctx)
		if err != nil {
			return fail("Could not see what fills the disk: %v", err)
		}
		res.Disk = &rep
	case proto.JobDiskClear:
		if j.DiskClear == nil {
			return fail("No images were chosen to clear.")
		}
		out, err := r.DiskClear(ctx, j.DiskClear.Images)
		if err != nil {
			return fail("Could not clear what nothing uses: %v", err)
		}
		for _, x := range out.Removed {
			res.FreedBytes += x.Bytes
		}
		res.Cleared = &out
	case proto.JobImageFolders:
		f, err := r.ImageFolders(ctx, j.Service)
		if err != nil {
			return fail("Could not read the folders the image keeps: %v", err)
		}
		res.ImageFolders = &f
	case proto.JobVolumeList:
		l, err := r.VolumeList(ctx, j.VolumeImages)
		if err != nil {
			return fail("Could not list the server's volumes: %v", err)
		}
		res.VolumeList = &l
	case proto.JobVolumeRemoveUnused:
		if len(j.VolumeRemove) == 0 {
			return fail("No volumes were chosen to remove.")
		}
		res.VolumesRemoved = r.VolumeRemoveUnused(ctx, j.VolumeRemove)
	case proto.JobDBQuery:
		return r.dbQuery(ctx, j)
	case proto.JobDBUser:
		return r.dbUser(ctx, j)
	case proto.JobDBMake:
		return r.dbMake(ctx, j)
	case proto.JobMoveCheck:
		return r.moveCheck(ctx, j)
	case proto.JobMoveQuiet:
		return r.moveQuiet(ctx, j)
	case proto.JobFiles:
		// A Files job ends at its own time limit, even if the control
		// server's word to stop never arrives (#1139).
		fctx, cancel := context.WithTimeout(ctx, timeout+filesGrace)
		defer cancel()
		return r.files(fctx, j)
	case proto.JobRedisPersist:
		return r.redisPersist(ctx, j)
	case proto.JobClickHouseLogs:
		return r.clickHouseLogs(ctx, j)
	case proto.JobMySQLImport:
		return r.mysqlImport(ctx, j)
	case proto.JobDBMove:
		return r.dbMove(ctx, j)
	case proto.JobBuild:
		return r.build(ctx, j, nil)
	case proto.JobClearCache:
		if r.Builder == nil {
			return fail("This server is not set up for builds, so it has no build cache to clear.")
		}
		// Clearing waits for the builds that run now, for as long as the
		// job allows. With builds off it removes the cache's volume, whose
		// size the last disk measure knows (#2057).
		left := r.lastVolumeSize(builderVolume)
		cctx, cancel := context.WithTimeout(ctx, timeout)
		freed, err := r.Builder.Clear(cctx)
		cancel()
		// What fills the disk is measured again at once, volumes too, so
		// the server's page shows what is left (#2057).
		r.remeasureDisk()
		if err != nil {
			return fail("%v", err)
		}
		if freed == 0 && r.Builder.Off() {
			freed = left
		}
		res.FreedBytes = freed
	case proto.JobProxyRestart:
		rs, ok := r.Proxy.(ProxyRestarter)
		if !ok {
			return fail("This server has no web proxy to restart.")
		}
		r.mu.Lock()
		cfg := r.desired.Proxy
		r.mu.Unlock()
		if !needsProxy(cfg) {
			return fail("No app on this server has an address yet, so the web proxy is not needed and stays off.")
		}
		if err := rs.Restart(ctx); err != nil {
			return fail("The web proxy could not be stopped to restart it: %v", err)
		}
		// Apply starts it again and loads every route.
		if err := r.Proxy.Apply(ctx, cfg); err != nil {
			return fail("The web proxy did not start again: %v", err)
		}
	case proto.JobImage:
		if r.Builder == nil {
			return fail("This server is not set up for builds, so it holds no built images.")
		}
		id, err := r.Builder.Driver.ImageID(ctx, j.Service.Image)
		if err != nil {
			res = fail("The image %s is no longer on this server.", j.Service.Image)
			// What a copy to this server can leave out.
			res.Layers, _ = r.Builder.Driver.LayerChains(ctx)
			return res
		}
		res.Digest = id
	case proto.JobCancel:
		// Nothing to stop is not a failure: the job already ended.
		r.cancelJob(j.Target)
	case proto.JobKeyMake, proto.JobKeyWrap, proto.JobStorageCheck, proto.JobBackup,
		proto.JobBackupForget, proto.JobBackupRestore, proto.JobVolumeRemove, proto.JobBackupTag, proto.JobBackupList,
		proto.JobPITRBase, proto.JobPITRDrop, proto.JobPITRRestore,
		proto.JobKeySame, proto.JobKeyAdd, proto.JobKeyProve, proto.JobKeyRemove:
		return r.backupJob(ctx, j, nil)
	case proto.JobSnapshot, proto.JobRestore:
		cctx, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()
		return r.snapshotJob(cctx, j)
	case proto.JobImageExport, proto.JobImageImport:
		cctx, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()
		if j.Kind == proto.JobImageExport {
			return r.exportImage(cctx, j)
		}
		return r.importImage(cctx, j)
	case proto.JobImportHostKey, proto.JobImportSurvey, proto.JobImportForget, proto.JobImportCopy, proto.JobImportCheck:
		cctx, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()
		return r.importJob(cctx, j, nil)
	default:
		return fail("This helper does not know the step %q. Update the helper.", j.Kind)
	}
	return res
}

// startCopies starts the new version's copies next to the old ones (or,
// for one-copy services, after stopping the old one).
func (r *Reconciler) startCopies(ctx context.Context, s proto.DesiredService) ([]string, error) {
	if err := r.previewGuard(s); err != nil {
		return nil, err
	}
	r.Hold(s, DeployHold)
	if s.Network != "" && s.Network != "host" {
		if err := r.Driver.EnsureNetwork(ctx, s.Network, s.Labels); err != nil {
			return nil, err
		}
	}
	for _, m := range s.Volumes {
		if err := r.ensureVolume(ctx, m.Volume, s.Labels, m.Adopted); err != nil {
			return nil, err
		}
	}
	hash := proto.SpecHash(s)
	list, err := r.Driver.List(ctx, s.ID)
	if err != nil {
		return nil, err
	}
	running := map[string]bool{}
	for _, c := range list {
		h, _, ok := proto.ParseContainerName(c.Name)
		switch {
		case ok && h == hash && c.State == "running":
			running[c.Name] = true
		case ok && h == hash:
			_ = r.replaced(ctx, s, c) // a stopped copy of this version from an earlier try
		case s.OneCopyAtATime:
			// Never two copies: the old one stops first (the UI warned of the short downtime).
			if c.State == "running" {
				_ = r.stopOnPurpose(ctx, c.Name, s.StopGrace)
			}
			_ = r.replaced(ctx, s, c)
		}
	}
	var names []string
	for n := 1; n <= max(want(s), 1); n++ {
		name := proto.ContainerName(s, n)
		names = append(names, name)
		if running[name] {
			continue
		}
		if err := r.start(ctx, s, name); err != nil {
			return names, err
		}
	}
	return names, nil
}

// stopCopies stops and removes copies. If old holds copies of s's own
// version, this is the clean-up after a failed deploy: only those go, and the
// hold ends. Otherwise it is the end of a switch: old, and every other copy of
// an older version, go.
func (r *Reconciler) stopCopies(ctx context.Context, s proto.DesiredService, old []string) []string {
	hash := proto.SpecHash(s)
	cleanup := slices.ContainsFunc(old, func(n string) bool { h, _, ok := proto.ParseContainerName(n); return ok && h == hash })
	targets := slices.Clone(old)
	list, _ := r.Driver.List(ctx, s.ID)
	byName := map[string]proto.ContainerState{}
	for _, c := range list {
		byName[c.Name] = c
	}
	if !cleanup {
		for _, c := range list {
			if h, _, ok := proto.ParseContainerName(c.Name); ok && h != hash && !slices.Contains(targets, c.Name) {
				targets = append(targets, c.Name)
			}
		}
	}
	for _, name := range targets {
		_ = r.stopOnPurpose(ctx, name, s.StopGrace)
		c, ok := byName[name]
		if !ok {
			c = proto.ContainerState{Name: name}
		}
		_ = r.replaced(ctx, s, c)
	}
	if cleanup {
		r.Release(s.ID)
	}
	var left []string
	if after, err := r.Driver.List(ctx, s.ID); err == nil {
		for _, c := range after {
			if slices.Contains(targets, c.Name) {
				left = append(left, c.Name)
			}
		}
	}
	return left
}

// healthTailLines is how many of a failed copy's last lines a deploy keeps.
const healthTailLines = 40

// copyTail is the last n lines a copy wrote, oldest first, for a deploy that
// failed at its health check: the copy is stopped afterwards and the deploy
// would otherwise show only an exit code. It says nothing when the copy's
// output cannot be read; the failure itself is reported either way.
func (r *Reconciler) copyTail(ctx context.Context, name string, n int) string {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	ch, err := r.Driver.Logs(ctx, name, time.Time{}, false)
	if err != nil {
		return ""
	}
	var lines []string
	for l := range ch {
		lines = append(lines, l.Text)
		if len(lines) > n {
			lines = lines[1:]
		}
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n")
}

// steadyFor is how long a copy must have been running, without a restart,
// before a port it listens on is trusted as the app's own. A crashing app
// can open a short-lived port (a migration tool's) between restarts, and
// suggesting that one would hide the real error (#1058).
const steadyFor = 30 * time.Second

// stable reports whether the copy name is running now, has not restarted
// since it was made, and has been up for steadyFor, or for the whole health
// wait when that was shorter (#1145). restarts is how often it restarted.
func (r *Reconciler) stable(ctx context.Context, s proto.DesiredService, name string, waited time.Duration) (ok bool, restarts int) {
	list, err := r.Driver.List(ctx, s.ID)
	if err != nil {
		return false, 0
	}
	for _, c := range list {
		if c.Name == name {
			return c.State == "running" && c.Restarts == 0 && !c.StartedAt.IsZero() && r.Now().Sub(c.StartedAt) >= min(steadyFor, waited), c.Restarts
		}
	}
	return false, 0
}

// healthMessage says plainly why a copy is not healthy. A copy that crashed
// is told with what the app itself last said (tail); only a copy that has
// stayed up gets a port suggestion, naming the port it really listens on when
// that is not the one set.
func (r *Reconciler) healthMessage(ctx context.Context, s proto.DesiredService, name string, err error, tail string) string {
	hc := s.Health
	timeout := hc.Timeout
	if timeout <= 0 {
		timeout = 5 * time.Minute
	}
	steady, restarts := r.stable(ctx, s, name, timeout)
	if !steady {
		// A copy that ran out the wait keeps the wait and the numbers;
		// "stopped while starting" is only for one that crashed (#1173).
		if withinRe.MatchString(err.Error()) {
			return r.neverAnswered(s, err, timeout, tail, restarts, false)
		}
		if last := lastOutputLine(tail); last != "" {
			return fmt.Sprintf("%s stopped while starting: %s", s.Name, last)
		}
		return s.Name + " " + strings.TrimPrefix(err.Error(), "the copy ") + "."
	}
	if hc.Kind == "http" || hc.Kind == "tcp" {
		ports, _ := r.Driver.Listening(ctx, name)
		if len(ports) > 0 && !slices.Contains(ports, hc.Port) {
			list := make([]string, len(ports))
			for i, p := range ports {
				list[i] = strconv.Itoa(p)
			}
			return fmt.Sprintf("%s did not answer on port %d within %s. It listens on %s: set the port to %d.",
				s.Name, hc.Port, pretty(timeout), strings.Join(list, ", "), ports[0])
		}
	}
	return r.neverAnswered(s, err, timeout, tail, 0, true)
}

// withinRe finds the wait the driver put at the end of a health failure.
var withinRe = regexp.MustCompile(` within \S+$`)

// migrationRe finds a migration still running: a tool at work, or wording
// of running or applying, never of one that ended ("migrated", "Migrations
// applied", "migrations complete") (#1173).
var migrationRe = regexp.MustCompile(`(?i)\b(running|applying|run|apply)\b.*\b(migrat\w*|upgrade)|\bmigrating\b|\bmigrate (deploy|up|dev)\b|\balembic upgrade\b|\bdb:(migrate|schema)|\bschema (push|sync)\b|\b(flyway|liquibase)\b.*\b(migrate|update)\b`)

// migrationDoneRe finds wording of a migration that finished. When the last
// lines also say that, it is not still running, so no hint (#1173).
var migrationDoneRe = regexp.MustCompile(`(?i)\b(applied|complete|completed|done|finished)\b`)

// migrationRunning reports whether lines end like a migration still
// running: one says so, and no later line says it finished (#1173). A step
// that ended before another began ("0041 done", then "Applying 0042") is
// still running.
func migrationRunning(lines []string) bool {
	for i := len(lines) - 1; i >= 0; i-- {
		if migrationRe.MatchString(lines[i]) && !migrationDoneRe.MatchString(lines[i]) {
			return true
		}
		if migrationDoneRe.MatchString(lines[i]) {
			return false
		}
	}
	return false
}

// migrationLines is how many of the last lines are read for a migration
// running at start: what the copy was doing when it was stopped.
const migrationLines = 3

// neverAnswered is the reason for a copy that never passed its check in the
// time given: Stackstead stopped it, and says so with the numbers and what
// the copy last printed (#1159). A copy that stayed up (steady) was stopped
// while still running; one that restarted says how often. Output that ends
// like a migration running at start gets the Release command as the way out.
func (r *Reconciler) neverAnswered(s proto.DesiredService, err error, timeout time.Duration, tail string, restarts int, steady bool) string {
	what := strings.TrimPrefix(err.Error(), "the copy ")
	if !withinRe.MatchString(what) {
		return s.Name + " " + what + "."
	}
	what = withinRe.ReplaceAllString(what, " within "+pretty(timeout))
	var msg string
	switch {
	case steady:
		msg = fmt.Sprintf("%s %s, so Stackstead stopped it while it was still running.", s.Name, what)
	case restarts == 1:
		msg = fmt.Sprintf("%s %s, so Stackstead stopped it. It restarted once while it waited.", s.Name, what)
	case restarts > 1:
		msg = fmt.Sprintf("%s %s, so Stackstead stopped it. It restarted %d times while it waited.", s.Name, what, restarts)
	default:
		msg = fmt.Sprintf("%s %s, so Stackstead stopped it.", s.Name, what)
	}
	last := lastOutputLine(tail)
	if last == "" {
		return msg
	}
	msg += fmt.Sprintf(" Its last line was \"%s\".", last)
	if migrationRunning(tailLines(tail, migrationLines)) {
		msg += " That looks like a migration running at start. Move it to the Release command (Settings, New versions): it runs once before the new copies start and the health check does not time it."
	}
	return msg
}

// escapeRe finds terminal escape codes (colours, cursor moves) in output.
var escapeRe = regexp.MustCompile(`\x1b(\[[0-9;?]*[ -/]*[@-~]|\][^\x07\x1b]*(\x07|\x1b\\)?|[@-Z\\-_])`)

// plainLine is a line of output as a person reads it: what is left on the
// screen after carriage returns (progress written over itself shows only its
// last state), with escape codes and other control characters taken out.
func plainLine(l string) string {
	l = escapeRe.ReplaceAllString(l, "")
	if i := strings.LastIndexByte(strings.TrimRight(l, "\r"), '\r'); i >= 0 {
		l = l[i+1:]
	}
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if r == '\t' {
			return ' '
		}
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, l))
}

// tailLines are the last n non-empty lines of text, made plain.
func tailLines(text string, n int) []string {
	var out []string
	lines := strings.Split(text, "\n")
	for i := len(lines) - 1; i >= 0 && len(out) < n; i-- {
		if l := plainLine(lines[i]); l != "" {
			out = append([]string{l}, out...)
		}
	}
	return out
}

// lastOutputLine is the last non-empty line of text, made plain.
func lastOutputLine(text string) string {
	if l := tailLines(text, 1); len(l) == 1 {
		return l[0]
	}
	return ""
}

// pretty writes 5m0s as "5 min" and 30s as "30 s".
func pretty(d time.Duration) string {
	if d >= time.Minute && d%time.Minute == 0 {
		return strconv.Itoa(int(d/time.Minute)) + " min"
	}
	return strconv.Itoa(int(d.Round(time.Second)/time.Second)) + " s"
}

// restartCopies restarts the running copies of the service id, one at a time,
// as the saved desired state has it, and returns why it stopped, or "" when
// every copy came back. A copy restarts while healing waits (healing would
// otherwise take the stopped copy for a dead one and replace it); its health
// check, when it has one, runs after. The first copy that does not come back
// ends the job: the copies after it are not touched and keep serving.
func (r *Reconciler) restartCopies(ctx context.Context, id string) string {
	r.mu.Lock()
	var s proto.DesiredService
	found := false
	for _, x := range r.desired.Services {
		if x.ID == id {
			s, found = x, true
			break
		}
	}
	r.mu.Unlock()
	switch {
	case !found:
		return "This part does not run on this server. Nothing was restarted."
	case s.Schedule != "":
		return s.Name + " is a scheduled job: it runs on its schedule, so there is nothing running to restart."
	case r.held(id):
		return "A deploy of " + s.Name + " is under way, so it was not restarted. Try again once the deploy ends."
	}
	hash := proto.SpecHash(s)
	list, err := r.Driver.List(ctx, id)
	if err != nil {
		return fmt.Sprintf("The copies of %s could not be listed: %v. Nothing was restarted.", s.Name, err)
	}
	var names []string
	for _, c := range list {
		if h, _, ok := proto.ParseContainerName(c.Name); ok && h == hash && c.State == "running" {
			names = append(names, c.Name)
		}
	}
	slices.Sort(names)
	if len(names) == 0 {
		return "No copy of " + s.Name + " is running, so there is nothing to restart. The server starts it again on its own."
	}
	for i, name := range names {
		r.heal.Lock()
		err := r.Driver.Restart(ctx, name, s.StopGrace)
		r.heal.Unlock()
		rest := ""
		switch left := len(names) - i - 1; {
		case left == 1:
			rest = " The other copy was not restarted and keeps running."
		case left > 1:
			rest = fmt.Sprintf(" The other %d copies were not restarted and keep running.", left)
		}
		copyOf := fmt.Sprintf("Copy %d of %s", i+1, s.Name)
		if len(names) == 1 {
			copyOf = s.Name
		}
		if err != nil {
			return fmt.Sprintf("%s could not be restarted: %v.%s", copyOf, err, rest)
		}
		if err := r.Driver.Health(ctx, name, s.Health, s.Health.Timeout); err != nil {
			return fmt.Sprintf("%s restarted but is not healthy: %s%s", copyOf, r.healthMessage(ctx, s, name, err, r.copyTail(ctx, name, healthTailLines)), rest)
		}
	}
	return ""
}

// previewGuard refuses a service of a preview environment that does not
// come marked as a preview (#1414 review): whatever sent it, it would run
// with the app's host settings, outside the walls. The environments are
// the ones the last desired state names as previews; the control server
// marks every job of a preview's deploy (deploys.AsPreview), so this only
// catches a mistake, and it fails closed.
func (r *Reconciler) previewGuard(s proto.DesiredService) error {
	if s.Preview {
		return nil
	}
	env := s.Labels[proto.LabelEnvironment]
	if env == "" {
		return nil
	}
	r.mu.Lock()
	previews := r.desired.PreviewEnvironments
	r.mu.Unlock()
	if slices.Contains(previews, env) {
		return fmt.Errorf("%s belongs to a pull request preview but was not sent as one; it is not started outside the preview walls", s.Name)
	}
	return nil
}
