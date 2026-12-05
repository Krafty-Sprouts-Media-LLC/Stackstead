// A preview's walls (#1306, decision 0014 "Previews can't reach the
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
	"os/exec"
	"slices"
	"strings"
)

// previewChains are the forward and input chains of a preview bridge.
func previewChains(bridge string) (fwd, in string) {
	id := strings.TrimPrefix(bridge, "ss-pv-")
	return "SS-PV-" + id, "SS-PVI-" + id
}

// blockedRanges are dropped from a preview whatever its own network is
// (besides its own subnet, which is returned to first).
var blockedRanges = []string{"169.254.0.0/16", "10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "100.64.0.0/10", "127.0.0.0/8"}

// previewRules are the rules of a preview bridge's two chains, as
// `iptables -S chain` prints them.
func previewRules(bridge, subnet string) (fwd, in []string, err error) {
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
	in = []string{"-N " + i, "-A " + i + " -m conntrack --ctstate RELATED,ESTABLISHED -j RETURN", "-A " + i + " -j DROP"}
	return fwd, in, nil
}

// Walls writes and checks preview bridges' rules.
type Walls struct {
	Run RunCommand
	// Restore runs iptables-restore with input on standard input.
	Restore func(ctx context.Context, input string) error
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
// preview network's IPv4 subnet.
func (w *Walls) Ensure(ctx context.Context, bridge, subnet string) error {
	fwd, in, err := previewRules(bridge, subnet)
	if err != nil {
		return err
	}
	if _, err := w.Run(ctx, "iptables", "-w", "-S", "DOCKER-USER"); err != nil {
		return fmt.Errorf("%w (Docker's DOCKER-USER chain: %v)", ErrNoWalls, err)
	}
	f, i := previewChains(bridge)
	if w.has(ctx, f, fwd) && w.has(ctx, i, in) && w.jumps(ctx, bridge) {
		return nil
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
	if !w.has(ctx, f, fwd) || !w.has(ctx, i, in) || !w.jumps(ctx, bridge) {
		return fmt.Errorf("%w: the rules did not stay as written", ErrNoWalls)
	}
	return nil
}

func (w *Walls) has(ctx context.Context, chain string, want []string) bool {
	out, err := w.Run(ctx, "iptables", "-w", "-S", chain)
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
}
