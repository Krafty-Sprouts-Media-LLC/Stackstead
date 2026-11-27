package importer

// The move's SSH login (design section 5): one ed25519 pair per move. The
// public half goes into root's authorized_keys on each Dokploy server,
// usable only from the target server's address; the private half is sealed
// and goes only to the target server's helper.

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/pem"
	"strings"

	"github.com/google/uuid"
	"golang.org/x/crypto/ssh"
)

// NewKeyPair makes a move's key pair: the private key in OpenSSH form and
// the public key as an authorized_keys entry ("ssh-ed25519 AAAA...").
func NewKeyPair(moveID uuid.UUID) (private []byte, public string, err error) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, "", err
	}
	block, err := ssh.MarshalPrivateKey(priv, "stackstead-move-"+moveID.String())
	if err != nil {
		return nil, "", err
	}
	sp, err := ssh.NewPublicKey(pub)
	if err != nil {
		return nil, "", err
	}
	return pem.EncodeToMemory(block), strings.TrimSpace(string(ssh.MarshalAuthorizedKey(sp))), nil
}

// keysFile is where the move's line goes on a Dokploy server.
const keysFile = "/root/.ssh/authorized_keys"

// gateFile is the program the move's key runs: the key can run nothing else.
const gateFile = "/usr/local/sbin/stackstead-move-gate"

// GateScript lets the move's key run only the commands a move sends (#579,
// the owner's decision: the key must not be a root shell). It compares the
// command, with its single-quoted values taken out, to the move's own
// shapes. Refused: a newline, a backslash, a double quote, a quoted value
// that starts with "-" (it would become an option), and anything chained on
// (; | & $( > < and backticks) outside the one fixed awk program. The
// values that vary are paths, container names, and the SQL psql runs inside
// a database's own container: they can read, but nothing runs on the host
// beyond these commands.
const GateScript = `#!/bin/sh
c="$SSH_ORIGINAL_COMMAND"
no() { echo "stackstead: this key may not run that" >&2; exit 1; }
nl='
'
case "$c" in *"$nl"*|*\\*|*\"*) no ;; esac
case "$c" in *"'-"*) no ;; esac
s=$(printf '%s' "$c" | sed "s/'[^']*'//g")
case "$s" in *[\;\&\|\` + "`" + `\$\<\>\(\)\{\}]*) bad=1 ;; *) bad=0 ;; esac
ok=0
case "$s" in
  "command -v rsync"|"docker exec  psql -U  -d  -Atc "|"docker exec  pg_dumpall --globals-only -U "|"docker exec  pg_dump -Fc -U  -d "|"tar -C  -cf - ."|"docker save "|"du -sb "|"docker ps --filter  --format ")
    [ "$bad" = 0 ] && ok=1 ;;
  "find  -type f -exec stat -c %s {} + | awk ")
    # The awk program must be exactly the importer's: nothing else may run.
    case "$c" in "find '"*"' -type f -exec stat -c %s {} + | awk '{n++; s+=\$1} END {print n+0, s+0}'") ok=1 ;; esac ;;
  "docker exec -i  sh -c ")
    case "$c" in
      *" sh -c 'read -r REDISCLI_AUTH; export REDISCLI_AUTH; redis-cli LASTSAVE'"|*" sh -c 'read -r REDISCLI_AUTH; export REDISCLI_AUTH; redis-cli BGSAVE'") ok=1 ;;
    esac ;;
  "sed -i  /root/.ssh/authorized_keys")
    # Only the move's own id, so the sed script can't carry a command (sed's e).
    id=${c#"sed -i '/stackstead-move-"}
    id=${id%"/d' /root/.ssh/authorized_keys"}
    case "$id" in ""|*[!0-9a-f-]*) ;; *) ok=1 ;; esac ;;
  "rsync --server --sender "*)
    case "$s" in *[!A-Za-z0-9\ .=,-]*) ;; *) ok=1 ;; esac ;;
esac
[ "$ok" = 1 ] || no
exec sh -c "$c"
`

// KeyLine is the authorized_keys line for a move: usable only from the
// target server's address, with no forwarding and no terminal, and running
// only the gate (#579).
func KeyLine(moveID uuid.UUID, targetIP, public string) string {
	return `command="` + gateFile + `",from="` + targetIP + `",no-agent-forwarding,no-port-forwarding,no-X11-forwarding,no-pty ` + public + " stackstead-move-" + moveID.String()
}

// AddLine is the command the owner runs as root on a Dokploy server to add
// the move's line, with the gate it runs.
func AddLine(moveID uuid.UUID, targetIP, public string) string {
	gate := base64.StdEncoding.EncodeToString([]byte(GateScript))
	return "echo '" + gate + "' | base64 -d > " + gateFile + " && chmod 755 " + gateFile +
		" && mkdir -p /root/.ssh && chmod 700 /root/.ssh && echo '" + KeyLine(moveID, targetIP, public) + "' >> " + keysFile + " && chmod 600 " + keysFile
}

// RemoveLine is the command that removes the move's line again, and its gate
// when no other move's line is left.
func RemoveLine(moveID uuid.UUID) string {
	return "sed -i '/stackstead-move-" + moveID.String() + "/d' " + keysFile +
		" && (grep -q stackstead-move- " + keysFile + " || rm -f " + gateFile + ")"
}
