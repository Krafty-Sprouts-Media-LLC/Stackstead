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
		`{"shmBytes":1073741824,"memoryBytes":536870912}`: "less than the memory limit",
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
