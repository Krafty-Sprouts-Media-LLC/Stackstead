package proto_test

import (
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func TestLiveness_BusyIsNeverDead(t *testing.T) {
	l := proto.NewLiveness()
	l.Got() // handling something, however long
	time.Sleep(30 * time.Millisecond)
	if l.Dead(10 * time.Millisecond) {
		t.Fatal("a busy read loop counted as a dead connection")
	}
}

func TestLiveness_QuietAndWaitingIsDead(t *testing.T) {
	l := proto.NewLiveness()
	l.Waiting()
	if l.Dead(time.Second) {
		t.Fatal("dead right after starting")
	}
	time.Sleep(30 * time.Millisecond)
	if !l.Dead(10 * time.Millisecond) {
		t.Fatal("nothing arrived and the loop waited, yet not dead")
	}
	l.Got()
	l.Waiting()
	if l.Dead(10 * time.Millisecond) {
		t.Fatal("something just arrived, yet dead")
	}
}
