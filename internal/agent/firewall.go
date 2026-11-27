// The server's own firewall (issue 456). Some providers ship ufw switched on
// with only SSH allowed, so the web proxy listens on 80 and 443 but no
// visitor reaches it. When the helper starts (after joining, and after each
// update) it looks: in an active ufw it adds exactly three rules, 80/tcp,
// 443/tcp and 443/udp, when they are missing. It never turns ufw off, never
// removes or changes another rule, and never touches SSH's rule (the
// owner's OK, 2026-11-24, covers exactly that). Any other firewall
// (firewalld, nftables rules) is reported to the control server, unchanged,
// so the dashboard can say in words what to open.
package agent

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// RunCommand runs a command on the server and returns its output.
type RunCommand func(ctx context.Context, name string, args ...string) (string, error)

// ExecCommand is RunCommand on the real system.
func ExecCommand(ctx context.Context, name string, args ...string) (string, error) {
	out, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	if err != nil {
		return string(out), fmt.Errorf("%s %s: %w: %s", name, strings.Join(args, " "), err, bytes.TrimSpace(out))
	}
	return string(out), nil
}

// webRules are the only rules the helper ever adds, in this order: plain
// web, secure web, and secure web over HTTP/3.
var webRules = []string{"80/tcp", "443/tcp", "443/udp"}

// webRuleComment marks the rules in ufw so a person can see who added them.
const webRuleComment = "Stackstead web proxy"

// CheckFirewall looks at the server's own firewall and, in an active ufw
// only, adds the web rules that are missing, once: marker (a file, "" for
// none) remembers that it did, so a rule the owner removed afterwards is
// never put back (#557). It never fails: what it could not do is in the
// report.
func CheckFirewall(ctx context.Context, run RunCommand, now time.Time, marker string) proto.Firewall {
	fw := proto.Firewall{CheckedAt: now.UTC()}
	if out, err := run(ctx, "ufw", "status"); err == nil && ufwActive(out) {
		fw.Kind = proto.FirewallUFW
		done := marker != "" && fileExists(marker)
		openUFW(ctx, run, out, &fw, !done)
		if !done && marker != "" && len(fw.Opened) > 0 {
			_ = os.WriteFile(marker, []byte(now.UTC().Format(time.RFC3339)+" "+strings.Join(fw.Opened, " ")+"\n"), 0o600)
		}
		return fw
	}
	if out, err := run(ctx, "systemctl", "is-active", "firewalld"); err == nil && strings.TrimSpace(out) == "active" {
		fw.Kind = proto.FirewallFirewalld
		list, err := run(ctx, "firewall-cmd", "--list-all")
		if err != nil || !firewalldAllowsWeb(list) {
			fw.Closed = true
			fw.Detail = "firewalld is on and does not allow http and https (ports 80 and 443). Stackstead does not change firewalld."
		}
		return fw
	}
	if out, err := run(ctx, "nft", "list", "ruleset"); err == nil && nftDropsInput(out) {
		fw.Kind = proto.FirewallNftables
		if missing := nftMissing(out); len(missing) > 0 {
			fw.Closed = true
			fw.Detail = "nftables drops incoming traffic and has no rule accepting " + strings.Join(missing, " and ") + ". Stackstead does not change nftables rules."
		}
	}
	return fw
}

// openUFW adds each web rule ufw does not already allow from anywhere, and
// notes a deny rule it leaves in place. A port the owner already has a rule
// for, from any source (only Cloudflare's addresses, say), is theirs: it is
// never opened to everyone (#557). add false only reports.
func openUFW(ctx context.Context, run RunCommand, status string, fw *proto.Firewall, add bool) {
	rules := parseUFW(status)
	limited := parseUFWLimited(status)
	var problems []string
	for _, want := range webRules {
		port, proto, _ := strings.Cut(want, "/")
		n, _ := strconv.Atoi(port)
		if _, ok := firstMatch(rules, n, proto); !ok {
			if r, ok := firstMatch(limited, n, proto); ok {
				problems = append(problems, fmt.Sprintf("ufw has its own rule for %s (%s %s), so Stackstead leaves that port as it is", want, strings.ToLower(r.action), r.from))
				continue
			}
			if !add {
				problems = append(problems, fmt.Sprintf("ufw does not allow %s; Stackstead added it once and it was removed since, so it is not put back", want))
				fw.Closed = fw.Closed || proto == "tcp"
				continue
			}
		}
		if r, ok := firstMatch(rules, n, proto); ok {
			if r.action != "ALLOW" {
				problems = append(problems, fmt.Sprintf("a %s rule for %s comes first in ufw, so that port stays closed (Stackstead does not change other rules)", strings.ToLower(r.action), want))
				fw.Closed = fw.Closed || proto == "tcp"
			}
			continue
		}
		if _, err := run(ctx, "ufw", "allow", want, "comment", webRuleComment); err != nil {
			problems = append(problems, fmt.Sprintf("could not add the ufw rule for %s (%v)", want, err))
			fw.Closed = fw.Closed || proto == "tcp"
			continue
		}
		fw.Opened = append(fw.Opened, want)
	}
	if len(problems) > 0 {
		d := strings.Join(problems, "; ") + "."
		fw.Detail = strings.ToUpper(d[:1]) + d[1:]
	}
}

// ufwActive reports whether `ufw status` says the firewall is on.
func ufwActive(status string) bool {
	for line := range strings.Lines(status) {
		if v, ok := strings.CutPrefix(strings.TrimSpace(line), "Status:"); ok {
			return strings.TrimSpace(v) == "active"
		}
	}
	return false
}

// ufwRule is one IPv4 line of `ufw status`.
type ufwRule struct {
	to     string // "80/tcp", "80,443/tcp", "443", "8000:8100/tcp"
	action string // ALLOW, DENY, REJECT, LIMIT
	from   string // "Anywhere", "173.245.48.0/20", ...
}

// ufwLine is a rule line: To, Action (with an optional IN), From, comment.
var ufwLine = regexp.MustCompile(`^(\S+)\s+(ALLOW|DENY|REJECT|LIMIT)(?: IN)?\s+(.+?)\s*(?:#.*)?$`)

// parseUFW returns the IPv4 rules that apply to traffic from anywhere, in
// order. Rules for one address, one interface or an application profile
// are left out: they do not open the port for every visitor.
func parseUFW(status string) []ufwRule {
	var out []ufwRule
	for line := range strings.Lines(status) {
		m := ufwLine.FindStringSubmatch(strings.TrimSpace(line))
		if m == nil || m[3] != "Anywhere" {
			continue
		}
		out = append(out, ufwRule{to: m[1], action: m[2], from: m[3]})
	}
	return out
}

// parseUFWLimited returns the IPv4 rules for some sources only (an address,
// a range): rules the owner made to decide who reaches a port.
func parseUFWLimited(status string) []ufwRule {
	var out []ufwRule
	for line := range strings.Lines(status) {
		m := ufwLine.FindStringSubmatch(strings.TrimSpace(line))
		if m == nil || strings.HasPrefix(m[3], "Anywhere") || strings.Contains(m[1], "(v6)") {
			continue
		}
		out = append(out, ufwRule{to: m[1], action: m[2], from: m[3]})
	}
	return out
}

// firstMatch returns the first rule that covers port/proto: ufw uses the
// first rule that matches.
func firstMatch(rules []ufwRule, port int, proto string) (ufwRule, bool) {
	for _, r := range rules {
		if covers(r.to, port, proto) {
			return r, true
		}
	}
	return ufwRule{}, false
}

// covers reports whether a ufw "To" field ("80,443/tcp", "443", "80:90")
// includes port over proto.
func covers(to string, port int, proto string) bool {
	ports, p, hasProto := strings.Cut(to, "/")
	if hasProto && p != proto {
		return false
	}
	for part := range strings.SplitSeq(ports, ",") {
		lo, hi, isRange := strings.Cut(part, ":")
		a, err := strconv.Atoi(lo)
		if err != nil {
			return false // a name, not a port
		}
		b := a
		if isRange {
			if b, err = strconv.Atoi(hi); err != nil {
				return false
			}
		}
		if port >= a && port <= b {
			return true
		}
	}
	return false
}

// firewalldAllowsWeb reports whether `firewall-cmd --list-all` allows plain
// and secure web, by service or by port.
func firewalldAllowsWeb(list string) bool {
	var services, ports []string
	for line := range strings.Lines(list) {
		k, v, ok := strings.Cut(strings.TrimSpace(line), ":")
		if !ok {
			continue
		}
		switch k {
		case "services":
			services = strings.Fields(v)
		case "ports":
			ports = strings.Fields(v)
		}
	}
	http := slices.Contains(services, "http") || slices.Contains(ports, "80/tcp")
	https := slices.Contains(services, "https") || slices.Contains(ports, "443/tcp")
	return http && https
}

// nftDropsInput reports whether a chain on the input hook drops by default.
func nftDropsInput(ruleset string) bool {
	for line := range strings.Lines(ruleset) {
		l := strings.TrimSpace(line)
		if strings.Contains(l, "hook input") && strings.Contains(l, "policy drop") {
			return true
		}
	}
	return false
}

// nftAccept is a rule accepting tcp ports: `tcp dport 80 ... accept` or
// `tcp dport { 22, 80, 443 } ... accept`.
var nftAccept = regexp.MustCompile(`tcp dport (\{[^}]*\}|\d+\b).*\baccept\b`)

// nftMissing returns the web ports ("port 80", "port 443") no rule accepts.
func nftMissing(ruleset string) []string {
	accepted := map[int]bool{}
	for line := range strings.Lines(ruleset) {
		m := nftAccept.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		for f := range strings.SplitSeq(strings.Trim(m[1], "{} "), ",") {
			if n, err := strconv.Atoi(strings.TrimSpace(f)); err == nil {
				accepted[n] = true
			}
		}
	}
	var out []string
	for _, p := range []int{80, 443} {
		if !accepted[p] {
			out = append(out, "port "+strconv.Itoa(p))
		}
	}
	return out
}
