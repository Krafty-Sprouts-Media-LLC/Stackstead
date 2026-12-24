package agent

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func TestSecurityUpdatesSetting(t *testing.T) {
	on := `APT::Periodic::Unattended-Upgrade "1";`
	off := `APT::Periodic::Unattended-Upgrade "0";`
	for name, c := range map[string]struct {
		confs []string
		want  bool
	}{
		"one file on":               {[]string{"APT::Periodic::Update-Package-Lists \"1\";\n" + on}, true},
		"off":                       {[]string{off}, false},
		"never set":                 {[]string{`APT::Periodic::Update-Package-Lists "1";`}, false},
		"commented out":             {[]string{"// " + on}, false},
		"in another file":           {[]string{`APT::Periodic::Update-Package-Lists "1";`, on}, true},
		"the later file wins (off)": {[]string{on, off}, false},
		"the later file wins (on)":  {[]string{off, on}, true},
		// #1342: apt takes the same setting inside blocks.
		"in a block":         {[]string{"APT::Periodic {\n  Update-Package-Lists \"1\";\n  Unattended-Upgrade \"1\";\n};"}, true},
		"in two blocks":      {[]string{`APT { Periodic { Unattended-Upgrade "1"; }; };`}, true},
		"a block turns off":  {[]string{on, `apt::periodic { unattended-upgrade "0"; };`}, false},
		"another block's":    {[]string{`Other::Periodic { Unattended-Upgrade "1"; };`}, false},
		"a block in comment": {[]string{"/* APT::Periodic { Unattended-Upgrade \"1\"; }; */\n# " + on}, false},
	} {
		if got := securityUpdatesSetting(c.confs); got != c.want {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
}

func TestNextRun(t *testing.T) {
	at := nextRun("NextElapseUSecRealtime=@1796363652\n")
	if at == nil || !at.Equal(time.Unix(1796363652, 0)) {
		t.Fatalf("nextRun = %v", at)
	}
	for _, s := range []string{"", "NextElapseUSecRealtime=\n", "NextElapseUSecRealtime=Fri 2026-12-04 06:34:12 UTC", "NextElapseUSecRealtime=@0"} {
		if nextRun(s) != nil {
			t.Errorf("%q should say nothing, rather than guess a zone", s)
		}
	}
}

// aptMachine answers for a machine: its apt.conf.d files, whether the program is
// installed, what systemctl says of the timer, and the next run.
func aptMachine(files map[string]string, installed bool, timer string, next string) secHost {
	return secHost{
		listDir: func(string) ([]string, error) {
			if files == nil {
				return nil, errors.New("no such directory")
			}
			var out []string
			for n := range files {
				out = append(out, n)
			}
			return out, nil
		},
		read: func(p string) ([]byte, error) {
			for n, c := range files {
				if p == aptConfDir+"/"+n {
					return []byte(c), nil
				}
			}
			return nil, errors.New("no file")
		},
		exists: func(string) bool { return installed },
		run: func(_ context.Context, _ string, args ...string) ([]byte, error) {
			if args[0] == "is-enabled" {
				if timer == "" {
					return nil, errors.New("no systemd")
				}
				return []byte(timer + "\n"), errors.New("exit status 1") // a non-zero exit still prints the word
			}
			if next == "" {
				return nil, errors.New("no systemd")
			}
			return []byte(next), nil
		},
		now: func() time.Time { return time.Unix(1796300000, 0) },
	}
}

func TestReadSecurityUpdates(t *testing.T) {
	on := map[string]string{"20auto-upgrades": `APT::Periodic::Unattended-Upgrade "1";`}
	ctx := context.Background()
	if got := readSecurityUpdates(ctx, aptMachine(nil, true, "enabled", "")); got != nil {
		t.Fatalf("not apt based: %+v, want nil (cannot tell)", got)
	}
	if got := readSecurityUpdates(ctx, aptMachine(on, true, "", "")); got != nil {
		t.Fatalf("no systemd: %+v, want nil (cannot tell)", got)
	}
	got := readSecurityUpdates(ctx, aptMachine(on, true, "enabled", "NextElapseUSecRealtime=@1796363652"))
	if got == nil || !got.On || got.NextAt == nil || !got.NextAt.Equal(time.Unix(1796363652, 0)) {
		t.Fatalf("on: %+v", got)
	}
	if got := readSecurityUpdates(ctx, aptMachine(on, true, "enabled", "")); got == nil || !got.On || got.NextAt != nil {
		t.Fatalf("on without a time: %+v", got)
	}
	if got := readSecurityUpdates(ctx, aptMachine(on, true, "enabled", "NextElapseUSecRealtime=@1796200000")); got == nil || !got.On || got.NextAt != nil {
		t.Fatalf("a next run in the past is left out: %+v", got)
	}
	// The setting in another file than 20auto-upgrades counts.
	if got := readSecurityUpdates(ctx, aptMachine(map[string]string{"02periodic": `APT::Periodic::Unattended-Upgrade "1";`}, true, "enabled", "")); got == nil || !got.On {
		t.Fatalf("setting in 02periodic: %+v", got)
	}
	// Not claimed when any of the three is missing.
	for name, h := range map[string]secHost{
		"timer disabled":    aptMachine(on, true, "disabled", "NextElapseUSecRealtime=@1796363652"),
		"timer masked":      aptMachine(on, true, "masked", "NextElapseUSecRealtime=@1796363652"),
		"setting off":       aptMachine(map[string]string{"20auto-upgrades": `APT::Periodic::Unattended-Upgrade "0";`}, true, "enabled", ""),
		"program not there": aptMachine(on, false, "enabled", ""),
	} {
		if got := readSecurityUpdates(ctx, h); got == nil || got.On || got.NextAt != nil {
			t.Errorf("%s: %+v, want off", name, got)
		}
	}
}

// The hello carries what the helper found about security updates.
func TestHelloCarriesSecurityUpdates(t *testing.T) {
	was := lookSecurityUpdates
	defer func() { lookSecurityUpdates = was }()
	at := time.Unix(1796363652, 0).UTC()
	lookSecurityUpdates = func(context.Context) *proto.SecurityUpdates { return &proto.SecurityUpdates{On: true, NextAt: &at} }
	h, err := NewSystemCollector("").Hello()
	if err != nil || h.SecurityUpdates == nil || !h.SecurityUpdates.On || !h.SecurityUpdates.NextAt.Equal(at) {
		t.Fatalf("hello = %+v (%v)", h.SecurityUpdates, err)
	}
}
