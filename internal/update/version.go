// Package update lets the control server update itself (design
// 2026-11-20-control-server-updates): versions and their order, signed
// release manifests, choosing what to offer, the hourly check, starting an
// update and the root one-shot that carries it out.
package update

import (
	"fmt"
	"regexp"
	"strconv"
)

// Version is a Stackstead version: vMAJOR.MINOR.PATCH, or a pre-release
// vMAJOR.MINOR.PATCH-rc.N. RC is 0 for a final.
type Version struct{ Major, Minor, Patch, RC int }

var versionRe = regexp.MustCompile(`^v(\d+)\.(\d+)\.(\d+)(?:-rc\.(\d+))?$`)

// ParseVersion reads a version such as v0.3.0 or v0.3.0-rc.2. Anything
// else (a development build is "dev") is refused.
func ParseVersion(s string) (Version, error) {
	m := versionRe.FindStringSubmatch(s)
	if m == nil {
		return Version{}, fmt.Errorf("%q is not a Stackstead version", s)
	}
	n := func(x string) int {
		if x == "" {
			return 0
		}
		i, _ := strconv.Atoi(x)
		return i
	}
	v := Version{Major: n(m[1]), Minor: n(m[2]), Patch: n(m[3]), RC: n(m[4])}
	if m[4] != "" && v.RC == 0 {
		return Version{}, fmt.Errorf("%q: a pre-release counts from rc.1", s)
	}
	return v, nil
}

// IsRC reports whether the version is a pre-release.
func (v Version) IsRC() bool { return v.RC > 0 }

// Less reports whether v comes before o. A pre-release comes before the
// final of the same number.
func (v Version) Less(o Version) bool {
	for _, d := range [][2]int{{v.Major, o.Major}, {v.Minor, o.Minor}, {v.Patch, o.Patch}} {
		if d[0] != d[1] {
			return d[0] < d[1]
		}
	}
	switch {
	case v.RC == o.RC:
		return false
	case v.RC == 0:
		return false
	case o.RC == 0:
		return true
	}
	return v.RC < o.RC
}

// String writes the version as its tag.
func (v Version) String() string {
	s := fmt.Sprintf("v%d.%d.%d", v.Major, v.Minor, v.Patch)
	if v.RC > 0 {
		s += fmt.Sprintf("-rc.%d", v.RC)
	}
	return s
}
