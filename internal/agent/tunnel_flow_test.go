// #100: the helper keeps to the control server's window and never waits on
// a database while reading its connection.
package agent_test

import (
	"context"
	"io"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

type flowSink struct {
	sink
	ackMu sync.Mutex
	acks  []proto.TunnelAck
}

func (s *flowSink) ack(a proto.TunnelAck) error {
	s.ackMu.Lock()
	defer s.ackMu.Unlock()
	s.acks = append(s.acks, a)
	return nil
}

func (s *flowSink) got(id uint32) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.frames[id])
}

func until(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatal(what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// database listens once and hands the accepted connection to serve.
func database(t *testing.T, serve func(net.Conn)) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		c, err := ln.Accept()
		if err == nil {
			serve(c)
		}
	}()
	return ln.Addr().String()
}

func newFlowTunnels(addr string, out *flowSink) *agent.Tunnels {
	tun := agent.NewTunnels(func(context.Context, string, int) (net.Conn, error) {
		return net.Dial("tcp", addr)
	}, out.frame, out.close)
	tun.Ack = out.ack
	return tun
}

func TestTunnel_HelperKeepsToTheWindow(t *testing.T) {
	const window = 64 << 10
	addr := database(t, func(c net.Conn) { _, _ = c.Write(make([]byte, 1<<20)) }) // a large answer
	out := &flowSink{sink: sink{frames: map[uint32][]byte{}}}
	tun := newFlowTunnels(addr, out)
	defer tun.CloseAll()
	tun.Open(context.Background(), proto.TunnelOpen{StreamID: 3, Window: window})
	until(t, "the helper did not say it keeps to the window", func() bool {
		out.ackMu.Lock()
		defer out.ackMu.Unlock()
		return len(out.acks) == 1 && out.acks[0] == proto.TunnelAck{StreamID: 3}
	})
	until(t, "no bytes came back", func() bool { return out.got(3) >= window })
	time.Sleep(100 * time.Millisecond)
	if n := out.got(3); n > window+32<<10 {
		t.Fatalf("sent %d bytes with a window of %d and no acknowledgement", n, window)
	}
	before := out.got(3)
	tun.Acked(3, window)
	until(t, "an acknowledgement did not let more bytes go", func() bool { return out.got(3) > before })
}

func TestTunnel_HelperNeverWaitsOnADatabaseThatIsNotReading(t *testing.T) {
	addr := database(t, func(c net.Conn) { time.Sleep(5 * time.Second); _ = c.Close() }) // reads nothing
	out := &flowSink{sink: sink{frames: map[uint32][]byte{}}}
	tun := newFlowTunnels(addr, out)
	defer tun.CloseAll()
	tun.Open(context.Background(), proto.TunnelOpen{StreamID: 4, Window: proto.TunnelWindow})
	chunk := make([]byte, 32<<10)
	start := time.Now()
	for i := 0; i < 300; i++ { // 9.4 MiB, past socket buffers and the queue
		tun.Frame(4, chunk)
	}
	if d := time.Since(start); d > time.Second {
		t.Fatalf("Frame waited %v on a database that is not reading", d)
	}
	until(t, "an overflowing stream was not ended", func() bool {
		out.mu.Lock()
		defer out.mu.Unlock()
		return len(out.closed) == 1 && strings.Contains(out.closed[0].Reason, "faster than the database")
	})
}

func TestTunnel_HelperAcknowledgesWhatTheDatabaseTook(t *testing.T) {
	got := make(chan int, 1)
	addr := database(t, func(c net.Conn) {
		buf := make([]byte, 64<<10)
		n := 0
		for n < proto.TunnelAckEvery {
			k, err := c.Read(buf)
			if err != nil {
				break
			}
			n += k
		}
		got <- n
	})
	out := &flowSink{sink: sink{frames: map[uint32][]byte{}}}
	tun := newFlowTunnels(addr, out)
	defer tun.CloseAll()
	tun.Open(context.Background(), proto.TunnelOpen{StreamID: 5, Window: proto.TunnelWindow})
	chunk := make([]byte, 32<<10)
	for i := 0; i < proto.TunnelAckEvery/len(chunk); i++ {
		tun.Frame(5, chunk)
	}
	<-got
	until(t, "no acknowledgement of the bytes written", func() bool {
		out.ackMu.Lock()
		defer out.ackMu.Unlock()
		n := 0
		for _, a := range out.acks {
			n += a.Bytes
		}
		return n == proto.TunnelAckEvery
	})
}

func TestTunnel_OlderControlServerGetsNoAcknowledgements(t *testing.T) {
	addr := database(t, func(c net.Conn) { _, _ = c.Write(make([]byte, 512<<10)) })
	out := &flowSink{sink: sink{frames: map[uint32][]byte{}}}
	tun := newFlowTunnels(addr, out)
	defer tun.CloseAll()
	tun.Open(context.Background(), proto.TunnelOpen{StreamID: 6}) // no window
	until(t, "without a window the whole answer should flow", func() bool { return out.got(6) == 512<<10 })
	out.ackMu.Lock()
	defer out.ackMu.Unlock()
	if len(out.acks) != 0 {
		t.Fatalf("acks sent to a control server that asked for none: %+v", out.acks)
	}
}

// #1079 review: when the control server ends a tunnel, the bytes already
// queued for the database (psql's goodbye) are still written.
func TestTunnel_HelperWritesQueuedBytesBeforeClosing(t *testing.T) {
	got := make(chan int, 1)
	addr := database(t, func(c net.Conn) {
		time.Sleep(200 * time.Millisecond) // busy: the bytes queue up
		b, _ := io.ReadAll(c)
		got <- len(b)
	})
	out := &flowSink{sink: sink{frames: map[uint32][]byte{}}}
	tun := newFlowTunnels(addr, out)
	tun.Open(context.Background(), proto.TunnelOpen{StreamID: 8, Window: proto.TunnelWindow})
	for i := 0; i < 64; i++ {
		tun.Frame(8, make([]byte, 16<<10))
	}
	tun.Close(8)
	select {
	case n := <-got:
		if n != 64*16<<10 {
			t.Fatalf("the database got %d bytes, want %d", n, 64*16<<10)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("the database connection was not closed after the queued bytes")
	}
}

// #1079 review: bytes the computer sends while the helper is still reaching
// the database (a Postgres startup message) are kept, not dropped.
func TestTunnel_HelperKeepsBytesSentWhileDialing(t *testing.T) {
	got := make(chan string, 1)
	addr := database(t, func(c net.Conn) {
		buf := make([]byte, 64)
		n, _ := c.Read(buf)
		got <- string(buf[:n])
	})
	out := &flowSink{sink: sink{frames: map[uint32][]byte{}}}
	tun := agent.NewTunnels(func(context.Context, string, int) (net.Conn, error) {
		time.Sleep(100 * time.Millisecond)
		return net.Dial("tcp", addr)
	}, out.frame, out.close)
	tun.Ack = out.ack
	defer tun.CloseAll()
	o := proto.TunnelOpen{StreamID: 9, Window: proto.TunnelWindow}
	tun.Expect(o) // on the read loop, before the dial starts
	go tun.Open(context.Background(), o)
	tun.Frame(9, []byte("STARTUP"))
	select {
	case s := <-got:
		if s != "STARTUP" {
			t.Fatalf("the database got %q", s)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("bytes sent while dialing were dropped")
	}
}
