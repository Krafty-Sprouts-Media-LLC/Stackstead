package importer

// The move's SSH login (design section 5): one ed25519 pair per move. The
// public half goes into root's authorized_keys on each Dokploy server,
// usable only from the target server's address; the private half is sealed
// and goes only to the target server's helper.

import (
	"crypto/ed25519"
	"crypto/rand"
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

// KeyLine is the authorized_keys line for a move: usable only from the
// target server's address, with no forwarding and no terminal.
func KeyLine(moveID uuid.UUID, targetIP, public string) string {
	return `from="` + targetIP + `",no-agent-forwarding,no-port-forwarding,no-X11-forwarding,no-pty ` + public + " stackstead-move-" + moveID.String()
}

// AddLine is the command the owner runs as root on a Dokploy server to add
// the move's line.
func AddLine(moveID uuid.UUID, targetIP, public string) string {
	return "mkdir -p /root/.ssh && chmod 700 /root/.ssh && echo '" + KeyLine(moveID, targetIP, public) + "' >> " + keysFile + " && chmod 600 " + keysFile
}

// RemoveLine is the command that removes the move's line again.
func RemoveLine(moveID uuid.UUID) string {
	return "sed -i '/stackstead-move-" + moveID.String() + "/d' " + keysFile
}
