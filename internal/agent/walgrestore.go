package agent

// Restore to a second or a named moment (Phase 9 point-in-time, task 5).
// A test copy's PostgreSQL data is built before the copy starts, on the
// copy's own new volumes, in two one-off containers, so that no storage
// secret and no WAL-G key is ever where PostgreSQL runs (the owner's spool
// decision: the restored data could load code of its own):
//
//  1. Fetching runs WAL-G alone, never PostgreSQL: the base backup into the
//     copy's data folder, and the generation's WAL files, from the base
//     backup's first to a last file fixed when the job started, into a
//     fetch volume. WAL-G's settings are in its root-only secret file.
//  2. Replaying runs PostgreSQL with no network, no secret file and no
//     WAL-G: restore_command only copies from the fetch volume, mounted
//     read-only. It replays to the second or the moment, is promoted, and
//     is stopped cleanly. Nothing of the recovery is left in the copy.
//
// Neither mounts a live volume. A named moment that is not found fails: it
// never stops somewhere else. When nothing changed between the last change
// sent and the second asked for, PostgreSQL refuses to stop there; only
// when every fixed file was replayed to its end does the copy replay to
// the end, and say what it last replayed. Before anything runs, the disk
// must hold the copy, its changes and a tenth of the disk to spare, so a
// copy never fills the disk live runs on.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent/docker"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// Where the fetched changes and their list are inside the one-offs.
const (
	walFetchDir   = "/stackstead/walfetch"
	walFetchFiles = "/run/stackstead/wal-files"
)

// fetchScript runs in the first one-off: WAL-G alone. $BASE, $TL and $N
// come from its environment (none is a secret); WAL-G's settings, one file
// for each key generation's place (walg.json, walg-1.json, …), and the list
// of files come from its secret files. The base is in the first place; each
// change file is in exactly one place, so each is fetched from the first
// place that holds it, with that place's key alone (#251).
const fetchScript = `set -eu
D="${PGDATA:-/var/lib/postgresql/data}"
G=/stackstead/wal-g
W=` + walFetchDir + `
cfg() { if [ "$1" = 0 ]; then echo /run/stackstead/walg.json; else echo "/run/stackstead/walg-$1.json"; fi; }
if [ -e "$D/PG_VERSION" ]; then echo "The copy's volume already holds a database." >&2; exit 3; fi
mkdir -p "$D"
if ! "$G" --config "$(cfg 0)" backup-fetch "$D" "$BASE" >/dev/null 2>/tmp/e; then
  echo "Could not fetch the base backup: $(tail -n 1 /tmp/e)" >&2; exit 8
fi
find "$W" -mindepth 1 -delete
fetch() {
  i=0
  while [ "$i" -lt "$N" ]; do
    if "$G" --config "$(cfg "$i")" wal-fetch "$1" "$2" >/dev/null 2>/tmp/e; then return 0; fi
    i=$((i + 1))
  done
  return 1
}
if [ "$TL" != 00000001 ]; then fetch "$TL.history" "$W/$TL.history" || true; fi
while read -r f; do
  [ -n "$f" ] || continue
  if ! fetch "$f" "$W/$f"; then
    echo "Could not fetch the change file $f: $(tail -n 1 /tmp/e)" >&2; exit 8
  fi
done < ` + walFetchFiles + `
# WAL-G's own prefetch folder is left out: its background prefetch may still
# be adding and removing files there, and nothing reads it (v1.1.1).
rm -rf "$W/.wal-g" 2>/dev/null || true
chown -R postgres:postgres "$D"
find "$W" -path "$W/.wal-g" -prune -o -exec chown postgres:postgres {} + 2>/dev/null || true
chmod 700 "$D"
echo stackstead-fetched
`

// restoreScript runs in the second one-off: PostgreSQL, with no network and
// no secret. $PGU, $TARGET, $KIND (time or name), $LAST and $NEXT come from
// its environment; none is a secret. restore_command copies a fetched file
// and notes it ("got"), or notes that it is not there ("miss").
const restoreScript = `set -eu
D="${PGDATA:-/var/lib/postgresql/data}"
if [ ! -e "$D/PG_VERSION" ]; then echo "The base backup is not in the copy's volume." >&2; exit 3; fi
printf '%s\n' '#!/bin/sh' \
  'if cp "` + walFetchDir + `/$1" "$2" 2>/dev/null; then echo "got $1" >> /tmp/replayed; exit 0; fi' \
  'echo "miss $1" >> /tmp/replayed' 'exit 1' > /tmp/fetch
chmod 755 /tmp/fetch
: > /tmp/replayed
chown postgres /tmp/replayed
{
  echo "# stackstead restore begin"
  echo "restore_command = '/tmp/fetch \"%f\" \"%p\"'"
  printf '%s\n' "$TARGET"
  echo "recovery_target_action = 'promote'"
  echo "# stackstead restore end"
} >> "$D/postgresql.auto.conf"
touch "$D/recovery.signal"
chown -R postgres:postgres "$D"
chmod 700 "$D"
as_pg() { if command -v gosu >/dev/null 2>&1; then gosu postgres "$@"; else su-exec postgres "$@"; fi; }
start() {
  as_pg postgres -D "$D" -c listen_addresses= -c archive_mode=off -c unix_socket_directories=/tmp >/tmp/pg.log 2>&1 &
  PID=$!
}
start
end=0
i=0
while :; do
  if ! kill -0 "$PID" 2>/dev/null; then
    if [ "$end" = 0 ] && grep -q "recovery ended before configured recovery" /tmp/pg.log; then
      if [ "$KIND" = name ]; then
        echo "The moment's place is not in its changes, so the copy was not built." >&2; exit 7
      fi
      if grep -qx "got $LAST" /tmp/replayed && grep -qx "miss $NEXT" /tmp/replayed; then
        sed -i -e '/^recovery_target_time/d' "$D/postgresql.auto.conf"
        end=1
        start
        continue
      fi
      echo "The changes stopped before the last file sent ($LAST) was replayed, so the copy was not built." >&2; exit 6
    fi
    m=$(grep -E "FATAL|PANIC" /tmp/pg.log | tail -n 1)
    [ -n "$m" ] || m=$(tail -n 1 /tmp/pg.log)
    echo "$m" >&2
    exit 4
  fi
  r=$(as_pg psql -X -h /tmp -U "$PGU" -d postgres -tAc "select pg_is_in_recovery()" 2>/dev/null || true)
  if [ "$r" = f ]; then break; fi
  i=$((i+1))
  if [ "$i" -gt 7200 ]; then echo "Replaying the changes took over two hours." >&2; exit 5; fi
  sleep 1
done
last=$(as_pg psql -X -h /tmp -U "$PGU" -d postgres -tAc "select coalesce(to_char(pg_last_xact_replay_timestamp() at time zone 'UTC', 'YYYY-MM-DD\"T\"HH24:MI:SS.US\"Z\"'), '')")
as_pg pg_ctl -D "$D" -m fast -w stop >/dev/null
sed -i '/# stackstead restore begin/,/# stackstead restore end/d' "$D/postgresql.auto.conf"
echo "stackstead-restored end=$end last=$last"
`

// walSegBytes is a WAL file's size: Stackstead's databases keep
// PostgreSQL's default. A database with another size fails to fetch its
// files, rather than replaying the wrong ones.
const walSegBytes = 16 << 20

// walSegsPerLog is how many WAL files one log number holds.
const walSegsPerLog = (1 << 32) / walSegBytes

// maxWALFiles bounds one restore's files (over 3 TB of changes).
const maxWALFiles = 200_000

// walSeg is a WAL file's place on its timeline.
type walSeg struct {
	tl  string
	num uint64 // log*walSegsPerLog + segment
}

func parseWALSeg(f string) (walSeg, error) {
	if !proto.ValidWALSegment(f) {
		return walSeg{}, fmt.Errorf("%q is not a WAL file's name", f)
	}
	log, _ := strconv.ParseUint(f[8:16], 16, 32)
	seg, _ := strconv.ParseUint(f[16:24], 16, 32)
	if seg >= walSegsPerLog {
		return walSeg{}, fmt.Errorf("%q is not a WAL file of the size Stackstead's databases use", f)
	}
	return walSeg{tl: f[:8], num: log*walSegsPerLog + seg}, nil
}

func (w walSeg) String() string {
	return fmt.Sprintf("%s%08X%08X", w.tl, w.num/walSegsPerLog, w.num%walSegsPerLog)
}

// walFiles are the WAL files from first to last, in order, and the one
// after last, which a copy that reached the end found missing.
func walFiles(first, last string) ([]string, string, error) {
	a, err := parseWALSeg(first)
	if err != nil {
		return nil, "", err
	}
	b, err := parseWALSeg(last)
	if err != nil {
		return nil, "", err
	}
	if a.tl != b.tl {
		return nil, "", errors.New("the base backup and the last file sent are on different timelines")
	}
	if b.num < a.num {
		return nil, "", errors.New("nothing was sent after the base backup began")
	}
	if b.num-a.num >= maxWALFiles {
		return nil, "", fmt.Errorf("going back needs %d change files, more than one restore fetches", b.num-a.num+1)
	}
	out := make([]string, 0, b.num-a.num+1)
	for n := a.num; n <= b.num; n++ {
		out = append(out, walSeg{tl: a.tl, num: n}.String())
	}
	return out, walSeg{tl: a.tl, num: b.num + 1}.String(), nil
}

// baseStart is the WAL file a base backup (as WAL-G names it) begins in.
func baseStart(base string) string { return base[len("base_") : len("base_")+24] }

// walgBaseName is a base backup's name as WAL-G gives it.
var walgBaseName = regexp.MustCompile(`^base_[0-9A-F]{24}(_D_[0-9A-F]{24})?$`)

// restoreTarget is where recovery stops, as postgresql.conf lines, and its
// kind: "time" or "name".
func restoreTarget(p *proto.PITRJob) (string, string, error) {
	switch {
	case p.TargetName != "" && !p.TargetTime.IsZero():
		return "", "", errors.New("the job named both a moment and a second")
	case p.TargetName != "":
		if !proto.ValidMomentPoint(p.TargetName) {
			return "", "", errors.New("that is not a moment Stackstead named")
		}
		return "recovery_target_name = '" + p.TargetName + "'", "name", nil
	case !p.TargetTime.IsZero():
		return "recovery_target_time = '" + p.TargetTime.UTC().Format("2006-01-02 15:04:05.000000") + "+00'", "time", nil
	}
	return "", "", errors.New("the job did not say where to stop")
}

// restoreSpare is the least kept free beside a copy: a tenth of the disk
// (the disk guard drops changes past 90% full), and never under 1 GB.
func restoreSpare(total uint64) uint64 { return max(total/10, 1<<30) }

// volumeDisker finds where a named volume's files are on the server.
type volumeDisker interface {
	VolumeDir(ctx context.Context, name string) (string, error)
}

// restoreDisk is the free and total bytes of the disk the volume is on.
func (r *Reconciler) restoreDisk(ctx context.Context, volume string) (uint64, uint64, error) {
	if r.RestoreDisk != nil {
		return r.RestoreDisk(ctx, volume)
	}
	dir := "/"
	if vd, ok := r.Driver.(volumeDisker); ok {
		if d, err := vd.VolumeDir(ctx, volume); err == nil && d != "" {
			if _, _, err := diskFree(d); err == nil {
				dir = d
			}
		}
	}
	return diskFree(dir)
}

// pitrRestore builds the copy's data for live database db.
// envs holds WAL-G's environment for each key generation's place, the
// base's place first.
func (r *Reconciler) pitrRestore(ctx context.Context, db *proto.DBRef, p *proto.PITRJob, envs [][]string) (*proto.PITRRestored, error) {
	if len(envs) == 0 {
		return nil, errors.New("the job named no place to fetch from")
	}
	env := envs[0]
	target, kind, err := restoreTarget(p)
	if err != nil {
		return nil, err
	}
	if !walgBaseName.MatchString(p.Base) {
		return nil, errors.New("the job did not name a base backup")
	}
	if !proto.ValidWALSegment(p.LastFile) {
		return nil, errors.New("the job did not say which change file is the last")
	}
	files, next, err := walFiles(baseStart(p.Base), p.LastFile)
	if err != nil {
		return nil, err
	}
	run := r.resticDriver()
	bs, ok := r.Driver.(Besider)
	if run == nil || !ok || r.WALG == nil {
		return nil, errors.New("this helper cannot run a one-off container for a database")
	}
	name, err := r.runningContainer(ctx, db.ServiceID)
	if err != nil {
		return nil, errors.New("the live database is not running, so its image and volumes are not known")
	}
	info, err := bs.Beside(ctx, name)
	if err != nil {
		return nil, err
	}
	// Only the copy's new volumes, each in place of a live one: never a
	// live volume itself.
	live := make([]string, 0, len(info.Volumes))
	for _, m := range info.Volumes {
		live = append(live, m.Volume)
	}
	mounts := make([]docker.Mount, 0, len(info.Volumes)+2)
	for _, m := range info.Volumes {
		to, ok := p.Into[m.Volume]
		if !ok || !strings.HasPrefix(to, m.Volume+"-r") || slices.Contains(live, to) {
			return nil, fmt.Errorf("the job gave no new volume for %s", m.Volume)
		}
		m.Volume = to
		mounts = append(mounts, m)
	}
	if len(mounts) == 0 {
		return nil, errors.New("the live database has no volume to restore into")
	}
	// The disk must hold the copy and its changes, and keep a tenth spare.
	list, err := r.baseList(ctx, env)
	if err != nil {
		return nil, fmt.Errorf("could not list the base backups: %w", err)
	}
	i := slices.IndexFunc(list, func(b walgBase) bool { return b.Name == p.Base })
	if i < 0 {
		return nil, errors.New("the storage does not list the base backup")
	}
	data := uint64(max(list[i].Uncompressed, 0))
	if data == 0 {
		data = 3 * uint64(max(list[i].Compressed, 0))
	}
	changes := uint64(len(files)) * walSegBytes
	// The copy's volumes are made where the live one is, on the same disk.
	free, total, err := r.restoreDisk(ctx, live[0])
	if err != nil {
		return nil, fmt.Errorf("could not read the server's free space: %w", err)
	}
	if spare := restoreSpare(total); free < data+changes+spare {
		return nil, fmt.Errorf("the server has %s free, and the copy needs about %s (%s of data, %s of changes to replay, and %s kept free so live keeps running), so it was not built",
			sizeWords(int64(free)), sizeWords(int64(data+changes+spare)), sizeWords(int64(data)), sizeWords(int64(changes)), sizeWords(int64(spare)))
	}
	// The fetched changes live in a volume of the copy's own, removed
	// after.
	fetchVol := mounts[0].Volume + "-wal"
	if slices.Contains(live, fetchVol) {
		return nil, errors.New("the copy's volume names a live volume")
	}
	// Made with Stackstead's label, so removing it after passes the label check (#587).
	if ve, ok := run.(interface {
		EnsureVolume(ctx context.Context, name string, labels map[string]string) error
	}); ok {
		if err := ve.EnsureVolume(ctx, fetchVol, nil); err != nil {
			return nil, err
		}
	}
	if vr, ok := run.(volumeRemover); ok {
		defer func() { _ = vr.RemoveVolume(context.WithoutCancel(ctx), fetchVol) }()
	}
	secretFiles := map[string][]byte{walFetchFiles: []byte(strings.Join(files, "\n") + "\n")}
	for i, e := range envs {
		cfg, err := walgConfig(e, db, "")
		if err != nil {
			return nil, err
		}
		defer clear(cfg)
		name := walgConfigBeside
		if i > 0 {
			name = fmt.Sprintf("/run/stackstead/walg-%d.json", i)
		}
		secretFiles[name] = cfg
	}
	fetch := docker.OneShot{
		Image:      info.Image,
		Entrypoint: []string{"sh", "-c", fetchScript},
		Env:        []string{"HOME=/tmp", "BASE=" + p.Base, "TL=" + p.LastFile[:8], "N=" + strconv.Itoa(len(envs))},
		Files:      secretFiles,
		Mounts: append(slices.Clone(mounts),
			docker.Mount{Volume: fetchVol, Target: walFetchDir},
			docker.Mount{Bind: r.WALG.Bin(), Target: walgInBeside, ReadOnly: true}),
		NanoCPUs: 2e9, Memory: 2 << 30, BlkioWeight: 100,
		Labels: map[string]string{"stackstead.walg": "restore-fetch", docker.LabelJob: "restore"},
	}
	trustStorage(&fetch)
	if stderr, err := run.RunOnce(ctx, fetch, nil, &bytes.Buffer{}); err != nil {
		if m := docker.OutOfMemoryAs(err, "The restore"); m != "" {
			return nil, errors.New(m)
		}
		var ee *docker.ExitError
		if errors.As(err, &ee) {
			return nil, errors.New(lastLine(stderr))
		}
		return nil, err
	}
	replay := docker.OneShot{
		Image:      info.Image,
		Entrypoint: []string{"sh", "-c", restoreScript},
		Env: []string{"HOME=/tmp", "PGU=" + db.PGUser(), "TARGET=" + target, "KIND=" + kind,
			"LAST=" + p.LastFile, "NEXT=" + next},
		Mounts:   append(slices.Clone(mounts), docker.Mount{Volume: fetchVol, Target: walFetchDir, ReadOnly: true}),
		NanoCPUs: 2e9, Memory: 2 << 30, BlkioWeight: 100,
		Labels:  map[string]string{"stackstead.walg": "restore", docker.LabelJob: "restore"},
		Network: "none",
	}
	var out bytes.Buffer
	stderr, err := run.RunOnce(ctx, replay, nil, &out)
	if err != nil {
		if m := docker.OutOfMemoryAs(err, "The restore"); m != "" {
			return nil, errors.New(m)
		}
		var ee *docker.ExitError
		if errors.As(err, &ee) {
			return nil, errors.New(lastLine(stderr))
		}
		return nil, err
	}
	done, err := parseRestored(out.String())
	if err != nil {
		return nil, err
	}
	if kind == "time" && done.LastChange.After(p.TargetTime) {
		return nil, fmt.Errorf("the copy holds a change from %s, after the second asked for, so it was not used",
			done.LastChange.UTC().Format("15:04:05.000000 UTC"))
	}
	return done, nil
}

// parseRestored reads the script's last line.
func parseRestored(out string) (*proto.PITRRestored, error) {
	lines := strings.Split(strings.TrimSpace(out), "\n")
	last := strings.TrimSpace(lines[len(lines)-1])
	rest, ok := strings.CutPrefix(last, "stackstead-restored ")
	if !ok {
		return nil, errors.New("the copy's database did not say it finished")
	}
	done := &proto.PITRRestored{}
	for _, f := range strings.Fields(rest) {
		k, v, _ := strings.Cut(f, "=")
		switch k {
		case "end":
			done.ReachedEnd = v == "1"
		case "last":
			if v != "" {
				t, err := time.Parse(time.RFC3339Nano, v)
				if err != nil {
					return nil, fmt.Errorf("the last change's time %q: %w", v, err)
				}
				done.LastChange = t
			}
		}
	}
	return done, nil
}
