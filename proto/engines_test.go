package proto

import (
	"os/exec"
	"strings"
	"testing"
)

// Valkey's client reads VALKEYCLI_AUTH and Redis's REDISCLI_AUTH (#864):
// the prefix sets both from the config file, inside the container, and the
// password never reaches the command line.
func TestRedisAuthSetsBothClientsPassword(t *testing.T) {
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("no sh")
	}
	dir := t.TempDir()
	conf := dir + "/stackstead.conf"
	pw := "pw-" + strings.Repeat("x", 12)
	if err := exec.Command(sh, "-c", "printf 'port 6379\\nrequirepass "+pw+"\\n' > "+conf).Run(); err != nil {
		t.Fatal(err)
	}
	prefix := RedisAuth(conf)
	if strings.Contains(prefix, pw) {
		t.Fatal("the password is in the command")
	}
	out, err := exec.Command(sh, "-c", prefix+`sh -c 'echo "$REDISCLI_AUTH $VALKEYCLI_AUTH"'`).Output()
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(string(out)); got != pw+" "+pw {
		t.Fatalf("got %q", got)
	}
}

// A Valkey image tag becomes the version Stackstead runs that can read its
// data (#864): 9 for latest and for any tag without a number, 8 for 8 and
// older (Valkey 7.2 data loads in 8).
func TestValkeyVersion(t *testing.T) {
	for tag, want := range map[string]string{
		"9": "9", "9.0.2": "9", "9-alpine": "9", "latest": "9", "": "9", "alpine": "9", "unstable": "9",
		"8": "8", "8.1.4-bookworm": "8", "7.2": "8", "7": "8",
	} {
		if got := ValkeyVersion(tag); got != want {
			t.Errorf("ValkeyVersion(%q) = %q, want %q", tag, got, want)
		}
	}
}
