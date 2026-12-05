package docker_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent/docker"
)

// A job's failure names memory and its cap (#306); any other failure keeps
// its own words.
func TestOutOfMemoryWords(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want string
	}{
		{&docker.ExitError{Code: 137, OutOfMemory: true, Memory: 512 << 20}, "The backup ran out of memory at its 512 MB cap."},
		{fmt.Errorf("wrapped: %w", &docker.ExitError{Code: 137, OutOfMemory: true, Memory: 2 << 30}), "The backup ran out of memory at its 2 GB cap."},
		{&docker.ExitError{Code: 137, OutOfMemory: true}, "The backup ran out of memory."},
		{&docker.ExitError{Code: 137, Stderr: "Killed"}, ""},
		{errors.New("no"), ""},
	} {
		if got := docker.OutOfMemoryAs(tc.err, "The backup"); got != tc.want {
			t.Errorf("%v: %q, want %q", tc.err, got, tc.want)
		}
	}
	if got := (&docker.ExitError{Code: 137, OutOfMemory: true, Memory: 256 << 20}).Error(); got != "ran out of memory at its 256 MB cap" {
		t.Errorf("Error() = %q", got)
	}
}
