package agent

import (
	"regexp"
	"strings"
)

// storageReasons are what the backup tools (restic, WAL-G) write when a
// storage refuses, and the same in words (#2245). The first that fits counts.
var storageReasons = []struct{ has, words string }{
	{"certificate signed by unknown authority", "the storage's certificate is not one this server trusts"},
	{"certificate has expired", "the storage's certificate has expired"},
	{"already locked", "another backup or clean-up is using the storage; it is tried again"},
	{"command can be used to remove stale locks", "another backup or clean-up is using the storage; it is tried again"},
	{"no such host", "the storage's address was not found"},
	{"connection refused", "the storage refused the connection"},
	{"i/o timeout", "the storage did not answer in time"},
	{"TLS handshake timeout", "the storage did not answer in time"},
	{"network is unreachable", "this server could not reach the storage"},
	{"InvalidAccessKeyId", "the storage does not know this access key"},
	{"SignatureDoesNotMatch", "the storage refused the secret key"},
	{"NoSuchBucket", "the storage has no bucket of that name"},
	{"AccessDenied", "the storage refused this access key: it may not read or write there"},
	{"QuotaExceeded", "the storage is full"},
}

// storageNoise is what those tools add that tells a person nothing: empty
// fields of a request that got no answer, and the address asked.
var storageNoise = regexp.MustCompile(`(?:https response error )?(?:StatusCode)?: 0, RequestID: ?, HostID: ?, |(?:Put|Get|Head|Post|Delete) "https?://[^"]*": `)

// storageWords says a storage's refusal in words when it is a known one, and
// without the noise when it is not.
func storageWords(msg string) string {
	for _, r := range storageReasons {
		if strings.Contains(msg, r.has) {
			return r.words
		}
	}
	return strings.TrimSpace(strings.TrimPrefix(storageNoise.ReplaceAllString(msg, ""), ": "))
}
