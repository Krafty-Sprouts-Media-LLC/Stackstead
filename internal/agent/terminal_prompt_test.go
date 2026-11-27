package agent

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// #770: when no start file sets a prompt, the terminal's prompt still says
// who and where (user@host:folder$), not just a bare word.
func TestBashRCSetsAPromptWhenNoneIs(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("no bash here")
	}
	home := t.TempDir()
	rc := filepath.Join(home, "rc")
	// Only the prompt line: the system's own start files differ per machine.
	var line string
	for l := range strings.SplitSeq(bashRC("n"), "\n") {
		if strings.HasPrefix(l, "case $PS1 in") {
			line = l
		}
	}
	if line == "" {
		t.Fatal("the rc file sets no prompt")
	}
	for _, start := range []string{"", `\s-\v\$ `} {
		if err := os.WriteFile(rc, []byte("PS1='"+start+"'\n"+line+"\nprintf '[%s]' \"$PS1\"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		out, err := exec.Command(bash, "--norc", rc).Output()
		if err != nil {
			t.Fatal(err)
		}
		if got := string(out); got != `[\u@\h:\w\$ ]` {
			t.Fatalf("PS1 %q became %s", start, got)
		}
	}
	// A prompt the server's own files set is kept.
	if err := os.WriteFile(rc, []byte("PS1='mine$ '\n"+line+"\nprintf '[%s]' \"$PS1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, _ := exec.Command(bash, "--norc", rc).Output(); string(out) != "[mine$ ]" {
		t.Fatalf("an own prompt became %s", out)
	}
}
