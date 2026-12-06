// System facts and resource samples, read by package machine.
package agent

import (
	"context"
	"os"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/machine"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// Version is the helper's version, reported in hello.
var Version = "dev"

// Collector reports facts about the server and samples its resource use.
type Collector interface {
	Hello() (proto.Hello, error)
	Sample(ctx context.Context) (proto.Metrics, error)
}

// SystemCollector reads the real machine (package machine).
type SystemCollector struct {
	m *machine.Sampler
}

// NewSystemCollector measures disk use at diskPath ("" means the system disk).
func NewSystemCollector(diskPath string) *SystemCollector {
	return &SystemCollector{m: machine.NewSampler(diskPath)}
}

// Hello describes the machine.
func (c *SystemCollector) Hello() (proto.Hello, error) {
	f := c.m.Facts()
	h := proto.Hello{AgentVersion: Version, Hostname: f.Hostname, OS: f.OS, OSVersion: f.OSVersion, Arch: f.Arch,
		CPUCount: f.CPUCount, MemTotalBytes: f.MemTotalBytes, DiskTotalBytes: f.DiskTotalBytes}
	h.SecurityUpdates = lookSecurityUpdates(context.Background())
	h.ControlMachine = onControlMachine()
	return h, nil
}

// Sample measures CPU (over one second), memory, disk, load and network rate.
// Parts that cannot be read on this system are left at zero.
func (c *SystemCollector) Sample(ctx context.Context) (proto.Metrics, error) {
	return c.m.Sample(ctx), nil
}

// ControlSettingsPath is where the control server keeps its own settings
// (the database password and the key that opens every secret).
var ControlSettingsPath = "/etc/stackstead/brain.env"

// onControlMachine says whether this helper runs on the machine that also
// runs the control server: its settings file is there. A shell on such a
// machine reaches the whole installation, so its server terminal is for
// instance admins only (#1445).
func onControlMachine() bool {
	_, err := os.Stat(ControlSettingsPath)
	return err == nil
}
