package investigate

// CoverageAnswer is coverageAnswer, for tests.
var CoverageAnswer = coverageAnswer

// HideReason is the reason a reader who sees only the services named in
// visible reads.
func HideReason(visible []string, s string) string {
	h := hider{visible: map[string]bool{}}
	for _, v := range visible {
		h.visible[v] = true
	}
	return h.reason(s)
}
