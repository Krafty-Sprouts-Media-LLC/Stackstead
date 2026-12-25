package agent

import (
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent/docker"
)

func TestStorageWords(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{`: 0, RequestID: , HostID: , request send failed, Put "https://x.r2.cloudflarestorage.com/b/wal/base_0001.json?x-id=PutObject": tls: failed to verify certificate: x509: certificate signed by unknown authority`,
			"the storage's certificate is not one this server trusts"},
		{`: 0, RequestID: , HostID: , request send failed, Put "https://x.example.com/b": something new`, "request send failed, something new"},
		{`dial tcp: lookup s3.example.test: no such host`, "the storage's address was not found"},
		{`ERROR: relation "x" does not exist`, `ERROR: relation "x" does not exist`},
		{"", ""},
	} {
		if got := storageWords(c.in); got != c.want {
			t.Errorf("%q\n got %q\nwant %q", c.in, got, c.want)
		}
	}
	// restic ends a lock's refusal with a hint for its own users.
	err := &docker.ExitError{Code: 11, Stderr: "unable to create lock in backend: repository is already locked by PID 1 on x\nlock was created at 2026-12-24\nstorage ID f3\nthe `unlock` command can be used to remove stale locks"}
	if got := resticMessage(err); got != "another backup or clean-up is using the storage; it is tried again" {
		t.Errorf("a locked storage: %q", got)
	}
}
