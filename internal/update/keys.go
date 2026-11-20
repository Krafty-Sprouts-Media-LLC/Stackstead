package update

import "crypto/ed25519"

// TrustedKeys are the public halves of the keys that sign Stackstead
// releases. A release is used only if one of them signed its manifest. To
// replace a key: ship a release that trusts both, sign with the new one,
// then drop the old one. Empty until the owner makes the signing key
// (`go run ./tools/task signing-key`); with no key, nothing is trusted.
var TrustedKeys []ed25519.PublicKey
