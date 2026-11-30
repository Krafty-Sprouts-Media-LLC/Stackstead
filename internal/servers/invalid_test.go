// Test helper: the plain-words message of a validation error from an action.
package servers_test

import (
	"errors"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
)

// invalidMessage returns the message of an actions.InvalidError in err, the
// one validation error the API maps for every package (#23).
func invalidMessage(err error) (string, bool) {
	var e *actions.InvalidError
	if errors.As(err, &e) {
		return e.Message, true
	}
	return "", false
}
