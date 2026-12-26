package api

import (
	"strings"
	"testing"
)

// What the AI reads of a command is its own output: not the prompt, the echo
// of the line, colours, or the part's secrets.
func TestAIOutput(t *testing.T) {
	clean := func(s string) string { return strings.ReplaceAll(s, "hunter2", "[hidden]") }
	line := "/app $  printf '\\nSS_BEGIN\\n'; (php artisan migrate\r\n> ); printf '\\nSS_END %s\\n' \"$?\"; exit\r\n"
	for name, c := range map[string]struct{ in, want string }{
		"well":    {line + "\r\nSS_BEGIN\r\n\x1b[32mMigrated\x1b[0m with hunter2\r\n\r\nSS_END 0\r\n", "It ended well (exit code 0).\nMigrated with [hidden]"},
		"badly":   {line + "\r\nSS_BEGIN\r\nNo such table\r\n\r\nSS_END 1\r\n", "It ended with exit code 1.\nNo such table"},
		"nothing": {line + "\r\nSS_BEGIN\r\n\r\nSS_END 0\r\n", "It ended well (exit code 0).\n"},
		"cut":     {line + "\r\nSS_BEGIN\r\nhalf", "It was cut off before it ended.\nhalf"},
	} {
		got, err := aiOutput(c.in, clean)
		if err != nil || got != c.want {
			t.Errorf("%s: %q (%v), want %q", name, got, err, c.want)
		}
	}
	if _, err := aiOutput(line, clean); err == nil {
		t.Error("a command that never began gave an answer")
	}
}
