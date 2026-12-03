package services_test

import (
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
)

// The parts a part waits for are named once each, as they are called (#881).
func TestWaitForNamesChecked(t *testing.T) {
	for _, w := range [][]string{{"Web"}, {"web", "web"}, {""}} {
		s := services.Defaults()
		s.WaitFor = w
		if s.Check() == nil {
			t.Fatalf("waitFor %q accepted", w)
		}
	}
	s := services.Defaults()
	s.WaitFor = []string{"installer", "migrate"}
	if err := s.Check(); err != nil {
		t.Fatal(err)
	}
}
