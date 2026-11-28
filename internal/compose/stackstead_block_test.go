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
