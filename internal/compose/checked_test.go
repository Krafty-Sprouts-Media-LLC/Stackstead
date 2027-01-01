// Tests for the checks an imported app goes through and for how an import
// again merges settings (#108, #127).
package compose

import (
	"slices"
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
)

// #108: Compose holds a CPU limit as a 32-bit number of cores, which must come
// out as the number in the file, not 0.10000000149.
func TestPlan_CPULimitIsCores(t *testing.T) {
	file := "services:\n  web:\n    image: nginx:1.29\n    deploy:\n      resources:\n        limits:\n          cpus: \"0.1\"\n          memory: 256M\n"
	p, err := Plan(t.Context(), []byte(file), nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := p.Services[0].Settings.CPU; got != 0.1 {
		t.Fatalf("cpu = %v, want 0.1", got)
	}
	if got := cores(2); got != 2 {
		t.Fatalf("cores(2) = %v", got)
	}
}

// #108: an app whose settings or image the plan only warned about is refused,
// saying which service and what to change.
func TestCheckPlanned_RefusesWhatServiceCreateRefuses(t *testing.T) {
	bad := PlannedService{Name: "web", Image: "nginx", Settings: services.Defaults()}
	bad.Settings.Health = services.Health{Kind: "http", Port: 80, Path: "health"}
	_, _, err := checkPlanned(bad, services.Settings{})
	if err == nil || !strings.Contains(err.Error(), "web: ") || !strings.Contains(err.Error(), "must start with /") {
		t.Fatalf("bad health path: %v", err)
	}
	bad = PlannedService{Name: "web", Image: "ng inx", Settings: services.Defaults()}
	if _, _, err := checkPlanned(bad, services.Settings{}); err == nil || !strings.Contains(err.Error(), "web: ") {
		t.Fatalf("bad image: %v", err)
	}
	// An app built from its repository has no image yet.
	if _, _, err := checkPlanned(PlannedService{Name: "web", Settings: services.Defaults()}, services.Settings{}); err != nil {
		t.Fatalf("no image yet: %v", err)
	}
	good := PlannedService{Name: "web", Image: " nginx ", Settings: services.Defaults()}
	img, _, err := checkPlanned(good, services.Settings{})
	if err != nil || img != "nginx" {
		t.Fatalf("good = %q, %v", img, err)
	}
}

// #127: what the file does not mention keeps its value; what it says wins.
func TestMergeSettings_KeepsWhatTheFileDoesNotSay(t *testing.T) {
	have := services.Defaults()
	have.Port = 80
	have.Health = services.Health{Kind: "tcp", Port: 80}
	have.Replicas = 3
	have.Aliases = []string{"wp-x1"}
	file := services.Defaults() // the file has no ports and no healthcheck
	file.MemoryBytes = 256 << 20
	got := mergeSettings(have, file)
	if got.Port != 80 || got.Health.Kind != "tcp" || got.Replicas != 3 || len(got.Aliases) != 1 {
		t.Fatalf("settings made here were reset: %+v", got)
	}
	if got.MemoryBytes != 256<<20 {
		t.Fatalf("memory from the file = %d", got.MemoryBytes)
	}
	file.Port = 8080
	if got := mergeSettings(have, file); got.Port != 8080 {
		t.Fatalf("a port the file says = %d, want 8080", got.Port)
	}
}

// #1236: an import again takes the file's variables: a setting the file now
// writes as a plain value follows no variable left from before.
func TestMergeSettings_FileSaysWhatFollowsAVariable(t *testing.T) {
	have := services.Defaults()
	have.MemoryBytes = 3 << 30
	have.FromVars = map[string]string{services.FromMemory: "${M:-3g}"}
	file := services.Defaults()
	file.MemoryBytes = 4 << 30
	got := mergeSettings(have, file)
	if got.MemoryBytes != 4<<30 || len(got.FromVars) != 0 {
		t.Fatalf("memory %d, from %v; want 4 GiB and no variable", got.MemoryBytes, got.FromVars)
	}
}

// #2292: the entrypoint the file writes now is the one that runs, whether the
// file cleared it before or cleared it since.
func TestMergeSettings_EntrypointReplacesACleared(t *testing.T) {
	cleared, set := services.Defaults(), services.Defaults()
	cleared.NoEntrypoint = true
	set.Entrypoint = []string{"/start.sh"}
	if got := mergeSettings(cleared, set); got.NoEntrypoint || !slices.Equal(got.Entrypoint, set.Entrypoint) {
		t.Fatalf("cleared, then set: %v, none %v", got.Entrypoint, got.NoEntrypoint)
	}
	if got := mergeSettings(set, cleared); !got.NoEntrypoint || len(got.Entrypoint) != 0 {
		t.Fatalf("set, then cleared: %v, none %v", got.Entrypoint, got.NoEntrypoint)
	}
	if got := mergeSettings(set, services.Defaults()); !slices.Equal(got.Entrypoint, set.Entrypoint) {
		t.Fatalf("not mentioned: %v", got.Entrypoint)
	}
}

// Importing the file again keeps the volumes a deploy adopted (#227).
func TestCheckPlannedKeepsAdopted(t *testing.T) {
	have := services.Defaults()
	have.Volumes = []services.Volume{{Name: strings.Repeat("a", 64), Path: "/data", Image: true, Adopted: true}}
	have.ImageFolders = []services.ImageFolder{{Path: "/data", Keep: true}}
	_, st, err := checkPlanned(PlannedService{Name: "web", Image: "nginx", Settings: mergeSettings(have, services.Settings{})}, have)
	if err != nil || !st.Volumes[0].Adopted || len(st.ImageFolders) != 1 {
		t.Fatalf("%v %+v", err, st)
	}
	if _, _, err := checkPlanned(PlannedService{Name: "web", Image: "nginx", Settings: have}, services.Settings{}); err == nil {
		t.Fatal("a new part called a named volume adopted")
	}
}

// #1427: Import again follows the file on whether a command is filled in: a
// command now written plainly is no longer filled in from its old line.
func TestMergeSettings_CommandFillFollowsTheFile(t *testing.T) {
	have := services.Defaults()
	have.Command, have.CommandLine, have.FillCommand = []string{"run", "${X:-1}"}, "run ${X:-1}", true
	file := services.Defaults()
	file.Command = []string{"run", "2"}
	got := mergeSettings(have, file)
	if got.FillCommand || got.CommandLine != "" || !slices.Equal(got.Command, []string{"run", "2"}) {
		t.Errorf("merged: command %q, line %q, filled in %v", got.Command, got.CommandLine, got.FillCommand)
	}
	file.Command, file.CommandLine, file.FillCommand = []string{"run", "${Y}"}, "run ${Y}", true
	if got := mergeSettings(have, file); !got.FillCommand || got.CommandLine != "run ${Y}" {
		t.Errorf("merged: line %q, filled in %v; want the file's", got.CommandLine, got.FillCommand)
	}
}

// #1426: Import again takes a changed schedule from the file's x-stackstead
// block.
func TestMergeSettings_ScheduleFollowsTheFile(t *testing.T) {
	have := services.Defaults()
	have.Schedule = "*/5 * * * *"
	file := services.Defaults()
	file.Schedule = "0 * * * *"
	if got := mergeSettings(have, file); got.Schedule != "0 * * * *" {
		t.Errorf("schedule = %q, want the file's new one", got.Schedule)
	}
}
