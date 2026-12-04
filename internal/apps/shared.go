package apps

import (
	"slices"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/compose"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
)

// SharedVar is a variable every app part sets to the same value (#1088):
// a Compose file lists the environment under each service, so each part
// would get its own copy, and fixing one leaves the others as they were.
// Add an app offers to make it one value for the app instead.
type SharedVar struct {
	Name  string   `json:"name"`
	Parts []string `json:"parts"`
}

// sharedVars are the variables every app part (built or ready-made) of p
// sets the same, as each part would be made (partService), when there are
// two parts or more; with what each is set to. A value written to a file
// stays the part's own.
func sharedVars(p Proposal) ([]SharedVar, map[string]compose.PlannedVar) {
	var names []string
	var sets []map[string]compose.PlannedVar
	for _, x := range p.Parts {
		if x.Kind != KindBuild && x.Kind != KindImage {
			continue
		}
		m := map[string]compose.PlannedVar{}
		for _, v := range partService(x, p).Vars {
			// A value that reads its own name (${X:-…}) reads the layer
			// below it; made the app's one value, nothing is below it.
			req, opt := variables.References(v.Value)
			self := v.Expand && (slices.Contains(req, v.Name) || slices.Contains(opt, v.Name))
			if v.AsFile == "" && !self {
				m[v.Name] = v
			}
		}
		names, sets = append(names, x.Name), append(sets, m)
	}
	if len(sets) < 2 {
		return nil, nil
	}
	var out []SharedVar
	same := map[string]compose.PlannedVar{}
	for name, v := range sets[0] {
		if slices.IndexFunc(sets[1:], func(m map[string]compose.PlannedVar) bool { return m[name] != v }) < 0 {
			out = append(out, SharedVar{Name: name, Parts: names})
			same[name] = v
		}
	}
	slices.SortFunc(out, func(a, b SharedVar) int {
		if a.Name < b.Name {
			return -1
		}
		return 1
	})
	return out, same
}
