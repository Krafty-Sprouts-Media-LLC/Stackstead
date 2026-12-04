// Tests for reading the machine: what it is, and a sample of how busy it is.
package machine_test

import (
	"context"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/machine"
)

func TestFactsAndSample(t *testing.T) {
	s := machine.NewSampler("")
	f := s.Facts()
	if f.CPUCount < 1 || f.MemTotalBytes == 0 || f.Arch == "" {
		t.Fatalf("facts = %+v", f)
	}
	m := s.Sample(context.Background())
	if m.At.IsZero() || m.MemUsedBytes == 0 || m.MemUsedBytes > f.MemTotalBytes {
		t.Fatalf("sample = %+v (of %d)", m, f.MemTotalBytes)
	}
	// The first sample has nothing to compare the network with: no rate, never a guess.
	if m.NetRxBps != 0 || m.NetTxBps != 0 {
		t.Fatalf("first sample has a network rate: %+v", m)
	}
}
