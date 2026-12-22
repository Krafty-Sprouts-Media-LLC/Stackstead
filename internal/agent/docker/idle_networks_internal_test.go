package docker

import (
	"errors"
	"strings"
	"testing"
)

// #2026: Docker's "fully subnetted" says what it means and what to do.
func TestPoolsWords(t *testing.T) {
	err := poolsWords(errors.New("Error response from daemon: all predefined address pools have been fully subnetted"))
	if !strings.Contains(err.Error(), "sudo docker network prune") || !strings.Contains(err.Error(), "fully subnetted") {
		t.Fatalf("words = %v", err)
	}
	other := errors.New("no such image")
	if poolsWords(other) != other || poolsWords(nil) != nil {
		t.Fatal("another error changed")
	}
}
