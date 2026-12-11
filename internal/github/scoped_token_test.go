// Tests for installation tokens that are asked for only what the work needs
// (#1800): the request names the permissions and repositories, and a token
// is reused only for the same installation, permissions and repositories.
package github_test

import (
	"context"
	"reflect"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/github"
)

func TestScopedToken_AsksOnlyForWhatTheWorkNeeds(t *testing.T) {
	ctx := context.Background()
	gh := newFakeGitHub(t, "")
	app := loadApp(t, gh, "https://github.com")

	pull, err := app.ScopedToken(ctx, 42, github.PullScopeFor([]string{"Acme/Shop", "Acme/Blog"}))
	if err != nil {
		t.Fatal(err)
	}
	read, err := app.ScopedToken(ctx, 42, github.ReadScope("Acme/Shop"))
	if err != nil {
		t.Fatal(err)
	}
	publish, err := app.ScopedToken(ctx, 42, github.PublishScope("Acme/Shop"))
	if err != nil {
		t.Fatal(err)
	}
	if pull == read || read == publish || pull == publish {
		t.Fatalf("one token served different scopes: %q %q %q", pull, read, publish)
	}
	want := []map[string]any{
		{"permissions": map[string]any{"packages": "read"}, "repositories": []any{"Shop", "Blog"}},
		{"permissions": map[string]any{"contents": "read"}, "repositories": []any{"Shop"}},
		{"permissions": map[string]any{"contents": "write", "workflows": "write", "pull_requests": "write"}, "repositories": []any{"Shop"}},
	}
	if !reflect.DeepEqual(gh.tokenAsks, want) {
		t.Fatalf("GitHub was asked for\n%v\nwant\n%v", gh.tokenAsks, want)
	}

	// The same scope is reused; another repository is another token.
	if again, _ := app.ScopedToken(ctx, 42, github.ReadScope("Acme/Shop")); again != read || gh.tokens.Load() != 3 {
		t.Fatalf("the same scope made a new token (%d calls)", gh.tokens.Load())
	}
	if other, _ := app.ScopedToken(ctx, 42, github.ReadScope("Acme/Blog")); other == read || gh.tokens.Load() != 4 {
		t.Fatalf("another repository shared a token (%d calls)", gh.tokens.Load())
	}
}

// The token every other caller uses is unchanged: no body, every permission.
func TestToken_IsStillTheInstallationsOwn(t *testing.T) {
	gh := newFakeGitHub(t, "")
	app := loadApp(t, gh, "https://github.com")
	if _, err := app.Token(context.Background(), 42); err != nil {
		t.Fatal(err)
	}
	if len(gh.tokenAsks) != 1 || gh.tokenAsks[0] != nil {
		t.Fatalf("asks = %v, want one with no body", gh.tokenAsks)
	}
}
