package docker

import (
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// #1399: an adopted volume is mounted only by the environment that holds
// it, never by a copy of it, nor taken from other software.
func TestAdoptedHeldElsewhere(t *testing.T) {
	own := map[string]string{LabelManaged: "true", proto.LabelEnvironment: "prod"}
	other := map[string]string{LabelManaged: "true", proto.LabelEnvironment: "staging"}
	foreign := map[string]string{"com.docker.compose.project": "x"}
	oneShot := map[string]string{LabelManaged: "true", LabelJob: "files"} // a backup, Files, a restore
	for _, c := range []struct {
		env     string
		holders []map[string]string
		refused bool
	}{
		{"prod", nil, false},                      // nobody holds it
		{"prod", []map[string]string{own}, false}, // its own old copy
		{"staging", []map[string]string{own}, true},
		{"prod", []map[string]string{own, other}, true},
		{"prod", []map[string]string{foreign}, true},
		{"", []map[string]string{own}, true},
		{"prod", []map[string]string{own, oneShot}, false},
		{"prod", []map[string]string{oneShot}, false},
	} {
		if err := adoptedHeldElsewhere("v", c.env, c.holders); (err != nil) != c.refused {
			t.Errorf("env %q, holders %v: refused %v, want %v", c.env, c.holders, err != nil, c.refused)
		}
	}
}
