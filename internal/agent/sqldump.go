// A MySQL or MariaDB (#1428) or PostgreSQL (#1559) app part's dump before
// its files are copied.
// Files copied while the server runs can catch it mid-write, so a restore
// may not start; a dump taken in one transaction always loads. The dump is
// written into the data folder itself (proto.DumpFile), so it is in the
// same restore point and comes back with the volume.
package agent

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// sqlDumpScript runs in the part's own container, so the password never
// leaves it: not in the job, not on a command line, not in a log. $1 is
// the data folder. It signs in as root when the image was given a root
// password (or allows none), else as the image's own user for its one
// database. A password kept in a file (MARIADB_ROOT_PASSWORD_FILE and the
// like, Docker secrets) is read from it. Free disk is checked first.
// The dump is written beside the data under another name and
// renamed only when the program ended it with its "Dump completed" line,
// so a half-written dump never replaces a whole one.
const sqlDumpScript = `set -eu
d="$1"
dump=$(command -v mariadb-dump || command -v mysqldump) || { echo "this image has no mariadb-dump or mysqldump" >&2; exit 3; }
# val NAME: $NAME, or what the file $NAME_FILE holds (Docker secrets).
val() {
  eval "v=\${$1:-}"
  eval "f=\${$1_FILE:-}"
  if [ -z "$v" ] && [ -n "$f" ] && [ -r "$f" ]; then v=$(cat "$f"); fi
  printf %s "$v"
}
rootpw=$(val MARIADB_ROOT_PASSWORD)
[ -n "$rootpw" ] || rootpw=$(val MYSQL_ROOT_PASSWORD)
user=$(val MARIADB_USER)
[ -n "$user" ] || user=$(val MYSQL_USER)
if [ -n "$rootpw" ] || [ -z "$user" ]; then
  export MYSQL_PWD="$rootpw"
  set -- -u root --all-databases
else
  pw=$(val MARIADB_PASSWORD)
  [ -n "$pw" ] || pw=$(val MYSQL_PASSWORD)
  db=$(val MARIADB_DATABASE)
  [ -n "$db" ] || db=$(val MYSQL_DATABASE)
  [ -n "$db" ] || { echo "no root password is set and the part names no database (MARIADB_DATABASE or MYSQL_DATABASE), so there is nothing its user can dump" >&2; exit 6; }
  export MYSQL_PWD="$pw"
  set -- -u "$user" --databases "$db"
fi
# Room first: a full disk would stop the database itself. The size asked
# for is what the server says its tables and indexes hold, which is more
# than a dump of them; the data folder's own size is not used, since its
# binary logs, redo and undo files never go into a dump. When the server
# or df cannot say, the check is skipped: the dump then fails by itself
# if it must.
rm -f "$d/.` + proto.DumpFile + `.part"
client=$(command -v mariadb || command -v mysql || true)
need=""
if [ -n "$client" ]; then
  need=$("$client" "$1" "$2" -N -B -e "select ceil(coalesce(sum(data_length+index_length),0)/1024) from information_schema.tables where table_schema not in ('information_schema','performance_schema','sys')" 2>/dev/null || true)
fi
free=$(df -Pk "$d" 2>/dev/null | tail -n 1 | tr -s ' ' | cut -d' ' -f4)
case "$need$free" in ''|*[!0-9]*) need="" ;; esac
if [ -n "$need" ] && [ -n "$free" ] && [ "$free" -lt "$need" ]; then
  echo "not enough free disk for the dump: it needs about $(( need / 1024 )) MB and $(( ${free:-0} / 1024 )) MB is free in the data folder" >&2
  exit 5
fi
umask 077
"$dump" "$@" --single-transaction --quick --routines --events --triggers > "$d/.` + proto.DumpFile + `.part"
tail -n 5 "$d/.` + proto.DumpFile + `.part" | grep -q "Dump completed" || { echo "the dump ended early" >&2; exit 4; }
mv -f "$d/.` + proto.DumpFile + `.part" "$d/` + proto.DumpFile + `"
`

// dumpBeforeCopy dumps the part's databases into its data folder and says
// how the backup is safe: proto.DumpedDump, or proto.DumpedStopped when
// the part is not running (a stopped server's files are whole). An error
// fails the backup: a copy that may not restore is never recorded as good.
func (r *Reconciler) dumpBeforeCopy(ctx context.Context, b *proto.BackupJob) (string, error) {
	d := b.Dump
	if d == nil {
		return "", nil
	}
	script := ""
	switch d.Engine {
	case "mysql":
		script = sqlDumpScript
	case "postgres":
		script = pgDumpScript
	default:
		return "", fmt.Errorf("this helper cannot dump a %q database; update it", d.Engine)
	}
	if !path.IsAbs(d.Path) || path.Clean(d.Path) != d.Path || strings.ContainsAny(d.Path, "\n\x00") {
		return "", fmt.Errorf("the data folder %q is not a plain path", d.Path)
	}
	ex, ok := r.Driver.(ContainerExec)
	if !ok {
		return "", errors.New("this helper cannot reach into containers")
	}
	name, err := r.runningContainer(ctx, hostOf(b))
	if err != nil {
		if err.Error() == "not running" {
			return proto.DumpedStopped, nil
		}
		return "", err
	}
	stderr, err := ex.ExecIn(ctx, name, []string{"sh", "-c", script, "sh", d.Path}, nil, io.Discard)
	if err != nil {
		if msg := strings.TrimSpace(stderr); msg != "" {
			return "", errors.New(dumpWhy(lastLine(msg)))
		}
		return "", err
	}
	return proto.DumpedDump, nil
}

// dumpWhy adds what to do to the two failures a person can fix. The images
// read their password variables only when the data folder is first made,
// so a password changed since (in phpMyAdmin, say) no longer matches them.
func dumpWhy(msg string) string {
	if strings.Contains(msg, "Access denied") || strings.Contains(msg, "password authentication failed") {
		return msg + ". The password in this part's variables no longer opens its database: it was probably changed after the part first started. Set the variable to the current password."
	}
	return msg
}
