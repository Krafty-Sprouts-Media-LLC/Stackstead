package agent

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestSecurityUpdatesOn(t *testing.T) {
	for conf, want := range map[string]bool{
		"APT::Periodic::Update-Package-Lists \"1\";\nAPT::Periodic::Unattended-Upgrade \"1\";\n": true,
		"APT::Periodic::Unattended-Upgrade \"0\";":                                               false,
		"APT::Periodic::Update-Package-Lists \"1\";":                                             false,
		"// APT::Periodic::Unattended-Upgrade \"1\";":                                            false,
	} {
		if on, ok := securityUpdatesOn(conf); !ok || on != want {
			t.Errorf("%q: on = %v, want %v", conf, on, want)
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

func TestReadSecurityUpdates(t *testing.T) {
	file := func(s string, err error) func(string) ([]byte, error) {
		return func(string) ([]byte, error) { return []byte(s), err }
	}
	run := func(out string, err error) func(context.Context, string, ...string) ([]byte, error) {
		return func(context.Context, string, ...string) ([]byte, error) { return []byte(out), err }
	}
	ctx := context.Background()
	if got := readSecurityUpdates(ctx, file("", errors.New("no file")), run("", nil)); got != nil {
		t.Fatalf("not apt based: %+v, want nil (cannot tell)", got)
	}
	got := readSecurityUpdates(ctx, file(`APT::Periodic::Unattended-Upgrade "1";`, nil), run("NextElapseUSecRealtime=@1796363652", nil))
	if got == nil || !got.On || got.NextAt == nil {
		t.Fatalf("on: %+v", got)
	}
	if got := readSecurityUpdates(ctx, file(`APT::Periodic::Unattended-Upgrade "1";`, nil), run("", errors.New("no systemd"))); got == nil || !got.On || got.NextAt != nil {
		t.Fatalf("on without a time: %+v", got)
	}
	if got := readSecurityUpdates(ctx, file(`APT::Periodic::Unattended-Upgrade "0";`, nil), run("never called", nil)); got == nil || got.On || got.NextAt != nil {
		t.Fatalf("off: %+v", got)
	}
}
