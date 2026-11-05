// Tests for the helper's command line.
package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestRun_Version(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"version"}, &out, &errOut); code != 0 || out.String() != "dev\n" {
		t.Fatalf("version = %d %q", code, out.String())
	}
}

func TestRun_JoinRequiresFlags(t *testing.T) {
	var out, errOut bytes.Buffer
	code := run([]string{"join", "--control", "https://c.example:7443"}, &out, &errOut)
	if code != 2 || !strings.Contains(errOut.String(), "missing --join, --ca-sha256, --ca-file.") {
		t.Fatalf("join without code = %d, stderr %q", code, errOut.String())
	}
}

func TestRun_RunWithoutStateExplains(t *testing.T) {
	var out, errOut bytes.Buffer
	code := run([]string{"run", "--state", t.TempDir()}, &out, &errOut)
	if code != 1 || !strings.Contains(errOut.String(), "has not joined yet") {
		t.Fatalf("run without state = %d, stderr %q", code, errOut.String())
	}
}
