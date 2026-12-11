package services_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
)

// #1236: Compose's references, as Compose fills them in.
func TestInterpolate(t *testing.T) {
	vars := map[string]string{"SET": "6g", "EMPTY": ""}
	lookup := func(n string) (string, bool) { v, ok := vars[n]; return v, ok }
	for _, c := range []struct {
		in, want string
		needs    []string
	}{
		{"${SET:-3g}", "6g", nil},
		{"${NOPE:-3g}", "3g", nil},
		{"${EMPTY:-3g}", "3g", nil},
		{"${EMPTY-3g}", "", nil},
		{"${NOPE:-${SET:-1g}}", "6g", nil},
		{"${NOPE:-${ALSO_NOPE:-1g}}", "1g", nil},
		{"${NOPE}", "", []string{"NOPE"}},
		{"$NOPE", "", []string{"NOPE"}},
		{"${EMPTY:?say}", "", []string{"EMPTY"}},
		{"${EMPTY?say}", "", nil},
		{"${SET:+2}", "2", nil},
		{"${NOPE:+2}", "", nil},
		{"$${SET}", "${SET}", nil},
		{"$$SET", "$SET", nil},
		{"${SET}b", "6gb", nil},
		{"${NOPE:-a}}", "a}", nil},
	} {
		r := services.Interpolate(c.in, lookup)
		if r.Value != c.want || !slices.Equal(r.Needs, c.needs) {
			t.Errorf("Interpolate(%q) = %q, needs %v; want %q, needs %v", c.in, r.Value, r.Needs, c.want, c.needs)
		}
	}
}

// #1236: a setting written with a variable is read from the part's variables
// at each deploy; with none set it keeps its value; a value that can't be
// read is a problem, named with the setting as written.
func TestSettings_FilledFromVariables(t *testing.T) {
	st := services.Defaults()
	st.MemoryBytes, st.ShmBytes = 3<<30, 1<<30
	st.Health = services.Health{Kind: "exec", Command: []string{"true"}, Timeout: services.Duration{Duration: 5 * time.Minute}}
	st.FromVars = map[string]string{
		services.FromMemory:   "${VIDEO_WORKER_MEMORY:-3g}",
		services.FromShm:      "${CHROME_WORKER_SHM:-1gb}",
		services.FromReplicas: "${COPIES:-1}",
		services.FromInterval: "${HEALTH_INTERVAL:-30s}",
		services.FromRetries:  "${HEALTH_RETRIES:-3}",
	}
	same, problems := st.Filled(map[string]string{})
	if len(problems) > 0 || same.MemoryBytes != 3<<30 || same.ShmBytes != 1<<30 || same.Replicas != 1 {
		t.Fatalf("with nothing set: memory %d, shm %d, copies %d, problems %v", same.MemoryBytes, same.ShmBytes, same.Replicas, problems)
	}
	got, problems := st.Filled(map[string]string{"VIDEO_WORKER_MEMORY": "6g", "COPIES": "3", "HEALTH_RETRIES": "20"})
	if len(problems) > 0 {
		t.Fatal(problems)
	}
	if got.MemoryBytes != 6<<30 || got.Replicas != 3 || got.ShmBytes != 1<<30 {
		t.Errorf("memory %d, copies %d, shm %d; want 6 GiB, 3 and 1 GiB", got.MemoryBytes, got.Replicas, got.ShmBytes)
	}
	if got.Health.Timeout.Duration != 20*time.Minute {
		t.Errorf("health window %v, want 20 retries of 30s and 30s", got.Health.Timeout)
	}
	if st.MemoryBytes != 3<<30 || st.FromVars[services.FromMemory] != "${VIDEO_WORKER_MEMORY:-3g}" {
		t.Errorf("the settings themselves changed: %d, %v", st.MemoryBytes, st.FromVars)
	}
	_, problems = st.Filled(map[string]string{"VIDEO_WORKER_MEMORY": "lots"})
	if len(problems) != 1 || !strings.Contains(problems[0], `memory limit is written as ${VIDEO_WORKER_MEMORY:-3g}, which gives "lots"`) {
		t.Errorf("problems = %v", problems)
	}
	_, problems = st.Filled(map[string]string{"CHROME_WORKER_SHM": "4g", "VIDEO_WORKER_MEMORY": "2g"})
	if len(problems) != 1 || !strings.Contains(problems[0], "4 GB of shared memory counts inside its 2 GB memory limit") {
		t.Errorf("shared memory over the limit: problems = %v", problems)
	}
}

// #1236: a setting changed by hand is no longer read from its variable.
func TestSettings_KeepFromVars(t *testing.T) {
	before := services.Defaults()
	before.MemoryBytes = 3 << 30
	before.FromVars = map[string]string{services.FromMemory: "${M:-3g}", services.FromShm: "${S:-1g}"}
	after := before
	after.FromVars = map[string]string{services.FromMemory: "${M:-3g}", services.FromShm: "${S:-1g}"}
	after.MemoryBytes = 4 << 30
	after.KeepFromVars(before)
	if _, ok := after.FromVars[services.FromMemory]; ok {
		t.Errorf("memory changed by hand is still read from its variable: %v", after.FromVars)
	}
	if after.FromVars[services.FromShm] != "${S:-1g}" {
		t.Errorf("shared memory, not changed, lost its variable: %v", after.FromVars)
	}
	bad := services.Defaults()
	bad.FromVars = map[string]string{"user": "${U}"}
	if bad.Check() == nil {
		t.Error("a setting a variable cannot set was accepted")
	}
}

// Review of #1237 (#1238): a variable set but empty is refused, as Compose
// does, and a size has an upper bound.
func TestSettings_FilledEdges(t *testing.T) {
	st := services.Defaults()
	st.FromVars = map[string]string{services.FromMemory: "${M}"}
	if _, problems := st.Filled(map[string]string{"M": ""}); len(problems) != 1 || !strings.Contains(problems[0], "M is set but empty") {
		t.Errorf("M empty: problems = %v", problems)
	}
	st.FromVars = map[string]string{services.FromMemory: "${M:-1g}"}
	if got, problems := st.Filled(map[string]string{"M": ""}); len(problems) > 0 || got.MemoryBytes != 1<<30 {
		t.Errorf("M empty with :-: memory %d, problems %v; want the default", got.MemoryBytes, problems)
	}
	if _, problems := st.Filled(map[string]string{"M": "99999999g"}); len(problems) != 1 || !strings.Contains(problems[0], "at most 4 TB") {
		t.Errorf("M huge: problems = %v", problems)
	}
	if got, problems := st.Filled(map[string]string{"M": "0"}); len(problems) > 0 || got.MemoryBytes != 0 {
		t.Errorf("M=0, no limit: memory %d, problems %v", got.MemoryBytes, problems)
	}
}

// ${C:-} treats an empty C as unset, so blanking it is fine; ${M-x} reads
// the empty value as given, which Compose refuses (#1238 review).
func TestSettings_EmptyOnlyWhenItMatters(t *testing.T) {
	st := services.Defaults()
	st.FromVars = map[string]string{services.FromCPU: "${C:-}"}
	if _, problems := st.Filled(map[string]string{"C": ""}); len(problems) > 0 {
		t.Errorf("C empty under :-: problems = %v", problems)
	}
	st.FromVars = map[string]string{services.FromMemory: "${M-1g}"}
	if _, problems := st.Filled(map[string]string{"M": ""}); len(problems) != 1 || !strings.Contains(problems[0], "M is set but empty") {
		t.Errorf("M empty under -: problems = %v", problems)
	}
}

// #1427: a Compose file's command and entrypoint are filled in at each
// deploy as Compose does, $$ becoming $; the settings keep them as written.
// A required variable with no value is refused with Compose's own words.
func TestSettings_FilledCommand(t *testing.T) {
	st := services.Defaults()
	st.Entrypoint = []string{"/bin/sh", "-c", "exec $$0 \"$$@\" --tag ${TAG-latest}"}
	st.Command = []string{"redis-server", "--maxmemory", "${REDIS_MAXMEMORY:-512mb}", "--requirepass", "${REDIS_PASSWORD:?set a password}", "${EXTRA:+--extra}", "${NOT_SET}"}
	st.FillEntrypoint, st.FillCommand = true, true
	got, problems := st.Filled(map[string]string{"REDIS_PASSWORD": "pw", "EXTRA": "yes"})
	if len(problems) > 0 {
		t.Fatal(problems)
	}
	want := []string{"redis-server", "--maxmemory", "512mb", "--requirepass", "pw", "--extra", ""}
	if !slices.Equal(got.Command, want) {
		t.Errorf("command = %q, want %q", got.Command, want)
	}
	if e := got.Entrypoint[2]; e != `exec $0 "$@" --tag latest` {
		t.Errorf("entrypoint = %q, want $$ as $ and the default", e)
	}
	got, _ = st.Filled(map[string]string{"REDIS_MAXMEMORY": "1gb", "REDIS_PASSWORD": "pw", "TAG": ""})
	if got.Command[2] != "1gb" || got.Command[5] != "" || got.Entrypoint[2] != `exec $0 "$@" --tag ` {
		t.Errorf("with values set: command %q, entrypoint %q", got.Command, got.Entrypoint)
	}
	if st.Command[2] != "${REDIS_MAXMEMORY:-512mb}" || st.Entrypoint[2] != "exec $$0 \"$$@\" --tag ${TAG-latest}" {
		t.Errorf("the settings themselves changed: %q %q", st.Command, st.Entrypoint)
	}
	_, problems = st.Filled(map[string]string{})
	if len(problems) != 1 || problems[0] != "its command says: required variable REDIS_PASSWORD is missing a value: set a password." {
		t.Errorf("problems = %q", problems)
	}
	// Not imported to be filled in: run as written.
	st.FillCommand, st.FillEntrypoint = false, false
	if got, _ := st.Filled(map[string]string{}); got.Command[2] != "${REDIS_MAXMEMORY:-512mb}" || !strings.Contains(got.Entrypoint[2], "$$0") {
		t.Errorf("filled in without being asked: %q %q", got.Command, got.Entrypoint)
	}
}

// #1427: a command changed by hand runs as written.
func TestSettings_KeepFromVarsCommand(t *testing.T) {
	before := services.Defaults()
	before.Command, before.Entrypoint = []string{"run", "${X:-1}"}, []string{"sh", "-c", "$$0"}
	before.FillCommand, before.FillEntrypoint = true, true
	after := before
	after.Command = []string{"run", "${X:-2}"}
	after.KeepFromVars(before)
	if after.FillCommand || !after.FillEntrypoint {
		t.Errorf("fill command %v, entrypoint %v; want the command changed by hand run as written, the entrypoint still filled", after.FillCommand, after.FillEntrypoint)
	}
}

// #1427: a command written on one line is filled in whole and then split
// into words, as Compose does: a reference holding spaces is not cut, and
// a quoted value stays one word.
func TestSettings_FilledCommandLine(t *testing.T) {
	st := services.Defaults()
	st.Command = []string{"echo", "${A:?set", "a", "password}", "${MSG:-hi there}"}
	st.CommandLine = `echo ${A:?set a password} "${MSG:-hi there}" $$HOME`
	st.FillCommand = true
	got, problems := st.Filled(map[string]string{"A": "x"})
	if want := []string{"echo", "x", "hi there", "$HOME"}; len(problems) > 0 || !slices.Equal(got.Command, want) {
		t.Errorf("command = %q, problems %v; want %q", got.Command, problems, want)
	}
	if _, problems = st.Filled(map[string]string{}); len(problems) != 1 || !strings.Contains(problems[0], "required variable A is missing a value: set a password") {
		t.Errorf("problems = %q", problems)
	}
	if w := st.CommandWords(); !slices.Equal(w, []string{st.CommandLine}) {
		t.Errorf("command words = %q, want the line", w)
	}
}
