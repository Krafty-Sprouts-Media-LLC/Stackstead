// Tests for the brain command-line entry point.
package main

import (
	"errors"
	"os"
	"os/exec"
	"testing"
)

// TestMain lets the test binary act as the brain binary when STACKSTEAD_TEST_RUN_MAIN is set,
// so subcommands can be exercised end to end without building a separate executable.
func TestMain(m *testing.M) {
	if os.Getenv("STACKSTEAD_TEST_RUN_MAIN") == "1" {
		main()
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func runMain(t *testing.T, args ...string) (stdout string, exitCode int) {
	t.Helper()
	cmd := exec.Command(os.Args[0], args...)
	cmd.Env = append(os.Environ(), "STACKSTEAD_TEST_RUN_MAIN=1")
	out, err := cmd.Output()
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return string(out), ee.ExitCode()
	} else if err != nil {
		t.Fatalf("run: %v", err)
	}
	return string(out), 0
}

func TestVersionFlag(t *testing.T) {
	out, code := runMain(t, "version")
	if code != 0 {
		t.Fatalf("exit code = %d, want 0", code)
	}
	if out != "dev\n" {
		t.Fatalf("stdout = %q, want %q", out, "dev\n")
	}
}

func TestUnknownSubcommandExits2(t *testing.T) {
	_, code := runMain(t, "nope")
	if code != 2 {
		t.Fatalf("exit code = %d, want 2", code)
	}
}
