// Review of #1237 (#1238): the edge cases of Compose settings written with a
// variable, as Add an app offers them.
package apps

import (
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
)

// One variable, two defaults: each part keeps its own until the variable
// is set, as Compose does, and the page says so.
func TestOneVariableTwoDefaults(t *testing.T) {
	p := readRepo(t, repoOf(t, map[string]string{
		"compose.yaml": "services:\n  web:\n    build: .\n    ports: ['3000:3000']\n  w1:\n    build: .\n    command: [node, a.js]\n    mem_limit: ${SHARED_MEM:-1g}\n  w2:\n    build: .\n    command: [node, b.js]\n    mem_limit: ${SHARED_MEM:-4g}\n",
		"Dockerfile":   dockerfileApp,
	}))
	v := vars(p)["SHARED_MEM"]
	if v.State != VarEmpty || v.Value != "" || !strings.Contains(v.Note, "w1 1g") || !strings.Contains(v.Note, "w2 4g") {
		t.Fatalf("SHARED_MEM = %+v, want left unset with each part's default said", v)
	}
	if m := partService(part(t, p, "w2"), p).Settings.MemoryBytes; m != 4<<30 {
		t.Fatalf("w2 memory %d, want its own 4g", m)
	}
}

// *_MEMORY_LIMIT and *_CPU_LIMIT, the commonest names, follow the variable
// like any other.
func TestLimitNamesFollowTheVariable(t *testing.T) {
	p := readRepo(t, repoOf(t, map[string]string{
		"compose.yaml": "services:\n  web:\n    build: .\n    ports: ['3000:3000']\n    mem_limit: ${WEB_MEMORY_LIMIT:-1g}\n    cpus: ${WEB_CPU_LIMIT:-0.5}\n",
		"Dockerfile":   dockerfileApp,
	}))
	v := vars(p)
	if v["WEB_MEMORY_LIMIT"].State != VarDefault || v["WEB_MEMORY_LIMIT"].Value != "1g" || v["WEB_CPU_LIMIT"].State != VarDefault {
		t.Fatalf("WEB_MEMORY_LIMIT = %+v, WEB_CPU_LIMIT = %+v, want offered with their defaults", v["WEB_MEMORY_LIMIT"], v["WEB_CPU_LIMIT"])
	}
	st := partService(part(t, p, "web"), p).Settings
	if st.FromVars[services.FromMemory] != "${WEB_MEMORY_LIMIT:-1g}" || st.FromVars[services.FromCPU] != "${WEB_CPU_LIMIT:-0.5}" {
		t.Fatalf("from variables: %v", st.FromVars)
	}
}

// ${W2_CPUS:-} can do without a value: it is not asked for.
func TestEmptyDefaultIsOptional(t *testing.T) {
	p := readRepo(t, repoOf(t, map[string]string{
		"compose.yaml": "services:\n  web:\n    build: .\n    ports: ['3000:3000']\n    cpus: ${W2_CPUS:-}\n",
		"Dockerfile":   dockerfileApp,
	}))
	if v := vars(p)["W2_CPUS"]; v.State == VarNeed {
		t.Fatalf("W2_CPUS = %+v, want not asked for", v)
	}
}

// A default that cannot be read: the variable is asked for, and setting it
// later sets the shared memory (under the part's memory limit).
func TestUnreadableDefaultIsAskedFor(t *testing.T) {
	p := readRepo(t, repoOf(t, map[string]string{
		"compose.yaml": "services:\n  web:\n    build: .\n    ports: ['3000:3000']\n    shm_size: ${S:-lots}\n",
		"Dockerfile":   dockerfileApp,
	}))
	if v := vars(p)["S"]; v.State != VarNeed || !strings.Contains(v.Note, "lots") {
		t.Fatalf("S = %+v, want asked for, its default said", v)
	}
	st := partService(part(t, p, "web"), p).Settings
	if st.FromVars[services.FromShm] != "${S:-lots}" {
		t.Fatalf("shared memory not read from S: %v", st.FromVars)
	}
	if got, problems := st.Filled(map[string]string{"S": "64m"}); len(problems) > 0 || got.ShmBytes != 64<<20 {
		t.Fatalf("S=64m: shm %d, problems %v", got.ShmBytes, problems)
	}
}

// An example that lists a limit with no value: the file's default is
// offered, not asked for (#1238 review).
func TestExampleWithoutValueOffersTheFileDefault(t *testing.T) {
	p := readRepo(t, repoOf(t, map[string]string{
		"compose.yaml": "services:\n  web:\n    build: .\n    ports: ['3000:3000']\n    mem_limit: ${APP_MEMORY_LIMIT:-1g}\n",
		".env.example": "APP_MEMORY_LIMIT=\n",
		"Dockerfile":   dockerfileApp,
	}))
	if v := vars(p)["APP_MEMORY_LIMIT"]; v.State != VarDefault || v.Value != "1g" {
		t.Fatalf("APP_MEMORY_LIMIT = %+v", v)
	}
}

// #1427: a command written with variables offers them on Add an app: one
// with a default shows it, ${NAME:?message} is required with the file's
// reason, and the part keeps the command to fill in at each deploy.
func TestCommandVariablesAreOffered(t *testing.T) {
	p := readRepo(t, repoOf(t, map[string]string{
		"compose.yaml": "services:\n  web:\n    build: .\n    ports: ['3000:3000']\n  cache:\n    image: ghcr.io/acme/cache:1\n    command: cache-server --maxmemory ${REDIS_MAXMEMORY:-512mb} --requirepass ${REDIS_PASSWORD:?set a password}\n",
		"Dockerfile":   dockerfileApp,
	}))
	v := vars(p)
	if m := v["REDIS_MAXMEMORY"]; m.State != VarDefault || m.Value != "512mb" {
		t.Errorf("REDIS_MAXMEMORY = %+v, want offered with its default", m)
	}
	if pw := v["REDIS_PASSWORD"]; pw.State != VarNeed || !pw.Required || pw.Reason != "set a password" {
		t.Errorf("REDIS_PASSWORD = %+v, want required, with the file's reason", pw)
	}
	st := partService(part(t, p, "cache"), p).Settings
	if !st.FillCommand || !strings.Contains(strings.Join(st.Command, " "), "${REDIS_MAXMEMORY:-512mb}") {
		t.Errorf("cache command %q, filled in %v", st.Command, st.FillCommand)
	}
}

// #1426: Add an app says a part its x-stackstead block schedules runs on a
// schedule, makes it scheduled, and says a schedule it cannot read.
func TestScheduleFromTheBlockIsShown(t *testing.T) {
	p := readRepo(t, repoOf(t, map[string]string{
		"compose.yaml": "services:\n  web:\n    build: .\n    ports: ['3000:3000']\n  cron:\n    build: .\n    command: [node, cron.js]\n    x-stackstead:\n      schedule: '*/5 * * * *'\n  nightly:\n    build: .\n    command: [node, nightly.js]\n    x-stackstead:\n      schedule: 'every fortnight'\n",
		"Dockerfile":   dockerfileApp,
	}))
	c := part(t, p, "cron")
	if !strings.Contains(c.What, "run on a schedule (`*/5 * * * *`, UTC), not kept running") {
		t.Errorf("cron says %q, want its schedule", c.What)
	}
	if st := partService(c, p).Settings; st.Schedule != "*/5 * * * *" {
		t.Errorf("cron is made with schedule %q", st.Schedule)
	}
	if n := part(t, p, "nightly"); strings.Contains(n.What, "schedule") || partService(n, p).Settings.Schedule != "" {
		t.Errorf("nightly = %q, scheduled %q; want kept running", n.What, partService(n, p).Settings.Schedule)
	}
	if w := strings.Join(p.Warnings, "\n"); !strings.Contains(w, `nightly: x-stackstead: schedule "every fortnight" is not a schedule`) {
		t.Errorf("warnings = %q, want the bad schedule said", w)
	}
}

// A database Stackstead runs is not said to run on a schedule: it ignores one (#1465).
func TestAManagedDatabaseIsNotSaidToBeScheduled(t *testing.T) {
	p := readRepo(t, repoOf(t, map[string]string{
		"compose.yaml": "services:\n  web:\n    build: .\n    ports: ['3000:3000']\n  db:\n    image: postgres:18\n    x-stackstead:\n      schedule: '*/5 * * * *'\n",
		"Dockerfile":   dockerfileApp,
	}))
	if d := part(t, p, "db"); d.Kind != KindDatabase || strings.Contains(d.What, "schedule") {
		t.Errorf("db = %s, %q", d.Kind, d.What)
	}
}

// A part whose shared memory is as large as the memory Add an app would give
// it is offered the next size up, and says its shared memory (#1719).
func TestMemoryOfferedAboveSharedMemory(t *testing.T) {
	p := readRepo(t, repoOf(t, map[string]string{
		"compose.yaml": "services:\n  web:\n    build: .\n    ports: ['3000:3000']\n  graphics:\n    build: .\n    command: [node, g.js]\n    shm_size: ${CHROME_WORKER_SHM:-256mb}\n  big:\n    build: .\n    command: [node, b.js]\n    shm_size: 1g\n",
		"Dockerfile":   dockerfileApp,
	}))
	for name, want := range map[string]int{"graphics": 384, "big": 2048, "web": 256} {
		x := part(t, p, name)
		if x.MemoryMB != want {
			t.Fatalf("%s memory %d MB, want %d", name, x.MemoryMB, want)
		}
	}
	g := part(t, p, "graphics")
	if g.ShmMB != 256 || g.ShmVar != "CHROME_WORKER_SHM" {
		t.Fatalf("graphics shm %d MB from %q, want 256 from CHROME_WORKER_SHM", g.ShmMB, g.ShmVar)
	}
}

// A database Stackstead runs never gets the file's shared memory, so it is
// not raised for it (#1719 review).
func TestDatabaseSharedMemoryRaisesNothing(t *testing.T) {
	p := readRepo(t, repoOf(t, map[string]string{
		"compose.yaml": "services:\n  web:\n    build: .\n    ports: ['3000:3000']\n  db:\n    image: postgres:16\n    shm_size: 1g\n",
		"Dockerfile":   dockerfileApp,
	}))
	if d := part(t, p, "db"); d.Kind != KindDatabase || d.MemoryMB != 512 || d.ShmMB != 0 {
		t.Fatalf("db = kind %s, %d MB, shm %d MB; want a database at 512 MB with no shared memory said", d.Kind, d.MemoryMB, d.ShmMB)
	}
}
