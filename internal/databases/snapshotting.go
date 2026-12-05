package databases

import (
	"sync"

	"github.com/google/uuid"
)

// The databases a snapshot is being taken of outside a deploy (Allow
// changes), so Stop can wait for it (#1034 review). The control server is
// one process, so this is held in memory.
var snapshotting = struct {
	sync.Mutex
	n map[uuid.UUID]int
}{n: map[uuid.UUID]int{}}

// Snapshotting marks a snapshot of id under way; call done when it ends.
func Snapshotting(id uuid.UUID) (done func()) {
	snapshotting.Lock()
	snapshotting.n[id]++
	snapshotting.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			snapshotting.Lock()
			defer snapshotting.Unlock()
			if snapshotting.n[id]--; snapshotting.n[id] <= 0 {
				delete(snapshotting.n, id)
			}
		})
	}
}

// IsSnapshotting says whether a snapshot of id is under way.
func IsSnapshotting(id uuid.UUID) bool {
	snapshotting.Lock()
	defer snapshotting.Unlock()
	return snapshotting.n[id] > 0
}
