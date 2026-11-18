// Tests for the helper's SSH login to a Dokploy server: it reads the host
// key's fingerprint without logging in, stops when the key changed since
// the owner confirmed it, surveys what the move copies, removes the move's
// line at the end, and never shows the private key.
package agent_test

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"encoding/pem"
	"io"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// sshWorld is an SSH server in the test process that lets in one client
// key and answers commands from a table.
type sshWorld struct {
	addr        string
	fingerprint string
	private     []byte // the client's key, as the brain sends it
	mu          sync.Mutex
	ran         []string
	stdin       []string
	answer      func(cmd string) (out string, code int)
	// answerIn, when set, answers with what the command read on stdin.
	answerIn func(cmd, stdin string) (out string, code int)
}

func newSSHWorld(t *testing.T, answer func(string) (string, int)) *sshWorld {
	t.Helper()
	_, hostPriv, _ := ed25519.GenerateKey(rand.Reader)
	hostSigner, _ := ssh.NewSignerFromKey(hostPriv)
	clientPub, clientPriv, _ := ed25519.GenerateKey(rand.Reader)
	block, _ := ssh.MarshalPrivateKey(clientPriv, "test")
	allowed, _ := ssh.NewPublicKey(clientPub)
	w := &sshWorld{fingerprint: ssh.FingerprintSHA256(hostSigner.PublicKey()), private: pem.EncodeToMemory(block), answer: answer}
	cfg := &ssh.ServerConfig{PublicKeyCallback: func(_ ssh.ConnMetadata, k ssh.PublicKey) (*ssh.Permissions, error) {
		if string(k.Marshal()) == string(allowed.Marshal()) {
			return nil, nil
		}
		return nil, ssh.ErrNoAuth
	}}
	cfg.AddHostKey(hostSigner)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	w.addr = ln.Addr().String()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go w.serve(c, cfg)
		}
	}()
	return w
}

func (w *sshWorld) serve(c net.Conn, cfg *ssh.ServerConfig) {
	_, chans, reqs, err := ssh.NewServerConn(c, cfg)
	if err != nil {
		return
	}
	go ssh.DiscardRequests(reqs)
	for nc := range chans {
		ch, in, err := nc.Accept()
		if err != nil {
			continue
		}
		go func() {
			defer func() { _ = ch.Close() }()
			for req := range in {
				if req.Type != "exec" {
					_ = req.Reply(false, nil)
					continue
				}
				n := binary.BigEndian.Uint32(req.Payload[:4])
				cmd := string(req.Payload[4 : 4+n])
				_ = req.Reply(true, nil)
				w.mu.Lock()
				w.ran = append(w.ran, cmd)
				w.mu.Unlock()
				var out string
				var code int
				if w.answerIn != nil {
					in, _ := io.ReadAll(ch)
					out, code = w.answerIn(cmd, string(in))
				} else {
					out, code = w.answer(cmd)
				}
				_, _ = ch.Write([]byte(out))
				_, _ = ch.SendRequest("exit-status", false, ssh.Marshal(struct{ C uint32 }{uint32(code)}))
				return
			}
		}()
	}
}

func (w *sshWorld) commands() []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]string(nil), w.ran...)
}

func runImport(kind proto.JobKind, ij proto.ImportJob) proto.JobResult {
	r := &agent.Reconciler{}
	return r.RunJob(context.Background(), proto.Job{ID: "j1", Kind: kind, Import: &ij, Timeout: 20 * time.Second})
}

const moveID = "0194f3a2-1111-7000-8000-000000000001"

func TestHostKeyFingerprint(t *testing.T) {
	w := newSSHWorld(t, func(string) (string, int) { return "", 0 })
	res := runImport(proto.JobImportHostKey, proto.ImportJob{Address: w.addr, MoveID: moveID})
	if !res.OK || res.Import == nil || res.Import.Fingerprint != w.fingerprint || !strings.HasPrefix(w.fingerprint, "SHA256:") {
		t.Fatalf("result = %+v, want %s", res, w.fingerprint)
	}
	if len(w.commands()) != 0 {
		t.Fatalf("ran commands while only reading the key: %v", w.commands())
	}
}

func TestChangedHostKeyStops(t *testing.T) {
	w := newSSHWorld(t, func(string) (string, int) { return "", 0 })
	res := runImport(proto.JobImportSurvey, proto.ImportJob{Address: w.addr, MoveID: moveID, PrivateKey: w.private, Fingerprint: "SHA256:somethingElse"})
	if res.OK || res.Message != "The Dokploy server's identity changed since you confirmed it. Nothing was copied." {
		t.Fatalf("result = %+v", res)
	}
	if len(w.commands()) != 0 {
		t.Fatalf("ran commands on a changed server: %v", w.commands())
	}
	if res := runImport(proto.JobImportSurvey, proto.ImportJob{Address: w.addr, MoveID: moveID, PrivateKey: w.private}); res.OK {
		t.Fatal("a survey without a pinned key ran")
	}
}

func TestSurveyFindsRsyncAndSizes(t *testing.T) {
	w := newSSHWorld(t, func(cmd string) (string, int) {
		switch {
		case strings.Contains(cmd, "command -v rsync"):
			return "/usr/bin/rsync\n", 0
		case strings.Contains(cmd, "du -sb '/var/lib/docker/volumes/web-uploads/_data'"):
			return "5120\t/var/lib/docker/volumes/web-uploads/_data\n", 0
		case strings.Contains(cmd, "du -sb '/etc/dokploy/compose/shop-ab12/files/up'"):
			return "300\t/etc/dokploy/compose/shop-ab12/files/up\n", 0
		case strings.Contains(cmd, "com.docker.swarm.service.name=web-x1"):
			return "web-x1.1.abc\n", 0
		case strings.Contains(cmd, "docker ps"):
			return "", 0
		}
		return "", 1
	})
	res := runImport(proto.JobImportSurvey, proto.ImportJob{Address: w.addr, MoveID: moveID, PrivateKey: w.private, Fingerprint: w.fingerprint,
		Items: []proto.ImportItem{
			{ID: "v", Kind: "volume", Name: "web-uploads"},
			{ID: "b", Kind: "bind", Name: "/etc/dokploy/compose/shop-ab12/files/up"},
			{ID: "s", Kind: "service", Name: "web-x1"},
			{ID: "gone", Kind: "service", Name: "old-x1"},
		}})
	if !res.OK || res.Import == nil || !res.Import.HasRsync {
		t.Fatalf("result = %+v", res)
	}
	got := map[string]proto.SurveyItem{}
	for _, s := range res.Import.Survey {
		got[s.ID] = s
	}
	if got["v"].SizeBytes != 5120 || got["b"].SizeBytes != 300 || got["s"].Container != "web-x1.1.abc" || got["gone"].Container != "" {
		t.Fatalf("survey = %+v", res.Import.Survey)
	}
}

func TestSurveyRefusesAHostileName(t *testing.T) {
	w := newSSHWorld(t, func(string) (string, int) { return "", 0 })
	res := runImport(proto.JobImportSurvey, proto.ImportJob{Address: w.addr, MoveID: moveID, PrivateKey: w.private, Fingerprint: w.fingerprint,
		Items: []proto.ImportItem{{ID: "v", Kind: "volume", Name: "x; rm -rf /"}}})
	for _, c := range w.commands() {
		if strings.Contains(c, "rm -rf") {
			t.Fatalf("ran %q", c)
		}
	}
	if res.Import == nil || len(res.Import.Survey) != 1 || res.Import.Survey[0].Error == "" {
		t.Fatalf("result = %+v", res)
	}
}

func TestForgetRunsRemovalLine(t *testing.T) {
	w := newSSHWorld(t, func(string) (string, int) { return "", 0 })
	res := runImport(proto.JobImportForget, proto.ImportJob{Address: w.addr, MoveID: moveID, PrivateKey: w.private, Fingerprint: w.fingerprint})
	if !res.OK {
		t.Fatalf("result = %+v", res)
	}
	want := "sed -i '/stackstead-move-" + moveID + "/d' /root/.ssh/authorized_keys"
	if cmds := w.commands(); len(cmds) != 1 || cmds[0] != want {
		t.Fatalf("ran %v, want %q", cmds, want)
	}
	if res := runImport(proto.JobImportForget, proto.ImportJob{Address: w.addr, MoveID: "x/d' /etc/passwd #", PrivateKey: w.private, Fingerprint: w.fingerprint}); res.OK {
		t.Fatal("a move id that is not an id was used in the line")
	}
}

func TestPrivateKeyNotInOutput(t *testing.T) {
	w := newSSHWorld(t, func(string) (string, int) { return "boom", 2 })
	other := newSSHWorld(t, nil) // a server that does not know this key
	body := strings.Split(string(w.private), "\n")[1]
	for _, ij := range []proto.ImportJob{
		{Address: w.addr, MoveID: moveID, PrivateKey: w.private, Fingerprint: w.fingerprint, Items: []proto.ImportItem{{ID: "v", Kind: "volume", Name: "a"}}},
		{Address: other.addr, MoveID: moveID, PrivateKey: w.private, Fingerprint: other.fingerprint},
		{Address: "127.0.0.1:1", MoveID: moveID, PrivateKey: w.private, Fingerprint: w.fingerprint},
		{Address: w.addr, MoveID: moveID, PrivateKey: []byte("not a key " + body), Fingerprint: w.fingerprint},
	} {
		res := runImport(proto.JobImportSurvey, ij)
		raw, _ := json.Marshal(res)
		if strings.Contains(string(raw), body) || strings.Contains(string(raw), "PRIVATE KEY") {
			t.Fatalf("the key is in the result: %s", raw)
		}
	}
}
