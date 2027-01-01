// Tests for reading the sign-in GitHub Actions gives a workflow run (#1800):
// the token is checked against GitHub's published keys, and only the claims
// that say which repository, branch, commit and workflow ran are trusted.
package github_test

import (
	"context"
	"crypto"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/github"
)

// fakeJWKS serves GitHub's key set, with whatever keys it is given now.
type fakeJWKS struct {
	mu    sync.Mutex
	srv   *httptest.Server
	keys  map[string]*rsa.PublicKey
	reads int
	fail  bool          // answer 500
	hold  chan struct{} // when set, answer only once it is closed
	empty bool          // answer a key set with no keys
}

func newFakeJWKS(t *testing.T) *fakeJWKS {
	f := &fakeJWKS{keys: map[string]*rsa.PublicKey{}}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.reads++
		fail, hold, empty := f.fail, f.hold, f.empty
		f.mu.Unlock()
		if hold != nil {
			<-hold
		}
		if fail {
			http.Error(w, "down", http.StatusInternalServerError)
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		var list []map[string]string
		for kid, k := range f.keys {
			if empty {
				break
			}
			list = append(list, map[string]string{"kty": "RSA", "alg": "RS256", "use": "sig", "kid": kid,
				"n": base64.RawURLEncoding.EncodeToString(k.N.Bytes()), "e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(k.E)).Bytes())})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": list})
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeJWKS) set(kid string, k *rsa.PublicKey) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.keys[kid] = k
}

func (f *fakeJWKS) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.reads
}

func newRSAKey(t *testing.T) *rsa.PrivateKey {
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

// sign makes a token as GitHub would: RS256 over header.claims.
func signJWT(t *testing.T, key *rsa.PrivateKey, kid string, claims map[string]any) string {
	t.Helper()
	head, _ := json.Marshal(map[string]string{"alg": "RS256", "typ": "JWT", "kid": kid})
	body, _ := json.Marshal(claims)
	signing := base64.RawURLEncoding.EncodeToString(head) + "." + base64.RawURLEncoding.EncodeToString(body)
	sum := sha256.Sum256([]byte(signing))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, sum[:])
	if err != nil {
		t.Fatal(err)
	}
	return signing + "." + base64.RawURLEncoding.EncodeToString(sig)
}

const (
	issuer   = "https://token.actions.githubusercontent.com"
	audience = "https://panel.example.com"
	sha40    = "0123456789abcdef0123456789abcdef01234567"
)

func goodClaims(now time.Time) map[string]any {
	return map[string]any{
		"iss": issuer, "aud": audience, "sub": "repo:Acme/booking:ref:refs/heads/main",
		"repository": "Acme/booking", "repository_id": "4242", "ref": "refs/heads/main", "ref_type": "branch", "event_name": "push", "sha": sha40,
		"job_workflow_ref": "Acme/booking/.github/workflows/stackstead-booking.yml@refs/heads/main",
		"iat":              now.Unix(), "nbf": now.Unix(), "exp": now.Add(5 * time.Minute).Unix(),
	}
}

func newVerifier(f *fakeJWKS, now *time.Time) *github.OIDC {
	return &github.OIDC{Issuer: issuer, JWKSURL: f.srv.URL, HTTP: f.srv.Client(), Now: func() time.Time { return *now }}
}

func TestOIDC_AcceptsARunsToken(t *testing.T) {
	now := time.Now()
	key, f := newRSAKey(t), newFakeJWKS(t)
	f.set("k1", &key.PublicKey)
	v := newVerifier(f, &now)
	c, err := v.Verify(t.Context(), signJWT(t, key, "k1", goodClaims(now)), audience)
	if err != nil {
		t.Fatal(err)
	}
	if c.Repository != "Acme/booking" || c.RepositoryID != "4242" || c.Ref != "refs/heads/main" || c.RefType != "branch" || c.EventName != "push" ||
		c.SHA != sha40 || c.JobWorkflowRef != "Acme/booking/.github/workflows/stackstead-booking.yml@refs/heads/main" {
		t.Fatalf("claims = %+v", c)
	}
	// The key set is kept: a second token asks GitHub for nothing.
	if _, err := v.Verify(t.Context(), signJWT(t, key, "k1", goodClaims(now)), audience); err != nil || f.count() != 1 {
		t.Fatalf("second token: %v, key set read %d times", err, f.count())
	}
	// A numeric repository_id and an audience list are read too.
	cl := goodClaims(now)
	cl["repository_id"], cl["aud"] = 4242, []string{"other", audience}
	if c, err := v.Verify(t.Context(), signJWT(t, key, "k1", cl), audience); err != nil || c.RepositoryID != "4242" {
		t.Fatalf("numeric id and audience list: %+v, %v", c, err)
	}
}

func TestOIDC_RefusesWhatIsNotARunsOwnToken(t *testing.T) {
	now := time.Now()
	key, other := newRSAKey(t), newRSAKey(t)
	f := newFakeJWKS(t)
	f.set("k1", &key.PublicKey)
	v := newVerifier(f, &now)
	mutate := func(fn func(map[string]any)) string {
		cl := goodClaims(now)
		fn(cl)
		return signJWT(t, key, "k1", cl)
	}
	for name, tok := range map[string]string{
		"wrong audience":        mutate(func(c map[string]any) { c["aud"] = "https://evil.example.com" }),
		"wrong issuer":          mutate(func(c map[string]any) { c["iss"] = "https://evil.example.com" }),
		"expired":               mutate(func(c map[string]any) { c["exp"] = now.Add(-10 * time.Minute).Unix() }),
		"not valid yet":         mutate(func(c map[string]any) { c["nbf"] = now.Add(10 * time.Minute).Unix() }),
		"issued in the future":  mutate(func(c map[string]any) { c["iat"] = now.Add(10 * time.Minute).Unix() }),
		"no expiry":             mutate(func(c map[string]any) { delete(c, "exp") }),
		"signed by another key": signJWT(t, other, "k1", goodClaims(now)),
		"unknown key":           signJWT(t, key, "zzz", goodClaims(now)),
		"not a token":           "abc.def",
		"alg none":              "eyJhbGciOiJub25lIiwia2lkIjoiazEifQ." + base64.RawURLEncoding.EncodeToString([]byte(`{"iss":"`+issuer+`","aud":"`+audience+`","exp":9999999999}`)) + ".",
	} {
		if c, err := v.Verify(t.Context(), tok, audience); err == nil {
			t.Errorf("%s was accepted: %+v", name, c)
		}
	}
}

// A key GitHub rotated in is found by asking again, but not on every bad
// token: the key set is read again only after a minute.
func TestOIDC_AnUnknownKeyReadsTheKeySetAgain(t *testing.T) {
	now := time.Now()
	old, fresh := newRSAKey(t), newRSAKey(t)
	f := newFakeJWKS(t)
	f.set("old", &old.PublicKey)
	v := newVerifier(f, &now)
	if _, err := v.Verify(t.Context(), signJWT(t, old, "old", goodClaims(now)), audience); err != nil {
		t.Fatal(err)
	}
	f.set("new", &fresh.PublicKey)
	tok := signJWT(t, fresh, "new", goodClaims(now))
	if _, err := v.Verify(t.Context(), tok, audience); err == nil {
		t.Fatal("a key that appeared a moment after the last read was accepted without a new read being allowed")
	}
	reads := f.count()
	now = now.Add(2 * time.Minute)
	if _, err := v.Verify(t.Context(), signJWT(t, fresh, "new", goodClaims(now)), audience); err != nil || f.count() != reads+1 {
		t.Fatalf("after a minute: %v (reads %d, was %d)", err, f.count(), reads)
	}
}

// An HS256 token, even one signed with a key GitHub published, is refused: the
// algorithm is never taken from the token.
func TestOIDC_RefusesHS256(t *testing.T) {
	now := time.Now()
	key, f := newRSAKey(t), newFakeJWKS(t)
	f.set("k1", &key.PublicKey)
	v := newVerifier(f, &now)
	head := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT","kid":"k1"}`))
	body, _ := json.Marshal(goodClaims(now))
	signing := head + "." + base64.RawURLEncoding.EncodeToString(body)
	mac := hmac.New(sha256.New, key.N.Bytes())
	mac.Write([]byte(signing))
	tok := signing + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	if c, err := v.Verify(t.Context(), tok, audience); err == nil || !strings.Contains(err.Error(), "RS256") {
		t.Fatalf("an HS256 token = %+v, %v", c, err)
	}
}

// GitHub's keys failing: unknown key ids make one read a minute, not one each;
// tokens whose key is held do not wait for the read; and an empty key set does
// not throw the held keys away.
func TestOIDC_AFailingKeySetIsReadOncePerWindowAndBlocksNobody(t *testing.T) {
	now := time.Now()
	key, f := newRSAKey(t), newFakeJWKS(t)
	f.set("k1", &key.PublicKey)
	v := newVerifier(f, &now)
	if _, err := v.Verify(t.Context(), signJWT(t, key, "k1", goodClaims(now)), audience); err != nil {
		t.Fatal(err)
	}
	now = now.Add(2 * time.Minute)
	f.mu.Lock()
	f.fail, f.hold = true, make(chan struct{})
	hold := f.hold
	f.mu.Unlock()
	reads := f.count()

	// The first unknown key starts the (slow, failing) read.
	first := make(chan error, 1)
	go func() {
		_, err := v.Verify(t.Context(), signJWT(t, key, "unknown-0", goodClaims(now)), audience)
		first <- err
	}()
	for f.count() == reads {
		time.Sleep(5 * time.Millisecond)
	}
	// A token with a held key is verified while it hangs.
	done := make(chan error, 1)
	go func() {
		_, err := v.Verify(t.Context(), signJWT(t, key, "k1", goodClaims(now)), audience)
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("a token with a held key waited for the key set to be read")
	}
	// Many more unknown keys wait for the same read.
	var wg sync.WaitGroup
	for i := 1; i <= 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = v.Verify(t.Context(), signJWT(t, key, "unknown-x", goodClaims(now)), audience)
		}()
	}
	close(hold)
	wg.Wait()
	if err := <-first; err == nil {
		t.Fatal("an unknown key was accepted")
	}
	// The read failed, and a failed read backs off like any other.
	for i := 0; i < 30; i++ {
		if _, err := v.Verify(t.Context(), signJWT(t, key, "unknown-y", goodClaims(now)), audience); err == nil {
			t.Fatal("an unknown key was accepted")
		}
	}
	if got := f.count() - reads; got != 1 {
		t.Fatalf("the key set was read %d times for a window, want 1", got)
	}
	// An empty key set later keeps what is held.
	now = now.Add(2 * time.Minute)
	f.mu.Lock()
	f.fail, f.hold, f.empty = false, nil, true
	f.mu.Unlock()
	_, _ = v.Verify(t.Context(), signJWT(t, key, "unknown-z", goodClaims(now)), audience)
	if _, err := v.Verify(t.Context(), signJWT(t, key, "k1", goodClaims(now)), audience); err != nil {
		t.Fatalf("the held key was lost to an empty key set: %v", err)
	}
}

// A caller who leaves while the key set is read does not spoil the read for
// the runs after it.
func TestOIDC_ACallerWhoLeavesDoesNotStopTheRead(t *testing.T) {
	now := time.Now()
	key, f := newRSAKey(t), newFakeJWKS(t)
	f.set("k1", &key.PublicKey)
	f.hold = make(chan struct{})
	v := newVerifier(f, &now)
	ctx, leave := context.WithCancel(t.Context())
	first := make(chan error, 1)
	go func() {
		_, err := v.Verify(ctx, signJWT(t, key, "k1", goodClaims(now)), audience)
		first <- err
	}()
	for f.count() == 0 {
		time.Sleep(5 * time.Millisecond)
	}
	leave()
	close(f.hold)
	_ = <-first
	if _, err := v.Verify(t.Context(), signJWT(t, key, "k1", goodClaims(now)), audience); err != nil {
		t.Fatalf("the next run = %v", err)
	}
}
