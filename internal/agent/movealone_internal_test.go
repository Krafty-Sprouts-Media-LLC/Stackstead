// The helper's own way out of a move's quiet time (#546): its alert by
// Telegram and in the login message when Stackstead is gone after the
// disarm, and "move end", refused after a commit.
package agent

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// The token's shape, built at run time so no secret-like text is written.
var testBotToken = "123456:" + strings.Repeat("Ab", 15)

type telegramSink struct {
	mu   sync.Mutex
	sent []string // path + text
}

func newTelegramSink(t *testing.T) (*telegramSink, string) {
	s := &telegramSink{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			ChatID string `json:"chat_id"`
			Text   string `json:"text"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		s.mu.Lock()
		s.sent = append(s.sent, r.URL.Path+" "+body.ChatID+" "+body.Text)
		s.mu.Unlock()
		_, _ = io.WriteString(w, `{"ok":true}`)
	}))
	t.Cleanup(srv.Close)
	return s, srv.URL
}

func (s *telegramSink) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.sent)
}

// waitFor waits, a little, for n alerts: they are sent outside the lease's
// lock, after the tick returns (#1408 item 3). It answers the count.
func (s *telegramSink) waitFor(n int) int {
	for end := time.Now().Add(3 * time.Second); s.count() < n && time.Now().Before(end); {
		time.Sleep(10 * time.Millisecond)
	}
	return s.count()
}

// settled is the count once a send in flight would have landed: for
// checks that no more alerts came.
func (s *telegramSink) settled() int {
	time.Sleep(200 * time.Millisecond)
	return s.count()
}

// at is alert i, read under the lock.
func (s *telegramSink) at(i int) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sent[i]
}

func TestHelperAlertsWhenStacksteadIsGoneAfterTheDisarm(t *testing.T) {
	sink, url := newTelegramSink(t)
	w := newLeaseWorld(t)
	w.tgURL, w.tg = url, []proto.MoveTelegram{{Token: testBotToken, ChatID: "-1001234"}}
	w.restart()
	w.arm()
	motd := w.r.MotdPath

	// Before the disarm the lease ends by itself: no alert.
	w.tick(10 * time.Second)
	if res := w.job(proto.MoveQuietDisarm, proto.MoveQuietJob{}); !res.MoveQuiet.Disarmed {
		t.Fatalf("disarm: %+v", res.MoveQuiet)
	}
	for range 59 {
		w.tick(10 * time.Second) // 9 minutes 50 seconds
	}
	if sink.count() != 0 {
		t.Fatal("alerted before 10 minutes")
	}
	w.tick(10 * time.Second)
	if n := sink.waitFor(1); n != 1 {
		t.Fatalf("after 10 minutes, %d alerts", n)
	}
	want := "Shop is read-only on A: a move to B is waiting for Stackstead, which A cannot reach. Run `stackstead-agent move end` on A as root to end it. If visitors already reached Shop on B, what they write on A is lost."
	if got := sink.at(0); got != "/bot"+testBotToken+"/sendMessage -1001234 "+want {
		t.Fatalf("sent %q", got)
	}
	if b, err := os.ReadFile(motd); err != nil || !strings.Contains(string(b), want) {
		t.Fatalf("login message %q %v", b, err)
	}
	// Once an hour, not every tick.
	for range 359 {
		w.tick(10 * time.Second)
	}
	if n := sink.settled(); n != 1 {
		t.Fatalf("within the hour, %d alerts", n)
	}
	w.tick(10 * time.Second)
	if n := sink.waitFor(2); n != 2 {
		t.Fatalf("after the hour, %d alerts", n)
	}
	// Stackstead is back: the login message goes.
	w.job(proto.MoveQuietRenew, proto.MoveQuietJob{})
	w.tick(10 * time.Second)
	if _, err := os.Stat(motd); !os.IsNotExist(err) {
		t.Fatal("the login message stayed after Stackstead was back")
	}
	// A commit: the waiting alert is never sent again. Two hours with no
	// tick let the Redis pause run out, which is told once (#1467 item 12).
	w.job(proto.MoveQuietCommit, proto.MoveQuietJob{})
	w.tick(2 * time.Hour)
	if n := sink.settled(); n != 3 || !strings.Contains(sink.at(2), "was briefly writable again") {
		t.Fatalf("after the commit, %d alerts", n)
	}
}

func TestArmRefusesABadTelegramChannel(t *testing.T) {
	w := newLeaseWorld(t)
	res := w.job(proto.MoveQuietArm, proto.MoveQuietJob{ForMs: 60000, Telegram: []proto.MoveTelegram{{Token: "x/../y", ChatID: "1"}}})
	if res.OK || !strings.Contains(res.Message, "Telegram") {
		t.Fatalf("arm with a bad token: %+v", res)
	}
}

func TestMoveEndByHand(t *testing.T) {
	w := newLeaseWorld(t)
	w.arm()
	w.tick(10 * time.Second)
	w.job(proto.MoveQuietDisarm, proto.MoveQuietJob{})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go w.r.ServeMoveEnd(ctx)
	sock := filepath.Join(w.dir, MoveSocket)
	for i := 0; i < 100; i++ {
		if _, err := os.Stat(sock); err == nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	end := func(typed string) (int, string) {
		var out strings.Builder
		code := MoveEnd(context.Background(), w.dir, strings.NewReader(typed+"\n"), &out, w.now.Add(15*time.Minute))
		return code, out.String()
	}

	code, out := end("shop")
	if code == 0 || !strings.Contains(out, "That is not the app's name. Nothing was changed.") || !w.d.paused {
		t.Fatalf("a wrong name: %d %q", code, out)
	}
	for _, want := range []string{"Shop is moving from A to B.", "The move has waited for Stackstead since 12:00 UTC (15m0s ago).",
		"Shop becomes writable on A again. If visitors already reached Shop on B, what they write on A is lost."} {
		if !strings.Contains(out, want) {
			t.Errorf("move end did not say %q:\n%s", want, out)
		}
	}
	code, out = end("Shop")
	if code != 0 || !strings.Contains(out, "Shop is writable on A again.") {
		t.Fatalf("move end: %d %q", code, out)
	}
	if w.d.paused || !w.d.running("files") || w.leaseOnDisk() {
		t.Fatal("move end did not give everything back")
	}
	// The control server, when back, reads "ended on A by hand", also
	// after a helper restart, and a late commit is refused.
	w.restart()
	s := w.r.LeaseState()
	if s == nil || !s.Ended || s.ByHand == nil || !s.ByHand.Equal(w.now) || !strings.Contains(s.Why, "Ended on A by hand at 12:00 UTC.") {
		t.Fatalf("after a restart the lease is %+v", s)
	}
	if res := w.job(proto.MoveQuietCommit, proto.MoveQuietJob{}); res.OK || !strings.Contains(res.Message, "by hand") ||
		res.MoveQuiet == nil || res.MoveQuiet.NotQuiet == "" || res.MoveQuiet.EndedByHand == nil || !res.MoveQuiet.EndedByHand.Equal(w.now) {
		t.Fatalf("a commit after move end: %+v", res)
	}
	// A renewal says so too: after the switch the owner then chooses a copy.
	if res := w.job(proto.MoveQuietRenew, proto.MoveQuietJob{}); !res.OK || res.MoveQuiet.Quiet || res.MoveQuiet.EndedByHand == nil {
		t.Fatalf("a renewal after move end: %+v", res)
	}
	code, out = end("Shop")
	if code == 0 || !strings.Contains(out, "No move's quiet time is held on this server.") {
		t.Fatalf("move end with no lease: %d %q", code, out)
	}
}

func TestMoveEndRefusedAfterACommit(t *testing.T) {
	w := newLeaseWorld(t)
	w.arm()
	w.job(proto.MoveQuietDisarm, proto.MoveQuietJob{})
	w.job(proto.MoveQuietCommit, proto.MoveQuietJob{})
	var out strings.Builder
	if code := MoveEnd(context.Background(), w.dir, strings.NewReader("Shop\n"), &out, w.now); code == 0 ||
		!strings.Contains(out.String(), "Shop has moved to B. A's parts are removed when Stackstead is back.") {
		t.Fatalf("move end after a commit: %d %q", code, out.String())
	}
	// And the helper refuses it too, whoever asks.
	if a := w.r.EndByHand(context.Background(), "m1"); a.OK || !strings.Contains(a.Message, "Shop has moved to B") {
		t.Fatalf("EndByHand after a commit: %+v", a)
	}
	if !w.d.paused || w.d.running("files") {
		t.Fatal("writes came back after a commit")
	}
	// Nobody answers on the socket: move end says so and changes nothing.
	w2 := newLeaseWorld(t)
	w2.arm()
	out.Reset()
	if code := MoveEnd(context.Background(), w2.dir, strings.NewReader("Shop\n"), &out, w2.now); code == 0 ||
		!strings.Contains(out.String(), "The helper is not running, so nothing was changed.") ||
		!strings.Contains(out.String(), "journalctl -u stackstead-agent") || !w2.d.paused { // #1408.7: where to see why it is down
		t.Fatalf("move end with no helper: %d %q", code, out.String())
	}
}

// #1433 review 3: while the move waits for an owner to keep the copy on B
// in the dashboard, the helper's own alert says so and never names "move
// end": ending the quiet time by hand there would leave A's database
// read-only.
func TestHelperAlertWhileTheMoveWaitsForAChoice(t *testing.T) {
	sink, url := newTelegramSink(t)
	w := newLeaseWorld(t)
	w.tgURL, w.tg = url, []proto.MoveTelegram{{Token: testBotToken, ChatID: "-1001234"}}
	w.restart()
	w.arm()
	if res := w.job(proto.MoveQuietDisarm, proto.MoveQuietJob{}); !res.MoveQuiet.Disarmed {
		t.Fatalf("disarm: %+v", res.MoveQuiet)
	}
	if res := w.job(proto.MoveQuietChoose, proto.MoveQuietJob{}); !res.OK {
		t.Fatalf("choose: %+v", res)
	}
	for range 61 {
		w.tick(10 * time.Second)
	}
	if n := sink.waitFor(1); n != 1 {
		t.Fatalf("after 10 minutes, %d alerts", n)
	}
	want := "Shop is stopped on A and on B: the move waits for an owner to keep the copy on B in Stackstead's dashboard. The quiet time on A ends once it is kept. Nothing needs doing on this server."
	if got := sink.at(0); got != "/bot"+testBotToken+"/sendMessage -1001234 "+want || strings.Contains(got, "move end") {
		t.Fatalf("sent %q", got)
	}
	if b, err := os.ReadFile(w.r.MotdPath); err != nil || strings.Contains(string(b), "move end") || !strings.Contains(string(b), want) {
		t.Fatalf("login message %q %v", b, err)
	}
	// Kept across a helper restart, and still the lease (nothing undone).
	w.restart()
	if !w.leaseOnDisk() || w.r.lease == nil || w.r.lease.Choosing.IsZero() {
		t.Fatal("the choice was not kept on disk")
	}
	// No lease held: the step answers, with nothing to tell.
	w2 := newLeaseWorld(t)
	if res := w2.job(proto.MoveQuietChoose, proto.MoveQuietJob{}); !res.OK {
		t.Fatalf("choose with no lease: %+v", res)
	}
}

// #1467 item 12: Redis on A restarting after the commit, before A's parts
// go, is told once, by Telegram and the login message: those writes are
// not on B.
func TestLapseAfterTheCommitIsToldOnce(t *testing.T) {
	sink, url := newTelegramSink(t)
	w := newLeaseWorld(t)
	w.tgURL, w.tg = url, []proto.MoveTelegram{{Token: testBotToken, ChatID: "-1001234"}}
	w.restart()
	w.arm()
	if res := w.job(proto.MoveQuietDisarm, proto.MoveQuietJob{}); !res.MoveQuiet.Disarmed {
		t.Fatalf("disarm: %+v", res.MoveQuiet)
	}
	if res := w.job(proto.MoveQuietCommit, proto.MoveQuietJob{}); !res.OK || !res.MoveQuiet.Committed {
		t.Fatalf("commit: %+v %+v", res, res.MoveQuiet)
	}
	w.tick(10 * time.Second)
	if n := sink.settled(); n != 0 {
		t.Fatalf("a quiet commit sent %d messages", n)
	}
	w.d.runID = "run-2" // Redis restarted after the commit
	w.tick(10 * time.Second)
	if n := sink.waitFor(1); n != 1 {
		t.Fatalf("after the restart, %d messages", n)
	}
	if got := sink.at(0); !strings.Contains(got, "Shop moved to B. While its old copy on A was being removed, its Redis (the app's cache or queue) was briefly writable again") ||
		!strings.Contains(got, "not on B") {
		t.Fatalf("sent %q", got)
	}
	if b, err := os.ReadFile(w.r.MotdPath); err != nil || !strings.Contains(string(b), "was briefly writable again") {
		t.Fatalf("login message %q %v", b, err)
	}
	for range 30 {
		w.tick(10 * time.Second)
	}
	if n := sink.settled(); n != 1 {
		t.Fatalf("said %d times, want once", n)
	}
	// Kept across a helper restart: not said again.
	w.restart()
	w.tick(10 * time.Second)
	if n := sink.settled(); n != 1 {
		t.Fatalf("said again after a restart: %d", n)
	}
}
