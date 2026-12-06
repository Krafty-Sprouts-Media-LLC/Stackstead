// A MySQL or MariaDB app part's dump before its files are copied (#1428).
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
// database. The dump is written beside the data under another name and
// renamed only when the program ended it with its "Dump completed" line,
// so a half-written dump never replaces a whole one.
const sqlDumpScript = `set -eu
d="$1"
dump=$(command -v mariadb-dump || command -v mysqldump) || { echo "this image has no mariadb-dump or mysqldump" >&2; exit 3; }
rootpw="${MARIADB_ROOT_PASSWORD:-${MYSQL_ROOT_PASSWORD:-}}"
user="${MARIADB_USER:-${MYSQL_USER:-}}"
if [ -n "$rootpw" ] || [ -z "$user" ]; then
  export MYSQL_PWD="$rootpw"
  set -- -u root --all-databases
else
  export MYSQL_PWD="${MARIADB_PASSWORD:-${MYSQL_PASSWORD:-}}"
  set -- -u "$user" --databases "${MARIADB_DATABASE:-${MYSQL_DATABASE:-}}"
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
	if d.Engine != "mysql" {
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
	stderr, err := ex.ExecIn(ctx, name, []string{"sh", "-c", sqlDumpScript, "sh", d.Path}, nil, io.Discard)
	if err != nil {
		if msg := strings.TrimSpace(stderr); msg != "" {
			return "", errors.New(lastLine(msg))
		}
		return "", err
	}
	return proto.DumpedDump, nil
}
