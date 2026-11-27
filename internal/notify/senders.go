// Package notify tells people what they need to know, by email (SMTP) and
// Telegram, in the style guide's four fields: what happened, does it matter,
// what to do, and a technical line. In Phase 4 only backups use it
// (docs/superpowers/specs/2026-11-17-phase-4-backups-design.md, section 10);
// alert rules and more channels come with Phase 5. A channel is used only
// after a test message has arrived, its secret (a mail password or bot
// token) is sealed and never returned, and messages go through an outbox
// that retries.
package notify

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"net/url"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Message is one notice.
type Message struct {
	Subject string `json:"subject"`
	What    string `json:"what"`
	// CauseLine is why it happened, as one line ("Cause: ..." or
	// "Likely cause: ..."); empty when there is no clear cause.
	CauseLine string `json:"causeLine,omitempty"`
	Matters   string `json:"matters"`
	Todo      string `json:"todo"`
	Detail    string `json:"detail,omitempty"`
	Link      string `json:"link,omitempty"`
}

// Text is the message as plain text.
func (m Message) Text() string {
	var b strings.Builder
	b.WriteString(m.What)
	if m.CauseLine != "" {
		b.WriteString("\n\n" + m.CauseLine)
	}
	if m.Matters != "" {
		b.WriteString("\n\nDoes it matter? " + m.Matters)
	}
	if m.Todo != "" {
		b.WriteString("\n\nWhat to do: " + m.Todo)
	}
	if m.Detail != "" {
		b.WriteString("\n\nDetail: " + m.Detail)
	}
	if m.Link != "" {
		b.WriteString("\n\n" + m.Link)
	}
	return b.String()
}

// SetupError is a failure that says the channel itself is wrong (a token or
// login refused, a chat that does not exist): trying again will not help,
// so three in a row pause the channel. Any other error is passing (no
// answer, a timeout, a busy server) and is retried.
type SetupError struct {
	// Reason says what is wrong, in plain words.
	Reason string
	// Said is what the other end answered, if anything.
	Said string
}

// Error is the reason, with what the other end said.
func (e *SetupError) Error() string {
	if e.Said == "" {
		return e.Reason
	}
	return e.Reason + " (" + e.Said + ")"
}

// setupErr is a SetupError.
func setupErr(reason, said string) error { return &SetupError{Reason: reason, Said: said} }

// smtpCode is the reply code of an SMTP error, or 0.
func smtpCode(err error) int {
	var te *textproto.Error
	if errors.As(err, &te) {
		return te.Code
	}
	return 0
}

// Sender delivers a message through one kind of channel.
type Sender interface {
	Send(ctx context.Context, c Channel, secret string, m Message) error
}

// DefaultSenders are the real email and Telegram senders.
func DefaultSenders() map[string]Sender {
	return map[string]Sender{
		KindEmail:    SMTP{},
		KindTelegram: Telegram{BaseURL: "https://api.telegram.org", Client: &http.Client{Timeout: 20 * time.Second}},
	}
}

// SMTP sends email through a mail server. TLS (optional) is the base TLS
// configuration, for tests that trust their own server.
type SMTP struct {
	TLS *tls.Config
}

// Send sends m to the channel's recipients.
func (s SMTP) Send(ctx context.Context, c Channel, secret string, m Message) error {
	host, mode, user := c.Config["host"], c.Config["tls"], c.Config["username"]
	if mode == "none" && user != "" {
		return setupErr("the mail server's connection is not encrypted, so the password is not sent to it: choose STARTTLS or TLS", "")
	}
	from, err := mail.ParseAddress(c.Config["from"])
	if err != nil {
		return setupErr("the sender address is not valid", err.Error())
	}
	to, err := mail.ParseAddressList(c.Config["to"])
	if err != nil || len(to) == 0 {
		return errors.New("the recipients are not valid email addresses")
	}
	cfg := &tls.Config{}
	if s.TLS != nil {
		cfg = s.TLS.Clone()
	}
	cfg.ServerName, cfg.MinVersion = host, tls.VersionTLS12
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	var d net.Dialer
	if c.WorkspaceID != nil {
		// A workspace's channel must not reach the control server's own
		// network (its database, a cloud's metadata address). Checked on the
		// address actually dialled, so a name that resolves differently later
		// can't get round it. The installation's channel may use a local relay.
		d.Control = func(_, address string, _ syscall.RawConn) error {
			h, _, _ := net.SplitHostPort(address)
			if ip := net.ParseIP(h); ip == nil || !publicIP(ip) {
				return errInternalAddress
			}
			return nil
		}
	}
	conn, err := d.DialContext(ctx, "tcp", net.JoinHostPort(host, c.Config["port"]))
	if errors.Is(err, errInternalAddress) {
		return setupErr(errInternalAddress.Error(), "")
	}
	if err != nil {
		return fmt.Errorf("could not reach the mail server: %w", err)
	}
	if dl, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(dl)
	}
	if mode == "tls" {
		tc := tls.Client(conn, cfg)
		if err := tc.HandshakeContext(ctx); err != nil {
			_ = conn.Close()
			return fmt.Errorf("the mail server's TLS did not work: %w", err)
		}
		conn = tc
	}
	cl, err := smtp.NewClient(conn, host)
	if err != nil {
		_ = conn.Close()
		return fmt.Errorf("the mail server did not answer as one: %w", err)
	}
	defer func() { _ = cl.Close() }()
	if mode == "starttls" {
		if ok, _ := cl.Extension("STARTTLS"); !ok {
			return errors.New("the mail server does not offer STARTTLS: choose TLS, or another port")
		}
		if err := cl.StartTLS(cfg); err != nil {
			return fmt.Errorf("STARTTLS did not work: %w", err)
		}
	}
	if user != "" {
		if err := cl.Auth(smtp.PlainAuth("", user, secret, host)); err != nil {
			if c := smtpCode(err); c == 535 || c == 534 || c == 530 {
				return setupErr("the mail server refused the login: check the username and password", err.Error())
			}
			return fmt.Errorf("the mail server refused the login: %w", err)
		}
	}
	if err := cl.Mail(from.Address); err != nil {
		if c := smtpCode(err); c == 550 || c == 553 || c == 555 {
			return setupErr("the mail server refused the from address "+from.Address+": use one it lets you send from", err.Error())
		}
		return fmt.Errorf("the mail server refused the sender: %w", err)
	}
	// An address the server refuses for good (5xx) is left out and named;
	// the others still get the message (#566). A temporary refusal (4xx)
	// fails the send, to be tried again.
	var names, refused []string
	for _, a := range to {
		if err := cl.Rcpt(a.Address); err != nil {
			if c := smtpCode(err); c >= 500 && c < 600 {
				refused = append(refused, a.Address)
				continue
			}
			if c := smtpCode(err); c == 421 || c == 450 || c == 451 {
				return &RateLimitError{After: time.Minute, Said: err.Error()}
			}
			return fmt.Errorf("the mail server refused %s: %w", a.Address, err)
		}
		names = append(names, a.String())
	}
	if len(names) == 0 {
		return &PartialError{Refused: refused}
	}
	w, err := cl.Data()
	if err != nil {
		return err
	}
	var b bytes.Buffer
	// A Message-ID of our own and the body's encoding said: some providers
	// (Gmail) bounce mail without them, after the send (#571).
	fmt.Fprintf(&b, "From: %s\r\nTo: %s\r\nSubject: %s\r\nDate: %s\r\nMessage-ID: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: 8bit\r\n\r\n",
		from.String(), strings.Join(names, ", "), mime.QEncoding.Encode("utf-8", m.Subject), time.Now().Format(time.RFC1123Z), messageID(from.Address))
	b.WriteString(strings.ReplaceAll(m.Text(), "\n", "\r\n"))
	b.WriteString("\r\n")
	if _, err := w.Write(b.Bytes()); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("the mail server did not take the message: %w", err)
	}
	_ = cl.Quit()
	if len(refused) > 0 {
		return &PartialError{Refused: refused, Sent: true}
	}
	return nil
}

// messageID is a new Message-ID at the sender's domain.
func messageID(from string) string {
	_, domain, ok := strings.Cut(from, "@")
	if !ok || domain == "" {
		domain = "stackstead.local"
	}
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return "<" + hex.EncodeToString(b) + "." + strconv.FormatInt(time.Now().UnixNano(), 36) + "@" + domain + ">"
}

// PartialError is a message the mail server took for some addresses and
// refused for good for the others (Sent), or refused for every address.
// Either way it is not sent again; the refused addresses are said (#566).
type PartialError struct {
	Refused []string
	Sent    bool
}

func (e *PartialError) Error() string {
	return "the mail server refused " + strings.Join(e.Refused, ", ") + " for good; check those addresses"
}

// RateLimitError is a provider asking to wait (Telegram's 429, a mail
// server's 421): nothing more goes to that channel in this round (#568).
type RateLimitError struct {
	After time.Duration
	Said  string
}

func (e *RateLimitError) Error() string {
	return "asked to wait " + e.After.String() + " before sending more: " + e.Said
}

// errInternalAddress is a workspace channel aimed at a private address.
var errInternalAddress = errors.New("that mail server's address is not allowed: it is on a private or local network. Use your provider's public address")

// PublicIP reports whether ip is on the public internet (uptime checks use
// it too).
func PublicIP(ip net.IP) bool { return publicIP(ip) }

// publicIP reports whether ip is on the public internet.
func publicIP(ip net.IP) bool {
	return !ip.IsLoopback() && !ip.IsPrivate() && !ip.IsLinkLocalUnicast() && !ip.IsLinkLocalMulticast() &&
		!ip.IsUnspecified() && !ip.IsMulticast() && !ip.IsInterfaceLocalMulticast() &&
		!ip.Equal(net.IPv4bcast) && !isSharedOrBenchmark(ip)
}

// isSharedOrBenchmark is carrier-grade NAT (100.64.0.0/10) and the
// benchmarking range (198.18.0.0/15), which are not public either.
func isSharedOrBenchmark(ip net.IP) bool {
	v4 := ip.To4()
	return v4 != nil && ((v4[0] == 100 && v4[1]&0xc0 == 64) || (v4[0] == 198 && (v4[1] == 18 || v4[1] == 19)))
}

// Telegram sends through a Telegram bot.
type Telegram struct {
	BaseURL string
	Client  *http.Client
}

// Send posts m to the channel's chat. Errors never carry the bot token,
// which is part of the address.
// telegramMax is Telegram's limit on a message's length, in characters,
// with room left for the link.
const telegramMax = 3900

// TelegramText is the message for Telegram, cut to its limit with the link
// kept at the end: a longer one is refused, never delivered (#567).
func TelegramText(m Message) string {
	text := m.Subject + "\n\n" + m.Text()
	if r := []rune(text); len(r) > telegramMax {
		cut := string(r[:telegramMax]) + "\n\n[cut short]"
		if m.Link != "" {
			cut += "\n" + m.Link
		}
		return cut
	}
	return text
}

func (t Telegram) Send(ctx context.Context, c Channel, token string, m Message) error {
	body, _ := json.Marshal(map[string]any{"chat_id": c.Config["chatId"], "text": TelegramText(m), "disable_web_page_preview": true})
	req, err := http.NewRequestWithContext(ctx, "POST", strings.TrimRight(t.BaseURL, "/")+"/bot"+token+"/sendMessage", bytes.NewReader(body))
	if err != nil {
		return errors.New("the bot token is not valid")
	}
	req.Header.Set("Content-Type", "application/json")
	client := t.Client
	if client == nil {
		client = http.DefaultClient
	}
	res, err := client.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return fmt.Errorf("could not reach Telegram: %v", err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode/100 != 2 {
		var e struct {
			Description string `json:"description"`
			Parameters  struct {
				RetryAfter int `json:"retry_after"`
			} `json:"parameters"`
		}
		raw, _ := io.ReadAll(io.LimitReader(res.Body, 4096))
		_ = json.Unmarshal(raw, &e)
		if res.StatusCode == http.StatusTooManyRequests {
			return &RateLimitError{After: time.Duration(max(e.Parameters.RetryAfter, 1)) * time.Second, Said: "Telegram said: " + e.Description}
		}
		if e.Description == "" {
			e.Description = res.Status
		}
		said := "Telegram said: " + e.Description
		switch {
		case res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusNotFound:
			return setupErr("Telegram refused the bot token: paste the token BotFather gave you again", said)
		case res.StatusCode == http.StatusForbidden:
			return setupErr("the bot may not send to this chat: it was removed from the chat or blocked. Add it to the chat again", said)
		case res.StatusCode == http.StatusBadRequest && strings.Contains(strings.ToLower(e.Description), "chat not found"):
			return setupErr("Telegram does not know this chat: check the chat ID, and that the bot is in the chat", said)
		}
		return errors.New(said)
	}
	return nil
}
