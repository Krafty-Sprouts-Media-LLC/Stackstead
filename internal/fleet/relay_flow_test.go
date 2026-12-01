// An image copy relayed between helpers that take windowed streams (#1110):
// the sending helper's read loop here never waits on the receiving helper,
// the receiver's credit and its word to stop reach the sender, and the
// relay stops both sides when it cannot go on.
package fleet_test

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

var windowed = proto.Hello{Hostname: "h", OS: "linux", Arch: "amd64", AgentVersion: "1.6.0", Caps: &proto.HelperCaps{InWindow: true}}

// until reads c until a text message of type typ arrives, within d.
func until(t *testing.T, c *websocket.Conn, typ string, d time.Duration) proto.Envelope {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), d)
	defer cancel()
	for {
		mt, b, err := c.Read(ctx)
		if err != nil {
			t.Fatalf("no %s within %s: %v", typ, d, err)
		}
		if mt != websocket.MessageText {
			continue
		}
		if env, err := proto.Decode(b); err == nil && env.Type == typ {
			return env
		}
	}
}

type relayRig struct {
	e        *hubEnv
	fromID   uuid.UUID
	toID     uuid.UUID
	from, to *websocket.Conn
}

func newRelayRig(t *testing.T, fromHello, toHello proto.Hello) relayRig {
	t.Helper()
	e := newHubEnv(t)
	fromID, fromCert := e.newServer(t, "edge-01")
	toID, toCert := e.newServer(t, "edge-02")
	g := relayRig{e: e, fromID: fromID, toID: toID, from: e.dial(t, fromCert), to: e.dial(t, toCert)}
	g.from.SetReadLimit(proto.HelperReadLimit) // as a helper reads
	g.to.SetReadLimit(proto.HelperReadLimit)
	send(t, g.from, proto.TypeHello, fromHello)
	recv(t, g.from)
	send(t, g.to, proto.TypeHello, toHello)
	recv(t, g.to)
	eventually(t, "both helpers to be connected", func() bool { return e.hub.Connected(fromID) && e.hub.Connected(toID) })
	return g
}

const out, in = proto.CopyStreamBase + 1, proto.CopyStreamBase + 2

func TestRelay_AReceiverThatDoesNotReadDoesNotHoldUpTheSender(t *testing.T) {
	g := newRelayRig(t, windowed, windowed)
	window, stop := g.e.hub.Relay(g.fromID, out, g.toID, in)
	defer stop()
	if window != proto.InWindow {
		t.Fatalf("window = %d between helpers that both take one, want %d", window, proto.InWindow)
	}
	// The sender sends its whole window; the receiver reads nothing yet.
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	want := make([]byte, 0, window)
	for i := 0; len(want) < window; i++ {
		p := bytes.Repeat([]byte{byte(i)}, 64<<10)
		want = append(want, p...)
		if err := g.from.Write(ctx, websocket.MessageBinary, proto.EncodeFrame(out, p)); err != nil {
			t.Fatal(err)
		}
	}
	// The sender's connection is still read: its ping is answered at once.
	send(t, g.from, proto.TypePing, struct{}{})
	until(t, g.from, proto.TypePong, time.Second)

	// The receiver's credit reaches the sender, on the sender's stream.
	send(t, g.to, proto.TypeTunnelAck, proto.TunnelAck{StreamID: in, Bytes: 12345})
	ack := until(t, g.from, proto.TypeTunnelAck, 3*time.Second)
	var a proto.TunnelAck
	if json.Unmarshal(ack.Body, &a) != nil || a.StreamID != out || a.Bytes != 12345 {
		t.Fatalf("the sender got %s, want 12345 bytes of credit on its stream", ack.Body)
	}
	// Every byte reaches the receiver, in order, once it reads.
	var got []byte
	for len(got) < len(want) {
		mt, b, err := g.to.Read(ctx)
		if err != nil {
			t.Fatalf("after %d of %d bytes: %v", len(got), len(want), err)
		}
		if mt != websocket.MessageBinary {
			continue
		}
		id, p, _ := proto.DecodeFrame(b)
		if id != in {
			t.Fatalf("a frame arrived on stream %d", id)
		}
		got = append(got, p...)
	}
	if !bytes.Equal(got, want) {
		t.Fatal("the relayed bytes differ from the ones sent")
	}
}

func TestRelay_TheReceiverStoppingStopsTheSender(t *testing.T) {
	g := newRelayRig(t, windowed, windowed)
	_, stop := g.e.hub.Relay(g.fromID, out, g.toID, in)
	defer stop()
	send(t, g.to, proto.TypeTunnelClose, proto.TunnelClose{StreamID: in, Reason: "the stream's reader stopped"})
	env := until(t, g.from, proto.TypeTunnelClose, 3*time.Second)
	var c proto.TunnelClose
	if json.Unmarshal(env.Body, &c) != nil || c.StreamID != out {
		t.Fatalf("the sender got %s, want a close on its stream", env.Body)
	}
}

func TestRelay_AReceiverThatLeftStopsTheSenderWaitingForCredit(t *testing.T) {
	g := newRelayRig(t, windowed, windowed)
	_, stop := g.e.hub.Relay(g.fromID, out, g.toID, in)
	defer stop()
	// The sender sent its window and now waits for credit: no further
	// frame will reveal that the receiver is gone.
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = g.from.Write(ctx, websocket.MessageBinary, proto.EncodeFrame(out, []byte("layer")))
	_ = g.to.CloseNow()
	env := until(t, g.from, proto.TypeTunnelClose, 3*time.Second)
	var c proto.TunnelClose
	if json.Unmarshal(env.Body, &c) != nil || c.StreamID != out {
		t.Fatalf("the sender got %s, want a close on its stream", env.Body)
	}
}

func TestRelay_AnOlderHelperGetsNoWindow(t *testing.T) {
	older := windowed
	older.Caps = nil
	g := newRelayRig(t, windowed, older)
	window, stop := g.e.hub.Relay(g.fromID, out, g.toID, in)
	defer stop()
	if window != 0 {
		t.Fatalf("window = %d with a receiver that takes none", window)
	}
}

// A helper's answer can carry a 1 MiB text file as base64: over the old
// 1 MiB read limit, which dropped the whole connection.
func TestConnect_ALargeAnswerKeepsTheConnection(t *testing.T) {
	e := newHubEnv(t)
	id, cert := e.newServer(t, "edge-01")
	c := e.dial(t, cert)
	send(t, c, proto.TypeHello, proto.Hello{})
	recv(t, c)
	big := proto.JobResult{ID: "read", OK: true, Files: &proto.FilesResult{Content: bytes.Repeat([]byte("x"), proto.FilesMaxText)}}
	send(t, c, proto.TypeJobResult, big)
	send(t, c, proto.TypePing, struct{}{})
	until(t, c, proto.TypePong, 3*time.Second)
	if !e.hub.Connected(id) {
		t.Fatal("the helper was dropped")
	}
}

// #1173: after a whole copy went through, stopping the relay does not tell
// the sender "the copy was stopped": it was not.
func TestRelay_AWholeCopyIsNotCalledStopped(t *testing.T) {
	g := newRelayRig(t, windowed, windowed)
	_, stop := g.e.hub.Relay(g.fromID, out, g.toID, in)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := g.from.Write(ctx, websocket.MessageBinary, proto.EncodeFrame(out, []byte("layer"))); err != nil {
		t.Fatal(err)
	}
	if err := g.from.Write(ctx, websocket.MessageBinary, proto.EncodeFrame(out, nil)); err != nil { // the copy's end
		t.Fatal(err)
	}
	for ended := false; !ended; {
		mt, b, err := g.to.Read(ctx)
		if err != nil {
			t.Fatalf("the copy did not reach the receiver: %v", err)
		}
		if mt == websocket.MessageBinary {
			_, p, _ := proto.DecodeFrame(b)
			ended = len(p) == 0
		}
	}
	stop() // the copy job ended
	rctx, rcancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer rcancel()
	for {
		mt, b, err := g.from.Read(rctx)
		if err != nil {
			return // nothing more arrived: right
		}
		if mt != websocket.MessageText {
			continue
		}
		if env, err := proto.Decode(b); err == nil && env.Type == proto.TypeTunnelClose {
			t.Fatalf("the sender was told %s after a whole copy", env.Body)
		}
	}
}
