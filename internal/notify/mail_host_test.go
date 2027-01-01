package notify_test

import (
	"strings"
	"testing"
)

// A kept password goes only to the server it was entered for.
func TestMailHostChangedNeedsThePassword(t *testing.T) {
	w := newNWorld(t)
	w.saveMail(t)
	in := map[string]any{"host": "smtp.other.example", "port": "587", "tls": "starttls", "username": "emailapikey", "from": "alerts@example.com"}
	if _, err := w.exec(t, "notify.mail.save", in); err == nil || !strings.Contains(err.Error(), "Enter the password for smtp.other.example") {
		t.Fatalf("another host = %v", err)
	}
	in["secret"] = "its-own"
	if _, err := w.exec(t, "notify.mail.save", in); err != nil {
		t.Fatal(err)
	}
	// The same server keeps it.
	delete(in, "secret")
	in["port"] = "2525"
	if _, err := w.exec(t, "notify.mail.save", in); err != nil {
		t.Fatal(err)
	}
}
