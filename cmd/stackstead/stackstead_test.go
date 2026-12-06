// Tests for the stackstead command-line tool against a fake control server.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// syncBuf is a buffer safe to read while the tool writes to it.
type syncBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuf) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuf) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func testApp(t *testing.T, env map[string]string) (*app, *syncBuf, *syncBuf) {
	t.Helper()
	out, errOut := &syncBuf{}, &syncBuf{}
	return &app{stdout: out, stderr: errOut, getenv: func(k string) string { return env[k] }, configDir: t.TempDir(), client: http.DefaultClient}, out, errOut
}

func TestDeployCommand_ExitCodeFollowsResult(t *testing.T) {
	var gotRun string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotRun = r.Header.Get("X-Stackstead-CI-Run")
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		w.Header().Set("Content-Type", "application/json")
		if body["tag"] == "v-busy" {
			w.WriteHeader(409)
			_, _ = w.Write([]byte(`{"error":{"code":"deploy_running","message":"A deploy of web is already running. Wait for it to finish, then try again.","deploymentId":"7"},"deploymentId":"7","status":"refused","url":"https://c/w/1/deployments/7"}`))
			return
		}
		if body["tag"] == "v-bad" {
			w.WriteHeader(422)
			_, _ = w.Write([]byte(`{"error":{"code":"deploy_failed","message":"web did not answer on port 3000 within 5 min.","detail":"Failed at health."},"url":"https://c/w/1/deployments/2"}`))
			return
		}
		_, _ = w.Write([]byte(`{"deploymentId":"2","status":"succeeded","tag":"v2","url":"https://c/w/1/deployments/2"}`))
	}))
	defer srv.Close()
	env := map[string]string{"STACKSTEAD_URL": srv.URL, "STACKSTEAD_TOKEN": "ss_d_x",
		"GITHUB_SERVER_URL": "https://github.com", "GITHUB_REPOSITORY": "org/app", "GITHUB_RUN_ID": "4512"}
	a, out, _ := testApp(t, env)
	if code := run(context.Background(), a, []string{"deploy", "--tag", "v2"}); code != 0 || !strings.Contains(out.String(), "Deployed v2") {
		t.Fatalf("good deploy = %d, %q", code, out.String())
	}
	if gotRun != "https://github.com/org/app/actions/runs/4512" {
		t.Fatalf("CI run header = %q", gotRun)
	}
	a, _, errOut := testApp(t, env)
	if code := run(context.Background(), a, []string{"deploy", "--tag", "v-bad"}); code != 1 || !strings.Contains(errOut.String(), "port 3000") || !strings.Contains(errOut.String(), "deployments/2") {
		t.Fatalf("failed deploy = %d, %q", code, errOut.String())
	}
	// #1341: another deploy running is not a failed deploy: it says nothing
	// was started and links the running one, and still fails the step.
	a, _, errOut = testApp(t, env)
	if code := run(context.Background(), a, []string{"deploy", "--tag", "v-busy"}); code != 1 || strings.Contains(errOut.String(), "failed") ||
		!strings.Contains(errOut.String(), "Not started: A deploy of web is already running") || !strings.Contains(errOut.String(), "deployments/7") {
		t.Fatalf("busy deploy = %d, %q", code, errOut.String())
	}
	a, _, errOut = testApp(t, map[string]string{})
	if code := run(context.Background(), a, []string{"deploy", "--tag", "v2"}); code != 2 || !strings.Contains(errOut.String(), "stackstead login") {
		t.Fatalf("no token = %d %q", code, errOut.String())
	}
}

func TestLogin_ConfigFileMode0600(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer ss_p_good" {
			w.WriteHeader(401)
			_, _ = w.Write([]byte(`{"error":{"message":"This API token is not valid."}}`))
			return
		}
		_, _ = w.Write([]byte(`{"workspaceId":"ws-1","email":"k@example.com","scope":"personal"}`))
	}))
	defer srv.Close()
	a, out, _ := testApp(t, nil)
	if code := run(context.Background(), a, []string{"login", "--url", srv.URL, "--token", "ss_p_good"}); code != 0 || !strings.Contains(out.String(), "k@example.com") {
		t.Fatalf("login = %d %q", code, out.String())
	}
	p := filepath.Join(a.configDir, "stackstead", "config.json")
	info, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatalf("config file mode = %o", info.Mode().Perm())
	}
	b, _ := os.ReadFile(p)
	if !strings.Contains(string(b), "ws-1") {
		t.Fatalf("config = %s", b)
	}
	a2, _, errOut := testApp(t, nil)
	if code := run(context.Background(), a2, []string{"login", "--url", srv.URL, "--token", "ss_p_bad"}); code != 1 || !strings.Contains(errOut.String(), "not valid") {
		t.Fatalf("bad token = %d %q", code, errOut.String())
	}
}

func TestDbConnect_ListensAndRelays(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/workspaces/ws-1/projects", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"projects":[{"name":"Shop","environments":[{"id":"env-1","name":"production","services":[{"id":"db-1","name":"orders-db","kind":"database"},{"id":"web-1","name":"web","kind":"app"}]}]}]}`))
	})
	mux.HandleFunc("GET /api/v1/workspaces/ws-1/services/db-1", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"id":"db-1","name":"orders-db","environmentId":"env-1","settings":{"port":5432,"database":{"engine":"postgres","version":"18"}}}`))
	})
	mux.HandleFunc("GET /api/v1/workspaces/ws-1/environments/env-1/variables", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"variables":[{"id":"v-1","name":"POSTGRES_PASSWORD","serviceId":"db-1","secret":true}]}`))
	})
	mux.HandleFunc("POST /api/v1/workspaces/ws-1/variables/v-1/reveal", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"value":"s3cretpw"}`))
	})
	mux.HandleFunc("GET /api/v1/workspaces/ws-1/databases/db-1/tunnel", func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		ctx := context.Background()
		for {
			typ, p, err := c.Read(ctx)
			if err != nil {
				return
			}
			_ = c.Write(ctx, typ, p) // the "database" repeats what it gets
		}
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	a, out, _ := testApp(t, nil)
	_ = saveConfig(a, config{URL: srv.URL, Token: "ss_p_good", WorkspaceID: "ws-1"})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan int, 1)
	go func() { done <- run(ctx, a, []string{"db", "connect", "orders-db", "--port", "0"}) }()
	re := regexp.MustCompile(`postgresql://app:s3cretpw@localhost:(\d+)/app`)
	var port string
	for i := 0; port == ""; i++ {
		if m := re.FindStringSubmatch(out.String()); m != nil {
			port = m[1]
		}
		if i > 200 {
			t.Fatalf("no connection line: %q", out.String())
		}
		time.Sleep(20 * time.Millisecond)
	}
	conn, err := net.Dial("tcp", "127.0.0.1:"+port)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = conn.Write([]byte("SELECT 1;"))
	_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	buf := make([]byte, 64)
	n, err := conn.Read(buf)
	if err != nil || string(buf[:n]) != "SELECT 1;" {
		t.Fatalf("relayed = %q %v", buf[:n], err)
	}
	_ = conn.Close()
	cancel()
	if code := <-done; code != 0 {
		t.Fatalf("db connect ended with %d", code)
	}
}
