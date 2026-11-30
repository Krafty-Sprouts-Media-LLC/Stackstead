// Test that a refusal never carries text from the error it came from: a
// decoding error quotes the client's own input, which must not be echoed
// back or stored as the call's reason.
package mcp

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
)

func TestToolErrorTextHasNoSecret(t *testing.T) {
	const secret = "pw-9f3a-do-not-echo"
	for _, err := range []error{
		fmt.Errorf("%w: parsing time %q as RFC 3339", actions.ErrInvalidInput, secret),
		fmt.Errorf("%w: %s", actions.ErrUnknownAction, secret),
		errors.New("boom " + secret),
	} {
		result, why := refusedWhy(err)
		if strings.Contains(why, secret) {
			t.Fatalf("%v: %s %q echoes the input", err, result, why)
		}
	}
	if r, _ := refusedWhy(fmt.Errorf("%w: x", actions.ErrInvalidInput)); r != Refused {
		t.Fatalf("invalid input should be refused, got %s", r)
	}
}
