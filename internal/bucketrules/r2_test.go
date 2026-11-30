// Tests for what the check does for Cloudflare R2 specially: sign with the
// region "auto", and say where to look in Cloudflare when it cannot read the
// rules (#1036).
package bucketrules

import (
	"strings"
	"testing"
)

func TestIsR2(t *testing.T) {
	for host, want := range map[string]bool{
		"abc123.r2.cloudflarestorage.com":       true,
		"abc123.eu.r2.cloudflarestorage.com":    true,
		"ABC.R2.CLOUDFLARESTORAGE.COM":          true,
		"abc123.r2.cloudflarestorage.com:443":   true,
		"s3.eu-central-003.backblazeb2.com":     false,
		"r2.cloudflarestorage.com.evil.example": false,
	} {
		if got := isR2(host); got != want {
			t.Errorf("isR2(%q) = %v, want %v", host, got, want)
		}
	}
}

func TestRegionFor(t *testing.T) {
	if got := regionFor("a.r2.cloudflarestorage.com", ""); got != "auto" {
		t.Fatalf("R2 with no region signs with %q, want auto", got)
	}
	if got := regionFor("a.r2.cloudflarestorage.com", "wnam"); got != "wnam" {
		t.Fatalf("a region that was set was replaced: %q", got)
	}
	if got := regionFor("s3.example.com", ""); got != "us-east-1" {
		t.Fatalf("others sign with %q, want us-east-1", got)
	}
}

func TestUncheckedWith_R2NamesWhereToLook(t *testing.T) {
	got := uncheckedWith("a.r2.cloudflarestorage.com", "why", "AccessDenied: x")
	if !strings.Contains(got.Hint, "Object lifecycle rules") || !strings.Contains(got.Hint, "stackstead/") {
		t.Fatalf("hint = %q", got.Hint)
	}
	if got := uncheckedWith("s3.example.com", "why", "x"); got.Hint != "" {
		t.Fatalf("a hint about Cloudflare for another provider: %q", got.Hint)
	}
}
