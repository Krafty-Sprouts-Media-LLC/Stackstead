package agent

import "github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"

// pgDumpScript is sqlDumpScript for a PostgreSQL app part (#1559). It runs
// in the part's own container, so the password never leaves it. $1 is the
// data folder.
//
// It signs in as the image's own user: POSTGRES_USER (the official image
// and those built on it, "postgres" when unset), or for Bitnami the
// postgres user when POSTGRESQL_POSTGRES_PASSWORD is set, else
// POSTGRESQL_USERNAME. A password kept in a file (_FILE, Docker secrets)
// is read from it. It tries the image's own socket first (the official
// image trusts it), then 127.0.0.1 with the password.
//
// A superuser dumps everything with pg_dumpall: roles, then each database
// in its own snapshot. Any other user dumps its own database with pg_dump.
// Room is checked first. The dump is written beside the data under another
// name and renamed only when it ends with the program's "dump complete"
// line, so a half-written dump never replaces a whole one. PostgreSQL
// ignores a plain file in its data folder.
const pgDumpScript = `set -eu
d="$1"
command -v pg_dumpall >/dev/null && command -v psql >/dev/null || { echo "this image has no pg_dumpall or psql" >&2; exit 3; }
# val NAME: $NAME, or what the file $NAME_FILE holds (Docker secrets).
val() {
  eval "v=\${$1:-}"
  eval "f=\${$1_FILE:-}"
  if [ -z "$v" ] && [ -n "$f" ] && [ -r "$f" ]; then v=$(cat "$f"); fi
  printf %s "$v"
}
user=$(val POSTGRES_USER)
pw=$(val POSTGRES_PASSWORD)
db=$(val POSTGRES_DB)
if [ -z "$user" ]; then
  bpw=$(val POSTGRESQL_POSTGRES_PASSWORD)
  buser=$(val POSTGRESQL_USERNAME)
  if [ -n "$bpw" ]; then
    user=postgres pw="$bpw"
  elif [ -n "$buser" ]; then
    user="$buser" pw=$(val POSTGRESQL_PASSWORD) db=$(val POSTGRESQL_DATABASE)
  else
    pw="${pw:-$(val POSTGRESQL_PASSWORD)}"
  fi
fi
export PGUSER="${user:-postgres}" PGPASSWORD="$pw" PGDATABASE="${db:-${user:-postgres}}" PGCONNECT_TIMEOUT=10
q() { psql -X -A -t -v ON_ERROR_STOP=1 -c "$1"; }
if ! err=$(q "select 1" 2>&1 >/dev/null); then
  export PGHOST=127.0.0.1
  if ! err=$(q "select 1" 2>&1 >/dev/null); then
    printf '%s\n' "$err" | tail -n 1 >&2
    exit 7
  fi
fi
super=$(q "select rolsuper from pg_roles where rolname = current_user")
if [ "$super" = t ]; then
  size="select ceil(coalesce(sum(pg_database_size(datname)),0)/1024) from pg_database where datallowconn"
else
  size="select ceil(pg_database_size(current_database())/1024)"
fi
# Room first; when the server or df cannot say, the check is skipped and
# the dump fails by itself if it must.
need=$(q "$size" 2>/dev/null || true)
` + dumpRoom + `
umask 077
if [ "$super" = t ]; then
  pg_dumpall > "$d/.` + proto.DumpFile + `.part"
else
  pg_dump "$PGDATABASE" > "$d/.` + proto.DumpFile + `.part"
  only=1
fi
tail -n 5 "$d/.` + proto.DumpFile + `.part" | grep -q "dump complete" || { echo "the dump ended early" >&2; exit 4; }
mv -f "$d/.` + proto.DumpFile + `.part" "$d/` + proto.DumpFile + `"
# Said last, once the dump is whole: only this database was dumped.
[ -z "${only:-}" ] || echo "dumped-one"
`

// dumpRoom is the room check both dump scripts make before they write
// (#1559 review). $need is what the server says its data holds, in KB, or
// empty. A dump can be larger than that (compressed text and JSON, bytea
// written as hex), and a full disk stops the database itself, so it asks
// for twice that plus 64 MB. From here on a dump that fails for any reason,
// the disk filling after all included, removes its half-written file, so
// a database that stopped for want of room can start again.
const dumpRoom = `rm -f "$d/.` + proto.DumpFile + `.part"
trap 'rm -f "$d/.` + proto.DumpFile + `.part"' EXIT
free=$(df -Pk "$d" 2>/dev/null | tail -n 1 | tr -s ' ' | cut -d' ' -f4)
case "$need$free" in ''|*[!0-9]*) need="" ;; esac
if [ -n "$need" ] && [ -n "$free" ] && [ "$free" -lt $(( need * 2 + 65536 )) ]; then
  echo "not enough free disk for the dump: it may need up to $(( (need * 2 + 65536) / 1024 )) MB and $(( free / 1024 )) MB is free in the data folder" >&2
  exit 5
fi`
