// The helper's own way out of a move's quiet time (#546, the design's
// "When the control server is gone after the disarm"). A disarmed lease
// never ends by itself, so when Stackstead has not been heard for 10
// minutes after the disarm the helper tells the owners itself: by Telegram
// when they have a channel, and always in its journal and in a login
// message. Whoever is on the server can then end the quiet time with
// "stackstead-agent move end", which the helper refuses once it has
// acknowledged a commit.
package agent

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// DefaultMotdPath is where the helper's words about a waiting move go.
const DefaultMotdPath = "/etc/motd.d/stackstead-move"

// MoveSocket is the helper's local socket for "move end", in its state
// folder.
const MoveSocket = "move.sock"

var (
	telegramTokenRe = regexp.MustCompile(`^[0-9]{1,20}:[A-Za-z0-9_-]{20,80}$`)
	telegramChatRe  = regexp.MustCompile(`^(-?[0-9]{1,20}|@[A-Za-z0-9_]{5,32})$`)
)

// aloneWords is what the helper says by itself while it waits.
func aloneWords(l *moveLease) string {
	app, from, to := cmpOr(l.App, "The app"), cmpOr(l.From, "this server"), cmpOr(l.To, "the other server")
	if !l.Choosing.IsZero() {
		// The move waits for an owner in the dashboard: nothing is asked
		// of this server, and ending the quiet time here by hand would
		// leave its database read-only (#1433 review 3).
		return app + " is stopped on " + from + " and on " + to + ": the move waits for an owner to keep the copy on " + to +
			" in Stackstead's dashboard. The quiet time on " + from + " ends once it is kept. Nothing needs doing on this server."
	}
	return app + " is read-only on " + from + ": a move to " + to + " is waiting for Stackstead, which " + from +
		" cannot reach. Run `stackstead-agent move end` on " + from + " as root to end it. If visitors already reached " +
		app + " on " + to + ", what they write on " + from + " is lost."
}

// alone tells the owners, once Stackstead has not been heard for
// MoveAloneAfter after the disarm, and again every MoveAloneEvery; and
// takes the login message away once it is heard again. Called with
// leaseMu held, for a disarmed lease that has not committed.
func (r *Reconciler) alone(ctx context.Context, l *moveLease) {
	now := r.Now()
	heard := l.Renewed
	if l.Disarmed.After(heard) {
		heard = l.Disarmed
	}
	if now.Sub(heard) < proto.MoveAloneAfter {
		if !l.Alone.IsZero() {
			l.Alone = time.Time{}
			r.clearMotd()
		}
		return
	}
	if !l.Alone.IsZero() && now.Sub(l.Alone) < proto.MoveAloneEvery {
		return
	}
	l.Alone = now
	words := aloneWords(l)
	r.Logf("%s", words)
	r.writeMotd(words)
	// Sent outside leaseMu (#1408 item 3): each send may wait up to 20
	// seconds, and the lease's steps must not wait on a chat service.
	chats := slices.Clone(l.Telegram)
	go func() {
		for _, tg := range chats {
			if err := r.sendTelegram(ctx, tg, words); err != nil {
				r.Logf("could not tell a Telegram chat about the waiting move: %v", err)
			}
		}
	}()
}

// writeMotd puts words in the login message, for whoever logs in.
func (r *Reconciler) writeMotd(words string) {
	path := cmpOr(r.MotdPath, DefaultMotdPath)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err == nil {
		if err := os.WriteFile(path, []byte("\n"+words+"\n\n"), 0o644); err != nil {
			r.Logf("could not write the login message: %v", err)
		}
	}
}

// clearMotd takes the login message away.
func (r *Reconciler) clearMotd() {
	if err := os.Remove(cmpOr(r.MotdPath, DefaultMotdPath)); err != nil && !errors.Is(err, os.ErrNotExist) {
		r.Logf("could not remove the login message: %v", err)
	}
}

// sendTelegram posts text to one chat. Errors never carry the token, which
// is part of the address.
func (r *Reconciler) sendTelegram(ctx context.Context, tg proto.MoveTelegram, text string) error {
	body, _ := json.Marshal(map[string]any{"chat_id": tg.ChatID, "text": text, "disable_web_page_preview": true})
	cctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(cctx, "POST", strings.TrimRight(cmpOr(r.TelegramURL, "https://api.telegram.org"), "/")+"/bot"+tg.Token+"/sendMessage", bytes.NewReader(body))
	if err != nil {
		return errors.New("the bot token is not valid")
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return errors.New("could not reach Telegram: " + strings.ReplaceAll(err.Error(), tg.Token, "…"))
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode/100 != 2 {
		return fmt.Errorf("the Telegram API answered %s", res.Status)
	}
	return nil
}

// endRequest and endAnswer travel over the local socket.
type endRequest struct {
	MoveID string `json:"moveId"`
}

type endAnswer struct {
	OK      bool   `json:"ok"`
	Message string `json:"message"`
}

// EndByHand ends the quiet time of the move held here, for "move end":
// every undo step runs, and "ended on A by hand" is kept with its time.
// Refused once a commit was acknowledged.
func (r *Reconciler) EndByHand(ctx context.Context, moveID string) endAnswer {
	defer r.healIfUndone(ctx) // after the unlock below: defers run last first
	r.leaseMu.Lock()
	defer r.leaseMu.Unlock()
	l := r.lease
	switch {
	case l == nil && moveID == "" && r.damagedWhy() != "":
		return r.endDamaged()
	case l == nil || l.MoveID != moveID:
		return endAnswer{Message: "This server holds no quiet time for that move any more."}
	case l.committed():
		return endAnswer{Message: committedWords(l)}
	}
	if l.ByHand.IsZero() {
		l.ByHand = r.Now()
	}
	if l.Ending == "" {
		l.Ending = "Ended on " + cmpOr(l.From, "this server") + " by hand at " + l.ByHand.UTC().Format("15:04 UTC") + "."
	}
	if err := r.saveLease(); err != nil {
		return endAnswer{Message: err.Error()}
	}
	ex, _ := r.Driver.(ContainerExec)
	if err := r.undoLease(ctx, ex); err != nil {
		return endAnswer{Message: "Not every write is given back yet; the helper goes on trying by itself: " + err.Error()}
	}
	return endAnswer{OK: true, Message: cmpOr(l.App, "The app") + " is writable on " + cmpOr(l.From, "this server") + " again."}
}

func committedWords(l *moveLease) string {
	return cmpOr(l.App, "The app") + " has moved to " + cmpOr(l.To, "another server") + ". " +
		cmpOr(l.From, "This server") + "'s parts are removed when Stackstead is back."
}

// ServeMoveEnd answers "move end" on a socket in the state folder,
// readable by root only, until ctx ends.
func (r *Reconciler) ServeMoveEnd(ctx context.Context) {
	path := filepath.Join(r.StateDir, MoveSocket)
	_ = os.Remove(path)
	ln, err := net.Listen("unix", path)
	if err != nil {
		r.Logf("could not open the local socket for 'move end': %v", err)
		return
	}
	_ = os.Chmod(path, 0o600)
	go func() { <-ctx.Done(); _ = ln.Close() }()
	for {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		go func() {
			defer func() { _ = c.Close() }()
			var req endRequest
			if err := json.NewDecoder(io.LimitReader(c, 4096)).Decode(&req); err != nil {
				return
			}
			_ = json.NewEncoder(c).Encode(r.EndByHand(ctx, req.MoveID))
		}()
	}
}

// MoveEnd is "stackstead-agent move end": it shows the move held here,
// asks for the app's name typed, and asks the running helper to end its
// quiet time. It answers the exit code.
func MoveEnd(ctx context.Context, stateDir string, in io.Reader, out io.Writer, now time.Time) int {
	var l moveLease
	if err := loadJSON(filepath.Join(stateDir, leaseFile), &l); err != nil {
		if errors.Is(err, errDamaged) {
			// The running helper found it damaged as it started, or could
			// not move it aside (a read-only disk): the same way out.
			return moveEndDamaged(ctx, stateDir, in, out)
		}
		_, _ = fmt.Fprintln(out, "Could not read the move held on this server:", err)
		return 1
	}
	if l.MoveID == "" {
		for _, f := range []string{damagedLeaseFile, damagedEndedFile} {
			if _, err := os.Stat(filepath.Join(stateDir, f)); err == nil {
				return moveEndDamaged(ctx, stateDir, in, out)
			}
		}
		_, _ = fmt.Fprintln(out, "No move's quiet time is held on this server. Nothing to end.")
		return 1
	}
	app, from, to := cmpOr(l.App, "The app"), cmpOr(l.From, "this server"), cmpOr(l.To, "the other server")
	if l.committed() {
		_, _ = fmt.Fprintln(out, committedWords(&l))
		return 1
	}
	_, _ = fmt.Fprintf(out, "%s is moving from %s to %s. It has been read-only here since %s.\n", app, from, to, l.Armed.UTC().Format("2006-01-02 15:04 UTC"))
	if l.disarmed() {
		_, _ = fmt.Fprintf(out, "The move has waited for Stackstead since %s (%s ago).\n", l.Disarmed.UTC().Format("15:04 UTC"), now.Sub(l.Disarmed).Round(time.Minute))
	}
	_, _ = fmt.Fprintf(out, "\n%s becomes writable on %s again. If visitors already reached %s on %s, what they write on %s is lost.\n\n", app, from, app, to, from)
	_, _ = fmt.Fprintf(out, "Type the app's name (%s) to end the quiet time: ", cmpOr(l.App, "its name"))
	line, _ := bufio.NewReader(in).ReadString('\n')
	if l.App == "" || strings.TrimSpace(line) != l.App {
		_, _ = fmt.Fprintln(out, "\nThat is not the app's name. Nothing was changed.")
		return 1
	}
	return askHelperEnd(ctx, stateDir, l.MoveID, out)
}

// askHelperEnd asks the running helper to end move id's quiet time (""
// for a damaged record) and prints its answer; it answers the exit code.
func askHelperEnd(ctx context.Context, stateDir, moveID string, out io.Writer) int {
	var d net.Dialer
	c, err := d.DialContext(ctx, "unix", filepath.Join(stateDir, MoveSocket))
	if err != nil {
		_, _ = fmt.Fprintln(out, "\nThe helper is not running, so nothing was changed. Start it with: systemctl start stackstead-agent, then run this again. If it will not stay up, see why with: journalctl -u stackstead-agent -n 50")
		return 1
	}
	defer func() { _ = c.Close() }()
	_ = c.SetDeadline(time.Now().Add(10 * time.Minute))
	if err := json.NewEncoder(c).Encode(endRequest{MoveID: moveID}); err != nil {
		_, _ = fmt.Fprintln(out, "\nCould not ask the helper:", err)
		return 1
	}
	var a endAnswer
	if err := json.NewDecoder(c).Decode(&a); err != nil {
		_, _ = fmt.Fprintln(out, "\nThe helper did not answer:", err)
		return 1
	}
	_, _ = fmt.Fprintln(out, "\n"+a.Message)
	if !a.OK {
		return 1
	}
	return 0
}

// moveEndDamaged is "move end" when the move record here was damaged: it
// says what the helper cannot give back, and asks for "end" typed.
func moveEndDamaged(ctx context.Context, stateDir string, in io.Reader, out io.Writer) int {
	_, _ = fmt.Fprintln(out, "The record of a move on this server could not be read, so the helper kept the app's stopped parts stopped and gave nothing back.")
	_, _ = fmt.Fprintln(out, "Ending it starts those parts again and lets moves start here again. What else the move changed here")
	_, _ = fmt.Fprintln(out, "(database users' rights, the read-only default) was in that record, so the helper cannot give it back:")
	_, _ = fmt.Fprintln(out, "check that the app can write to its databases.")
	_, _ = fmt.Fprintf(out, "\nIf the app has already moved to the other server, do not end it here: remove the app's old parts from this server in Stackstead instead.\n\n")
	_, _ = fmt.Fprint(out, "Type end to clear the damaged record: ")
	line, _ := bufio.NewReader(in).ReadString('\n')
	if strings.TrimSpace(line) != "end" {
		_, _ = fmt.Fprintln(out, "\nNothing was changed.")
		return 1
	}
	return askHelperEnd(ctx, stateDir, "", out)
}

// lapsedAfterCommit tells, once, that Redis on this server took writes
// after the move committed (#1467 item 12): a restart or a pause that ran
// out before the parts here were removed. Those writes are not on the new
// server, and nothing else would say so. Under leaseMu, for a committed
// lease.
func (r *Reconciler) lapsedAfterCommit(ctx context.Context, l *moveLease) {
	if l.Lapse == "" || !l.LapseSaid.IsZero() {
		return
	}
	l.LapseSaid = r.Now()
	if err := r.saveLease(); err != nil {
		l.LapseSaid = time.Time{} // said again next tick, once it is kept
		return
	}
	words := lapseWords(l)
	r.Logf("%s (%s)", words, strings.TrimSuffix(l.Lapse, "."))
	r.writeMotd(words)
	chats := slices.Clone(l.Telegram)
	// Not cut short when the helper stops: the note is said once.
	bg := context.WithoutCancel(ctx)
	go func() {
		for _, tg := range chats {
			if err := r.sendTelegram(bg, tg, words); err != nil {
				r.Logf("could not tell a Telegram chat about writes after the move: %v", err)
			}
		}
	}()
}

// lapseWords is the note of a lapse after the commit, for an owner: what
// happened and what to look at. The raw reason goes to the log only.
func lapseWords(l *moveLease) string {
	app, to, from := cmpOr(l.App, "The app"), cmpOr(l.To, "the new server"), cmpOr(l.From, "the old server")
	return app + " moved to " + to + ". While its old copy on " + from + " was being removed, its Redis (the app's cache or queue) " +
		"was briefly writable again, so anything written to it in that time is not on " + to + ". A cache fills again by itself; " +
		"if this Redis holds queued jobs or sessions, check them on " + to + "."
}
