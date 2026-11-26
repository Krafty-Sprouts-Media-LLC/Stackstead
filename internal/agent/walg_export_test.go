package agent

// PretendTmpfs makes every folder count as memory-only, for a test, and
// gives back the real check.
func PretendTmpfs(yes bool) func() {
	old := onTmpfs
	onTmpfs = func(string) (bool, error) { return yes, nil }
	return func() { onTmpfs = old }
}

// WALGS3 is walgS3.
var WALGS3 = walgS3

// HTTPGet is httpGet.
var HTTPGet = httpGet
