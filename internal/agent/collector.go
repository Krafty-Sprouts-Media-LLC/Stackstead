// System facts and resource samples, read with gopsutil.
package agent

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

// Version is the helper's version, reported in hello.
var Version = "dev"

// Collector reports facts about the server and samples its resource use.
type Collector interface {
	Hello() (proto.Hello, error)
	Sample(ctx context.Context) (proto.Metrics, error)
}

// SystemCollector reads the real machine.
type SystemCollector struct {
	diskPath string
	mu       sync.Mutex
	lastNet  time.Time
	lastRx   uint64
	lastTx   uint64
}

// NewSystemCollector measures disk use at diskPath ("" means the system disk).
func NewSystemCollector(diskPath string) *SystemCollector {
	if diskPath == "" {
		diskPath = "/"
		if runtime.GOOS == "windows" {
			diskPath = os.Getenv("SystemDrive") + `\`
		}
	}
	return &SystemCollector{diskPath: diskPath}
}

// Hello describes the machine.
func (c *SystemCollector) Hello() (proto.Hello, error) {
	h := proto.Hello{AgentVersion: Version, OS: runtime.GOOS, Arch: runtime.GOARCH, CPUCount: runtime.NumCPU()}
	if info, err := host.Info(); err == nil {
		h.Hostname = info.Hostname
		h.OSVersion = strings.TrimSpace(info.Platform + " " + info.PlatformVersion)
	} else {
		h.Hostname, _ = os.Hostname()
	}
	if vm, err := mem.VirtualMemory(); err == nil {
		h.MemTotalBytes = vm.Total
	}
	if du, err := disk.Usage(c.diskPath); err == nil {
		h.DiskTotalBytes = du.Total
	}
	h.SecurityUpdates = lookSecurityUpdates(context.Background())
	return h, nil
}

// Sample measures CPU (over one second), memory, disk, load and network rate.
// Parts that cannot be read on this system are left at zero.
func (c *SystemCollector) Sample(ctx context.Context) (proto.Metrics, error) {
	m := proto.Metrics{}
	if p, err := cpu.PercentWithContext(ctx, time.Second, false); err == nil && len(p) > 0 {
		m.CPUPct = p[0]
	}
	m.At = time.Now().UTC()
	if vm, err := mem.VirtualMemoryWithContext(ctx); err == nil {
		m.MemUsedBytes = vm.Used
	}
	if du, err := disk.UsageWithContext(ctx, c.diskPath); err == nil {
		m.DiskUsedBytes = du.Used
	}
	if l, err := load.AvgWithContext(ctx); err == nil {
		m.Load1, m.Load5, m.Load15 = l.Load1, l.Load5, l.Load15
	}
	if io, err := net.IOCountersWithContext(ctx, false); err == nil && len(io) > 0 {
		c.mu.Lock()
		now := time.Now()
		if !c.lastNet.IsZero() {
			secs := now.Sub(c.lastNet).Seconds()
			if secs > 0 && io[0].BytesRecv >= c.lastRx && io[0].BytesSent >= c.lastTx {
				m.NetRxBps = uint64(float64(io[0].BytesRecv-c.lastRx) * 8 / secs)
				m.NetTxBps = uint64(float64(io[0].BytesSent-c.lastTx) * 8 / secs)
			}
		}
		c.lastNet, c.lastRx, c.lastTx = now, io[0].BytesRecv, io[0].BytesSent
		c.mu.Unlock()
	}
	return m, nil
}
