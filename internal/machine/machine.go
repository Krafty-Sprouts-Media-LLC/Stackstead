// Package machine reads the machine it runs on: what it is (processors,
// memory, disk) and how busy it is (CPU, memory, disk, load, network). The
// helper reports these for each server, and the control server measures its
// own machine with the same code (#827), so both pages say the same thing.
package machine

import (
	"context"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"

	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/host"
	"github.com/shirou/gopsutil/v4/load"
	"github.com/shirou/gopsutil/v4/mem"
	"github.com/shirou/gopsutil/v4/net"
)

// Facts is what the machine is. Parts that cannot be read are left empty.
type Facts struct {
	Hostname       string `json:"hostname"`
	OS             string `json:"os"`
	OSVersion      string `json:"osVersion"`
	Arch           string `json:"arch"`
	CPUCount       int    `json:"cpuCount"`
	MemTotalBytes  uint64 `json:"memTotalBytes"`
	DiskTotalBytes uint64 `json:"diskTotalBytes"`
}

// Sampler reads the machine; it keeps the last network counters, so the
// network rate is the average since the last sample.
type Sampler struct {
	diskPath string
	mu       sync.Mutex
	lastNet  time.Time
	lastRx   uint64
	lastTx   uint64
}

// NewSampler measures disk use at diskPath ("" means the system disk).
func NewSampler(diskPath string) *Sampler {
	if diskPath == "" {
		diskPath = "/"
		if runtime.GOOS == "windows" {
			diskPath = os.Getenv("SystemDrive") + `\`
		}
	}
	return &Sampler{diskPath: diskPath}
}

// Facts describes the machine.
func (s *Sampler) Facts() Facts {
	f := Facts{OS: runtime.GOOS, Arch: runtime.GOARCH, CPUCount: runtime.NumCPU()}
	if info, err := host.Info(); err == nil {
		f.Hostname = info.Hostname
		f.OSVersion = strings.TrimSpace(info.Platform + " " + info.PlatformVersion)
	} else {
		f.Hostname, _ = os.Hostname()
	}
	if vm, err := mem.VirtualMemory(); err == nil {
		f.MemTotalBytes = vm.Total
	}
	if du, err := disk.Usage(s.diskPath); err == nil {
		f.DiskTotalBytes = du.Total
	}
	return f
}

// Sample measures CPU (over one second), memory, disk, load and network rate.
// Parts that cannot be read on this system are left at zero; the first
// sample has no network rate (there is nothing to compare it with yet).
func (s *Sampler) Sample(ctx context.Context) proto.Metrics {
	m := proto.Metrics{}
	if p, err := cpu.PercentWithContext(ctx, time.Second, false); err == nil && len(p) > 0 {
		m.CPUPct = p[0]
	}
	m.At = time.Now().UTC()
	if vm, err := mem.VirtualMemoryWithContext(ctx); err == nil {
		m.MemUsedBytes = vm.Used
	}
	if du, err := disk.UsageWithContext(ctx, s.diskPath); err == nil {
		m.DiskUsedBytes = du.Used
	}
	if l, err := load.AvgWithContext(ctx); err == nil {
		m.Load1, m.Load5, m.Load15 = l.Load1, l.Load5, l.Load15
	}
	if io, err := net.IOCountersWithContext(ctx, false); err == nil && len(io) > 0 {
		s.mu.Lock()
		now := time.Now()
		if !s.lastNet.IsZero() {
			secs := now.Sub(s.lastNet).Seconds()
			if secs > 0 && io[0].BytesRecv >= s.lastRx && io[0].BytesSent >= s.lastTx {
				m.NetRxBps = uint64(float64(io[0].BytesRecv-s.lastRx) * 8 / secs)
				m.NetTxBps = uint64(float64(io[0].BytesSent-s.lastTx) * 8 / secs)
			}
		}
		s.lastNet, s.lastRx, s.lastTx = now, io[0].BytesRecv, io[0].BytesSent
		s.mu.Unlock()
	}
	return m
}
