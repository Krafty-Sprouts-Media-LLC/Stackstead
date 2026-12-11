// Tokens for the GitHub App: a short JWT signed with the app's key proves
// the app itself, and installation tokens read one account's repositories.
// Installation tokens are reused until a minute before GitHub's expiry.
package github

import (
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

// TokenMargin is how long before expiry an installation token is replaced.
// A token lasts an hour; one is reused only while it has 50 minutes left,
// so a build that waits its turn before cloning still holds a good one
// (#591).
const TokenMargin = 50 * time.Minute

// JWT is the app's own token: RS256, issued by the app id, back-dated 60 s
// against clock drift, valid 9 minutes (GitHub's limit is 10).
func (a *App) JWT() (string, error) {
	now := a.Now()
	head := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"RS256","typ":"JWT"}`))
	claims, _ := json.Marshal(map[string]any{"iat": now.Add(-60 * time.Second).Unix(), "exp": now.Add(9 * time.Minute).Unix(), "iss": strconv.FormatInt(a.AppID, 10)})
	signing := head + "." + base64.RawURLEncoding.EncodeToString(claims)
	sum := sha256.Sum256([]byte(signing))
	sig, err := rsa.SignPKCS1v15(nil, a.key, crypto.SHA256, sum[:])
	if err != nil {
		return "", err
	}
	return signing + "." + base64.RawURLEncoding.EncodeToString(sig), nil
}

// Scope is what an installation token may do: the permissions it has (by
// GitHub's names, "contents": "read") and the repositories it reaches (by
// name, without the owner). The zero Scope is everything the installation has.
type Scope struct {
	Permissions  map[string]string
	Repositories []string
}

// PullScopeFor is for pulling images from GitHub's registry and nothing else,
// and only the packages of these repositories (owner/name): the ones whose
// apps build on GitHub.
func PullScopeFor(repos []string) Scope {
	names := make([]string, 0, len(repos))
	for _, r := range repos {
		names = append(names, repoName(r))
	}
	return Scope{Permissions: map[string]string{"packages": "read"}, Repositories: names}
}

// repoName is the repository's name without its owner, as GitHub's token
// request wants it.
func repoName(repo string) string {
	_, name, ok := strings.Cut(repo, "/")
	if !ok {
		return repo
	}
	return name
}

// ReadScope is for reading one repository's code: cloning it, and asking
// which commits are in a branch.
func ReadScope(repo string) Scope {
	return Scope{Permissions: map[string]string{"contents": "read"}, Repositories: []string{repoName(repo)}}
}

// PublishScope is for putting Build on GitHub into one repository: the
// workflow file, its branch and pull request. Nothing else holds these write
// permissions.
func PublishScope(repo string) Scope {
	return Scope{Permissions: map[string]string{"contents": "write", "workflows": "write", "pull_requests": "write"},
		Repositories: []string{repoName(repo)}}
}

// tokenKey is what a kept token is for: one installation, and one scope.
type tokenKey struct {
	installation int64
	scope        string
}

func keyOf(id int64, s Scope) tokenKey {
	perms := make([]string, 0, len(s.Permissions))
	for k, v := range s.Permissions {
		perms = append(perms, k+"="+v)
	}
	sort.Strings(perms)
	repos := slices.Clone(s.Repositories)
	sort.Strings(repos)
	return tokenKey{id, strings.Join(perms, ",") + "|" + strings.Join(repos, ",")}
}

// Token is an installation token for installationID, made or reused. It has
// every permission the installation has: use ScopedToken for anything that
// leaves Stackstead or writes.
func (a *App) Token(ctx context.Context, installationID int64) (string, error) {
	return a.ScopedToken(ctx, installationID, Scope{})
}

// ScopedToken is an installation token that can do only what scope says,
// made or reused: a kept token serves the same installation, permissions and
// repositories only.
func (a *App) ScopedToken(ctx context.Context, installationID int64, scope Scope) (string, error) {
	key := keyOf(installationID, scope)
	a.mu.Lock()
	if a.tokens == nil {
		a.tokens = map[tokenKey]cachedToken{}
	}
	c, ok := a.tokens[key]
	a.mu.Unlock()
	if ok && a.Now().Before(c.expires.Add(-TokenMargin)) {
		return c.token, nil
	}
	jwt, err := a.JWT()
	if err != nil {
		return "", err
	}
	tok, exp, err := a.Client.AccessToken(ctx, jwt, installationID, scope)
	if err != nil {
		return "", err
	}
	a.mu.Lock()
	a.tokens[key] = cachedToken{token: tok, expires: exp}
	a.mu.Unlock()
	return tok, nil
}

// forget drops every kept token for installationID, so the next ask makes a
// new one. GitHub refusing a token means it is no longer good.
func (a *App) forget(installationID int64) {
	a.mu.Lock()
	for k := range a.tokens {
		if k.installation == installationID {
			delete(a.tokens, k)
		}
	}
	a.mu.Unlock()
}
