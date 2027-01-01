package agent

import (
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"
)

// SetFollowScan sets how often live logs look for new copies, for a test.
func SetFollowScan(t *testing.T, d time.Duration) {
	t.Helper()
	was := followScan
	followScan = d
	t.Cleanup(func() { followScan = was })
}

// #2280: two deploys that finish pulling together leave a readable list
// with both images.
func TestMadeImagesSavedTogether(t *testing.T) {
	for range 40 {
		dir := t.TempDir()
		r := &Reconciler{StateDir: dir, Now: time.Now, Logf: t.Logf, images: map[string]bool{}, made: map[string]time.Time{}}
		var wg sync.WaitGroup
		for i := range 8 {
			wg.Add(1)
			go func() { defer wg.Done(); r.MadeImage("ghcr.io/org/web:v" + strconv.Itoa(i)) }()
		}
		wg.Wait()
		var made map[string]time.Time
		if err := loadJSON(filepath.Join(dir, madeFile), &made); err != nil || len(made) != 8 {
			t.Fatalf("%d of 8 images saved (%v)", len(made), err)
		}
	}
}
