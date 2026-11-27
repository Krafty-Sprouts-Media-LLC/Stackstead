// Tests for the server's own firewall check (issue 456): the helper opens
// 80/tcp, 443/tcp and 443/udp in an active ufw, never anything else, and
// reports other firewalls without touching them.
package agent

import (
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// fakeHost answers commands like a server would and records every call.
type fakeHost struct {
	answers map[string]string // "ufw status" -> output
	fail    map[string]error
	calls   []string
}

func (f *fakeHost) run(_ context.Context, name string, args ...string) (string, error) {
	cmd := strings.Join(append([]string{name}, args...), " ")
	f.calls = append(f.calls, cmd)
	if err, ok := f.fail[cmd]; ok {
		return "", err
	}
	if out, ok := f.answers[cmd]; ok {
		return out, nil
	}
	return "", exec.ErrNotFound
}

// changes returns the calls that change the firewall.
func (f *fakeHost) changes() []string {
	var out []string
	for _, c := range f.calls {
		if strings.HasPrefix(c, "ufw ") && c != "ufw status" {
			out = append(out, c)
		}
	}
	return out
}

const ufwSSHOnly = `Status: active

To                         Action      From
--                         ------      ----
22/tcp                     ALLOW       Anywhere
22/tcp (v6)                ALLOW       Anywhere (v6)
`

var fwNow = time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC)

func check(f *fakeHost) proto.Firewall {
	return CheckFirewall(context.Background(), f.run, fwNow, "")
}

func TestFirewallUFWWithOnlySSHGetsTheThreeRules(t *testing.T) {
	f := &fakeHost{answers: map[string]string{"ufw status": ufwSSHOnly}}
	for _, r := range webRules {
		f.answers["ufw allow "+r+" comment Stackstead web proxy"] = "Rule added\nRule added (v6)"
	}
	got := check(f)
	want := []string{
		"ufw allow 80/tcp comment Stackstead web proxy",
		"ufw allow 443/tcp comment Stackstead web proxy",
		"ufw allow 443/udp comment Stackstead web proxy",
	}
	if !slices.Equal(f.changes(), want) {
		t.Fatalf("changes = %q, want %q", f.changes(), want)
	}
	if got.Kind != proto.FirewallUFW || got.Closed || !slices.Equal(got.Opened, []string{"80/tcp", "443/tcp", "443/udp"}) || !got.CheckedAt.Equal(fwNow) {
		t.Fatalf("report = %+v", got)
	}
}

func TestFirewallUFWInactiveIsLeftAlone(t *testing.T) {
	f := &fakeHost{answers: map[string]string{"ufw status": "Status: inactive\n"}}
	got := check(f)
	if len(f.changes()) != 0 {
		t.Fatalf("changed an inactive ufw: %q", f.changes())
	}
	if got.Kind != "" || got.Closed || len(got.Opened) != 0 {
		t.Fatalf("report = %+v", got)
	}
}

func TestFirewallExistingRulesAreNotDuplicated(t *testing.T) {
	status := `Status: active

To                         Action      From
--                         ------      ----
22/tcp                     ALLOW       Anywhere
80,443/tcp                 ALLOW       Anywhere                   # web
443                        ALLOW       Anywhere
22/tcp (v6)                ALLOW       Anywhere (v6)
`
	f := &fakeHost{answers: map[string]string{"ufw status": status}}
	got := check(f)
	if len(f.changes()) != 0 {
		t.Fatalf("added a rule that already exists: %q", f.changes())
	}
	if got.Kind != proto.FirewallUFW || got.Closed || len(got.Opened) != 0 {
		t.Fatalf("report = %+v", got)
	}
}

func TestFirewallOnlyMissingRulesAreAdded(t *testing.T) {
	status := ufwSSHOnly + "80/tcp                     ALLOW       Anywhere\n"
	f := &fakeHost{answers: map[string]string{"ufw status": status,
		"ufw allow 443/tcp comment Stackstead web proxy": "Rule added",
		"ufw allow 443/udp comment Stackstead web proxy": "Rule added"}}
	got := check(f)
	if !slices.Equal(got.Opened, []string{"443/tcp", "443/udp"}) || got.Closed {
		t.Fatalf("report = %+v, changes %q", got, f.changes())
	}
}

// #557: a port the owner limits to some addresses (Cloudflare's, say) is
// theirs: it is never opened to everyone; the other ports still are.
func TestFirewallRuleLimitedToSomeAddressesIsLeftAlone(t *testing.T) {
	status := ufwSSHOnly + "80/tcp                     ALLOW       173.245.48.0/20\n" +
		"443/tcp                    ALLOW       173.245.48.0/20\n"
	f := &fakeHost{answers: map[string]string{"ufw status": status}}
	for _, r := range webRules {
		f.answers["ufw allow "+r+" comment Stackstead web proxy"] = "Rule added"
	}
	got := check(f)
	if slices.Contains(got.Opened, "80/tcp") || slices.Contains(got.Opened, "443/tcp") {
		t.Fatalf("opened a port the owner limited: %q", got.Opened)
	}
	if !strings.Contains(got.Detail, "173.245.48.0/20") || got.Closed {
		t.Fatalf("detail = %q closed = %v", got.Detail, got.Closed)
	}
}

// #557: the rules are added once; one the owner removed is not put back.
func TestFirewallAddsOnlyOnce(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "ufw-web-rules")
	f := &fakeHost{answers: map[string]string{"ufw status": ufwSSHOnly}}
	for _, r := range webRules {
		f.answers["ufw allow "+r+" comment Stackstead web proxy"] = "Rule added"
	}
	if got := CheckFirewall(context.Background(), f.run, fwNow, marker); len(got.Opened) != 3 {
		t.Fatalf("first start opened %q", got.Opened)
	}
	f.calls = nil // the owner removed them since
	got := CheckFirewall(context.Background(), f.run, fwNow, marker)
	if len(f.changes()) != 0 || !got.Closed || !strings.Contains(got.Detail, "not put back") {
		t.Fatalf("second start changed %v, report %+v", f.changes(), got)
	}
}

func TestFirewallDenyRuleIsLeftAndReported(t *testing.T) {
	status := ufwSSHOnly + "80/tcp                     DENY        Anywhere\n"
	f := &fakeHost{answers: map[string]string{"ufw status": status}}
	for _, r := range webRules {
		f.answers["ufw allow "+r+" comment Stackstead web proxy"] = "Rule added"
	}
	got := check(f)
	for _, c := range f.changes() {
		if strings.Contains(c, "delete") || strings.Contains(c, "deny") {
			t.Fatalf("touched another rule: %q", c)
		}
	}
	if !got.Closed || !strings.Contains(got.Detail, "80/tcp") {
		t.Fatalf("report = %+v", got)
	}
}

func TestFirewallFailedRuleIsReported(t *testing.T) {
	f := &fakeHost{answers: map[string]string{"ufw status": ufwSSHOnly},
		fail: map[string]error{"ufw allow 80/tcp comment Stackstead web proxy": errors.New("exit status 1")}}
	f.answers["ufw allow 443/tcp comment Stackstead web proxy"] = "Rule added"
	f.answers["ufw allow 443/udp comment Stackstead web proxy"] = "Rule added"
	got := check(f)
	if !got.Closed || !slices.Equal(got.Opened, []string{"443/tcp", "443/udp"}) || !strings.Contains(got.Detail, "80/tcp") {
		t.Fatalf("report = %+v", got)
	}
}

func TestFirewallNeverTouchesSSH(t *testing.T) {
	f := &fakeHost{answers: map[string]string{"ufw status": ufwSSHOnly}}
	for _, r := range webRules {
		f.answers["ufw allow "+r+" comment Stackstead web proxy"] = "Rule added"
	}
	check(f)
	for _, c := range f.changes() {
		if strings.Contains(c, "22") || strings.Contains(c, "disable") || strings.Contains(c, "delete") || strings.Contains(c, "reset") {
			t.Fatalf("changed something beyond the three rules: %q", c)
		}
	}
}

func TestFirewallFirewalldIsReportedNotChanged(t *testing.T) {
	f := &fakeHost{answers: map[string]string{
		"systemctl is-active firewalld": "active",
		"firewall-cmd --list-all":       "public (active)\n  services: dhcpv6-client ssh\n  ports: \n",
	}}
	got := check(f)
	if len(f.changes()) != 0 || slices.ContainsFunc(f.calls, func(c string) bool { return strings.Contains(c, "--add") }) {
		t.Fatalf("changed firewalld: %q", f.calls)
	}
	if got.Kind != proto.FirewallFirewalld || !got.Closed || got.Detail == "" {
		t.Fatalf("report = %+v", got)
	}
}

func TestFirewallFirewalldAllowingWebIsNotClosed(t *testing.T) {
	f := &fakeHost{answers: map[string]string{
		"systemctl is-active firewalld": "active",
		"firewall-cmd --list-all":       "public (active)\n  services: http https ssh\n  ports: 443/udp\n",
	}}
	got := check(f)
	if got.Kind != proto.FirewallFirewalld || got.Closed {
		t.Fatalf("report = %+v", got)
	}
}

func TestFirewallNftablesDroppingWebIsReported(t *testing.T) {
	ruleset := `table inet filter {
	chain input {
		type filter hook input priority filter; policy drop;
		ct state established,related accept
		tcp dport 22 accept
	}
}
`
	f := &fakeHost{answers: map[string]string{"nft list ruleset": ruleset}}
	got := check(f)
	if got.Kind != proto.FirewallNftables || !got.Closed {
		t.Fatalf("report = %+v", got)
	}
}

func TestFirewallNftablesAcceptingWebIsNotClosed(t *testing.T) {
	ruleset := `table inet filter {
	chain input {
		type filter hook input priority filter; policy drop;
		tcp dport { 22, 80, 443 } accept
		udp dport 443 counter packets 0 bytes 0 accept
	}
}
`
	f := &fakeHost{answers: map[string]string{"nft list ruleset": ruleset}}
	got := check(f)
	if got.Closed {
		t.Fatalf("report = %+v", got)
	}
}

func TestFirewallNothingFound(t *testing.T) {
	f := &fakeHost{answers: map[string]string{}}
	got := check(f)
	if got.Kind != "" || got.Closed || !got.CheckedAt.Equal(fwNow) {
		t.Fatalf("report = %+v", got)
	}
}
