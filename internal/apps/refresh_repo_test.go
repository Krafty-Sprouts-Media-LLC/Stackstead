package apps

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/github"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

type fakeRepoReader struct {
	repo github.Repo
	err  error
}

func (f fakeRepoReader) Repository(context.Context, int64, int64) (github.Repo, error) {
	return f.repo, f.err
}

// #1610: picking a repository in Add app brings its row up to date, so an
// App that never heard of the change corrects itself; GitHub failing leaves
// the row as it was.
func TestRefreshRepo(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.New(t)
	ws, _ := tenancy.NewStore(pool).CreateWorkspace(ctx, pool, "W")
	if _, err := pool.Exec(ctx, `insert into github_installations (id, workspace_id, installation_id, account_login, account_type) values ($1, $2, 42, 'acme', 'Organization')`, uuid.New(), ws.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `insert into github_repositories (installation_id, repo_id, full_name, default_branch, private) values (42, 7, 'acme/press', 'main', true)`); err != nil {
		t.Fatal(err)
	}
	row := func() (name, branch string, private bool) {
		if err := pool.QueryRow(ctx, `select full_name, default_branch, private from github_repositories where installation_id = 42 and repo_id = 7`).Scan(&name, &branch, &private); err != nil {
			t.Fatal(err)
		}
		return
	}
	RefreshRepo(ctx, pool, fakeRepoReader{err: errors.New("GitHub did not answer")}, 42, 7)
	if name, _, private := row(); name != "acme/press" || !private {
		t.Fatalf("after a failed read: %q private %v", name, private)
	}
	RefreshRepo(ctx, pool, fakeRepoReader{repo: github.Repo{ID: 8, FullName: "acme/other"}}, 42, 7)
	if name, _, _ := row(); name != "acme/press" {
		t.Fatalf("another repository's answer changed the row to %q", name)
	}
	RefreshRepo(ctx, pool, fakeRepoReader{repo: github.Repo{ID: 7, FullName: "acme/stacksteadpress", DefaultBranch: "trunk", Private: false}}, 42, 7)
	if name, branch, private := row(); name != "acme/stacksteadpress" || branch != "trunk" || private {
		t.Fatalf("after refresh: %q %q private %v", name, branch, private)
	}
}
