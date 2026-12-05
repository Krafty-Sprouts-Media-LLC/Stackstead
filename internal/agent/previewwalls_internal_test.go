package agent

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

// fakeTables is iptables in memory: chains of rules as -S prints them.
type fakeTables struct {
	chains   map[string][]string
	restores int
	calls    []string
	failIns  bool
}

func newFakeTables() *fakeTables {
	return &fakeTables{chains: map[string][]string{"DOCKER-USER": {"-N DOCKER-USER"}, "INPUT": {"-P INPUT ACCEPT"}}}
}

func (t *fakeTables) run(_ context.Context, name string, args ...string) (string, error) {
	t.calls = append(t.calls, name+" "+strings.Join(args, " "))
	if name != "iptables" || len(args) < 3 || args[0] != "-w" {
		return "", errors.New("unexpected command")
	}
	op, chain, rest := args[1], args[2], args[3:]
	rules, ok := t.chains[chain]
	switch op {
	case "-S":
		if !ok {
			return "", errors.New("no chain")
		}
		return strings.Join(rules, "\n") + "\n", nil
	case "-C":
		if ok && slices.Contains(rules, "-A "+chain+" "+strings.Join(rest, " ")) {
			return "", nil
		}
		return "", errors.New("no rule")
	case "-I":
		if t.failIns || !ok {
			return "", errors.New("can't insert")
		}
		t.chains[chain] = append(rules, "-A "+chain+" "+strings.Join(rest[1:], " "))
		return "", nil
	case "-D":
		r := "-A " + chain + " " + strings.Join(rest, " ")
		if i := slices.Index(rules, r); i >= 0 {
			t.chains[chain] = slices.Delete(rules, i, i+1)
			return "", nil
		}
		return "", errors.New("no rule")
	case "-F":
		if ok {
			t.chains[chain] = rules[:1]
		}
		return "", nil
	case "-X":
		delete(t.chains, chain)
		return "", nil
	}
	return "", errors.New("unexpected op")
}

func (t *fakeTables) restore(_ context.Context, input string) error {
	t.restores++
	for _, l := range strings.Split(input, "\n") {
		switch {
		case strings.HasPrefix(l, ":"):
			c := strings.Fields(l[1:])[0]
			t.chains[c] = []string{"-N " + c}
		case strings.HasPrefix(l, "-A "):
			c := strings.Fields(l)[1]
			t.chains[c] = append(t.chains[c], l)
		}
	}
	return nil
}

func TestPreviewRules(t *testing.T) {
	fwd, in, err := previewRules("ss-pv-0a1b2c3d", "172.30.4.0/24")
	if err != nil {
		t.Fatal(err)
	}
	wantFwd := []string{
		"-N SS-PV-0a1b2c3d",
		"-A SS-PV-0a1b2c3d -d 172.30.4.0/24 -j RETURN",
		"-A SS-PV-0a1b2c3d -d 169.254.0.0/16 -j DROP",
		"-A SS-PV-0a1b2c3d -m conntrack --ctstate DNAT -j DROP",
		"-A SS-PV-0a1b2c3d -d 10.0.0.0/8 -j DROP",
		"-A SS-PV-0a1b2c3d -d 172.16.0.0/12 -j DROP",
		"-A SS-PV-0a1b2c3d -d 192.168.0.0/16 -j DROP",
		"-A SS-PV-0a1b2c3d -d 100.64.0.0/10 -j DROP",
		"-A SS-PV-0a1b2c3d -d 127.0.0.0/8 -j DROP",
	}
	if !slices.Equal(fwd, wantFwd) {
		t.Fatalf("forward rules:\n%s", strings.Join(fwd, "\n"))
	}
	wantIn := []string{"-N SS-PVI-0a1b2c3d", "-A SS-PVI-0a1b2c3d -m conntrack --ctstate RELATED,ESTABLISHED -j RETURN", "-A SS-PVI-0a1b2c3d -j DROP"}
	if !slices.Equal(in, wantIn) {
		t.Fatalf("input rules:\n%s", strings.Join(in, "\n"))
	}
	for _, bad := range []string{"", "fd00::/64", "not a subnet"} {
		if _, _, err := previewRules("ss-pv-0a1b2c3d", bad); err == nil {
			t.Errorf("subnet %q: want refused", bad)
		}
	}
}

// The walls make no exception for any resolver: not the server's own (on
// the gateway, or a private address such as 10.0.0.2 or 127.0.0.53), not
// metadata's. Previews resolve through the public ones they are given.
func TestPreviewFirewall_NoResolverHole(t *testing.T) {
	fwd, in, err := previewRules("ss-pv-0a1b2c3d", "172.30.4.0/24")
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range append(fwd, in...) {
		for _, hole := range []string{"ACCEPT", "--dport", "-p udp", "-p tcp", "53"} {
			if strings.Contains(r, hole) {
				t.Errorf("rule %q opens a hole (%s)", r, hole)
			}
		}
	}
	// Every new connection to the server itself ends in DROP.
	if in[len(in)-1] != "-A SS-PVI-0a1b2c3d -j DROP" {
		t.Errorf("input chain does not end in DROP: %v", in)
	}
}

func TestWalls_EnsureWritesThenChecks(t *testing.T) {
	ft := newFakeTables()
	w := &Walls{Run: ft.run, Restore: ft.restore}
	ctx := context.Background()
	if err := w.Ensure(ctx, "ss-pv-0a1b2c3d", "172.30.4.0/24"); err != nil {
		t.Fatal(err)
	}
	if ft.restores != 1 {
		t.Fatalf("restores = %d, want 1", ft.restores)
	}
	if !slices.Contains(ft.chains["DOCKER-USER"], "-A DOCKER-USER -i ss-pv-0a1b2c3d -j SS-PV-0a1b2c3d") ||
		!slices.Contains(ft.chains["INPUT"], "-A INPUT -i ss-pv-0a1b2c3d -j SS-PVI-0a1b2c3d") {
		t.Fatalf("jumps missing: %v", ft.chains)
	}
	// In place: nothing written again.
	if err := w.Ensure(ctx, "ss-pv-0a1b2c3d", "172.30.4.0/24"); err != nil {
		t.Fatal(err)
	}
	if ft.restores != 1 {
		t.Fatalf("rules in place were written again")
	}
	// Someone removes a rule: written again whole.
	ft.chains["SS-PV-0a1b2c3d"] = ft.chains["SS-PV-0a1b2c3d"][:3]
	if err := w.Ensure(ctx, "ss-pv-0a1b2c3d", "172.30.4.0/24"); err != nil {
		t.Fatal(err)
	}
	want, _, _ := previewRules("ss-pv-0a1b2c3d", "172.30.4.0/24")
	if ft.restores != 2 || !slices.Equal(ft.chains["SS-PV-0a1b2c3d"], want) {
		t.Fatalf("changed rules not rewritten: %v", ft.chains["SS-PV-0a1b2c3d"])
	}
	if n := strings.Count(strings.Join(ft.chains["DOCKER-USER"], "\n"), "SS-PV-0a1b2c3d"); n != 1 {
		t.Fatalf("jump added %d times", n)
	}
	w.Remove(ctx, "ss-pv-0a1b2c3d")
	if _, ok := ft.chains["SS-PV-0a1b2c3d"]; ok {
		t.Fatal("chain left after Remove")
	}
	if len(ft.chains["DOCKER-USER"]) != 1 || len(ft.chains["INPUT"]) != 1 {
		t.Fatalf("jumps left after Remove: %v", ft.chains)
	}
}

func TestWalls_NoDockerUserChain(t *testing.T) {
	ft := newFakeTables()
	delete(ft.chains, "DOCKER-USER")
	w := &Walls{Run: ft.run, Restore: ft.restore}
	err := w.Ensure(context.Background(), "ss-pv-0a1b2c3d", "172.30.4.0/24")
	if !errors.Is(err, ErrNoWalls) || ft.restores != 0 {
		t.Fatalf("err = %v, restores = %d; want ErrNoWalls before writing", err, ft.restores)
	}
}

func TestWalls_JumpRefused(t *testing.T) {
	ft := newFakeTables()
	ft.failIns = true
	w := &Walls{Run: ft.run, Restore: ft.restore}
	if err := w.Ensure(context.Background(), "ss-pv-0a1b2c3d", "172.30.4.0/24"); !errors.Is(err, ErrNoWalls) {
		t.Fatalf("err = %v, want ErrNoWalls", err)
	}
}

// Against the server's real iptables, when the test may change it.
func TestWalls_RealIptables(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("needs root")
	}
	if _, err := exec.LookPath("iptables-restore"); err != nil {
		t.Skip("no iptables")
	}
	ctx := context.Background()
	if _, err := ExecCommand(ctx, "iptables", "-w", "-S", "DOCKER-USER"); err != nil {
		t.Skip("no DOCKER-USER chain")
	}
	w := &Walls{Run: ExecCommand, Restore: IptablesRestore}
	bridge := "ss-pv-7e570000"
	t.Cleanup(func() { w.Remove(context.Background(), bridge) })
	if err := w.Ensure(ctx, bridge, "172.31.250.0/24"); err != nil {
		t.Fatal(err)
	}
	// Written as iptables prints them, so a second check changes nothing.
	if !w.has(ctx, "SS-PV-7e570000", fwdOf(previewRules(bridge, "172.31.250.0/24"))) {
		out, _ := ExecCommand(ctx, "iptables", "-w", "-S", "SS-PV-7e570000")
		t.Fatalf("rules differ from what iptables prints:\n%s", out)
	}
	if err := w.Ensure(ctx, bridge, "172.31.250.0/24"); err != nil {
		t.Fatal(err)
	}
	w.Remove(ctx, bridge)
	if _, err := ExecCommand(ctx, "iptables", "-w", "-S", "SS-PV-7e570000"); err == nil {
		t.Fatal("chain left after Remove")
	}
}

func fwdOf(fwd, _ []string, err error) []string {
	if err != nil {
		panic(err)
	}
	return fwd
}
