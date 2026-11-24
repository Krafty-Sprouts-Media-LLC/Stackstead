// Tests for who is behind a deploy: a person from the dashboard or with
// their own token, never a deploy token, GitHub or the registry.
package deploys

import (
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
)

func TestPersonBehind(t *testing.T) {
	u := uuid.New()
	for _, c := range []struct {
		a    actions.Actor
		want bool
	}{
		{actions.Actor{Kind: actions.ActorPerson, UserID: u}, true},
		{actions.Actor{Kind: actions.ActorAssistant, UserID: u}, true},
		{actions.Actor{Kind: actions.ActorSystem, UserID: u, Label: "Token ci"}, false}, // a deploy token
		{actions.Actor{Kind: actions.ActorGitHub}, false},
		{actions.Actor{Kind: actions.ActorSystem}, false},
	} {
		got := personBehind(c.a)
		if (got != nil) != c.want || got != nil && *got != u {
			t.Errorf("%+v: got %v, want a person %v", c.a, got, c.want)
		}
	}
}
