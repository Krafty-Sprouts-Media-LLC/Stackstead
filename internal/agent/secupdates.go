// Whether the server installs security updates by itself (#863): read from
// apt's own settings and its systemd timer, only looked at, never changed.
package agent

import (
	"context"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

var unattendedRE = regexp.MustCompile(`(?m)^\s*APT::Periodic::Unattended-Upgrade\s+"(\d+)"`)

// securityUpdatesOn reads /etc/apt/apt.conf.d/20auto-upgrades: on when
// Unattended-Upgrade is set to a number above 0. It reports ok false when the
// file is not there (not an apt-based server, or the package is not set up).
func securityUpdatesOn(conf string) (on, ok bool) {
	m := unattendedRE.FindStringSubmatch(conf)
	if m == nil {
		return false, true
	}
	n, _ := strconv.Atoi(m[1])
	return n > 0, true
}

// nextRun reads the unix time `systemctl show --timestamp=unix` gives for a
// timer ("@1796363652"); nil when it is not one (an older systemd).
func nextRun(show string) *time.Time {
	v := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(show), "NextElapseUSecRealtime="))
	v = strings.TrimPrefix(v, "@")
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil || n <= 0 {
		return nil
	}
	t := time.Unix(n, 0).UTC()
	return &t
}

// readSecurityUpdates looks at this server; nil when it cannot tell. run
// runs a command and returns its output.
func readSecurityUpdates(ctx context.Context, read func(string) ([]byte, error), run func(context.Context, string, ...string) ([]byte, error)) *proto.SecurityUpdates {
	raw, err := read("/etc/apt/apt.conf.d/20auto-upgrades")
	if err != nil {
		return nil
	}
	on, ok := securityUpdatesOn(string(raw))
	if !ok {
		return nil
	}
	out := &proto.SecurityUpdates{On: on}
	if on {
		ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		if b, err := run(ctx, "systemctl", "show", "--timestamp=unix", "-p", "NextElapseUSecRealtime", "apt-daily-upgrade.timer"); err == nil {
			out.NextAt = nextRun(string(b))
		}
	}
	return out
}

// securityUpdates is readSecurityUpdates on this machine; nil off Linux.
func securityUpdates(ctx context.Context) *proto.SecurityUpdates {
	if runtime.GOOS != "linux" {
		return nil
	}
	return readSecurityUpdates(ctx, os.ReadFile, func(ctx context.Context, name string, args ...string) ([]byte, error) {
		return exec.CommandContext(ctx, name, args...).Output()
	})
}
