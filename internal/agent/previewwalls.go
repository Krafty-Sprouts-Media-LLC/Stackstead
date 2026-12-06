// A preview's walls (#1306, decision 0019 "Previews can't reach the
// server"). A preview runs code nobody at the workspace has necessarily
// read, so the bridge of its network gets firewall rules before anything
// runs on it:
//
//   - forwarded traffic coming in on the bridge (Docker's DOCKER-USER
//     chain) is dropped when it goes to 169.254.0.0/16 (cloud metadata and
//     link-local), to any port the server publishes (connection tracking's
//     DNAT state: other apps' ports, the dashboard through the server's
//     public address), or to the private ranges other than the preview's
//     own network;
//   - new connections from the bridge to the server itself (INPUT) are
//     dropped: its gateway address, its other addresses, the helper.
//     Replies to connections the proxy opened still pass.
//
// IPv6 is walled whole (owner's review of #1403, 3): the networks are
// IPv4-only, but the preview builder is privileged, and code that escaped
// BuildKit's sandbox could turn IPv6 on inside its own network namespace.
// So every preview bridge also has IPv6 turned off on the server's side
// (which nothing in the namespace can turn back on), and ip6tables drops
// everything it forwards to or from the bridge and everything it sends to
// the server.
//
// Outbound internet stays open. There is no exception for the server's
// own resolvers: previews use PreviewResolvers. The rules live in two
// chains per bridge, written in one iptables-restore transaction, so they
// are never half there; each check compares them with what they should be
// and writes them again if they differ.
package agent

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
)

// previewChains are the forward and input chains of a preview bridge.
func previewChains(bridge string) (fwd, in string) {
	id := strings.TrimPrefix(bridge, "ss-pv-")
	return "SS-PV-" + id, "SS-PVI-" + id
}

// blockedRanges are dropped from a preview whatever its own network is
// (besides its own subnet, which is returned to first): link-local and
// metadata, the private and shared ranges, loopback, "this network",
// benchmarking, multicast and the reserved range (owner's review of #1401).
var blockedRanges = []string{"169.254.0.0/16", "10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "100.64.0.0/10", "127.0.0.0/8",
	"0.0.0.0/8", "198.18.0.0/15", "224.0.0.0/4", "240.0.0.0/4"}

// previewRules are the rules of a preview bridge's two chains, as
// `iptables -S chain` prints them. others are Docker's other networks and
// address pools: those outside blockedRanges are dropped too (Docker's
// pools can be set to any range).
func previewRules(bridge, subnet string, others []string) (fwd, in []string, err error) {
	p, err := netip.ParsePrefix(subnet)
	if err != nil || !p.Addr().Is4() {
		return nil, nil, fmt.Errorf("a preview network needs an IPv4 subnet, not %q", subnet)
	}
	f, i := previewChains(bridge)
	fwd = []string{"-N " + f, "-A " + f + " -d " + p.Masked().String() + " -j RETURN"}
	for _, r := range blockedRanges[:1] {
		fwd = append(fwd, "-A "+f+" -d "+r+" -j DROP")
	}
	fwd = append(fwd, "-A "+f+" -m conntrack --ctstate DNAT -j DROP")
	for _, r := range blockedRanges[1:] {
		fwd = append(fwd, "-A "+f+" -d "+r+" -j DROP")
	}
	for _, r := range extraRanges(p.Masked(), others) {
		fwd = append(fwd, "-A "+f+" -d "+r+" -j DROP")
	}
	in = []string{"-N " + i, "-A " + i + " -m conntrack --ctstate RELATED,ESTABLISHED -j RETURN", "-A " + i + " -j DROP"}
	return fwd, in, nil
}

// extraRanges are others' IPv4 ranges that blockedRanges leave open, other
// than own, sorted and without repeats, so the rules don't change with the
// order Docker lists them in.
func extraRanges(own netip.Prefix, others []string) []string {
	var blocked []netip.Prefix
	for _, r := range blockedRanges {
		blocked = append(blocked, netip.MustParsePrefix(r))
	}
	var out []string
	for _, o := range others {
		q, err := netip.ParsePrefix(o)
		if err != nil || !q.Addr().Is4() {
			continue
		}
		q = q.Masked()
		if q == own {
			continue
		}
		covered := false
		for _, b := range blocked {
			if b.Bits() <= q.Bits() && b.Contains(q.Addr()) {
				covered = true
				break
			}
		}
		if !covered {
			out = append(out, q.String())
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// Walls writes and checks preview bridges' rules.
type Walls struct {
	Run RunCommand
	// Restore runs iptables-restore with input on standard input.
	Restore func(ctx context.Context, input string) error

	// IPv6 says whether the server's kernel has IPv6 (HostHasIPv6). When it
	// does, a bridge's IPv6 walls must be in place and IPv6 off on it, or
	// no preview runs there. When it doesn't, nothing can use IPv6, and the
	// IPv6 walls are written only where ip6tables works.
	IPv6 func() bool
	// DisableIPv6 turns IPv6 off on a bridge (DisableBridgeIPv6).
	DisableIPv6 func(bridge string) error

	mu    sync.Mutex
	kept  map[string][]string // each walled bridge's rules and jumps, as `iptables -S` prints them
	kept6 map[string][]string // the same for ip6tables
}

// HostHasIPv6 reports whether the server's kernel has IPv6.
func HostHasIPv6() bool {
	_, err := os.Stat("/proc/sys/net/ipv6")
	return err == nil
}

// DisableBridgeIPv6 turns IPv6 off on a bridge, from the server's side.
func DisableBridgeIPv6(bridge string) error {
	if !strings.HasPrefix(bridge, "ss-pv-") || strings.ContainsAny(bridge, "/.") {
		return fmt.Errorf("%q is not a preview bridge", bridge)
	}
	return os.WriteFile("/proc/sys/net/ipv6/conf/"+bridge+"/disable_ipv6", []byte("1"), 0o644)
}

// previewChain6 is a preview bridge's ip6tables chain, and its jumps.
func previewChain6(bridge string) (chain string, jumps [][]string) {
	c := "SS-PV6-" + strings.TrimPrefix(bridge, "ss-pv-")
	return c, [][]string{{"FORWARD", "-i", bridge, "-j", c}, {"FORWARD", "-o", bridge, "-j", c}, {"INPUT", "-i", bridge, "-j", c}}
}

// ensure6 puts bridge's IPv6 walls in place and turns IPv6 off on it.
func (w *Walls) ensure6(ctx context.Context, bridge string) error {
	need := w.IPv6 != nil && w.IPv6()
	c, jumps := previewChain6(bridge)
	want := []string{"-N " + c, "-A " + c + " -j DROP"}
	err := func() error {
		if !w.has(ctx, "ip6tables", c, want) {
			_, _ = w.Run(ctx, "ip6tables", "-w", "-N", c)
			if _, err := w.Run(ctx, "ip6tables", "-w", "-F", c); err != nil {
				return err
			}
			if _, err := w.Run(ctx, "ip6tables", "-w", "-A", c, "-j", "DROP"); err != nil {
				return err
			}
		}
		for _, j := range jumps {
			if _, err := w.Run(ctx, "ip6tables", append([]string{"-w", "-C"}, j...)...); err == nil {
				continue
			}
			if _, err := w.Run(ctx, "ip6tables", append([]string{"-w", "-I", j[0], "1"}, j[1:]...)...); err != nil {
				return err
			}
		}
		if !w.has(ctx, "ip6tables", c, want) {
			return errors.New("the rules did not stay as written")
		}
		return nil
	}()
	if err != nil {
		if !need {
			return nil // no IPv6 on this server: nothing to wall
		}
		return fmt.Errorf("%w (IPv6: %v)", ErrNoWalls, err)
	}
	if need {
		if w.DisableIPv6 == nil {
			return fmt.Errorf("%w: IPv6 can't be turned off on the preview network", ErrNoWalls)
		}
		if err := w.DisableIPv6(bridge); err != nil {
			return fmt.Errorf("%w: IPv6 can't be turned off on the preview network: %v", ErrNoWalls, err)
		}
	}
	lines := []string{want[1]}
	for _, j := range jumps {
		lines = append(lines, "-A "+strings.Join(j, " "))
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.kept6 == nil {
		w.kept6 = map[string][]string{}
	}
	w.kept6[bridge] = lines
	return nil
}

// IptablesRestore adds input's rules to the server's firewall without
// flushing anything else (iptables-restore --noflush): each chain the input
// declares is replaced whole, in one transaction.
func IptablesRestore(ctx context.Context, input string) error {
	cmd := exec.CommandContext(ctx, "iptables-restore", "--noflush")
	cmd.Stdin = strings.NewReader(input)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("iptables-restore: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// ErrNoWalls says the rules can't be set, so no preview runs on this server.
var ErrNoWalls = errors.New("the server's firewall can't close previews off, so none run here")

// Ensure puts bridge's rules in place, or checks they are. subnet is the
// preview network's IPv4 subnet; others are Docker's other networks and
// address pools.
func (w *Walls) Ensure(ctx context.Context, bridge, subnet string, others []string) error {
	w.forget(bridge) // until they are checked again
	fwd, in, err := previewRules(bridge, subnet, others)
	if err != nil {
		return err
	}
	if _, err := w.Run(ctx, "iptables", "-w", "-S", "DOCKER-USER"); err != nil {
		return fmt.Errorf("%w (Docker's DOCKER-USER chain: %v)", ErrNoWalls, err)
	}
	f, i := previewChains(bridge)
	if w.has(ctx, "iptables", f, fwd) && w.has(ctx, "iptables", i, in) && w.jumps(ctx, bridge) {
		return w.keep(ctx, bridge, fwd, in)
	}
	var b strings.Builder
	b.WriteString("*filter\n:" + f + " - [0:0]\n:" + i + " - [0:0]\n")
	for _, r := range append(slices.Clone(fwd[1:]), in[1:]...) {
		b.WriteString(r + "\n")
	}
	b.WriteString("COMMIT\n")
	if err := w.Restore(ctx, b.String()); err != nil {
		return fmt.Errorf("%w: %v", ErrNoWalls, err)
	}
	for _, j := range [][]string{{"DOCKER-USER", f}, {"INPUT", i}} {
		if _, err := w.Run(ctx, "iptables", "-w", "-C", j[0], "-i", bridge, "-j", j[1]); err == nil {
			continue
		}
		if _, err := w.Run(ctx, "iptables", "-w", "-I", j[0], "1", "-i", bridge, "-j", j[1]); err != nil {
			return fmt.Errorf("%w: %v", ErrNoWalls, err)
		}
	}
	if !w.has(ctx, "iptables", f, fwd) || !w.has(ctx, "iptables", i, in) || !w.jumps(ctx, bridge) {
		return fmt.Errorf("%w: the rules did not stay as written", ErrNoWalls)
	}
	return w.keep(ctx, bridge, fwd, in)
}

// keep puts the IPv6 walls in place too, then remembers the bridge's rules
// for Lost.
func (w *Walls) keep(ctx context.Context, bridge string, fwd, in []string) error {
	if err := w.ensure6(ctx, bridge); err != nil {
		return err
	}
	f, i := previewChains(bridge)
	all := append(append(slices.Clone(fwd[1:]), in[1:]...),
		"-A DOCKER-USER -i "+bridge+" -j "+f, "-A INPUT -i "+bridge+" -j "+i)
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.kept == nil {
		w.kept = map[string][]string{}
	}
	w.kept[bridge] = all
	return nil
}

func (w *Walls) forget(bridge string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	delete(w.kept, bridge)
	delete(w.kept6, bridge)
}

// Lost reports whether any rule of a bridge walled here is gone: a
// firewall reload (firewalld, ufw) or a flush took it. It reads the whole
// filter table once, so it can run every second; the heal it starts puts
// the rules back, or stops the previews if it can't (owner's review of
// #1401, 2).
func (w *Walls) Lost(ctx context.Context) bool {
	w.mu.Lock()
	var want, want6 []string
	for _, rules := range w.kept {
		want = append(want, rules...)
	}
	for _, rules := range w.kept6 {
		want6 = append(want6, rules...)
	}
	w.mu.Unlock()
	return w.lost(ctx, "iptables", want) || w.lost(ctx, "ip6tables", want6)
}

func (w *Walls) lost(ctx context.Context, bin string, want []string) bool {
	if len(want) == 0 {
		return false
	}
	out, err := w.Run(ctx, bin, "-w", "-S")
	if err != nil {
		return true
	}
	have := map[string]bool{}
	for _, l := range strings.Split(out, "\n") {
		have[strings.TrimSpace(l)] = true
	}
	for _, r := range want {
		if !have[r] {
			return true
		}
	}
	return false
}

func (w *Walls) has(ctx context.Context, bin, chain string, want []string) bool {
	out, err := w.Run(ctx, bin, "-w", "-S", chain)
	if err != nil {
		return false
	}
	var got []string
	for _, l := range strings.Split(strings.TrimSpace(out), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			got = append(got, l)
		}
	}
	return slices.Equal(got, want)
}

func (w *Walls) jumps(ctx context.Context, bridge string) bool {
	f, i := previewChains(bridge)
	_, e1 := w.Run(ctx, "iptables", "-w", "-C", "DOCKER-USER", "-i", bridge, "-j", f)
	_, e2 := w.Run(ctx, "iptables", "-w", "-C", "INPUT", "-i", bridge, "-j", i)
	return e1 == nil && e2 == nil
}

// Remove takes bridge's rules away, once its network is gone.
func (w *Walls) Remove(ctx context.Context, bridge string) {
	w.forget(bridge)
	f, i := previewChains(bridge)
	for _, j := range [][]string{{"DOCKER-USER", f}, {"INPUT", i}} {
		for n := 0; n < 10; n++ {
			if _, err := w.Run(ctx, "iptables", "-w", "-D", j[0], "-i", bridge, "-j", j[1]); err != nil {
				break
			}
		}
	}
	for _, c := range []string{f, i} {
		_, _ = w.Run(ctx, "iptables", "-w", "-F", c)
		_, _ = w.Run(ctx, "iptables", "-w", "-X", c)
	}
	c6, jumps := previewChain6(bridge)
	for _, j := range jumps {
		for n := 0; n < 10; n++ {
			if _, err := w.Run(ctx, "ip6tables", append([]string{"-w", "-D"}, j...)...); err != nil {
				break
			}
		}
	}
	_, _ = w.Run(ctx, "ip6tables", "-w", "-F", c6)
	_, _ = w.Run(ctx, "ip6tables", "-w", "-X", c6)
}
