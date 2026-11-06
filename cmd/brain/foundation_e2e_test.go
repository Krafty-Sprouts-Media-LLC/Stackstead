// End-to-end: the real control server wiring (serve) and a real helper, talking
// over the network, exactly as a person and a server would:
//
//	setup -> client workspace -> join code -> helper joins and reports ->
//	privacy between workspaces -> server removed -> helper stops for good.
//
// It lives in package main because serve does.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/config"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tlsx"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

type oven struct{}

func (oven) Hello() (proto.Hello, error) {
	return proto.Hello{Hostname: "oven-01.lagos", OS: "linux", OSVersion: "Ubuntu 26.04", Arch: "amd64", CPUCount: 2, AgentVersion: "e2e"}, nil
}

func (oven) Sample(context.Context) (proto.Metrics, error) {
	return proto.Metrics{At: time.Now(), CPUPct: 37, MemUsedBytes: 1 << 30, DiskUsedBytes: 10 << 30}, nil
}

// freePort returns a port nothing listens on right now.
func freePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	return ln.Addr().(*net.TCPAddr).Port
}

type browser struct {
	t    *testing.T
	base string
	c    *http.Client
}

func newBrowser(t *testing.T, base string) *browser {
	jar, _ := cookiejar.New(nil)
	return &browser{t: t, base: base, c: &http.Client{Jar: jar, Timeout: 10 * time.Second}}
}

func (b *browser) call(method, path string, body any) (int, map[string]any) {
	b.t.Helper()
	var rd io.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		rd = bytes.NewReader(raw)
	}
	req, _ := http.NewRequest(method, b.base+path, rd)
	// Like the dashboard: every change is marked as JSON, with or without a body.
	if method != http.MethodGet {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := b.c.Do(req)
	if err != nil {
		b.t.Fatalf("%s %s: %v", method, path, err)
	}
	defer func() { _ = res.Body.Close() }()
	var out map[string]any
	_ = json.NewDecoder(res.Body).Decode(&out)
	return res.StatusCode, out
}

func (b *browser) must(method, path string, body any) map[string]any {
	b.t.Helper()
	code, out := b.call(method, path, body)
	if code >= 300 {
		b.t.Fatalf("%s %s = %d %v", method, path, code, out)
	}
	return out
}

func eventually(t *testing.T, what string, within time.Duration, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(within)
	for time.Now().Before(deadline) {
		if ok() {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("timed out after %s waiting for %s", within, what)
}

func TestFoundation_InstallJoinReport(t *testing.T) {
	dataDir := t.TempDir()
	helperPort := freePort(t)
	cfg := config.Config{
		DatabaseURL: dbtest.URL(t), DataDir: dataDir, TLS: tlsx.Off,
		HTTPAddr: "127.0.0.1:0", HelperAddr: "127.0.0.1:" + strconv.Itoa(helperPort),
		PublicURL: "http://127.0.0.1", HelperPublicURL: "https://127.0.0.1:" + strconv.Itoa(helperPort),
	}
	ctx, cancel := context.WithCancel(context.Background())
	ready := make(chan string, 1)
	served := make(chan error, 1)
	go func() {
		served <- serve(ctx, cfg, serveOptions{
			Logf: t.Logf, MetricsInterval: 100 * time.Millisecond,
			Ready: func(dash, _ string) { ready <- dash },
		})
	}()
	t.Cleanup(func() {
		cancel()
		select {
		case err := <-served:
			if err != nil {
				t.Logf("control server ended with: %v", err)
			}
		case <-time.After(15 * time.Second):
			t.Error("the control server did not stop")
		}
	})
	var dash string
	select {
	case dash = <-ready:
	case err := <-served:
		t.Fatalf("serve stopped: %v", err)
	case <-time.After(60 * time.Second):
		t.Fatal("the control server did not start")
	}
	base := "http://" + dash

	// 1-2. First-time setup with the token the server wrote.
	token, err := os.ReadFile(filepath.Join(dataDir, "setup-token"))
	if err != nil {
		t.Fatal(err)
	}
	admin := newBrowser(t, base)
	admin.must("POST", "/api/v1/setup", map[string]any{
		"token": string(token), "email": "kingsley@harbourpine.example", "password": "a long admin password", "workspaceName": "Harbour & Pine Studio",
	})

	// 3. A client workspace; its owner accepts the invite.
	out := admin.must("POST", "/api/v1/admin/workspaces", map[string]any{"name": "Okafor Bakeries", "ownerEmail": "chidi@okafor.example"})
	link := out["inviteUrl"].(string)
	chidi := newBrowser(t, base)
	acc := chidi.must("POST", "/api/v1/invites/accept", map[string]any{"token": link[strings.LastIndex(link, "/")+1:], "password": "chidi long password"})
	ws := acc["workspace"].(map[string]any)["id"].(string)

	// 4. The owner asks for a join code; the command carries the CA fingerprint.
	jc := chidi.must("POST", "/api/v1/workspaces/"+ws+"/servers/join-codes", map[string]any{"name": "oven-01"})
	command := jc["command"].(string)
	fp := command[strings.Index(command, "--ca-sha256 ")+len("--ca-sha256 "):]
	res, err := http.Get(base + "/ca.pem")
	if err != nil {
		t.Fatal(err)
	}
	caPEM, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()
	caFile := filepath.Join(t.TempDir(), "ca.pem")
	if err := os.WriteFile(caFile, caPEM, 0o600); err != nil {
		t.Fatal(err)
	}

	// 5. The helper joins and reports.
	state := t.TempDir()
	if err := agent.Join(ctx, agent.JoinOptions{
		ControlURL: cfg.HelperPublicURL, Code: jc["code"].(string), CASHA256: fp, CAFile: caFile, StateDir: state, Collector: oven{},
	}); err != nil {
		t.Fatalf("join: %v", err)
	}
	runCtx, stopAgent := context.WithCancel(ctx)
	defer stopAgent()
	ran := make(chan error, 1)
	go func() { ran <- agent.Run(runCtx, agent.RunOptions{StateDir: state, Collector: oven{}, Logf: t.Logf}) }()

	// 6. Online, with metrics and an Activity entry, within 5 s.
	var serverID string
	eventually(t, "the server to be online", 5*time.Second, func() bool {
		_, out := chidi.call("GET", "/api/v1/workspaces/"+ws+"/servers", nil)
		list, _ := out["servers"].([]any)
		if len(list) == 1 && list[0].(map[string]any)["status"] == "online" {
			serverID = list[0].(map[string]any)["id"].(string)
			return true
		}
		return false
	})
	eventually(t, "metrics in the 1h chart", 5*time.Second, func() bool {
		_, m := chidi.call("GET", "/api/v1/workspaces/"+ws+"/servers/"+serverID+"/metrics?range=1h", nil)
		cpu, _ := m["cpuPct"].([]any)
		if len(cpu) != 60 {
			return false
		}
		for _, v := range cpu {
			if v != nil {
				return true
			}
		}
		return false
	})
	_, act := chidi.call("GET", "/api/v1/workspaces/"+ws+"/activity", nil)
	if !strings.Contains(asText(act), "Server oven-01 joined") {
		t.Fatalf("Activity lacks the join: %v", act)
	}

	// 7. The instance admin is not a member of the client's workspace.
	if code, _ := admin.call("GET", "/api/v1/workspaces/"+ws+"/servers", nil); code != 404 {
		t.Fatalf("instance admin reading a client's servers = %d, want 404", code)
	}

	// 8. Removal: the helper stops within 2 s and cannot come back.
	chidi.must("DELETE", "/api/v1/workspaces/"+ws+"/servers/"+serverID, nil)
	select {
	case err := <-ran:
		if err != nil {
			t.Fatalf("helper ended with %v, want a clean stop", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("helper kept running after its server was removed")
	}
	again := make(chan error, 1)
	go func() { again <- agent.Run(ctx, agent.RunOptions{StateDir: state, Collector: oven{}, Logf: t.Logf}) }()
	select {
	case err := <-again:
		if err != nil {
			t.Fatalf("restarted helper ended with %v, want a clean stop (410)", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("a removed server's helper was let back in")
	}
}

func asText(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}
