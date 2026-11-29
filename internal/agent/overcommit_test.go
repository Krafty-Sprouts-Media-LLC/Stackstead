// Tests for the memory setting the helper brings to servers joined before the
// installer set it (#930).
package agent_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent"
)

func TestOvercommit_WritesAndAppliesOnceWhenMissing(t *testing.T) {
	file := filepath.Join(t.TempDir(), "sysctl.d", "60-stackstead.conf")
	var ran []string
	run := func(_ context.Context, name string, args ...string) (string, error) {
		ran = append(ran, name+" "+strings.Join(args, " "))
		return "", nil
	}
	o := agent.Overcommit{File: file, Run: run}
	msg, err := o.Ensure(context.Background())
	if err != nil || msg == "" {
		t.Fatalf("first run = %q, %v, want it to say what it set", msg, err)
	}
	b, _ := os.ReadFile(file)
	if !strings.Contains(string(b), "vm.overcommit_memory = 1") {
		t.Fatalf("file = %q", b)
	}
	if len(ran) != 1 || ran[0] != "sysctl -q -w vm.overcommit_memory=1" {
		t.Fatalf("commands = %v, want one sysctl", ran)
	}
	// Again, as after every restart of the helper: nothing to do.
	msg, err = o.Ensure(context.Background())
	if err != nil || msg != "" || len(ran) != 1 {
		t.Fatalf("second run = %q, %v, commands %v, want nothing", msg, err, ran)
	}
}

func TestOvercommit_LeavesAnExistingFileAlone(t *testing.T) {
	file := filepath.Join(t.TempDir(), "60-stackstead.conf")
	_ = os.WriteFile(file, []byte("vm.overcommit_memory = 2\n"), 0o600)
	run := func(context.Context, string, ...string) (string, error) { t.Fatal("ran a command"); return "", nil }
	if msg, err := (agent.Overcommit{File: file, Run: run}).Ensure(context.Background()); err != nil || msg != "" {
		t.Fatalf("= %q, %v", msg, err)
	}
	if b, _ := os.ReadFile(file); string(b) != "vm.overcommit_memory = 2\n" {
		t.Fatalf("file changed to %q", b)
	}
}

func TestOvercommit_SavedEvenWhenItCannotBeAppliedNow(t *testing.T) {
	file := filepath.Join(t.TempDir(), "60-stackstead.conf")
	run := func(context.Context, string, ...string) (string, error) { return "", os.ErrPermission }
	msg, err := (agent.Overcommit{File: file, Run: run}).Ensure(context.Background())
	if err != nil || !strings.Contains(msg, "next restart") {
		t.Fatalf("= %q, %v, want it saved with a note", msg, err)
	}
	if _, err := os.Stat(file); err != nil {
		t.Fatal("file not written")
	}
}
