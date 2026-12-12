// A test helper: runs a test with the clock's zone set to a zone that is not UTC (#1806).
package deploys_test

import (
	"testing"
	"time"
)

// inZone makes times read back from the database come in zone z for the rest of the test,
// as they do on a control server whose own zone is not UTC. It is put back afterwards.
func inZone(t *testing.T, z *time.Location) {
	t.Helper()
	old := time.Local
	time.Local = z
	t.Cleanup(func() { time.Local = old })
}
