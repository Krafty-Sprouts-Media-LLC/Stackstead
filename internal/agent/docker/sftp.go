package docker

// SFTP containers (#815, decision 0021): one for each volume with SFTP on,
// long-running, publishing one port, holding only that volume.

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	cerrdefs "github.com/containerd/errdefs"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/mount"
	"github.com/moby/moby/api/types/network"
	"github.com/moby/moby/client"
)

// SFTP container labels: the access it serves and the hash of its spec, so
// a change (a new sign-in, another port) replaces it.
const (
	LabelSFTP     = "stackstead.sftp"
	LabelSFTPSpec = "stackstead.sftp.spec"
)

// SFTPNetwork is the bridge network SFTP containers share: no app is on it.
const SFTPNetwork = "stackstead-sftp"

// Where things are inside an SFTP container.
const (
	SFTPVolumeDir = "/stackstead-volume"
	SFTPProgram   = "/stackstead-sftp"
	SFTPSettings  = "/stackstead-sftp.json"
	SFTPInside    = 2222 // the program's port in the container (sftpd.Port)
)

// Limits of an SFTP container (decision 0021, "What it runs as").
const (
	SFTPPids     = 64
	SFTPMemory   = 128 << 20
	SFTPNanoCPUs = 500_000_000
)

// SFTPSpec is one SFTP container.
type SFTPSpec struct {
	Name     string // stackstead-sftp-<id>
	AccessID string
	Image    string
	Volume   string
	ReadOnly bool
	Port     int    // the server's port
	Program  string // the helper's program on the server
	Settings string // the settings file on the server
	User     string // uid:gid
	Hash     string
}

// SFTPContainer is an SFTP container on the server.
type SFTPContainer struct {
	Name     string
	AccessID string
	Hash     string
	Running  bool
}

// sftpConfig is an SFTP container's settings: a read-only root, every
// capability dropped, no new privileges, the limits, its own network, one
// published port, and three mounts, nothing else.
func sftpConfig(s SFTPSpec) (*container.Config, *container.HostConfig, *network.NetworkingConfig, error) {
	if s.Port < 1 || s.Port > 65535 {
		return nil, nil, nil, fmt.Errorf("SFTP port %d is not valid", s.Port)
	}
	port, ok := network.PortFrom(SFTPInside, network.TCP)
	if !ok {
		return nil, nil, nil, fmt.Errorf("SFTP port %d is not valid", SFTPInside)
	}
	labels := managedLabels(map[string]string{
		LabelOneOff: "true", LabelJob: "sftp", // not a part's copy: the reconciler leaves it alone
		LabelSFTP: s.AccessID, LabelSFTPSpec: s.Hash,
	})
	cfg := &container.Config{
		Image: s.Image, User: s.User, Labels: labels,
		Entrypoint:   []string{SFTPProgram},
		Cmd:          []string{"sftp", SFTPSettings, SFTPVolumeDir},
		ExposedPorts: network.PortSet{port: struct{}{}},
		Env:          []string{},
	}
	pids := int64(SFTPPids)
	hc := &container.HostConfig{
		ReadonlyRootfs: true,
		CapDrop:        []string{"ALL"},
		SecurityOpt:    []string{"no-new-privileges:true"},
		NetworkMode:    container.NetworkMode(SFTPNetwork),
		PortBindings:   network.PortMap{port: []network.PortBinding{{HostPort: strconv.Itoa(s.Port)}}},
		Mounts: []mount.Mount{
			{Type: mount.TypeVolume, Source: s.Volume, Target: SFTPVolumeDir, ReadOnly: s.ReadOnly},
			{Type: mount.TypeBind, Source: s.Program, Target: SFTPProgram, ReadOnly: true},
			{Type: mount.TypeBind, Source: s.Settings, Target: SFTPSettings, ReadOnly: true},
		},
		// The helper starts it again if it stops; once its time is up the
		// program ends by itself and nothing starts it.
		RestartPolicy: container.RestartPolicy{Name: container.RestartPolicyDisabled},
		LogConfig:     container.LogConfig{Type: "json-file", Config: map[string]string{"max-size": "1m", "max-file": "2"}},
	}
	hc.PidsLimit = &pids
	hc.Memory = SFTPMemory
	hc.NanoCPUs = SFTPNanoCPUs
	nc := &network.NetworkingConfig{EndpointsConfig: map[string]*network.EndpointSettings{SFTPNetwork: {}}}
	return cfg, hc, nc, nil
}

// StartSFTP creates and starts an SFTP container on its network.
func (d *Driver) StartSFTP(ctx context.Context, s SFTPSpec) error {
	if err := d.EnsureNetwork(ctx, SFTPNetwork, nil); err != nil {
		return err
	}
	cfg, hc, nc, err := sftpConfig(s)
	if err != nil {
		return err
	}
	res, err := d.c.ContainerCreate(ctx, client.ContainerCreateOptions{Name: s.Name, Config: cfg, HostConfig: hc, NetworkingConfig: nc})
	if err != nil {
		return fmt.Errorf("could not create %s: %w", s.Name, err)
	}
	if _, err := d.c.ContainerStart(ctx, res.ID, client.ContainerStartOptions{}); err != nil {
		_, _ = d.c.ContainerRemove(context.WithoutCancel(ctx), res.ID, client.ContainerRemoveOptions{Force: true})
		return fmt.Errorf("could not start %s: %w", s.Name, err)
	}
	return nil
}

// SFTPContainers lists the SFTP containers on the server.
func (d *Driver) SFTPContainers(ctx context.Context) ([]SFTPContainer, error) {
	f := client.Filters{}.Add("label", LabelManaged+"=true").Add("label", LabelSFTP)
	res, err := d.c.ContainerList(ctx, client.ContainerListOptions{All: true, Filters: f})
	if err != nil {
		return nil, err
	}
	var out []SFTPContainer
	for _, c := range res.Items {
		sc := SFTPContainer{AccessID: c.Labels[LabelSFTP], Hash: c.Labels[LabelSFTPSpec], Running: c.State == container.StateRunning}
		if len(c.Names) > 0 {
			sc.Name = strings.TrimPrefix(c.Names[0], "/")
		}
		out = append(out, sc)
	}
	return out, nil
}

// StopSFTP stops an SFTP container at once (2 seconds, then killed), which
// ends its sessions; it stays, so its last output can be read.
func (d *Driver) StopSFTP(ctx context.Context, name string) error {
	in, err := d.c.ContainerInspect(ctx, name, client.ContainerInspectOptions{})
	if cerrdefs.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if in.Container.Config == nil || in.Container.Config.Labels[LabelManaged] != "true" || in.Container.Config.Labels[LabelSFTP] == "" {
		return fmt.Errorf("container %s: %w", name, ErrNotManaged)
	}
	grace := 2
	_, err = d.c.ContainerStop(ctx, in.Container.ID, client.ContainerStopOptions{Timeout: &grace})
	if cerrdefs.IsNotFound(err) {
		return nil
	}
	return err
}

// RemoveSFTP removes an SFTP container at once, ending its sessions. One
// that is gone already is done; a container that is not an SFTP one is
// refused.
func (d *Driver) RemoveSFTP(ctx context.Context, name string) error {
	in, err := d.c.ContainerInspect(ctx, name, client.ContainerInspectOptions{})
	if cerrdefs.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if in.Container.Config == nil || in.Container.Config.Labels[LabelManaged] != "true" || in.Container.Config.Labels[LabelSFTP] == "" {
		return fmt.Errorf("container %s: %w", name, ErrNotManaged)
	}
	_, err = d.c.ContainerRemove(ctx, in.Container.ID, client.ContainerRemoveOptions{Force: true})
	if cerrdefs.IsNotFound(err) {
		return nil
	}
	return err
}
