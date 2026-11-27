// #567: a long message is cut to Telegram's limit, keeping its link.
package notify_test

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/notify"
)

func TestTelegramTextCutKeepsTheLink(t *testing.T) {
	m := notify.Message{Subject: "Backup failed", What: strings.Repeat("x", 6000), Link: "https://stack.example.com/w/1/alerts"}
	got := notify.TelegramText(m)
	if n := utf8.RuneCountInString(got); n > 4096 {
		t.Fatalf("%d characters, over Telegram's 4096", n)
	}
	if !strings.HasSuffix(got, m.Link) || !strings.Contains(got, "[cut short]") {
		t.Fatalf("the cut message lost its link or its mark: ...%s", got[len(got)-80:])
	}
	short := notify.Message{Subject: "Site down", What: "shop.example.com answered 502."}
	if strings.Contains(notify.TelegramText(short), "[cut short]") {
		t.Fatal("a short message was cut")
	}
}
