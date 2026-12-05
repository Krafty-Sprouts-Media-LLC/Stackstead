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
	v6       *fakeTables // ip6tables, when the server has it
}

func newFakeTables() *fakeTables {
	return &fakeTables{chains: map[string][]string{"DOCKER-USER": {"-N DOCKER-USER"}, "INPUT": {"-P INPUT ACCEPT"}}}
}

func (t *fakeTables) run(_ context.Context, name string, args ...string) (string, error) {
	t.calls = append(t.calls, name+" "+strings.Join(args, " "))
	if name == "ip6tables" {
		if t.v6 == nil {
			return "", errors.New("ip6tables: not found")
		}
		return t.v6.run(context.Background(), "iptables", args...)
	}
	if name == "iptables" && len(args) == 2 && args[0] == "-w" && args[1] == "-S" {
		var all []string
		for _, rules := range t.chains {
			all = append(all, rules...)
		}
		return strings.Join(all, "\n") + "\n", nil
	}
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
	case "-N":
		if ok {
			return "", errors.New("chain exists")
		}
		t.chains[chain] = []string{"-N " + chain}
		return "", nil
	case "-A":
		if !ok {
			return "", errors.New("no chain")
		}
		t.chains[chain] = append(rules, "-A "+chain+" "+strings.Join(rest, " "))
		return "", nil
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
	fwd, in, err := previewRules("ss-pv-0a1b2c3d", "172.30.4.0/24", nil)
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
		"-A SS-PV-0a1b2c3d -d 0.0.0.0/8 -j DROP",
		"-A SS-PV-0a1b2c3d -d 198.18.0.0/15 -j DROP",
		"-A SS-PV-0a1b2c3d -d 224.0.0.0/4 -j DROP",
		"-A SS-PV-0a1b2c3d -d 240.0.0.0/4 -j DROP",
	}
	if !slices.Equal(fwd, wantFwd) {
		t.Fatalf("forward rules:\n%s", strings.Join(fwd, "\n"))
	}
	wantIn := []string{"-N SS-PVI-0a1b2c3d", "-A SS-PVI-0a1b2c3d -m conntrack --ctstate RELATED,ESTABLISHED -j RETURN", "-A SS-PVI-0a1b2c3d -j DROP"}
	if !slices.Equal(in, wantIn) {
		t.Fatalf("input rules:\n%s", strings.Join(in, "\n"))
	}
	for _, bad := range []string{"", "fd00::/64", "not a subnet"} {
		if _, _, err := previewRules("ss-pv-0a1b2c3d", bad, nil); err == nil {
			t.Errorf("subnet %q: want refused", bad)
		}
	}
}

// The walls make no exception for any resolver: not the server's own (on
// the gateway, or a private address such as 10.0.0.2 or 127.0.0.53), not
// metadata's. Previews resolve through the public ones they are given.
func TestPreviewFirewall_NoResolverHole(t *testing.T) {
	fwd, in, err := previewRules("ss-pv-0a1b2c3d", "172.30.4.0/24", nil)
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
	if err := w.Ensure(ctx, "ss-pv-0a1b2c3d", "172.30.4.0/24", nil); err != nil {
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
	if err := w.Ensure(ctx, "ss-pv-0a1b2c3d", "172.30.4.0/24", nil); err != nil {
		t.Fatal(err)
	}
	if ft.restores != 1 {
		t.Fatalf("rules in place were written again")
	}
	// Someone removes a rule: written again whole.
	ft.chains["SS-PV-0a1b2c3d"] = ft.chains["SS-PV-0a1b2c3d"][:3]
	if err := w.Ensure(ctx, "ss-pv-0a1b2c3d", "172.30.4.0/24", nil); err != nil {
		t.Fatal(err)
	}
	want, _, _ := previewRules("ss-pv-0a1b2c3d", "172.30.4.0/24", nil)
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
	err := w.Ensure(context.Background(), "ss-pv-0a1b2c3d", "172.30.4.0/24", nil)
	if !errors.Is(err, ErrNoWalls) || ft.restores != 0 {
		t.Fatalf("err = %v, restores = %d; want ErrNoWalls before writing", err, ft.restores)
	}
}

func TestWalls_JumpRefused(t *testing.T) {
	ft := newFakeTables()
	ft.failIns = true
	w := &Walls{Run: ft.run, Restore: ft.restore}
	if err := w.Ensure(context.Background(), "ss-pv-0a1b2c3d", "172.30.4.0/24", nil); !errors.Is(err, ErrNoWalls) {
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
	if err := w.Ensure(ctx, bridge, "172.31.250.0/24", nil); err != nil {
		t.Fatal(err)
	}
	// Written as iptables prints them, so a second check changes nothing.
	if !w.has(ctx, "iptables", "SS-PV-7e570000", fwdOf(previewRules(bridge, "172.31.250.0/24", nil))) {
		out, _ := ExecCommand(ctx, "iptables", "-w", "-S", "SS-PV-7e570000")
		t.Fatalf("rules differ from what iptables prints:\n%s", out)
	}
	if err := w.Ensure(ctx, bridge, "172.31.250.0/24", nil); err != nil {
		t.Fatal(err)
	}
	// IPv6 too, where the server has ip6tables (owner's review of #1403, 3).
	v6 := false
	if _, err := ExecCommand(ctx, "ip6tables", "-w", "-S", "FORWARD"); err == nil {
		v6 = true
		if out, err := ExecCommand(ctx, "ip6tables", "-w", "-S", "SS-PV6-7e570000"); err != nil || !strings.Contains(out, "-A SS-PV6-7e570000 -j DROP") {
			t.Fatalf("no IPv6 wall: %v\n%s", err, out)
		}
		for _, j := range []string{"FORWARD -i", "FORWARD -o", "INPUT -i"} {
			c := strings.Fields(j)
			if _, err := ExecCommand(ctx, "ip6tables", "-w", "-C", c[0], c[1], bridge, "-j", "SS-PV6-7e570000"); err != nil {
				t.Fatalf("no IPv6 jump %s: %v", j, err)
			}
		}
	}
	w.Remove(ctx, bridge)
	if _, err := ExecCommand(ctx, "iptables", "-w", "-S", "SS-PV-7e570000"); err == nil {
		t.Fatal("chain left after Remove")
	}
	if _, err := ExecCommand(ctx, "ip6tables", "-w", "-S", "SS-PV6-7e570000"); v6 && err == nil {
		t.Fatal("IPv6 chain left after Remove")
	}
}

func fwdOf(fwd, _ []string, err error) []string {
	if err != nil {
		panic(err)
	}
	return fwd
}

// Docker's other networks and pools outside the ranges already dropped
// are dropped too (owner's review of #1401, 3), in a fixed order.
func TestPreviewRules_DockerPoolsOutsidePrivateRanges(t *testing.T) {
	fwd, _, err := previewRules("ss-pv-0a1b2c3d", "172.30.4.0/24", []string{"8.10.0.0/16", "172.17.0.0/16", "fd00::/64", "172.30.4.0/24", "8.10.0.0/16", "5.5.0.0/24", "not a range"})
	if err != nil {
		t.Fatal(err)
	}
	tail := fwd[len(fwd)-2:]
	if !slices.Equal(tail, []string{"-A SS-PV-0a1b2c3d -d 5.5.0.0/24 -j DROP", "-A SS-PV-0a1b2c3d -d 8.10.0.0/16 -j DROP"}) {
		t.Fatalf("rules end with %v", fwd[len(fwd)-3:])
	}
	if len(fwd) != 2+len(blockedRanges)+1+2 {
		t.Fatalf("%d rules: %v", len(fwd), fwd)
	}
}

// A flush or a firewall reload is noticed at once (owner's review of
// #1401, 2).
func TestWalls_LostAfterAFlush(t *testing.T) {
	ft := newFakeTables()
	w := &Walls{Run: ft.run, Restore: ft.restore}
	ctx := context.Background()
	if w.Lost(ctx) {
		t.Fatal("lost with nothing walled")
	}
	if err := w.Ensure(ctx, "ss-pv-0a1b2c3d", "172.30.4.0/24", nil); err != nil {
		t.Fatal(err)
	}
	if w.Lost(ctx) {
		t.Fatal("lost right after Ensure")
	}
	// firewalld reload: Docker's chains come back, ours don't.
	delete(ft.chains, "SS-PV-0a1b2c3d")
	ft.chains["DOCKER-USER"] = []string{"-N DOCKER-USER"}
	if !w.Lost(ctx) {
		t.Fatal("a flushed wall was not noticed")
	}
	if err := w.Ensure(ctx, "ss-pv-0a1b2c3d", "172.30.4.0/24", nil); err != nil || w.Lost(ctx) {
		t.Fatalf("after Ensure again: %v, lost %v", err, w.Lost(ctx))
	}
	w.Remove(ctx, "ss-pv-0a1b2c3d")
	if w.Lost(ctx) {
		t.Fatal("a removed bridge's rules are still watched")
	}
}

// Owner's review of #1403, 1: the helper says it has the preview builder
// only when it does, so the control server builds no preview elsewhere.
func TestHelperCaps_PreviewBuilder(t *testing.T) {
	rec := &Reconciler{}
	if c := helperCaps(rec, "29.1.0"); !c.PreviewWalls || c.PreviewBuilder {
		t.Fatalf("no preview builder: %+v", c)
	}
	rec.PreviewBuilder = &Builder{}
	if c := helperCaps(rec, "29.1.0"); !c.PreviewWalls || !c.PreviewBuilder {
		t.Fatalf("with the preview builder: %+v", c)
	}
	if c := helperCaps(rec, "25.0.3"); c.PreviewWalls || c.PreviewBuilder {
		t.Fatalf("Docker 25: %+v", c)
	}
	if c := helperCaps(nil, "29.1.0"); c.PreviewWalls || c.PreviewBuilder {
		t.Fatalf("no reconciler: %+v", c)
	}
}

// Owner's review of #1403, 3: every preview bridge is walled for IPv6 too,
// and has IPv6 turned off on the server's side; on a server with IPv6, a
// bridge whose IPv6 can't be walled runs no preview.
func TestWalls_IPv6(t *testing.T) {
	ctx := context.Background()
	const bridge = "ss-pv-0a1b2c3d"
	newV6 := func() *fakeTables {
		return &fakeTables{chains: map[string][]string{"FORWARD": {"-P FORWARD ACCEPT"}, "INPUT": {"-P INPUT ACCEPT"}}}
	}

	ft := newFakeTables()
	ft.v6 = newV6()
	var off []string
	w := &Walls{Run: ft.run, Restore: ft.restore, IPv6: func() bool { return true },
		DisableIPv6: func(b string) error { off = append(off, b); return nil }}
	if err := w.Ensure(ctx, bridge, "172.30.4.0/24", nil); err != nil {
		t.Fatal(err)
	}
	if got := ft.v6.chains["SS-PV6-0a1b2c3d"]; !slices.Equal(got, []string{"-N SS-PV6-0a1b2c3d", "-A SS-PV6-0a1b2c3d -j DROP"}) {
		t.Fatalf("IPv6 chain: %v", got)
	}
	for _, j := range []string{"-A FORWARD -i " + bridge, "-A FORWARD -o " + bridge, "-A INPUT -i " + bridge} {
		c := strings.Fields(j)[1]
		if !slices.Contains(ft.v6.chains[c], j+" -j SS-PV6-0a1b2c3d") {
			t.Fatalf("no IPv6 jump %q: %v", j, ft.v6.chains[c])
		}
	}
	if !slices.Equal(off, []string{bridge}) {
		t.Fatalf("IPv6 turned off on %v", off)
	}
	// An IPv6 flush is noticed like an IPv4 one.
	if w.Lost(ctx) {
		t.Fatal("lost right after Ensure")
	}
	ft.v6.chains["FORWARD"] = ft.v6.chains["FORWARD"][:1]
	if !w.Lost(ctx) {
		t.Fatal("an IPv6 flush went unnoticed")
	}
	if err := w.Ensure(ctx, bridge, "172.30.4.0/24", nil); err != nil || w.Lost(ctx) {
		t.Fatalf("walls not put back: %v", err)
	}
	w.Remove(ctx, bridge)
	if _, ok := ft.v6.chains["SS-PV6-0a1b2c3d"]; ok || len(ft.v6.chains["FORWARD"]) != 1 || len(ft.v6.chains["INPUT"]) != 1 {
		t.Fatalf("IPv6 rules left after Remove: %v", ft.v6.chains)
	}

	// With IPv6 on the server, no ip6tables means no preview.
	ft = newFakeTables()
	w = &Walls{Run: ft.run, Restore: ft.restore, IPv6: func() bool { return true }, DisableIPv6: func(string) error { return nil }}
	if err := w.Ensure(ctx, bridge, "172.30.4.0/24", nil); !errors.Is(err, ErrNoWalls) {
		t.Fatalf("IPv6 unwalled: %v", err)
	}
	if w.Lost(ctx) {
		t.Fatal("a bridge that failed is watched")
	}
	// Nor if IPv6 can't be turned off on the bridge.
	ft.v6 = newV6()
	w.DisableIPv6 = func(string) error { return errors.New("read-only file system") }
	if err := w.Ensure(ctx, bridge, "172.30.4.0/24", nil); !errors.Is(err, ErrNoWalls) {
		t.Fatalf("IPv6 left on: %v", err)
	}
	// Without IPv6 in the kernel, nothing can use it: IPv4 walls do.
	ft = newFakeTables()
	w = &Walls{Run: ft.run, Restore: ft.restore, IPv6: func() bool { return false }}
	if err := w.Ensure(ctx, bridge, "172.30.4.0/24", nil); err != nil {
		t.Fatalf("no IPv6 on the server: %v", err)
	}
}
