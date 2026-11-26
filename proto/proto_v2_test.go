// Tests for the Phase 2 messages: desired state, jobs, logs, the tunnel and
// helper updates, and the binary frames that carry tunnel bytes.
package proto_test

import (
	"bytes"
	"encoding/json"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func TestEnvelope_RoundTripsEveryNewType(t *testing.T) {
	at := time.Date(2026, 11, 6, 12, 0, 0, 0, time.UTC)
	svc := proto.DesiredService{
		ID: "svc1", Name: "booking-api", Image: "ghcr.io/org/app:v2", Command: []string{"node", "server.js"},
		Env:     map[string]string{"PORT": "3000"},
		Files:   []proto.File{{Path: "/run/secrets/key", Content: []byte("k"), Mode: 0o400}},
		Volumes: []proto.Mount{{Volume: "ss-vol-1", Path: "/data"}},
		Ports:   []proto.PublishedPort{{Host: 2222, Container: 22, Proto: "tcp"}},
		Network: "ss-env-abc", Aliases: []string{"booking-api"}, Replicas: 2, CPU: 0.5, MemoryBytes: 512 << 20,
		Health:    proto.HealthCheck{Kind: "http", Path: "/health", Port: 3000, Timeout: 5 * time.Minute},
		StopGrace: 30 * time.Second, Labels: map[string]string{"stackstead.managed": "true"},
		OneCopyAtATime: true, Schedule: "0 3 * * *",
	}
	roundTrip(t, proto.TypeDesired, proto.Desired{
		Revision: 7,
		Networks: []proto.Network{{Name: "ss-env-abc", Labels: map[string]string{"stackstead.managed": "true"}}},
		Volumes:  []proto.Volume{{Name: "ss-vol-1"}},
		Services: []proto.DesiredService{svc},
		Proxy: proto.ProxyConfig{
			Routes: []proto.Route{{Hosts: []string{"a.example.com"}, Upstreams: []string{"ss-1-2-1:3000"}, ForceHTTPS: true, WWWRedirect: true,
				BasicAuth: &proto.BasicAuth{Username: "u", PasswordHash: "$2a$..."}, PathPrefix: "/api"}},
			Certs:             []proto.CertBundle{{Hosts: []string{"*.apps.example.com"}, CertPEM: []byte("c"), KeyPEM: []byte("k")}},
			DashboardUpstream: "127.0.0.1:8080",
		},
		KeepImages: []string{"ghcr.io/org/app:v1"},
	})
	roundTrip(t, proto.TypeActual, proto.Actual{
		Revision: 7, ProxyOK: true, CaddyVersion: "v2.11.7",
		Services: []proto.ActualService{{ID: "svc1", Containers: []proto.ContainerState{{
			Name: "ss-1-2-1", Image: "ghcr.io/org/app:v2", State: "running", Health: "healthy", StartedAt: at,
			Restarts: 1, CPUPercent: 3.5, MemoryBytes: 1 << 20, ListensOn: []int{3000}}}}},
		Certs: []proto.CertState{{Host: "a.example.com", Issuer: "Let's Encrypt", NotAfter: at, LastError: ""}},
	})
	roundTrip(t, proto.TypeJob, proto.Job{ID: "j1", Kind: proto.JobRelease, Service: svc,
		Auth: &proto.RegistryAuth{Server: "ghcr.io", Username: "me", Password: "tok"}, Old: []string{"ss-1-1-1"}, Timeout: time.Minute})
	roundTrip(t, proto.TypeJobResult, proto.JobResult{ID: "j1", OK: false, Step: "health", Message: "m", Detail: "d", Output: "o", Containers: []string{"c"}})
	roundTrip(t, proto.TypeJobRun, proto.JobRun{ServiceID: "svc1", StartedAt: at, FinishedAt: at.Add(time.Second), ExitCode: 2, Output: "out"})
	roundTrip(t, proto.TypeLogsSubscribe, proto.LogsSubscribe{ServiceID: "svc1", Since: at})
	roundTrip(t, proto.TypeLogsUnsubscribe, proto.LogsUnsubscribe{ServiceID: "svc1"})
	roundTrip(t, proto.TypeLogLines, proto.LogLines{ServiceID: "svc1", Lines: []proto.LogLine{{At: at, Stream: "stderr", Text: "boom", Container: "ss-1-2-1"}}})
	roundTrip(t, proto.TypeTunnelOpen, proto.TunnelOpen{StreamID: 9, ServiceID: "db1", Port: 5432})
	roundTrip(t, proto.TypeTunnelClose, proto.TunnelClose{StreamID: 9, Reason: "idle"})
	roundTrip(t, proto.TypeUpdate, proto.Update{Version: "v0.2.0", URL: "https://c/downloads/agent/linux/amd64", SHA256: "ab"})
	roundTrip(t, proto.TypeUpdateResult, proto.UpdateResult{Version: "v0.2.0", OK: true, Message: "updated"})
}

func TestBinaryFrame_StreamIDAndPayload(t *testing.T) {
	b := proto.EncodeFrame(0x01020304, []byte("SELECT 1"))
	if !bytes.Equal(b[:4], []byte{1, 2, 3, 4}) {
		t.Fatalf("stream id is not big-endian first: % x", b[:4])
	}
	id, p, err := proto.DecodeFrame(b)
	if err != nil || id != 0x01020304 || string(p) != "SELECT 1" {
		t.Fatalf("DecodeFrame = %d %q %v", id, p, err)
	}
	if _, _, err := proto.DecodeFrame([]byte{1, 2, 3}); err == nil {
		t.Fatal("a frame shorter than its stream id must be an error")
	}
	if id, p, err := proto.DecodeFrame(proto.EncodeFrame(5, nil)); err != nil || id != 5 || len(p) != 0 {
		t.Fatalf("empty payload = %d %q %v", id, p, err)
	}
}

// The spec hash names a version of a service: scaling or a new registry
// token does not make a new version, any other change does.
func TestSpecHash_IgnoresReplicasAndAuth(t *testing.T) {
	a := proto.DesiredService{ID: "0f9c2b7e-1111-2222-3333-444455556666", Image: "app:v1", Replicas: 1, Env: map[string]string{"A": "1", "B": "2"}}
	b := a
	b.Replicas = 3
	b.Auth = &proto.RegistryAuth{Server: "ghcr.io", Password: "new"}
	b.Env = map[string]string{"B": "2", "A": "1"}
	if proto.SpecHash(a) != proto.SpecHash(b) {
		t.Fatal("replicas, auth or map order changed the spec hash")
	}
	c := a
	c.Image = "app:v2"
	if proto.SpecHash(a) == proto.SpecHash(c) {
		t.Fatal("a new image kept the same spec hash")
	}
	h := proto.SpecHash(a)
	if len(h) != 8 {
		t.Fatalf("spec hash %q is not 8 characters", h)
	}
	if got := proto.UpstreamAlias(a); got != "ss-55556666-"+h { // the random tail of the id, not its timestamp
		t.Fatalf("UpstreamAlias = %q", got)
	}
	if got := proto.ContainerName(a, 2); got != "ss-55556666-"+h+"-2" {
		t.Fatalf("ContainerName = %q", got)
	}
	if hash, n, ok := proto.ParseContainerName("ss-55556666-" + h + "-2"); !ok || hash != h || n != 2 {
		t.Fatalf("ParseContainerName = %q %d %v", hash, n, ok)
	}
	if _, _, ok := proto.ParseContainerName("stackstead-proxy"); ok {
		t.Fatal("a name outside the pattern parsed")
	}
}

// A Phase 1 helper sends no protocolLevel, so it reads as level 0 and gets no
// Phase 2 messages.
func TestHello_OldHelperHasLevel0(t *testing.T) {
	var h proto.Hello
	if err := json.Unmarshal([]byte(`{"agentVersion":"v0.1.0","hostname":"s1"}`), &h); err != nil {
		t.Fatal(err)
	}
	if h.ProtocolLevel != 0 || h.SupportsApps() {
		t.Fatalf("old hello = level %d, supports apps %v", h.ProtocolLevel, h.SupportsApps())
	}
	h.ProtocolLevel = proto.ProtocolLevel
	if !h.SupportsApps() || proto.ProtocolLevel != 2 {
		t.Fatalf("level %d does not support apps", proto.ProtocolLevel)
	}
}

// A helper older than Phase 9 sends no caps, so the control server knows it
// cannot run terminals and says so instead of waiting (Review Focus 5).
func TestHello_OldHelperHasNoTerminals(t *testing.T) {
	var h proto.Hello
	if err := json.Unmarshal([]byte(`{"agentVersion":"v0.8.0","protocolLevel":2}`), &h); err != nil {
		t.Fatal(err)
	}
	if h.SupportsTerminals() {
		t.Fatal("an old helper claims terminals")
	}
	h.Caps = &proto.HelperCaps{Terminals: true}
	b, _ := json.Marshal(h)
	var back proto.Hello
	if err := json.Unmarshal(b, &back); err != nil || !back.SupportsTerminals() {
		t.Fatalf("caps lost on the wire: %s", b)
	}
}

// Terminal messages round-trip, and their stream ids sit between tunnels'
// and image copies'.
func TestTermMessagesRoundTrip(t *testing.T) {
	for typ, body := range map[string]any{
		proto.TypeTermOpen:    proto.TermOpen{StreamID: proto.TermStreamBase + 1, Kind: proto.TermPart, ServiceID: "s1", Copy: 2, Client: proto.TermPsql, Database: &proto.DBRef{User: "shop", Name: "shop"}, Cols: 80, Rows: 24},
		proto.TypeTermResize:  proto.TermResize{StreamID: proto.TermStreamBase + 1, Cols: 120, Rows: 40},
		proto.TypeTermClose:   proto.TermClose{StreamID: proto.TermStreamBase + 1, Reason: proto.TermEndNoShell},
		proto.TypeTermEcho:    proto.TermEcho{StreamID: proto.TermStreamBase + 1, On: false},
		proto.TypeTermCommand: proto.TermCommand{StreamID: proto.TermStreamBase + 1, Line: "ls -la"},
		proto.TypeTermOpened:  proto.TermOpened{StreamID: proto.TermStreamBase + 1, Copy: 1, Of: 2, As: "root", Bash: true, Hold: true, Dir: "/app"},
		proto.TypeTermAsk:     proto.TermAsk{StreamID: proto.TermStreamBase + 1, Line: "rm -rf /app", Words: "This deletes the app's folder (/app)"},
		proto.TypeTermAnswer:  proto.TermAnswer{StreamID: proto.TermStreamBase + 1, Run: true},
	} {
		b, err := proto.Encode(typ, body)
		if err != nil {
			t.Fatal(err)
		}
		env, err := proto.Decode(b)
		if err != nil || env.Type != typ {
			t.Fatalf("%s: %v %q", typ, err, env.Type)
		}
	}
	if proto.TermStreamBase >= proto.CopyStreamBase {
		t.Fatal("terminal ids overlap image copies")
	}
}
