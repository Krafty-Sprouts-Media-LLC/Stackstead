// The control server's restic is killed when its input fails, so a dump cut
// short is never saved as whole.
package backups

import (
	"errors"
	"io"
	"strings"
	"testing"
)

type failingReader struct{ sent bool }

func (f *failingReader) Read(p []byte) (int, error) {
	if !f.sent {
		f.sent = true
		return copy(p, "PGDMP part"), nil
	}
	return 0, errors.New("pg_dump failed")
}

func TestBrokenInputStopsRestic(t *testing.T) {
	stopped := false
	r := stopOnError(&failingReader{}, func() { stopped = true })
	_, err := io.ReadAll(r)
	if err == nil || !stopped {
		t.Fatalf("err %v, stopped %v", err, stopped)
	}
	stopped = false
	if _, err := io.ReadAll(stopOnError(strings.NewReader("whole"), func() { stopped = true })); err != nil || stopped {
		t.Fatalf("a whole input stopped restic: %v %v", err, stopped)
	}
}
