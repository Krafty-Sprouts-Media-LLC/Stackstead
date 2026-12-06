package backups

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
)

// A restored copy of an adopted volume (#227) has a short name of the
// environment's, so the part's setting points at it and still checks.
func TestRenameAdoptedVolume(t *testing.T) {
	env := uuid.New()
	anon := strings.Repeat("a", 64)
	st := services.Defaults()
	st.Volumes = []services.Volume{{Name: anon, Path: "/data", Image: true, Adopted: true}}
	st.ImageFolders = []services.ImageFolder{{Path: "/data", Keep: true}}
	raw, _ := json.Marshal(st)
	to := deploys.VolumeName(env, "data-"+anon[:12]+"-rabcdef")
	out, changed, err := renameVolumes(raw, env, map[string]string{anon: to})
	if err != nil || !changed {
		t.Fatalf("rename: %v %v", changed, err)
	}
	var got services.Settings
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatal(err)
	}
	if deploys.PartVolume(env, got.Volumes[0]) != to || got.Volumes[0].Adopted || !got.Volumes[0].Image {
		t.Fatalf("volume: %+v", got.Volumes[0])
	}
	if err := got.Check(); err != nil {
		t.Fatal(err)
	}
}

// A backup of the adopted volume, taken before a restore was applied,
// still finds the volume the part uses now.
func TestStoredAdoptedVolumeAfterApply(t *testing.T) {
	env := uuid.New()
	anon := strings.Repeat("a", 64)
	now := deploys.VolumeName(env, "data-"+anon[:12]+"-rabcdef")
	got, err := storedVolumes(env, []string{anon}, map[string]string{now: now + "-rghijkl"})
	if err != nil || got[anon] != now+"-rghijkl" {
		t.Fatalf("%v %v", got, err)
	}
}

// A revived part restores an adopted volume's files into a volume of its own.
func TestReviveAdoptedVolume(t *testing.T) {
	anon := strings.Repeat("b", 64)
	st := services.Defaults()
	st.Volumes = []services.Volume{{Name: anon, Path: "/data", Image: true, Adopted: true}}
	raw, ok := unadopt(st)
	if !ok {
		t.Fatal("nothing changed")
	}
	var got services.Settings
	_ = json.Unmarshal(raw, &got)
	if err := got.Check(); err != nil || got.Volumes[0].Name != "data-"+anon[:12] || got.Volumes[0].Adopted {
		t.Fatalf("%v %+v", err, got.Volumes)
	}
	oldEnv, newEnv := uuid.New(), uuid.New()
	into, err := storedVolumes(oldEnv, []string{anon}, map[string]string{deploys.PartVolume(oldEnv, got.Volumes[0]): deploys.PartVolume(newEnv, got.Volumes[0])})
	if err != nil || into[anon] != deploys.VolumeName(newEnv, "data-"+anon[:12]) {
		t.Fatalf("%v %v", into, err)
	}
}
