package compose_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/compose"
)

// #747: a service's x-stackstead block carries the settings a Compose file
// can say that Stackstead has an equivalent for: one copy at a time, the
// deploy group it deploys with, and the group's release step.
func TestPlan_StacksteadBlockSetsCopyGroupAndRelease(t *testing.T) {
	p := plan(t, []byte(`services:
  web:
    image: teme/web:1.0
    x-stackstead:
      one-copy-at-a-time: true
      deploy-group: teme
      release-step: php artisan teme:deploy
  worker:
    image: teme/web:1.0
    x-stackstead:
      deploy-group: teme
      release-step: php artisan teme:deploy
`), nil)
	web := svc(p, "web")
	if web == nil || !web.Settings.OneCopyAtATime {
		t.Fatalf("web one-copy = %+v, want true", web)
	}
	if web.Group != "teme" || svc(p, "worker").Group != "teme" {
		t.Fatalf("groups = %q and %q, want teme for both", web.Group, svc(p, "worker").Group)
	}
	if svc(p, "worker").Settings.OneCopyAtATime {
		t.Fatal("worker got one-copy-at-a-time it did not ask for")
	}
	if len(p.Groups) != 1 || p.Groups[0].Name != "teme" || !slices.Equal(p.Groups[0].ReleaseCommand, []string{"php", "artisan", "teme:deploy"}) {
		t.Fatalf("groups = %+v, want teme with its release step split into words", p.Groups)
	}
}

// A release step belongs to a deploy group: without one it is not applied,
// and the report says why.
func TestPlan_ReleaseStepNeedsAGroup(t *testing.T) {
	p := plan(t, []byte(`services:
  web:
    image: teme/web:1.0
    x-stackstead:
      release-step: php artisan migrate
`), nil)
	if len(p.Groups) != 0 {
		t.Fatalf("groups = %+v, want none", p.Groups)
	}
	if !hasReport(p, "web", "release-step needs a deploy-group") {
		t.Fatalf("report = %+v, want the release step refused for lack of a group", p.Report)
	}
}

// Two services in one group that name different release steps cannot both be
// true: neither is applied, and the owner decides.
func TestPlan_ConflictingReleaseStepsAreNotApplied(t *testing.T) {
	p := plan(t, []byte(`services:
  web:
    image: teme/web:1.0
    x-stackstead:
      deploy-group: teme
      release-step: php artisan migrate
  worker:
    image: teme/web:1.0
    x-stackstead:
      deploy-group: teme
      release-step: php artisan queue:restart
`), nil)
	if len(p.Groups) != 1 || len(p.Groups[0].ReleaseCommand) != 0 {
		t.Fatalf("groups = %+v, want teme without a release step", p.Groups)
	}
	if !hasReport(p, "teme", "two release steps") {
		t.Fatalf("report = %+v, want the conflict named", p.Report)
	}
}

// Keys the block does not know are reported, never silently dropped.
func TestPlan_UnknownStacksteadKeyIsReported(t *testing.T) {
	p := plan(t, []byte(`services:
  web:
    image: teme/web:1.0
    x-stackstead:
      one-copy: true
`), nil)
	if !hasReport(p, "web", "x-stackstead: one-copy is not known") {
		t.Fatalf("report = %+v, want the unknown key named", p.Report)
	}
}

// hasReport reports whether the plan says text about service name.
func hasReport(p compose.ImportPlan, name, text string) bool {
	for _, r := range p.Report {
		if strings.Contains(r.Text, name) && strings.Contains(r.Text, text) {
			return true
		}
	}
	return false
}

// #1426: x-stackstead: schedule makes the part a scheduled part, read as the
// Schedule setting is (five-field cron in UTC, or "every day at 03:00"); a
// bad value is reported and not applied, so the part is kept running.
func TestPlan_StacksteadBlockSchedule(t *testing.T) {
	p := plan(t, []byte(`services:
  cron:
    image: wordpress:6
    command: ["wp", "cron", "event", "run", "--due-now"]
    x-stackstead:
      schedule: "*/5 * * * *"
  dump:
    image: postgres:18
    x-stackstead:
      schedule: every day at 03:00
  bad:
    image: busybox:1
    x-stackstead:
      schedule: "every fortnight"
  wrong:
    image: busybox:1
    x-stackstead:
      schedule: 5
`), nil)
	if c := svc(p, "cron"); c == nil || c.Settings.Schedule != "*/5 * * * *" {
		t.Fatalf("cron = %+v, want scheduled every 5 minutes", c)
	}
	if d := svc(p, "dump"); d == nil || d.Settings.Schedule != "0 3 * * *" {
		t.Fatalf("dump = %+v, want 0 3 * * *", d)
	}
	for _, n := range []string{"bad", "wrong"} {
		if s := svc(p, n); s == nil || s.Settings.Schedule != "" {
			t.Fatalf("%s = %+v, want imported, not scheduled", n, s)
		}
	}
	report := ""
	for _, l := range p.Report {
		report += l.Level + " " + l.Text + "\n"
	}
	for _, want := range []string{
		`warn bad: x-stackstead: schedule "every fortnight" is not a schedule. Use cron`,
		"so bad is kept running",
		"warn wrong: x-stackstead: schedule must be a cron expression",
		"info cron: runs on a schedule (*/5 * * * *, UTC)",
	} {
		if !strings.Contains(report, want) {
			t.Errorf("the report does not say %q:\n%s", want, report)
		}
	}
}

// #1465: a block that is not a list of settings is said, and never takes the
// other services' blocks with it; a long value is cut in the message.
func TestPlan_AMalformedBlockLeavesTheOthers(t *testing.T) {
	p := plan(t, []byte("services:\n  odd:\n    image: busybox:1\n    x-stackstead: nightly\n  empty:\n    image: busybox:1\n    x-stackstead:\n"+
		"  cron:\n    image: busybox:1\n    x-stackstead:\n      schedule: '*/5 * * * *'\n  long:\n    image: busybox:1\n    x-stackstead:\n      schedule: '"+strings.Repeat("x", 500)+"'\n"), nil)
	if c := svc(p, "cron"); c == nil || c.Settings.Schedule != "*/5 * * * *" {
		t.Fatalf("cron = %+v, want its schedule kept", c)
	}
	report := ""
	for _, l := range p.Report {
		report += l.Text + "\n"
	}
	if !strings.Contains(report, "odd: its x-stackstead block must be a list of settings") || strings.Contains(report, "empty:") {
		t.Errorf("report:\n%s", report)
	}
	if strings.Contains(report, strings.Repeat("x", 81)) || !strings.Contains(report, strings.Repeat("x", 80)+"…") {
		t.Errorf("the long value is not cut:\n%s", report)
	}
}

// #2473: a part can say it updates the app, and what it reads its deploy
// token from; no file says the token's key.
func TestPlan_SelfUpdate(t *testing.T) {
	p := plan(t, []byte(`services:
  updater:
    image: teme/web:1.0
    x-stackstead:
      self-update: TEME_STACKSTEAD_TOKEN
  web:
    image: teme/web:1.0
    x-stackstead:
      self-update: true
`), nil)
	u := svc(p, "updater").Settings.SelfUpdate
	if u == nil || u.Variable != "TEME_STACKSTEAD_TOKEN" || u.Key != "" {
		t.Fatalf("updater = %+v", u)
	}
	if svc(p, "web").Settings.SelfUpdate != nil {
		t.Fatal("web updates the app from a value that is not a name")
	}
}
