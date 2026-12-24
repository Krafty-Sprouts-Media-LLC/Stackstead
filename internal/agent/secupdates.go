// Whether the server installs security updates by itself (#863): read from
// apt's own settings and its systemd timer, only looked at, never changed.
package agent

import (
	"context"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// aptTokens are the pieces of an apt configuration file: comments (left
// out), quoted values, braces, the ; that ends a setting, and names.
var aptTokens = regexp.MustCompile(`(?s)/\*.*?\*/|(?m)//[^\n]*$|(?m)#[^\n]*$|"[^"]*"|[{};]|[^\s{};"]+`)

// unattended reads one file's Unattended-Upgrade settings, in order, in both
// forms apt accepts: APT::Periodic::Unattended-Upgrade "1"; and the same
// inside blocks, APT { Periodic { Unattended-Upgrade "1"; }; }; (#1342). Names
// are compared as apt does, ignoring case.
func unattended(conf string) (values []string) {
	var in []string // the names of the blocks open now
	name := ""
	for _, t := range aptTokens.FindAllString(conf, -1) {
		switch {
		case strings.HasPrefix(t, "//"), strings.HasPrefix(t, "/*"), strings.HasPrefix(t, "#"):
		case t == "{":
			in, name = append(in, name), ""
		case t == "}":
			if len(in) > 0 {
				in = in[:len(in)-1]
			}
			name = ""
		case t == ";":
			name = ""
		case t[0] == '"':
			if strings.EqualFold(strings.Join(append(slices.Clone(in), name), "::"), "APT::Periodic::Unattended-Upgrade") {
				values = append(values, strings.Trim(t, `"`))
			}
		default:
			name = t
		}
	}
	return values
}

// securityUpdatesSetting is apt's Unattended-Upgrade setting as its
// configuration files give it: apt reads /etc/apt/apt.conf.d in name order and
// the last one to set it wins (02periodic, 20auto-upgrades, 50unattended-...).
// Never set means off.
func securityUpdatesSetting(confs []string) bool {
	on := false
	for _, conf := range confs {
		for _, v := range unattended(conf) {
			n, _ := strconv.Atoi(v)
			on = n > 0
		}
	}
	return on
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

// secHost is what readSecurityUpdates asks of the machine, so a test can
// answer for it.
type secHost struct {
	listDir func(dir string) ([]string, error)
	read    func(path string) ([]byte, error)
	exists  func(path string) bool
	run     func(ctx context.Context, name string, args ...string) ([]byte, error)
	now     func() time.Time
}

const aptConfDir = "/etc/apt/apt.conf.d"

// readSecurityUpdates looks at this server; nil when it cannot tell (not apt
// based, or no systemd). "On" is claimed only when all three are true: the
// unattended-upgrade program is installed, apt's setting turns it on (read
// from every apt.conf.d file), and the systemd timer that runs it is enabled
// (not disabled, not masked). A next run already past is left out.
func readSecurityUpdates(ctx context.Context, h secHost) *proto.SecurityUpdates {
	names, err := h.listDir(aptConfDir)
	if err != nil {
		return nil
	}
	sort.Strings(names)
	var confs []string
	for _, n := range names {
		if b, err := h.read(aptConfDir + "/" + n); err == nil {
			confs = append(confs, string(b))
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	state, _ := h.run(ctx, "systemctl", "is-enabled", "apt-daily-upgrade.timer")
	word := strings.TrimSpace(string(state))
	if word == "" {
		return nil // no systemd, or it did not answer: cannot tell
	}
	out := &proto.SecurityUpdates{On: h.exists("/usr/bin/unattended-upgrade") && securityUpdatesSetting(confs) && word == "enabled"}
	if out.On {
		if b, err := h.run(ctx, "systemctl", "show", "--timestamp=unix", "-p", "NextElapseUSecRealtime", "apt-daily-upgrade.timer"); err == nil {
			if at := nextRun(string(b)); at != nil && at.After(h.now()) {
				out.NextAt = at
			}
		}
	}
	return out
}

// lookSecurityUpdates is what a hello asks; a test swaps it.
var lookSecurityUpdates = securityUpdates

// securityUpdates is readSecurityUpdates on this machine; nil off Linux.
func securityUpdates(ctx context.Context) *proto.SecurityUpdates {
	if runtime.GOOS != "linux" {
		return nil
	}
	return readSecurityUpdates(ctx, secHost{
		listDir: func(dir string) ([]string, error) {
			es, err := os.ReadDir(dir)
			var out []string
			for _, e := range es {
				if !e.IsDir() {
					out = append(out, e.Name())
				}
			}
			return out, err
		},
		read:   os.ReadFile,
		exists: func(p string) bool { _, err := os.Stat(p); return err == nil },
		run: func(ctx context.Context, name string, args ...string) ([]byte, error) {
			// Output keeps what the command printed when it exits non-zero:
			// "disabled" and "masked" come with a failing exit.
			return exec.CommandContext(ctx, name, args...).Output()
		},
		now: time.Now,
	})
}
