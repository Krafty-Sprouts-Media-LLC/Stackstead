// The stackstead-term user a server terminal runs as. The helper makes it when it
// first starts: a system user in the docker group (so `docker ps` works, as
// the drawing shows), with a home folder, no password and no sudo. Being in
// the docker group is close to root, which is why the server terminal is for
// owners only and its warning says nothing undoes what is done there.
package agent

import (
	"context"
	"errors"
	"fmt"
	"os/user"
	"slices"
)

// HostUser makes the stackstead user once, and keeps it in the docker group.
type HostUser struct {
	// Name is the user; empty means HostUserName.
	Name string
	// Lookup, LookupGroup and Run default to os/user and ExecCommand.
	Lookup      func(name string) (*user.User, error)
	LookupGroup func(name string) (*user.Group, error)
	Run         func(ctx context.Context, name string, args ...string) (string, error)
	// Groups defaults to the user's own group ids.
	Groups func(u *user.User) ([]string, error)
}

// hostUserComment marks the user the helper made; a user of the same name
// without it is someone else's and is never changed (#581).
const hostUserComment = "Stackstead terminal"

// controlAccount is the control server's own service account, made by its
// installer with this home folder.
const controlAccount, controlHome = "stackstead", "/var/lib/stackstead"

func (h HostUser) groups(u *user.User) ([]string, error) {
	if h.Groups != nil {
		return h.Groups(u)
	}
	return u.GroupIds()
}

// Ensure makes the user when it is missing, and adds it to the docker group
// when Docker came later. It never sets a password or adds sudo.
func (h HostUser) Ensure(ctx context.Context) error {
	name := cmpOr(h.Name, HostUserName)
	lookup, lookupGroup, run := h.Lookup, h.LookupGroup, h.Run
	if lookup == nil {
		lookup = user.Lookup
	}
	if lookupGroup == nil {
		lookupGroup = user.LookupGroup
	}
	if run == nil {
		run = ExecCommand
	}
	docker, err := lookupGroup("docker")
	if err != nil {
		docker = nil // no Docker yet: the user is made without the group
	}
	u, err := lookup(name)
	var unknown user.UnknownUserError
	switch {
	case errors.As(err, &unknown):
		shell := "/bin/sh"
		if fileExists("/bin/bash") {
			shell = "/bin/bash"
		}
		args := []string{"--system", "--create-home", "--shell", shell, "--comment", "Stackstead terminal"}
		if docker != nil {
			args = append(args, "--groups", docker.Name)
		}
		if _, err := run(ctx, "useradd", append(args, name)...); err != nil {
			return err
		}
		// useradd leaves the password locked; say so once more, on purpose.
		_, err = run(ctx, "usermod", "--lock", name)
		return err
	case err != nil:
		return err
	}
	if u.Name != hostUserComment {
		return fmt.Errorf("a user named %s already exists and Stackstead did not make it, so the server's terminal won't use it or change it", name)
	}
	if docker == nil {
		return nil
	}
	if groups, err := h.groups(u); err == nil && slices.Contains(groups, docker.Gid) {
		return nil
	}
	_, err = run(ctx, "usermod", "--append", "--groups", docker.Name, name)
	return err
}

// UndoControlDocker takes the docker group back from the control server's
// own service account, which earlier helpers gave it by mistake when the
// terminal user shared its name (#581): Docker is root, and the web-facing
// control server must never have it. Only that account (its name and home
// folder) is touched, and only to remove what was added.
func (h HostUser) UndoControlDocker(ctx context.Context) error {
	lookup, lookupGroup, run := h.Lookup, h.LookupGroup, h.Run
	if lookup == nil {
		lookup = user.Lookup
	}
	if lookupGroup == nil {
		lookupGroup = user.LookupGroup
	}
	if run == nil {
		run = ExecCommand
	}
	u, err := lookup(controlAccount)
	if err != nil || u.HomeDir != controlHome || u.Name == hostUserComment {
		return nil // no control server here, or the old terminal user
	}
	docker, err := lookupGroup("docker")
	if err != nil {
		return nil
	}
	groups, err := h.groups(u)
	if err != nil || !slices.Contains(groups, docker.Gid) {
		return err
	}
	_, err = run(ctx, "gpasswd", "--delete", controlAccount, docker.Name)
	return err
}
