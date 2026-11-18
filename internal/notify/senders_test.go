// Tests for the senders: Telegram posts to the bot's chat, and email goes
// through STARTTLS with the login, to a small fake mail server.
package notify_test

import (
	"bufio"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"context"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/notify"
)

var msg = notify.Message{Subject: "Backup failing: shop-web", What: "shop-web's backup failed.",
	Matters: "Its newest restore point gets older.", Todo: "Open its backups.", Detail: "Access Denied.", Link: "https://control.example.com/w/1/backups"}

func TestTelegramSendsToChat(t *testing.T) {
	var path string
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		_ = json.NewDecoder(r.Body).Decode(&body)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()
	tg := notify.Telegram{BaseURL: srv.URL, Client: srv.Client()}
	c := notify.Channel{Kind: "telegram", Config: map[string]string{"chatId": "-100123"}}
	if err := tg.Send(context.Background(), c, "123:ABC", msg); err != nil {
		t.Fatal(err)
	}
	if path != "/bot123:ABC/sendMessage" || body["chat_id"] != "-100123" {
		t.Fatalf("path %q body %v", path, body)
	}
	text, _ := body["text"].(string)
	for _, want := range []string{msg.What, msg.Matters, msg.Todo, msg.Detail, msg.Link} {
		if !strings.Contains(text, want) {
			t.Fatalf("text %q lacks %q", text, want)
		}
	}
}

func TestTelegramSaysWhyItFailed(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(400)
		_, _ = w.Write([]byte(`{"ok":false,"description":"Bad Request: chat not found"}`))
	}))
	defer srv.Close()
	tg := notify.Telegram{BaseURL: srv.URL, Client: srv.Client()}
	err := tg.Send(context.Background(), notify.Channel{Config: map[string]string{"chatId": "1"}}, "123:ABC", msg)
	if err == nil || !strings.Contains(err.Error(), "chat not found") || strings.Contains(err.Error(), "123:ABC") {
		t.Fatalf("err = %v", err)
	}
}

// fakeSMTP is a mail server that speaks just enough SMTP, STARTTLS included.
type fakeSMTP struct {
	ln       net.Listener
	cfg      *tls.Config
	roots    *x509.CertPool
	mu       sync.Mutex
	auth     string
	from, to string
	data     string
	tls      bool
}

func newFakeSMTP(t *testing.T) *fakeSMTP {
	t.Helper()
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "127.0.0.1"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), IPAddresses: []net.IP{net.ParseIP("127.0.0.1")},
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, _ := x509.ParseCertificate(der)
	roots := x509.NewCertPool()
	roots.AddCert(cert)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeSMTP{ln: ln, roots: roots, cfg: &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}}}
	t.Cleanup(func() { _ = ln.Close() })
	go f.serve()
	return f
}

func (f *fakeSMTP) serve() {
	conn, err := f.ln.Accept()
	if err != nil {
		return
	}
	defer func() { _ = conn.Close() }()
	rw := bufio.NewReadWriter(bufio.NewReader(conn), bufio.NewWriter(conn))
	say := func(s string) { _, _ = rw.WriteString(s + "\r\n"); _ = rw.Flush() }
	say("220 fake ESMTP")
	for {
		line, err := rw.ReadString('\n')
		if err != nil {
			return
		}
		line = strings.TrimRight(line, "\r\n")
		cmd := strings.ToUpper(strings.SplitN(line, " ", 2)[0])
		switch cmd {
		case "EHLO", "HELO":
			if f.tls {
				say("250-fake\r\n250 AUTH PLAIN")
			} else {
				say("250-fake\r\n250 STARTTLS")
			}
		case "STARTTLS":
			say("220 go ahead")
			tc := tls.Server(conn, f.cfg)
			if tc.Handshake() != nil {
				return
			}
			f.mu.Lock()
			f.tls = true
			f.mu.Unlock()
			conn = tc
			rw = bufio.NewReadWriter(bufio.NewReader(tc), bufio.NewWriter(tc))
		case "AUTH":
			parts := strings.Fields(line)
			raw, _ := base64.StdEncoding.DecodeString(parts[len(parts)-1])
			f.mu.Lock()
			f.auth = string(raw)
			f.mu.Unlock()
			say("235 ok")
		case "MAIL":
			f.mu.Lock()
			f.from = line
			f.mu.Unlock()
			say("250 ok")
		case "RCPT":
			f.mu.Lock()
			f.to += line + "\n"
			f.mu.Unlock()
			say("250 ok")
		case "DATA":
			say("354 go")
			var b strings.Builder
			for {
				l, err := rw.ReadString('\n')
				if err != nil || l == ".\r\n" {
					break
				}
				b.WriteString(l)
			}
			f.mu.Lock()
			f.data = b.String()
			f.mu.Unlock()
			say("250 queued")
		case "QUIT":
			say("221 bye")
			return
		default:
			say("250 ok")
		}
	}
}

func TestSMTPSendsWithStartTLS(t *testing.T) {
	f := newFakeSMTP(t)
	host, port, _ := net.SplitHostPort(f.ln.Addr().String())
	s := notify.SMTP{TLS: &tls.Config{RootCAs: f.roots}}
	c := notify.Channel{Kind: "email", Config: map[string]string{"host": host, "port": port, "tls": "starttls",
		"username": "alerts@example.com", "from": "Stackstead <alerts@example.com>", "to": "owner@example.com, ops@example.com"}}
	if err := s.Send(context.Background(), c, "mail-password", msg); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.tls || !strings.Contains(f.auth, "alerts@example.com") || !strings.Contains(f.auth, "mail-password") {
		t.Fatalf("tls %v auth %q", f.tls, f.auth)
	}
	if !strings.Contains(f.from, "<alerts@example.com>") || strings.Count(f.to, "RCPT") != 2 {
		t.Fatalf("from %q to %q", f.from, f.to)
	}
	for _, want := range []string{"Subject: Backup failing: shop-web", msg.What, msg.Todo, msg.Link} {
		if !strings.Contains(f.data, want) {
			t.Fatalf("message lacks %q:\n%s", want, f.data)
		}
	}
}

func TestSMTPRefusesPasswordWithoutTLS(t *testing.T) {
	s := notify.SMTP{}
	c := notify.Channel{Kind: "email", Config: map[string]string{"host": "mail.example.com", "port": "25", "tls": "none",
		"username": "a@example.com", "from": "a@example.com", "to": "b@example.com"}}
	err := s.Send(context.Background(), c, "pw", msg)
	if err == nil || !strings.Contains(err.Error(), "encrypted") {
		t.Fatalf("err = %v", err)
	}
}

// A workspace's email channel can't reach the control server's own network:
// loopback, private, link-local and metadata addresses are refused when
// connecting. The installation's own channel may use a local relay.
func TestSMTPWorkspaceChannelRefusesInternalAddresses(t *testing.T) {
	f := newFakeSMTP(t)
	host, port, _ := net.SplitHostPort(f.ln.Addr().String())
	ws := uuid.New()
	s := notify.SMTP{TLS: &tls.Config{RootCAs: f.roots}}
	for _, h := range []string{host, "localhost", "10.0.0.5", "192.168.1.10", "169.254.169.254", "0.0.0.0", "[::1]"} {
		c := notify.Channel{WorkspaceID: &ws, Kind: "email", Config: map[string]string{"host": strings.Trim(h, "[]"), "port": port, "tls": "starttls",
			"from": "a@example.com", "to": "b@example.com"}}
		err := s.Send(context.Background(), c, "", msg)
		if err == nil || !strings.Contains(err.Error(), "not allowed") {
			t.Fatalf("%s: err = %v", h, err)
		}
	}
	// The installation's channel (no workspace) still reaches a local relay.
	c := notify.Channel{Kind: "email", Config: map[string]string{"host": host, "port": port, "tls": "starttls", "from": "a@example.com", "to": "b@example.com"}}
	if err := s.Send(context.Background(), c, "", msg); err != nil {
		t.Fatal(err)
	}
}
