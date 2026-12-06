package docker

import (
	"slices"
	"testing"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/mount"
	"github.com/moby/moby/api/types/network"
)

// Decision 0021, "What it runs as": a read-only root, every capability
// dropped, no new privileges, the limits, its own network, one published
// port, and only the volume, the program and the settings mounted.
func TestSFTPConfig_IsWalled(t *testing.T) {
	for _, ro := range []bool{false, true} {
		cfg, hc, nc, err := sftpConfig(SFTPSpec{Name: "stackstead-sftp-a", AccessID: "a", Image: "img", Volume: "ss-vol",
			ReadOnly: ro, Port: 2230, Program: "/usr/local/bin/agent", Settings: "/var/lib/stackstead/sftp/a.json", User: "1000:1000", Hash: "h"})
		if err != nil {
			t.Fatal(err)
		}
		if !hc.ReadonlyRootfs || !slices.Equal(hc.CapDrop, []string{"ALL"}) || len(hc.CapAdd) != 0 || hc.Privileged ||
			!slices.Contains(hc.SecurityOpt, "no-new-privileges:true") {
			t.Fatalf("not walled: %+v", hc)
		}
		if hc.PidsLimit == nil || *hc.PidsLimit != SFTPPids || hc.Memory != SFTPMemory || hc.NanoCPUs != SFTPNanoCPUs {
			t.Fatalf("limits %+v", hc)
		}
		if hc.NetworkMode != SFTPNetwork || len(nc.EndpointsConfig) != 1 || nc.EndpointsConfig[SFTPNetwork] == nil {
			t.Fatalf("network %v %+v", hc.NetworkMode, nc)
		}
		if hc.RestartPolicy.Name != container.RestartPolicyDisabled || hc.PublishAllPorts {
			t.Fatalf("restart %v, publish all %v", hc.RestartPolicy, hc.PublishAllPorts)
		}
		p, _ := network.PortFrom(SFTPInside, network.TCP)
		if len(hc.PortBindings) != 1 || len(hc.PortBindings[p]) != 1 || hc.PortBindings[p][0].HostPort != "2230" {
			t.Fatalf("ports %+v", hc.PortBindings)
		}
		want := []mount.Mount{
			{Type: mount.TypeVolume, Source: "ss-vol", Target: SFTPVolumeDir, ReadOnly: ro},
			{Type: mount.TypeBind, Source: "/usr/local/bin/agent", Target: SFTPProgram, ReadOnly: true},
			{Type: mount.TypeBind, Source: "/var/lib/stackstead/sftp/a.json", Target: SFTPSettings, ReadOnly: true},
		}
		if !slices.EqualFunc(hc.Mounts, want, func(a, b mount.Mount) bool {
			return a.Type == b.Type && a.Source == b.Source && a.Target == b.Target && a.ReadOnly == b.ReadOnly
		}) || len(hc.Binds) != 0 {
			t.Fatalf("mounts %+v", hc.Mounts)
		}
		if cfg.User != "1000:1000" || !slices.Equal(cfg.Entrypoint, []string{SFTPProgram}) ||
			!slices.Equal(cfg.Cmd, []string{"sftp", SFTPSettings, SFTPVolumeDir}) || len(cfg.Env) != 0 {
			t.Fatalf("config %+v", cfg)
		}
		if cfg.Labels[LabelOneOff] != "true" || cfg.Labels[LabelSFTP] != "a" || cfg.Labels[LabelManaged] != "true" || cfg.Labels[LabelService] != "" {
			t.Fatalf("labels %v", cfg.Labels)
		}
	}
	if _, _, _, err := sftpConfig(SFTPSpec{Port: 0}); err == nil {
		t.Fatal("port 0 was taken")
	}
}
