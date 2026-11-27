// #717: a part's address reaches the other parts under a name built from
// the part's own.
package domains_test

import (
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/domains"
)

func TestURLName(t *testing.T) {
	for in, want := range map[string]string{"web": "STACKSTEAD_URL_WEB", "web-api": "STACKSTEAD_URL_WEB_API", "Admin 2": "STACKSTEAD_URL_ADMIN_2"} {
		if got := domains.URLName(in); got != want {
			t.Fatalf("URLName(%q) = %q, want %q", in, got, want)
		}
	}
}
