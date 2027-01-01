// Reading the sign-in GitHub Actions gives a workflow run (#1800, Build on
// GitHub). A run asks GitHub for an OpenID Connect token for an audience;
// the token is a JWT signed with a key GitHub publishes, and its claims say
// which repository, branch, commit and workflow file the run is. Stackstead
// checks it itself, with the standard library: nothing is stored in the
// repository, so there is no secret for another branch's workflow to read.
package github

import (
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"strings"
	"sync"
	"time"
)

// ActionsIssuer and ActionsJWKS are where GitHub.com's Actions tokens come
// from and where their keys are published.
const (
	ActionsIssuer = "https://token.actions.githubusercontent.com"
	ActionsJWKS   = "https://token.actions.githubusercontent.com/.well-known/jwks"
)

const (
	// oidcSkew is the clock difference allowed between GitHub and this server.
	oidcSkew = time.Minute
	// jwksRefetch is how soon the key set is read again for a key it does
	// not hold: GitHub rotates keys rarely, and a stranger's bad tokens must
	// not make this server read GitHub on each call.
	jwksRefetch = time.Minute
)

// OIDC verifies Actions tokens against GitHub's published keys.
type OIDC struct {
	// Issuer and JWKSURL default to GitHub.com's.
	Issuer  string
	JWKSURL string
	HTTP    *http.Client
	Now     func() time.Time

	mu       sync.Mutex
	keys     map[string]*rsa.PublicKey
	fetched  time.Time
	lastErr  error
	inflight chan struct{}
}

// ActionsClaims are the claims of a run's token that Stackstead relies on.
type ActionsClaims struct {
	Repository     string
	RepositoryID   string
	Ref            string
	RefType        string
	EventName      string
	SHA            string
	JobWorkflowRef string
}

func (o *OIDC) now() time.Time {
	if o.Now != nil {
		return o.Now()
	}
	return time.Now()
}

// Verify checks raw is a token GitHub signed, issued for audience, valid now,
// and returns its claims. It checks nothing about which repository or branch:
// the caller decides what it accepts.
func (o *OIDC) Verify(ctx context.Context, raw, audience string) (ActionsClaims, error) {
	var none ActionsClaims
	parts := strings.Split(raw, ".")
	if len(parts) != 3 {
		return none, errors.New("it is not a token")
	}
	var head struct {
		Alg string `json:"alg"`
		Kid string `json:"kid"`
	}
	if err := decodePart(parts[0], &head); err != nil {
		return none, errors.New("its header cannot be read")
	}
	if head.Alg != "RS256" || head.Kid == "" {
		return none, errors.New("it is not signed with RS256 by a named key")
	}
	key, err := o.key(ctx, head.Kid)
	if err != nil {
		return none, err
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return none, errors.New("its signature cannot be read")
	}
	sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if rsa.VerifyPKCS1v15(key, crypto.SHA256, sum[:], sig) != nil {
		return none, errors.New("its signature is not GitHub's")
	}
	var c struct {
		Iss          string          `json:"iss"`
		Aud          json.RawMessage `json:"aud"`
		Exp          *int64          `json:"exp"`
		Nbf          *int64          `json:"nbf"`
		Iat          *int64          `json:"iat"`
		Repository   string          `json:"repository"`
		RepositoryID json.RawMessage `json:"repository_id"`
		Ref          string          `json:"ref"`
		RefType      string          `json:"ref_type"`
		EventName    string          `json:"event_name"`
		SHA          string          `json:"sha"`
		JobWorkflow  string          `json:"job_workflow_ref"`
	}
	if err := decodePart(parts[1], &c); err != nil {
		return none, errors.New("its claims cannot be read")
	}
	issuer := o.Issuer
	if issuer == "" {
		issuer = ActionsIssuer
	}
	if c.Iss != issuer {
		return none, errors.New("it was not issued by GitHub Actions")
	}
	if !audienceHas(c.Aud, audience) {
		return none, errors.New("it was issued for another audience")
	}
	now := o.now()
	if c.Exp == nil || !now.Before(time.Unix(*c.Exp, 0).Add(oidcSkew)) {
		return none, errors.New("it has expired")
	}
	if c.Nbf != nil && now.Add(oidcSkew).Before(time.Unix(*c.Nbf, 0)) {
		return none, errors.New("it is not valid yet")
	}
	if c.Iat != nil && now.Add(oidcSkew).Before(time.Unix(*c.Iat, 0)) {
		return none, errors.New("it was issued in the future")
	}
	return ActionsClaims{Repository: c.Repository, RepositoryID: strings.Trim(string(c.RepositoryID), `"`), Ref: c.Ref, RefType: c.RefType,
		EventName: c.EventName, SHA: c.SHA, JobWorkflowRef: c.JobWorkflow}, nil
}

func decodePart(s string, v any) error {
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

// audienceHas reads aud, a string or a list of them.
func audienceHas(aud json.RawMessage, want string) bool {
	var one string
	if json.Unmarshal(aud, &one) == nil {
		return one == want
	}
	var many []string
	if json.Unmarshal(aud, &many) == nil {
		for _, a := range many {
			if a == want {
				return true
			}
		}
	}
	return false
}

// errUnknownKey is what a token signed with a key that is not held gets.
var errUnknownKey = errors.New("it is signed with a key GitHub has not published")

// key is the public key named kid: kept, or found by reading the key set
// again when it is not held. A read is made at most once a minute, whether
// it worked or not, so unknown key ids (or GitHub being down) cannot make
// the control server call GitHub for every request. The read is made outside
// the lock, by one caller at a time; the others wait for it, and tokens whose
// key is held are never held up. An empty key set keeps the keys held.
func (o *OIDC) key(ctx context.Context, kid string) (*rsa.PublicKey, error) {
	o.mu.Lock()
	if k, ok := o.keys[kid]; ok {
		o.mu.Unlock()
		return k, nil
	}
	if wait := o.inflight; wait != nil {
		o.mu.Unlock()
		select {
		case <-wait:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		return o.held(kid)
	}
	if !o.fetched.IsZero() && o.now().Sub(o.fetched) < jwksRefetch {
		err := o.lastErr
		o.mu.Unlock()
		if err != nil {
			return nil, err
		}
		return nil, errUnknownKey
	}
	done := make(chan struct{})
	o.inflight, o.fetched = done, o.now()
	o.mu.Unlock()

	// The others wait for this read too, so it goes on when this caller leaves.
	read, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
	keys, err := o.fetchKeys(read)
	cancel()

	o.mu.Lock()
	if err == nil && len(keys) > 0 {
		o.keys = keys
	}
	o.lastErr = err
	o.inflight = nil
	close(done)
	o.mu.Unlock()
	if err != nil {
		return nil, err
	}
	return o.held(kid)
}

func (o *OIDC) held(kid string) (*rsa.PublicKey, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if k, ok := o.keys[kid]; ok {
		return k, nil
	}
	if o.lastErr != nil {
		return nil, o.lastErr
	}
	return nil, errUnknownKey
}

// fetchKeys reads GitHub's key set.
func (o *OIDC) fetchKeys(ctx context.Context) (map[string]*rsa.PublicKey, error) {
	url := o.JWKSURL
	if url == "" {
		url = ActionsJWKS
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	hc := o.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 10 * time.Second}
	}
	res, err := hc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("GitHub's keys could not be read: %w", err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub's keys could not be read: HTTP %d", res.StatusCode)
	}
	var set struct {
		Keys []struct {
			Kty string `json:"kty"`
			Kid string `json:"kid"`
			N   string `json:"n"`
			E   string `json:"e"`
		} `json:"keys"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(nil, res.Body, 1<<20)).Decode(&set); err != nil {
		return nil, errors.New("GitHub's keys could not be read")
	}
	keys := map[string]*rsa.PublicKey{}
	for _, k := range set.Keys {
		if k.Kty != "RSA" {
			continue
		}
		n, err1 := base64.RawURLEncoding.DecodeString(k.N)
		e, err2 := base64.RawURLEncoding.DecodeString(k.E)
		if err1 != nil || err2 != nil || len(e) > 4 {
			continue
		}
		exp := 0
		for _, b := range e {
			exp = exp<<8 | int(b)
		}
		keys[k.Kid] = &rsa.PublicKey{N: new(big.Int).SetBytes(n), E: exp}
	}
	return keys, nil
}
