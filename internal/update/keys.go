package update

import (
	"crypto/ed25519"
	"encoding/hex"
)

// TrustedKeys are the public halves of the keys that sign Stackstead
// releases. A release is used only if one of them signed its manifest. To
// replace a key: ship a release that trusts both, sign with the new one,
// then drop the old one. Empty until the owner makes the signing key
// (`go run ./tools/task signing-key` prints the line to add here); with no
// key, nothing is trusted.
var TrustedKeys = []ed25519.PublicKey{}

// mustHex reads a public key written in hex; a wrong line fails at start.
func mustHex(s string) []byte {
	b, err := hex.DecodeString(s)
	if err != nil || len(b) != ed25519.PublicKeySize {
		panic("update: a trusted key is not a 32-byte hex public key")
	}
	return b
}

var _ = mustHex // used by the lines added to TrustedKeys
