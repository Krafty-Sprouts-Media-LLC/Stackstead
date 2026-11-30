package agent

import (
	"strings"
	"sync"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// #1137: a build printing many long lines at once must never send a batch
// larger than the control server reads (1 MiB), or the whole connection
// drops, and the deploy with it. Control characters grow sixfold in JSON.
func TestJobOutputBatchesStayUnderTheReadLimit(t *testing.T) {
	var mu sync.Mutex
	var sizes []int
	o := startOutput("j", "build", func(l proto.JobLog) error {
		b, err := proto.Encode(proto.TypeJobLog, l)
		if err != nil {
			return err
		}
		mu.Lock()
		sizes = append(sizes, len(b))
		mu.Unlock()
		return nil
	})
	long := strings.Repeat("\x01", maxLineBytes)
	for range 600 {
		o.line(long)
	}
	o.close()
	mu.Lock()
	defer mu.Unlock()
	total := 0
	for _, n := range sizes {
		if n >= 1<<20 {
			t.Fatalf("a batch of %d bytes, over the control server's 1 MiB read limit", n)
		}
		total += n
	}
	if total < 600*maxLineBytes {
		t.Fatalf("lines were lost: %d bytes sent", total)
	}
}
