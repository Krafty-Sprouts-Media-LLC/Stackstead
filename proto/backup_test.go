package proto_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func TestCheckPoints(t *testing.T) {
	full := func(c string) string { return strings.Repeat(c, 64) }
	listed := []proto.ListedPoint{
		{Name: full("a"), Run: "r1"},
		{Name: full("b")},
		{Name: full("c"), Run: "r3"},
		{Name: full("d"), Run: "r4"},
		{Name: full("e"), Run: "r4"},
	}
	missing, renamed := proto.CheckPoints(listed, []proto.PointCheck{
		{Name: full("a"), Run: "r1"},    // there by name
		{Name: "bbbbbbbb"},              // there by prefix (an older helper's short name)
		{Name: full("1"), Run: "r3"},    // renamed: its run's tag is on c
		{Name: full("2"), Run: "r4"},    // its run's tag on two points: left as it is
		{Name: full("3"), Run: "r9"},    // missing
		{Name: full("4")},               // missing, no run
		{Name: "ffffffff"},              // a short name nothing starts with
		{Name: strings.Repeat("a", 63)}, // a short name of a's
		{Name: ""},                      // nothing to look for
	})
	if want := []string{full("3"), full("4"), "ffffffff"}; !slices.Equal(missing, want) {
		t.Errorf("missing = %v, want %v", missing, want)
	}
	if len(renamed) != 1 || renamed[full("1")] != full("c") {
		t.Errorf("renamed = %v", renamed)
	}
	// A full name matches only itself, never by prefix.
	if missing, _ := proto.CheckPoints([]proto.ListedPoint{{Name: full("a") + "0"}}, []proto.PointCheck{{Name: full("a")}}); len(missing) != 1 {
		t.Errorf("a full name matched another by prefix: missing = %v", missing)
	}
}
