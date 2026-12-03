// Tests for a program's own log (#880): whole lines kept without the
// logger's date, partial writes joined, and found again by Search.
package logkeep

import (
	"context"
	"log"
	"strings"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func ownSearch(t *testing.T, o *Own, text string) []proto.LogLine {
	t.Helper()
	if err := o.Store.Flush(); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	p, err := o.Search(context.Background(), proto.LogQuery{From: now.Add(-time.Hour), To: now.Add(time.Hour), Text: text})
	if err != nil {
		t.Fatal(err)
	}
	return p.Lines
}

func TestOwnKeepsALoggersLines(t *testing.T) {
	o := NewOwn(t.TempDir(), "control server")
	l := log.New(o, "", log.LstdFlags)
	l.Printf("Stackstead control server %s starting", "v1.6.1")
	l.Printf("Could not renew the certificate for %s: timeout\nsecond line", "a.example.com")
	got := ownSearch(t, o, "")
	var texts []string
	for _, x := range got {
		texts = append(texts, x.Text)
		if x.Container != "control server" {
			t.Fatalf("source = %q", x.Container)
		}
	}
	// Newest first; the logger's date is not part of the text.
	want := "second line|Could not renew the certificate for a.example.com: timeout|Stackstead control server v1.6.1 starting"
	if strings.Join(texts, "|") != want {
		t.Fatalf("lines = %q, want %q", texts, want)
	}
	if got := ownSearch(t, o, "renew"); len(got) != 1 || got[0].Level == "" {
		t.Fatalf("search = %+v", got)
	}
}

func TestOwnJoinsAWriteSplitInTwo(t *testing.T) {
	o := NewOwn(t.TempDir(), "helper")
	_, _ = o.Write([]byte("half of a "))
	if got := ownSearch(t, o, ""); len(got) != 0 {
		t.Fatalf("a line without its end was kept: %+v", got)
	}
	_, _ = o.Write([]byte("line\n"))
	if got := ownSearch(t, o, ""); len(got) != 1 || got[0].Text != "half of a line" {
		t.Fatalf("lines = %+v", got)
	}
}

func TestOwnAroundFindsTheLine(t *testing.T) {
	o := NewOwn(t.TempDir(), "helper")
	for _, s := range []string{"one\n", "two\n", "three\n"} {
		_, _ = o.Write([]byte(s))
	}
	hit := ownSearch(t, o, "two")
	if len(hit) != 1 {
		t.Fatalf("search = %+v", hit)
	}
	p, err := o.Around(context.Background(), hit[0].Cursor)
	if err != nil || len(p.Lines) != 3 {
		t.Fatalf("around = %+v, %v", p, err)
	}
}
