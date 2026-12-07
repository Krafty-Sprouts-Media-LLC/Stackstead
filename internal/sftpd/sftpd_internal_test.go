package sftpd

import (
	"encoding/json"
	"strings"
	"testing"
)

// A change under a path near MaxPath, full of bytes JSON writes as six,
// still fits one line the helper reads (#815 review).
func TestFit_KeepsEveryEventOnOneLine(t *testing.T) {
	long := strings.Repeat("\x01", MaxPath)
	e := fit(Event{Kind: EventChange, Op: "rename", Path: "/" + long, To: "/" + long})
	b, err := json.Marshal(e)
	if err != nil || len(b) > eventMax || !strings.HasPrefix(e.Path, "/") || !strings.HasSuffix(e.To, "…") {
		t.Fatalf("%d bytes, %v", len(b), err)
	}
	short := Event{Kind: EventChange, Op: "write", Path: "/a.txt"}
	if fit(short) != short {
		t.Fatal("a short event was changed")
	}
}
