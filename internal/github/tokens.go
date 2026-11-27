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
	"strconv"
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

// Token is an installation token for installationID, made or reused.
func (a *App) Token(ctx context.Context, installationID int64) (string, error) {
	a.mu.Lock()
	if a.tokens == nil {
		a.tokens = map[int64]cachedToken{}
	}
	c, ok := a.tokens[installationID]
	a.mu.Unlock()
	if ok && a.Now().Before(c.expires.Add(-TokenMargin)) {
		return c.token, nil
	}
	jwt, err := a.JWT()
	if err != nil {
		return "", err
	}
	tok, exp, err := a.Client.AccessToken(ctx, jwt, installationID)
	if err != nil {
		return "", err
	}
	a.mu.Lock()
	a.tokens[installationID] = cachedToken{token: tok, expires: exp}
	a.mu.Unlock()
	return tok, nil
}

// forget drops the kept token for installationID, so the next ask makes a
// new one. GitHub refusing a token means it is no longer good.
func (a *App) forget(installationID int64) {
	a.mu.Lock()
	delete(a.tokens, installationID)
	a.mu.Unlock()
}
