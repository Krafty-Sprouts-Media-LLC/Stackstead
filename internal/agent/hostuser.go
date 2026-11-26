// The stackstead user a server terminal runs as. The helper makes it when it
// first starts: a system user in the docker group (so `docker ps` works, as
// the drawing shows), with a home folder, no password and no sudo. Being in
// the docker group is close to root, which is why the server terminal is for
// owners only and its warning says nothing undoes what is done there.
package agent

import (
	"context"
	"errors"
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
	if docker == nil {
		return nil
	}
	if groups, err := u.GroupIds(); err == nil && slices.Contains(groups, docker.Gid) {
		return nil
	}
	_, err = run(ctx, "usermod", "--append", "--groups", docker.Name, name)
	return err
}
