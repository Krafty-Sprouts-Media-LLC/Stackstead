// Owner's review of #1403, 2: a pull request's symlinks can't make the
// checkout, or anything that reads it on the server, reach outside it.
package agent_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func TestClone_SymlinkCantWriteOutside(t *testing.T) {
	outside := t.TempDir()
	// A tree no git client makes but a pull request can push: "out" is a
	// link to a folder outside, and also a folder holding "owned". A
	// checkout that follows the link writes "owned" outside. go-git refuses
	// this tree today; the bound filesystem keeps it so if that changes.
	srv := newGitServer(t, testToken, map[string]string{"Dockerfile": "FROM busybox:1.37\n"})
	commit := srv.craft(t, map[string]string{"out": "symlink:" + outside, "out/owned": "x"})
	dst := filepath.Join(t.TempDir(), "src")
	err := agent.Clone(context.Background(), dst, proto.BuildJob{RepoURL: srv.URL, Commit: commit, Token: testToken}, func(string) {})
	t.Logf("clone: %v", err)
	if entries, _ := os.ReadDir(outside); len(entries) != 0 {
		t.Fatalf("a checkout wrote outside its folder: %v", entries)
	}
}

func TestClone_PreviewRefusesLinksOutside(t *testing.T) {
	secret := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(secret, []byte("host only"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		files  map[string]string
		refuse string
	}{
		{"absolute", map[string]string{"package.json": "symlink:" + secret}, "outside the repository"},
		{"up", map[string]string{"a/package.json": "symlink:../../../../../../../../.." + secret}, "outside the repository"},
		// b is the checkout itself, so b/.. is its parent: a lexical check
		// would think a stays inside.
		{"through a link", map[string]string{"b": "symlink:.", "a": "symlink:b/.."}, "outside the repository"},
		{"to nothing", map[string]string{"plan.json": "symlink:nowhere/plan.json"}, "leads to nothing"},
		{"inside", map[string]string{"lib/x.txt": "x", "y.txt": "symlink:lib/x.txt", "pkg/z": "symlink:../lib"}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files := map[string]string{"Dockerfile": "FROM busybox:1.37\n"}
			for k, v := range tc.files {
				files[k] = v
			}
			srv := newGitServer(t, testToken, files)
			job := proto.BuildJob{RepoURL: srv.URL, Commit: srv.Commits[0], Token: testToken, Preview: true}
			err := agent.Clone(context.Background(), filepath.Join(t.TempDir(), "src"), job, func(string) {})
			switch {
			case tc.refuse == "" && err != nil:
				t.Fatalf("links inside the repository refused: %v", err)
			case tc.refuse != "" && (err == nil || !strings.Contains(err.Error(), tc.refuse)):
				t.Fatalf("got %v, want %q", err, tc.refuse)
			}
			// An app's own repository is trusted as before.
			job.Preview = false
			if tc.refuse != "" && tc.name != "to nothing" {
				if err := agent.Clone(context.Background(), filepath.Join(t.TempDir(), "src"), job, func(string) {}); err != nil {
					t.Fatalf("an app's clone: %v", err)
				}
			}
		})
	}
}
