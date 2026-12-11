// Tests for a part's shared memory, the user it runs as, and read-only
// volumes (#761, #731, #730).
package services_test

import (
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
)

func TestShmUserReadOnlyRules(t *testing.T) {
	st, err := services.ParseSettings([]byte(`{"shmBytes":1073741824,"memoryBytes":2147483648,"user":"9990:9990","volumes":[{"name":"exts","path":"/app/ext","readOnly":true}]}`))
	if err != nil {
		t.Fatalf("good settings refused: %v", err)
	}
	if st.ShmBytes != 1<<30 || st.User != "9990:9990" || !st.Volumes[0].ReadOnly {
		t.Fatalf("settings = %+v", st)
	}
	for raw, want := range map[string]string{
		`{"shmBytes":-1}`:                                 "Shared memory must be",
		`{"shmBytes":20000000000}`:                        "16 GB",
		`{"shmBytes":1073741824,"memoryBytes":536870912}`: "must be more than 1 GB",
		`{"user":"root; rm -rf /"}`:                       "user name or number",
		`{"user":"a:b:c"}`:                                "user name or number",
	} {
		if _, err := services.ParseSettings([]byte(raw)); err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("%s: err = %v, want %q", raw, err, want)
		}
	}
	for _, ok := range []string{"9990", "app", "app:app", "1000:1000", "www-data"} {
		if !services.ValidUser(ok) {
			t.Fatalf("%q refused", ok)
		}
	}
}

// The refusal names both sizes and, when a variable sets the shared memory,
// that variable (#1719).
func TestShmRefusalSaysTheSizes(t *testing.T) {
	_, err := services.ParseSettings([]byte(`{"shmBytes":268435456,"memoryBytes":268435456,"fromVars":{"shmBytes":"${CHROME_WORKER_SHM:-256mb}"}}`))
	if err == nil {
		t.Fatal("256 MB of shared memory in a 256 MB limit was taken")
	}
	for _, want := range []string{"256 MB of shared memory", "256 MB memory limit", "more than 256 MB", "CHROME_WORKER_SHM"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("err = %q, want it to say %q", err, want)
		}
	}
}

// Just under 1 GB says 1 GB, never 1024 MB (#1719 review).
func TestSizeWordsRounds(t *testing.T) {
	for b, want := range map[int64]string{1<<30 - 1<<18: "1 GB", 256 << 20: "256 MB", 3 << 29: "1.5 GB"} {
		if got := services.SizeWords(b); got != want {
			t.Fatalf("SizeWords(%d) = %q, want %q", b, got, want)
		}
	}
}
