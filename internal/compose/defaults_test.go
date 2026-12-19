package compose_test

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/compose"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
)

// #745: ${NAME:-default} is optional and kept as a reference; ${NAME:?message}
// and ${NAME} are required. A reference to its own variable becomes the default.
func TestPlan_DefaultsAreOptional(t *testing.T) {
	p := plan(t, []byte(`services:
  web:
    image: nginx:1.29
    environment:
      MEDIA_STORAGE: ${MEDIA_STORAGE:-server}
      APP_KEY: ${APP_KEY:?set APP_KEY}
      DB_URL: postgres://${DB_HOST}/app
`), nil)
	web := svc(p, "web")
	if web == nil {
		t.Fatal("web not imported")
	}
	if !slices.Equal(web.Settings.RequiredVars, []string{"APP_KEY", "DB_HOST"}) {
		t.Fatalf("required = %v, want APP_KEY and DB_HOST only", web.Settings.RequiredVars)
	}
	for _, v := range web.Vars {
		// A reference to itself has nothing to fill in: it is its default (#1086).
		if v.Name == "MEDIA_STORAGE" && (v.Value != "server" || v.Expand) {
			t.Fatalf("MEDIA_STORAGE = %+v, want the plain default", v)
		}
	}
}

// #894: a port written with a variable must not make the whole file
// unreadable; every service stays, and an unreadable port is dropped with a
// note.
func TestPlan_PortsWithVariables(t *testing.T) {
	file, err := os.ReadFile("testdata/ports/telema.yaml")
	if err != nil {
		t.Fatal(err)
	}
	p, err := compose.PlanWith(context.Background(), file, nil, compose.Options{FromRepo: true})
	if err != nil {
		t.Fatalf("the file was refused: %v", err)
	}
	for _, name := range []string{"postgres", "redis", "minio", "worker"} {
		if svc(p, name) == nil {
			t.Errorf("%s was left out of %d services", name, len(p.Services))
		}
	}
	if pg := svc(p, "postgres"); pg != nil && pg.Settings.Port != 5432 {
		t.Errorf("postgres port = %d, want 5432", pg.Settings.Port)
	}
	if w := svc(p, "worker"); w != nil && w.Settings.Port != 4000 {
		t.Errorf("worker port = %d, want 4000 (its host port had no default)", w.Settings.Port)
	}
	var said bool
	for _, l := range p.Report {
		if strings.Contains(l.Text, "ALSO_GONE") {
			said = true
		}
	}
	if !said {
		t.Errorf("the port that could not be read was dropped without a note: %+v", p.Report)
	}
}

// #1086: Telema's BETTER_AUTH_URL: ${BETTER_AUTH_URL:-http://localhost:3000}
// becomes a plain value, with a note because the default is a local address.
func TestPlan_SelfReferenceBecomesPlainValue(t *testing.T) {
	p := plan(t, []byte(`services:
  web:
    image: nginx:1.29
    environment:
      BETTER_AUTH_URL: ${BETTER_AUTH_URL:-http://localhost:3000}
      PEER_URL: ${PEER_URL:-http://peer:3000}
`), nil)
	web := svc(p, "web")
	if web == nil {
		t.Fatal("web not imported")
	}
	got := map[string]compose.PlannedVar{}
	for _, v := range web.Vars {
		got[v.Name] = v
	}
	if v := got["BETTER_AUTH_URL"]; v.Value != "http://localhost:3000" || v.Expand {
		t.Fatalf("BETTER_AUTH_URL = %+v, want the plain default", v)
	}
	if v := got["PEER_URL"]; v.Value != "http://peer:3000" || v.Expand {
		t.Fatalf("PEER_URL = %+v", v)
	}
	if slices.Contains(web.Settings.RequiredVars, "BETTER_AUTH_URL") {
		t.Fatalf("a self reference with a default is not required: %v", web.Settings.RequiredVars)
	}
	var noted []string
	for _, n := range p.Report {
		noted = append(noted, n.Text)
	}
	if !strings.Contains(strings.Join(noted, "\n"), "BETTER_AUTH_URL defaults to an address on the same machine") || strings.Contains(strings.Join(noted, "\n"), "PEER_URL defaults") {
		t.Fatalf("notes = %v", noted)
	}
}

// #1229: a ${NAME:-default} in any typed field (a byte size, duration, number
// or switch) is read as its default; one that still cannot be read is left
// out with a note that shows it as written. The file is never refused, every
// part is read, postgres included, and the required variables are kept.
func TestPlan_TypedFieldsWithVariables(t *testing.T) {
	file, err := os.ReadFile("testdata/typed/biobele.yaml")
	if err != nil {
		t.Fatal(err)
	}
	p, err := compose.PlanWith(context.Background(), file, nil, compose.Options{FromRepo: true})
	if err != nil {
		t.Fatalf("the file was refused: %v", err)
	}
	for _, name := range []string{"postgres", "worker-video", "worker-graphics", "worker-light"} {
		if svc(p, name) == nil {
			t.Errorf("%s was left out of %d services", name, len(p.Services))
		}
	}
	if v := svc(p, "worker-video"); v != nil {
		if v.Settings.ShmBytes != 1<<30 {
			t.Errorf("worker-video shm %d, want 1 GiB", v.Settings.ShmBytes)
		}
		for _, n := range []string{"API_KEY", "DATABASE_URL"} {
			if !slices.Contains(v.Settings.RequiredVars, n) {
				t.Errorf("worker-video required = %v, want %s kept", v.Settings.RequiredVars, n)
			}
		}
	}
	if g := svc(p, "worker-graphics"); g != nil && g.Settings.StopGrace.String() != "20s" {
		t.Errorf("worker-graphics stop grace = %v, want 20s", g.Settings.StopGrace)
	}
	if l := svc(p, "worker-light"); l != nil && l.Settings.MemoryBytes != 512<<20 {
		t.Errorf("worker-light memory = %d, want 512 MiB", l.Settings.MemoryBytes)
	}
	var notes []string
	for _, l := range p.Report {
		notes = append(notes, l.Text)
	}
	all := strings.Join(notes, "\n")
	for _, want := range []string{"${LIGHT_RESERVATION}", "${LIGHT_SWAP:-lots}"} {
		if !strings.Contains(all, want) {
			t.Errorf("no note shows %s as written: %v", want, notes)
		}
	}
	// Read as their defaults: no note says they could not be read.
	if strings.Contains(all, "could not be read, so") {
		t.Errorf("notes = %v", notes)
	}
}

// #1236: a typed setting written with a variable stays changeable. It holds
// its default, keeps the variable as written for each deploy, and says so;
// mem_limit is a memory limit. A variable a typed field cannot do without
// (${X}, ${X:?msg}) is required, not a dropped field.
func TestPlan_TypedVariablesStayChangeable(t *testing.T) {
	file, err := os.ReadFile("testdata/typed/biobele.yaml")
	if err != nil {
		t.Fatal(err)
	}
	p, err := compose.PlanWith(context.Background(), file, nil, compose.Options{FromRepo: true})
	if err != nil {
		t.Fatalf("the file was refused: %v", err)
	}
	v := svc(p, "worker-video")
	if v == nil {
		t.Fatal("worker-video was left out")
	}
	if v.Settings.MemoryBytes != 3<<30 {
		t.Errorf("worker-video memory = %d, want mem_limit's 3 GiB", v.Settings.MemoryBytes)
	}
	if got := v.Settings.FromVars[services.FromMemory]; got != "${VIDEO_WORKER_MEMORY:-3g}" {
		t.Errorf("worker-video memory from %q, want the variable as written", got)
	}
	if got := v.Settings.FromVars[services.FromShm]; got != "${CHROME_WORKER_SHM:-1gb}" {
		t.Errorf("worker-video shm from %q, want the variable as written", got)
	}
	l := svc(p, "worker-light")
	if l == nil {
		t.Fatal("worker-light was left out")
	}
	if !slices.Contains(l.Settings.RequiredVars, "LIGHT_RESERVATION") {
		t.Errorf("worker-light required = %v, want LIGHT_RESERVATION", l.Settings.RequiredVars)
	}
	if got := l.Settings.FromVars[services.FromMemory]; got != "${LIGHT_MEMORY:-512m}" {
		t.Errorf("worker-light memory from %q, want deploy's limit as written", got)
	}
	if g := svc(p, "worker-graphics"); g == nil || g.Settings.FromVars[services.FromRetries] != "${HEALTH_RETRIES:-3}" || g.Settings.FromVars[services.FromStopGrace] != "${STOP_GRACE:-20s}" {
		t.Errorf("worker-graphics from = %v", g.Settings.FromVars)
	}
	var notes []string
	for _, n := range p.Report {
		notes = append(notes, n.Level+": "+n.Text)
	}
	all := strings.Join(notes, "\n")
	for _, want := range []string{
		"info: worker-video: mem_limit takes its value from VIDEO_WORKER_MEMORY when you set it in Stackstead; until then it is 3g.",
		"info: worker-light: mem_reservation is written as \"${LIGHT_RESERVATION}\", so LIGHT_RESERVATION must be set in Stackstead.",
	} {
		if !strings.Contains(all, want) {
			t.Errorf("no note %q in:\n%s", want, all)
		}
	}
	if strings.Contains(all, "mem_limit/cpus is not applied") {
		t.Errorf("mem_limit is applied now, but a note says it is not:\n%s", all)
	}
}

// #1236: a typed field with no default left out says plainly what that means,
// as a warning; $${X} is the text ${X}, never a reference; a default may hold
// another reference; a value inside a list that can't be read is left out;
// and any number of fields that can't be read never refuse the file.
func TestPlan_TypedSmallCases(t *testing.T) {
	var many strings.Builder
	for i := range 14 {
		fmt.Fprintf(&many, "  w%d:\n    image: busybox:1.37\n    shm_size: ${S%d:-lots}\n", i, i)
	}
	p, err := compose.Plan(context.Background(), []byte(`services:
  web:
    image: nginx:1.29
    mem_limit: ${WEB_MEMORY:-}
    cpus: ${WEB_CPUS:+2}
    shm_size: $${SHM}
    stop_grace_period: ${GRACE:-${OLD_GRACE:-45s}}
    deploy:
      resources:
        reservations:
          devices:
            - capabilities: [gpu]
              count: ${GPUS:-several}
`+many.String()), nil)
	if err != nil {
		t.Fatalf("the file was refused: %v", err)
	}
	web := svc(p, "web")
	if web == nil {
		t.Fatal("web was left out")
	}
	if web.Settings.StopGrace.String() != "45s" {
		t.Errorf("stop grace = %v, want the inner default 45s", web.Settings.StopGrace)
	}
	if slices.Contains(web.Settings.RequiredVars, "SHM") {
		t.Errorf("$${SHM} was read as a reference: required = %v", web.Settings.RequiredVars)
	}
	if web.Settings.MemoryBytes != 0 || web.Settings.CPU != 0 {
		t.Errorf("memory %d, cpu %v, want no limits", web.Settings.MemoryBytes, web.Settings.CPU)
	}
	var notes []string
	for _, n := range p.Report {
		notes = append(notes, n.Level+": "+n.Text)
	}
	all := strings.Join(notes, "\n")
	for _, want := range []string{
		"warn: web: mem_limit is written as \"${WEB_MEMORY:-}\", which is empty while WEB_MEMORY is not set, so it has no memory limit.",
		"warn: web: cpus is written as \"${WEB_CPUS:+2}\", which is empty while WEB_CPUS is not set, so it has no CPU limit.",
		"web: shm_size is written as \"$${SHM}\", which could not be read; it was left out.",
		"web: deploy.resources.reservations.devices[0].count is written as \"${GPUS:-several}\", which could not be read; it was left out.",
		// #1238: read from S13 at each deploy, so setting S13 sets it.
		"w13: shm_size is written as \"${S13:-lots}\", whose default cannot be used; it is read from S13 at each deploy, which waits until that is a value it can use.",
	} {
		if !strings.Contains(all, want) {
			t.Errorf("no note %q in:\n%s", want, all)
		}
	}
}

// Review of #1233: typed fields of networks and volumes are read too, and a
// field compose-go cannot read that is not a number, size, duration or
// switch still refuses the file, as before: only typed fields are left out.
func TestPlan_TypedTopLevelAndTextFields(t *testing.T) {
	p, err := compose.Plan(context.Background(), []byte(`services:
  web:
    image: nginx:1.29
    networks: [back]
    volumes: [data:/data]
networks:
  back:
    internal: ${BACK_INTERNAL:-true}
volumes:
  data:
    external: ${DATA_EXTERNAL:-false}
`), nil)
	if err != nil {
		t.Fatalf("the file was refused: %v", err)
	}
	for _, l := range p.Report {
		if strings.Contains(l.Text, "BACK_INTERNAL") || strings.Contains(l.Text, "DATA_EXTERNAL") {
			t.Errorf("a typed network or volume field was not read: %s", l.Text)
		}
	}
	if _, err := compose.Plan(context.Background(), []byte(`services:
  web:
    image: nginx:1.29
    extra_hosts: ["foo"]
`), nil); err == nil {
		t.Errorf("a text field compose-go cannot read was left out, want the file refused as before")
	}
}

// #1427: a command and an entrypoint written with ${NAME} or $$ are kept as
// written, to be filled in at each deploy; the report says which variables
// they read. A command without either is run as written.
func TestPlan_CommandWithVariables(t *testing.T) {
	p := plan(t, []byte(`services:
  redis:
    image: redis:8
    command: redis-server --maxmemory ${REDIS_MAXMEMORY:-512mb}
  cron:
    image: wordpress:6
    entrypoint: ["/bin/sh", "-c"]
    command: ["while true; do wp cron event run --due-now --path=$${WP_PATH}; sleep 60; done"]
  web:
    image: nginx:1.29
    command: ["nginx", "-g", "daemon off;"]
`), nil)
	r, c, w := svc(p, "redis"), svc(p, "cron"), svc(p, "web")
	if r == nil || c == nil || w == nil {
		t.Fatal("a part was not imported")
	}
	if !slices.Equal(r.Settings.Command, []string{"redis-server", "--maxmemory", "${REDIS_MAXMEMORY:-512mb}"}) || !r.Settings.FillCommand {
		t.Errorf("redis command %q, filled in %v", r.Settings.Command, r.Settings.FillCommand)
	}
	if r.Settings.CommandLine != "redis-server --maxmemory ${REDIS_MAXMEMORY:-512mb}" || c.Settings.CommandLine != "" {
		t.Errorf("command lines: redis %q, cron %q; want redis's as written, none for cron's list", r.Settings.CommandLine, c.Settings.CommandLine)
	}
	if c.Settings.Command[0] != "while true; do wp cron event run --due-now --path=$${WP_PATH}; sleep 60; done" || !c.Settings.FillCommand || c.Settings.FillEntrypoint {
		t.Errorf("cron command %q, filled in %v, entrypoint filled in %v", c.Settings.Command, c.Settings.FillCommand, c.Settings.FillEntrypoint)
	}
	if got, _ := c.Settings.Filled(map[string]string{}); got.Command[0] != "while true; do wp cron event run --due-now --path=${WP_PATH}; sleep 60; done" {
		t.Errorf("cron runs %q, want $$ as $", got.Command[0])
	}
	if w.Settings.FillCommand {
		t.Error("a command with nothing to fill in is filled in")
	}
	said := false
	for _, n := range p.Report {
		said = said || strings.Contains(n.Text, "redis: its command reads REDIS_MAXMEMORY, filled in at each deploy")
	}
	if !said {
		t.Errorf("the report does not say redis's command reads REDIS_MAXMEMORY: %+v", p.Report)
	}
}

// #2016: X: ${X:-} is kept as a reference to itself, not as an empty value
// of the part's own, so a value set later for every part reaches it at
// deploy (plantnimals' BOOTSTRAP_OWNER_EMAIL).
func TestPlan_EmptySelfDefaultStaysAReference(t *testing.T) {
	p := plan(t, []byte(`services:
  worker:
    image: nginx:1.29
    environment:
      BOOTSTRAP_OWNER_EMAIL: ${BOOTSTRAP_OWNER_EMAIL:-}
      MEDIA_BASE: ${MEDIA_BASE-}
      LOG_LEVEL: ${LOG_LEVEL:-info}
`), nil)
	w := svc(p, "worker")
	if w == nil {
		t.Fatal("worker not imported")
	}
	got := map[string]compose.PlannedVar{}
	for _, v := range w.Vars {
		got[v.Name] = v
	}
	for n, want := range map[string]string{"BOOTSTRAP_OWNER_EMAIL": "${BOOTSTRAP_OWNER_EMAIL:-}", "MEDIA_BASE": "${MEDIA_BASE-}"} {
		if v := got[n]; v.Value != want || !v.Expand {
			t.Errorf("%s = %+v, want the reference %s kept", n, v, want)
		}
	}
	if v := got["LOG_LEVEL"]; v.Value != "info" || v.Expand {
		t.Errorf("LOG_LEVEL = %+v, want the plain default", v)
	}
	if slices.Contains(w.Settings.RequiredVars, "BOOTSTRAP_OWNER_EMAIL") {
		t.Errorf("an empty default made the name required: %v", w.Settings.RequiredVars)
	}
}
