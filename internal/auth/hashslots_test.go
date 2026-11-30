package auth

import (
	"errors"
	"sync"
	"testing"
	"time"
)

// #45: each password hash takes 64 MiB, so only a few run at once. With
// every slot taken, another waits briefly and then says it is busy, instead
// of starting one more: a flood of sign-ins cannot exhaust the memory.
func TestPasswordHashingIsBounded(t *testing.T) {
	old := hashWait
	hashWait = 50 * time.Millisecond
	defer func() { hashWait = old }()
	stored := mustHash(t)

	var held []func()
	for range cap(hashSlots) {
		release, err := takeHashSlot()
		if err != nil {
			t.Fatalf("a free slot was refused: %v", err)
		}
		held = append(held, release)
	}
	if _, err := HashPassword("a long enough password"); !errors.Is(err, ErrBusy) {
		t.Fatalf("hashing with every slot taken = %v, want ErrBusy", err)
	}
	if _, err := VerifyPassword(stored, "a long enough password"); !errors.Is(err, ErrBusy) {
		t.Fatalf("checking with every slot taken = %v, want ErrBusy", err)
	}
	for _, r := range held {
		r()
	}
	if _, err := HashPassword("a long enough password"); err != nil {
		t.Fatalf("hashing once slots are free = %v", err)
	}
}

// Slots come back after each run, also when many run at once.
func TestPasswordHashingReleasesItsSlot(t *testing.T) {
	h := mustHash(t)
	var wg sync.WaitGroup
	for range 3 * cap(hashSlots) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = VerifyPassword(h, "a long enough password")
		}()
	}
	wg.Wait()
	if n := len(hashSlots); n != 0 {
		t.Fatalf("%d slots still held after every run ended", n)
	}
}

var preHashed string

func mustHash(t *testing.T) string {
	t.Helper()
	if preHashed == "" {
		h, err := HashPassword("a long enough password")
		if err != nil {
			t.Fatal(err)
		}
		preHashed = h
	}
	return preHashed
}

// #1073 review: with every ordinary slot taken by strangers, a sign-in from
// an address its account used before still gets the reserved slot.
func TestKnownAddressGetsTheReservedSlot(t *testing.T) {
	old := hashWait
	hashWait = 50 * time.Millisecond
	defer func() { hashWait = old }()
	stored := mustHash(t)
	var held []func()
	for range cap(hashSlots) {
		r, err := takeHashSlot()
		if err != nil {
			t.Fatal(err)
		}
		held = append(held, r)
	}
	defer func() {
		for _, r := range held {
			r()
		}
	}()
	if _, err := VerifyPasswordFrom(stored, "a long enough password", false); !errors.Is(err, ErrBusy) {
		t.Fatalf("a stranger with every slot taken = %v, want ErrBusy", err)
	}
	if ok, err := VerifyPasswordFrom(stored, "a long enough password", true); err != nil || !ok {
		t.Fatalf("a known address with every ordinary slot taken = %v %v, want a check", ok, err)
	}
}
