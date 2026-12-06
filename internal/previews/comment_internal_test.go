package previews

import (
	"strings"
	"testing"
)

// Decision 0019, "What the pull request is told": a private repository's
// comment gives the reason and the dashboard link; a public one's says
// only fixed words, never the reason, the server or a dashboard address.
func TestCommentBody_PrivateAndPublic(t *testing.T) {
	failed := told{app: "Shop", private: true, state: StateFailed, reason: "The deploy failed: server s-1 is out of disk.",
		details: "https://stackstead.example/w/1/deployments/2", commented: true}
	b := failed.body()
	for _, want := range []string{"Stackstead preview of Shop: Failed", "server s-1 is out of disk", "https://stackstead.example/w/1/deployments/2"} {
		if !strings.Contains(b, want) {
			t.Fatalf("private comment lacks %q:\n%s", want, b)
		}
	}
	failed.private = false
	b = failed.body()
	if !strings.Contains(b, "**Stackstead preview: Failed**") || !strings.Contains(b, "An admin can see why in Stackstead.") {
		t.Fatalf("public comment:\n%s", b)
	}
	for _, never := range []string{"Shop", "s-1", "disk", "stackstead.example", "deployments"} {
		if strings.Contains(b, never) {
			t.Fatalf("public comment says %q:\n%s", never, b)
		}
	}
}

// The address is given only once the preview runs and its certificate is
// there; until then it says "Certificate pending" and gives none.
func TestCommentBody_AddressOnlyWithCertificate(t *testing.T) {
	run := told{app: "Shop", state: StateRunning, address: "https://web-pr-12.apps.example", password: true}
	b := run.body()
	if !strings.Contains(b, ": Certificate pending**") || strings.Contains(b, "web-pr-12") {
		t.Fatalf("without the certificate:\n%s", b)
	}
	run.certReady = true
	b = run.body()
	if !strings.Contains(b, ": Ready**") || !strings.Contains(b, "Address: https://web-pr-12.apps.example (it asks for the preview password") {
		t.Fatalf("ready:\n%s", b)
	}
	run.password = false
	if strings.Contains(run.body(), "password") {
		t.Fatalf("no password asked, yet the comment mentions one:\n%s", run.body())
	}
}

// Each state's words; a pull request never told about its preview is not
// told it closed, and one that was is told "Deleted" once its copy is gone.
func TestCommentBody_States(t *testing.T) {
	for _, c := range []struct {
		t    told
		word string
	}{
		{told{state: StateWaiting}, "Waiting"},
		{told{state: StateWaitingApproval}, "Waiting for approval"},
		{told{state: StateNotApproved}, "Not approved in 7 days"},
		{told{state: StateDeclined}, "Declined"},
		{told{state: StateNever}, "Not made"},
		{told{state: StateReady}, "Building"},
		{told{state: StateMaking}, "Building"},
		{told{state: StateBuilding}, "Building"},
		{told{state: StateFailed}, "Failed"},
		{told{state: StateClosed, hasCopy: true, commented: true}, "Closed"},
		{told{state: StateClosed, commented: true}, "Deleted"},
		{told{state: StateClosed}, ""},
		{told{state: StateOff}, ""},
		{told{state: StateNew}, ""},
	} {
		c.t.app, c.t.private = "Shop", true
		b := c.t.body()
		if c.word == "" {
			if b != "" {
				t.Errorf("%s: told %q", c.t.state, b)
			}
			continue
		}
		if !strings.Contains(b, "Stackstead preview of Shop: "+c.word+"**") {
			t.Errorf("%s: %q", c.t.state, b)
		}
	}
	if b := (told{app: "Shop", state: StateNever}).body(); !strings.Contains(b, "**Stackstead preview: Not made**") || !strings.Contains(b, "Previews are not made for pull requests from outside here.") {
		t.Fatalf("never: %q", b)
	}
}

// Text from GitHub or a person (an app name, a reason quoting a pull
// request) makes no mention, link or markup in the comment.
func TestCommentBody_TextIsInert(t *testing.T) {
	b := told{app: "Shop **x** @team", private: true, state: StateFailed, reason: "Bad [click](https://evil.example) <img src=x> @everyone #1\nline"}.body()
	for _, never := range []string{"[click](", "<img", "@everyone", "@team", "**x**", "\nline"} {
		if strings.Contains(b, never) {
			t.Fatalf("comment carries %q:\n%s", never, b)
		}
	}
}
