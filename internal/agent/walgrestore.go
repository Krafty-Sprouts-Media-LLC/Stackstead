package agent

// Restore to a second or a named moment (Phase 9 point-in-time, task 5).
// A test copy's PostgreSQL data is built before the copy starts, in a
// one-off container on the copy's own new volumes: the live database's
// image (WAL-G must put the data where PostgreSQL looks), WAL-G's settings
// in its root-only secret file, and the pinned binary read-only. In it WAL-G
// fetches the base backup, then PostgreSQL replays the changes it fetches up
// to the second or the moment and is promoted, then stopped cleanly. The
// one-off has no network but its own, and it never mounts a live volume, so
// the live database is never touched. Nothing of the recovery, and no
// secret, is left in the copy's data. When nothing changed between the last
// change sent and the second asked for, PostgreSQL refuses to stop there; it
// then replays to the end of what was sent, and says what it last replayed.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent/docker"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// restoreScript runs in the one-off. $BASE, $PGU and $TARGET come from its
// environment (none is a secret); WAL-G's settings come from the secret
// file, copied for PostgreSQL's own restore_command and removed after.
const restoreScript = `set -eu
D="${PGDATA:-/var/lib/postgresql/data}"
C=/run/stackstead/walg.json
if [ -e "$D/PG_VERSION" ]; then echo "The copy's volume already holds a database." >&2; exit 3; fi
mkdir -p "$D"
/stackstead/wal-g --config "$C" backup-fetch "$D" "$BASE" >/dev/null
install -o postgres -m 600 "$C" /tmp/walg.json
{
  echo "# stackstead restore begin"
  echo "restore_command = '/stackstead/wal-g --config /tmp/walg.json wal-fetch \"%f\" \"%p\"'"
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
      sed -i -e '/^recovery_target_time/d' -e '/^recovery_target_name/d' "$D/postgresql.auto.conf"
      end=1
      start
      continue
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
rm -f /tmp/walg.json
echo "stackstead-restored end=$end last=$last"
`

// walgBaseName is a base backup's name as WAL-G gives it.
var walgBaseName = regexp.MustCompile(`^base_[0-9A-F]{24}(_D_[0-9A-F]{24})?$`)

// restoreTarget is where recovery stops, as postgresql.conf lines.
func restoreTarget(p *proto.PITRJob) (string, error) {
	switch {
	case p.TargetName != "" && !p.TargetTime.IsZero():
		return "", errors.New("the job named both a moment and a second")
	case p.TargetName != "":
		if !proto.ValidMomentPoint(p.TargetName) {
			return "", errors.New("that is not a moment Stackstead named")
		}
		return "recovery_target_name = '" + p.TargetName + "'", nil
	case !p.TargetTime.IsZero():
		return "recovery_target_time = '" + p.TargetTime.UTC().Format("2006-01-02 15:04:05.000000") + "+00'", nil
	}
	return "", errors.New("the job did not say where to stop")
}

// pitrRestore builds the copy's data for live database db.
func (r *Reconciler) pitrRestore(ctx context.Context, db *proto.DBRef, p *proto.PITRJob, env []string) (*proto.PITRRestored, error) {
	target, err := restoreTarget(p)
	if err != nil {
		return nil, err
	}
	if !walgBaseName.MatchString(p.Base) {
		return nil, errors.New("the job did not name a base backup")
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
	mounts := make([]docker.Mount, 0, len(info.Volumes)+1)
	for _, m := range info.Volumes {
		to, ok := p.Into[m.Volume]
		if !ok || !strings.HasPrefix(to, m.Volume+"-r") || slices.Contains(live, to) {
			return nil, fmt.Errorf("the job gave no new volume for %s", m.Volume)
		}
		m.Volume = to
		mounts = append(mounts, m)
	}
	cfg, err := walgConfig(env, db, "")
	if err != nil {
		return nil, err
	}
	defer clear(cfg)
	o := docker.OneShot{
		Image:      info.Image,
		Entrypoint: []string{"sh", "-c", restoreScript},
		Env:        []string{"HOME=/tmp", "BASE=" + p.Base, "PGU=" + db.PGUser(), "TARGET=" + target},
		Files:      map[string][]byte{walgConfigBeside: cfg},
		Mounts:     append(mounts, docker.Mount{Bind: r.WALG.Bin(), Target: walgInBeside, ReadOnly: true}),
		NanoCPUs:   2e9, Memory: 2 << 30, BlkioWeight: 100,
		Labels: map[string]string{"stackstead.walg": "restore"},
	}
	var out bytes.Buffer
	stderr, err := run.RunOnce(ctx, o, nil, &out)
	if err != nil {
		var ee *docker.ExitError
		if errors.As(err, &ee) {
			return nil, errors.New(lastLine(stderr))
		}
		return nil, err
	}
	return parseRestored(out.String())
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
