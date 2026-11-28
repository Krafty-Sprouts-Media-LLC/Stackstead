package agent

import (
	"strings"
	"testing"
)

// #748: a Compose volume is read only when exactly one Docker volume carries
// its project and key labels. Zero or several is a failure that names them.
func TestVolumeChoice(t *testing.T) {
	got, err := volumeChoice([]string{"shop-x8k2_media"}, "shop-x8k2", "media")
	if err != nil || got != "shop-x8k2_media" {
		t.Fatalf("one match = %q, %v", got, err)
	}
	if _, err := volumeChoice(nil, "shop-x8k2", "media"); err == nil || !strings.Contains(err.Error(), "none") {
		t.Fatalf("no match = %v, want a failure saying none", err)
	}
	_, err = volumeChoice([]string{"a_media", "b_media"}, "shop-x8k2", "media")
	if err == nil || !strings.Contains(err.Error(), "a_media") || !strings.Contains(err.Error(), "b_media") {
		t.Fatalf("two matches = %v, want both names listed", err)
	}
}
