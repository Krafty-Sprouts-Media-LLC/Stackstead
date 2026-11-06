// Tests for the helper's side of a database tunnel: frames go to the
// database and its answers come back as frames; a closed connection says so.
package agent_test

import (
	"context"
	"io"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

type sink struct {
	mu     sync.Mutex
	frames map[uint32][]byte
	closed []proto.TunnelClose
}

func (s *sink) frame(id uint32, p []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.frames[id] = append(s.frames[id], p...)
	return nil
}

func (s *sink) close(c proto.TunnelClose) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = append(s.closed, c)
	return nil
}

func TestTunnel_HelperRelaysToDatabase(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	go func() { // the "database": repeats what it gets, then hangs up after one exchange
		c, err := ln.Accept()
		if err != nil {
			return
		}
		buf := make([]byte, 64)
		n, _ := c.Read(buf)
		_, _ = c.Write(buf[:n])
		_ = c.Close()
	}()
	out := &sink{frames: map[uint32][]byte{}}
	tun := agent.NewTunnels(func(_ context.Context, serviceID string, port int) (net.Conn, error) {
		return net.Dial("tcp", ln.Addr().String())
	}, out.frame, out.close)
	ctx := context.Background()
	tun.Open(ctx, proto.TunnelOpen{StreamID: 7, ServiceID: "db1", Port: 5432})
	tun.Frame(7, []byte("PING"))
	deadline := time.Now().Add(3 * time.Second)
	for {
		out.mu.Lock()
		got, closed := string(out.frames[7]), len(out.closed)
		out.mu.Unlock()
		if got == "PING" && closed == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("frames %q, closes %d", got, closed)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if out.closed[0].StreamID != 7 {
		t.Fatalf("close = %+v", out.closed[0])
	}
	_ = io.EOF
}

func TestTunnel_DatabaseUnreachableSaysSo(t *testing.T) {
	out := &sink{frames: map[uint32][]byte{}}
	tun := agent.NewTunnels(func(context.Context, string, int) (net.Conn, error) {
		return nil, &net.OpError{Op: "dial", Err: io.ErrUnexpectedEOF}
	}, out.frame, out.close)
	tun.Open(context.Background(), proto.TunnelOpen{StreamID: 3, ServiceID: "db1", Port: 5432})
	if len(out.closed) != 1 || out.closed[0].Reason == "" {
		t.Fatalf("close = %+v", out.closed)
	}
}
