// #572: the certificate alert says who renews it.
package uptime

import (
	"strings"
	"testing"
)

func TestCertTodo(t *testing.T) {
	if got := certTodo("Let's Encrypt"); !strings.Contains(got, "renews it by itself") {
		t.Fatalf("Let's Encrypt: %q", got)
	}
	if got := certTodo("Google Trust Services"); !strings.Contains(got, "not by Stackstead") || !strings.Contains(got, "Google Trust Services") {
		t.Fatalf("a CDN's: %q", got)
	}
}
