// Docker's side of app terminals, adapted to TermDriver (the docker package
// cannot name the helper's types).
package agent

import (
	"context"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent/docker"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent/holdpipe"
)

// DockerTerms opens terminals inside copies through d.
func DockerTerms(d *docker.Driver) TermDriver { return dockerTerms{d} }

type dockerTerms struct{ d *docker.Driver }

func (t dockerTerms) ImageUser(ctx context.Context, id string) (string, error) {
	return t.d.ImageUser(ctx, id)
}

func (t dockerTerms) ImageDir(ctx context.Context, id string) (string, error) {
	return t.d.ImageDir(ctx, id)
}

func (t dockerTerms) Fifo(ctx context.Context, id, name string) (*holdpipe.Pipe, error) {
	return t.d.Fifo(ctx, id, name)
}

func (t dockerTerms) HasPath(ctx context.Context, id, path string) bool {
	return t.d.HasPath(ctx, id, path)
}

func (t dockerTerms) ExecTTY(ctx context.Context, s TermSpec) (TermProc, error) {
	p, err := t.d.ExecTTY(ctx, s.Container, s.User, s.Cmd, s.Env, s.Cols, s.Rows)
	if err != nil {
		return nil, err
	}
	return p, nil
}
