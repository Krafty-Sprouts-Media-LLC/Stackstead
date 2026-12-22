// A ClickHouse app part's backup before its files are copied (#2061).
// ClickHouse merges its data files in the background, so files copied while
// it runs can hold a mix of old and new parts. Its own BACKUP command takes a
// consistent copy, written into the data folder's backups folder (the stock
// image allows BACKUP there by default), so it is in the same restore point
// and comes back with the volume; RESTORE ALL FROM File('stackstead-dump.zip')
// loads it.
package agent

import "github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"

// chDumpScript runs in the part's own container, so the password never leaves
// it: the client reads it from its environment, not a command line. $1 is the
// data folder. The user is the image's CLICKHOUSE_USER (or default), with its
// password from CLICKHOUSE_PASSWORD or CLICKHOUSE_PASSWORD_FILE. The backup
// is written under another name and renamed once ClickHouse says it was
// created, so a half-written one never replaces a whole one.
const chDumpScript = `set -eu
d="$1"
command -v clickhouse-client >/dev/null 2>&1 || { echo "this image has no clickhouse-client" >&2; exit 3; }
val() {
  eval "v=\${$1:-}"
  eval "f=\${$1_FILE:-}"
  if [ -z "$v" ] && [ -n "$f" ] && [ -r "$f" ]; then v=$(cat "$f"); fi
  printf %s "$v"
}
user=$(val CLICKHOUSE_USER)
[ -n "$user" ] || user=default
CLICKHOUSE_USER="$user"
CLICKHOUSE_PASSWORD=$(val CLICKHOUSE_PASSWORD)
export CLICKHOUSE_USER CLICKHOUSE_PASSWORD
dir="$d/backups"
part="$dir/.` + proto.ClickHouseDumpPart + `"
# ClickHouse makes the backups folder itself, as its own user: one made here
# would be root's, and ClickHouse could not write into it.
rm -f "$part"
trap 'rm -f "$part"' EXIT
# Room first: a full disk would stop ClickHouse itself. Its parts are
# compressed already, so the backup is about their size on disk.
need=$(clickhouse-client -q "select intDiv(sum(bytes_on_disk), 1024) from system.parts where active and database not in ('system', 'INFORMATION_SCHEMA', 'information_schema')" 2>/dev/null || true)
free=$(df -Pk "$d" 2>/dev/null | tail -n 1 | tr -s ' ' | cut -d' ' -f4)
case "$need$free" in ''|*[!0-9]*) need="" ;; esac
if [ -n "$need" ] && [ -n "$free" ] && [ "$free" -lt $(( need + need / 4 + 65536 )) ]; then
  echo "not enough free disk for the backup: it may need up to $(( (need + need / 4 + 65536) / 1024 )) MB and $(( free / 1024 )) MB is free in the data folder" >&2
  exit 5
fi
said=$(clickhouse-client -q "BACKUP ALL EXCEPT DATABASES system, INFORMATION_SCHEMA, information_schema TO File('.` + proto.ClickHouseDumpPart + `')")
case "$said" in *BACKUP_CREATED*) ;; *) echo "the backup did not finish: $said" >&2; exit 4 ;; esac
mv -f "$part" "$dir/` + proto.ClickHouseDumpFile + `"
`
