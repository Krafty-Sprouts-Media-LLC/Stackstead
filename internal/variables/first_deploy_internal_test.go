// Tests for the FirstDeploy reading (#1653): what row.pick gives a part's
// first deploy.
package variables

import (
	"testing"

	"github.com/google/uuid"
)

func TestPick_FirstDeploy(t *testing.T) {
	own := uuid.New()
	m := func(v int) *Meta { return &Meta{Version: v} }
	for _, c := range []struct {
		name     string
		x        row
		wantLive bool
	}{
		{"shared with a live value", row{Next: m(2), Live: m(1), NextSealed: []byte("n"), LiveSealed: []byte("l")}, true},
		{"shared staged for deletion", row{Live: m(1), LiveSealed: []byte("l")}, true},
		{"shared with no live value", row{Next: m(1), NextSealed: []byte("n")}, false},
		{"the part's own", row{ServiceID: &own, Next: m(2), Live: m(1), NextSealed: []byte("n"), LiveSealed: []byte("l")}, false},
	} {
		got, sealed := c.x.pick(FirstDeploy)
		want, wantSealed := c.x.Next, c.x.NextSealed
		if c.wantLive {
			want, wantSealed = c.x.Live, c.x.LiveSealed
		}
		if got != want || string(sealed) != string(wantSealed) {
			t.Errorf("%s: picked %+v, want %+v", c.name, got, want)
		}
	}
}
