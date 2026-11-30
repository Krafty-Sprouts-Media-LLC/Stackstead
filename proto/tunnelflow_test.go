package proto_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func TestWindow_WaitsForCreditAndWakesOnGive(t *testing.T) {
	w := proto.NewWindow(100)
	done := make(chan struct{})
	ctx := context.Background()
	if err := w.Wait(ctx, done); err != nil {
		t.Fatal(err)
	}
	w.Add(100) // window full
	got := make(chan error, 1)
	go func() { got <- w.Wait(ctx, done) }()
	select {
	case err := <-got:
		t.Fatalf("Wait returned with the window full: %v", err)
	case <-time.After(50 * time.Millisecond):
	}
	w.Give(40)
	select {
	case err := <-got:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("Give did not wake the waiter")
	}
}

func TestWindow_ZeroSizeNeverWaits(t *testing.T) {
	w := proto.NewWindow(0)
	w.Add(1 << 30)
	if err := w.Wait(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
}

func TestWindow_WaitEndsOnDoneAndContext(t *testing.T) {
	w := proto.NewWindow(1)
	w.Add(1)
	done := make(chan struct{})
	close(done)
	if err := w.Wait(context.Background(), done); !errors.Is(err, proto.ErrStreamDone) {
		t.Fatalf("done: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := w.Wait(ctx, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("ctx: %v", err)
	}
}

func TestQueue_PutNeverWaitsAndRefusesOverMax(t *testing.T) {
	q := proto.NewQueue(1000)
	for i := 0; i < 3; i++ {
		if !q.Put(make([]byte, 300)) {
			t.Fatalf("put %d refused under the limit", i)
		}
	}
	if q.Put(make([]byte, 300)) {
		t.Fatal("put over the limit was taken")
	}
	// Tiny frames count as at least proto.MinFrameCost, so a flood of
	// one-byte frames cannot grow the queue without bound.
	q2 := proto.NewQueue(10 * proto.MinFrameCost)
	n := 0
	for q2.Put([]byte{1}) {
		n++
		if n > 1000 {
			t.Fatal("one-byte frames are not bounded")
		}
	}
	if n != 10 {
		t.Fatalf("took %d one-byte frames, want 10", n)
	}
}

func TestQueue_GetInOrderWaitsAndEnds(t *testing.T) {
	q := proto.NewQueue(1 << 20)
	done := make(chan struct{})
	ctx := context.Background()
	q.Put([]byte("a"))
	q.Put([]byte("b"))
	for _, want := range []string{"a", "b"} {
		p, err := q.Get(ctx, done)
		if err != nil || string(p) != want {
			t.Fatalf("Get = %q %v, want %q", p, err, want)
		}
	}
	got := make(chan string, 1)
	go func() { p, _ := q.Get(ctx, done); got <- string(p) }()
	time.Sleep(20 * time.Millisecond)
	q.Put([]byte("c"))
	select {
	case s := <-got:
		if s != "c" {
			t.Fatalf("got %q", s)
		}
	case <-time.After(time.Second):
		t.Fatal("Put did not wake Get")
	}
	close(done)
	if _, err := q.Get(ctx, done); !errors.Is(err, proto.ErrStreamDone) {
		t.Fatalf("after done: %v", err)
	}
}
