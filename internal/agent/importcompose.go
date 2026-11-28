// Compose stack volumes on the Dokploy server (#748): a volume is found by the
// Compose labels Docker put on it, never by rebuilding its name, and a copy
// that reads nothing from a running stack is a failure, not a success.
package agent

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// dockerVolumeRoot is where Docker keeps local volumes; a mount point must be
// under it.
const dockerVolumeRoot = "/var/lib/docker/volumes"

// volumeChoice returns the one volume among names that carries the project and
// key labels. It refuses zero or several, and names what it found.
func volumeChoice(names []string, project, key string) (string, error) {
	switch len(names) {
	case 1:
		return names[0], nil
	case 0:
		return "", fmt.Errorf("found none of the Docker volumes of %s with the key %s; nothing was copied", project, key)
	default:
		return "", fmt.Errorf("found %d Docker volumes of %s with the key %s (%s); nothing was copied, as Stackstead cannot tell which one holds the data", len(names), project, key, strings.Join(names, ", "))
	}
}

// composeVolume returns the folder on the Dokploy server that holds a Compose
// stack's volume, found by its labels.
func (c *copier) composeVolume(ctx context.Context, it proto.ImportItem) (string, error) {
	if err := errors.Join(SafeName(it.Project), SafeName(it.Name)); err != nil {
		return "", err
	}
	out, err := c.l.run(ctx, "docker volume ls -q --filter "+ShellQuote("label=com.docker.compose.project="+it.Project)+
		" --filter "+ShellQuote("label=com.docker.compose.volume="+it.Name))
	if err != nil {
		return "", fmt.Errorf("listing the volumes of %s: %w", it.Project, err)
	}
	name, err := volumeChoice(strings.Fields(out), it.Project, it.Name)
	if err != nil {
		return "", err
	}
	if err := SafeName(name); err != nil {
		return "", err
	}
	mp, err := c.l.run(ctx, "docker volume inspect --format '{{.Mountpoint}}' "+ShellQuote(name))
	if err != nil {
		return "", fmt.Errorf("finding the folder of %s: %w", name, err)
	}
	mp = strings.TrimSpace(mp)
	if err := SafePath(mp, dockerVolumeRoot); err != nil {
		return "", err
	}
	return mp, nil
}

// stackRunning reports whether any container of the Compose project runs.
func (c *copier) stackRunning(ctx context.Context, project string) (bool, error) {
	out, err := c.l.run(ctx, "docker ps -q --filter "+ShellQuote("label=com.docker.compose.project="+project))
	if err != nil {
		return false, fmt.Errorf("checking whether %s runs: %w", project, err)
	}
	return strings.TrimSpace(out) != "", nil
}
