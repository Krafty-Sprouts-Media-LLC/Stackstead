package notify

import (
	"strings"
	"testing"
)

// Names people typed stay on one short line of the invitation: no line
// breaks or control characters, at most 60 letters for the workspace.
func TestInviteMessageNamesOneLine(t *testing.T) {
	m := inviteMessage(Invite{Inviter: "Mallory\r\nBcc: x@y.com", Workspace: "Acme\n\nClick https://evil.example now\x00" + strings.Repeat("x", 100), Role: "Viewer", Link: "https://s/invite/t"})
	for _, s := range []string{m.Subject, m.What} {
		if strings.ContainsAny(s, "\r\n\x00") {
			t.Fatalf("line break or control in %q", s)
		}
	}
	if !strings.Contains(m.What, "Mallory Bcc: x@y.com invited you to join Acme Click https://evil.example now") || !strings.Contains(m.Subject, "…") {
		t.Fatalf("message = %+v", m)
	}
	if got := inviteText("Acme "+strings.Repeat("é", 100), 60); len([]rune(got)) > 61 {
		t.Fatalf("not capped: %d", len([]rune(got)))
	}
}
