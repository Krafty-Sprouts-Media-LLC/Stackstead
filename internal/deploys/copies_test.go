// #789: a part with a volume and more than one copy gets a warning before
// its deploy, never a refusal; one copy, read-only volumes, or One copy at a
// time say nothing.
package deploys_test

import (
	"context"
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
)

func TestCopiesSharingFilesAreWarned(t *testing.T) {
	f := setup(t)
	e, _ := newEngine(t, f)
	ctx := context.Background()
	check := func(settings string) []deploys.Problem {
		t.Helper()
		if _, err := f.pool.Exec(ctx, `update services set settings = settings || $2::jsonb where id = $1`, f.web, settings); err != nil {
			t.Fatal(err)
		}
		ps, err := e.Check(ctx, deploys.Request{WorkspaceID: f.ws, ServiceID: &f.web, Tag: "v2", IncludeStaged: true})
		if err != nil {
			t.Fatal(err)
		}
		var out []deploys.Problem
		for _, p := range ps {
			if strings.Contains(p.What, "copies that use the same files") {
				out = append(out, p)
			}
		}
		return out
	}
	if ps := check(`{"replicas": 2, "volumes": [{"name": "media", "path": "/media"}]}`); len(ps) != 1 || !ps[0].Warning || !strings.Contains(ps[0].What, "media") {
		t.Fatalf("two copies with a volume = %+v", ps)
	}
	for _, quiet := range []string{
		`{"replicas": 1, "volumes": [{"name": "media", "path": "/media"}]}`,
		`{"replicas": 2, "volumes": [{"name": "media", "path": "/media", "readOnly": true}]}`,
		`{"replicas": 2, "oneCopyAtATime": true, "volumes": [{"name": "media", "path": "/media"}]}`,
	} {
		if ps := check(quiet); len(ps) != 0 {
			t.Fatalf("%s warned: %+v", quiet, ps)
		}
	}
}
