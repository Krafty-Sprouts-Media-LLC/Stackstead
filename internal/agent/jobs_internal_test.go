// Tests for how a copy's output is read before it is quoted in a message.
package agent

import "testing"

// #1173 review: progress written over itself with carriage returns reads
// as the last thing shown, not as every step joined together.
func TestPlainLine_KeepsTheLastSegmentAfterACarriageReturn(t *testing.T) {
	for in, want := range map[string]string{
		"10%\r20%":             "20%",
		"10%\r20%\r":           "20%",
		"listening on :3000\r": "listening on :3000",
		"\x1b[32mready\x1b[0m": "ready",
		"a\tb":                 "a b",
	} {
		if got := plainLine(in); got != want {
			t.Errorf("plainLine(%q) = %q, want %q", in, got, want)
		}
	}
	if got := tailLines("Running migrations\r\nMigrating 10%\rMigrating 20%\n", 3); len(got) != 2 || got[1] != "Migrating 20%" {
		t.Errorf("tailLines = %q", got)
	}
}
