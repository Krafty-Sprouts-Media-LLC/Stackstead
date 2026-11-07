// Docker Engine on servers comes from Docker's apt repository and is only
// upgraded when the server's packages are; Ubuntu's automatic security
// updates skip that repository by default. A server whose Docker Engine is
// older than the current release is marked, with the command to upgrade it
// (#92).
package servers

import (
	"strconv"
	"strings"
)

// DockerCurrent is the current Docker Engine release. Renovate keeps it up to
// date (renovate.json); a new Stackstead release carries the new value.
const DockerCurrent = "29.9.3"

// DockerUpgrade is the command that upgrades Docker Engine on a server.
const DockerUpgrade = "sudo apt-get update && sudo apt-get install --only-upgrade docker-ce docker-ce-cli containerd.io"

// DockerBehind reports whether a server's Docker Engine is older than
// DockerCurrent.
func DockerBehind(have string) bool { return DockerBehindOf(have, DockerCurrent) }

// DockerBehindOf reports whether version have is older than current. A
// version it cannot read (empty, a pre-release) is never called old.
func DockerBehindOf(have, current string) bool {
	h, ok1 := parts(have)
	c, ok2 := parts(current)
	if !ok1 || !ok2 {
		return false
	}
	for i := range 3 {
		if h[i] != c[i] {
			return h[i] < c[i]
		}
	}
	return false
}

func parts(v string) ([3]int, bool) {
	var out [3]int
	fields := strings.Split(strings.TrimPrefix(v, "v"), ".")
	if len(fields) != 3 {
		return out, false
	}
	for i, f := range fields {
		n, err := strconv.Atoi(f)
		if err != nil {
			return out, false
		}
		out[i] = n
	}
	return out, true
}
