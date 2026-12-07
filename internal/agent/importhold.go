package agent

// A MariaDB or MySQL app part whose data a conversion copied out (#96,
// decision 0020 section 7; review of #1485, blocker 1). The copy ends with
// the old part stopped while it is still read-only, so no write lands in it
// that the new part would never see. The helper then keeps it stopped,
// across its own restarts, until the control server either drops it from
// the desired state (the switch) or asks for it back (an undo's Writable
// job, which starts it again).

import (
	"maps"
	"slices"
)

// importHeldFile keeps the parts held stopped after a copy.
const importHeldFile = "import-held.json"

// holdImportStopped keeps part stopped from now on, saved first so a
// restart of the helper keeps it too.
func (r *Reconciler) holdImportStopped(part string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.importHeld == nil {
		r.importHeld = map[string]bool{}
	}
	r.importHeld[part] = true
	return saveJSON(r.StateDir, importHeldFile, slices.Sorted(maps.Keys(r.importHeld)))
}

// releaseImportHold lets part run again when the desired state wants it.
func (r *Reconciler) releaseImportHold(part string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.importHeld[part] {
		return nil
	}
	delete(r.importHeld, part)
	return saveJSON(r.StateDir, importHeldFile, slices.Sorted(maps.Keys(r.importHeld)))
}

// importHeldStopped says part is held stopped after a copy.
func (r *Reconciler) importHeldStopped(part string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.importHeld[part]
}

// dropImportHolds ends the holds of parts the desired state no longer runs
// (the switch paused them): nothing is left to keep stopped. r.mu is held.
func (r *Reconciler) dropImportHoldsLocked(wanted map[string]bool) {
	changed := false
	for id := range r.importHeld {
		if !wanted[id] {
			delete(r.importHeld, id)
			changed = true
		}
	}
	if changed {
		_ = saveJSON(r.StateDir, importHeldFile, slices.Sorted(maps.Keys(r.importHeld)))
	}
}
