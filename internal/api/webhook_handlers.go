// Signed deploy webhooks (#111): a GitHub or GitLab webhook pointed at
// /hooks/deploy/{target} proves itself with a deploy token's webhook secret
// instead of carrying a token in its address, where proxies and the
// provider's delivery log keep it.
//
// What the providers send (their docs, 2026-12-01):
//   - GitHub: X-Hub-Signature-256 = "sha256=" + hex HMAC-SHA256 of the raw
//     body, keyed with the webhook's secret; X-GitHub-Event names the event
//     (ping when the webhook is made). JSON, or form-encoded with the JSON in
//     a payload field (the signature still covers the raw body). No
//     timestamp is signed. GitHub gives up on a delivery after 10 seconds.
//   - GitLab: X-Gitlab-Token = the secret token, as plain text (no HMAC);
//     X-Gitlab-Event "Tag Push Hook" or "Release Hook".
//
// So a delivery is answered at once (202 queued); the deploy goes on, and
// its page shows how it went. A refusal is the same 401 whatever was wrong.
package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tokens"
)

// maxHookBody bounds a delivery: the events that deploy (a tag, a release, a
// package) are usually a few kilobytes (#1247).
const maxHookBody = 1 << 20

// maxSignedHookBody bounds a signed GitHub delivery, read only once its
// signature has its form and the target has a secret to check it with:
// GitHub's own cap, since a release with many assets passes 1 MB (each asset
// is about 1.7 KB, measured on a real release; GitHub allows 1,000 of them),
// and a package's README can be large too (#1249).
const maxSignedHookBody = 25 << 20

// bigHooks lets one delivery per target, and four in all, read a body past
// maxHookBody and check it, so senders that know a target's id cannot make
// the server hold many large bodies at once (#1249), nor keep other apps'
// large deliveries out (#1249 review of #1264). A delivery waits bigHookWait
// for a place, then is answered "busy"; and every delivery's body must
// arrive within hookReadWait, so no sender holds a place for long.
var bigHooks = &hookPlaces{perTarget: 1, total: 4, held: map[uuid.UUID]int{}, changed: make(chan struct{})}

// hookPlaces are the places large webhook deliveries are read in.
type hookPlaces struct {
	mu               sync.Mutex
	perTarget, total int
	held             map[uuid.UUID]int
	inUse            int
	changed          chan struct{} // closed, and replaced, when a place frees
}

// take waits until target has a place, at most wait; it returns the
// function that gives the place back.
func (p *hookPlaces) take(ctx context.Context, target uuid.UUID, wait time.Duration) (func(), error) {
	t := time.NewTimer(wait)
	defer t.Stop()
	for {
		p.mu.Lock()
		if p.held[target] < p.perTarget && p.inUse < p.total {
			p.held[target]++
			p.inUse++
			p.mu.Unlock()
			return sync.OnceFunc(func() { p.give(target) }), nil
		}
		changed := p.changed
		p.mu.Unlock()
		select {
		case <-changed:
		case <-t.C:
			return nil, errHookBusy
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

func (p *hookPlaces) give(target uuid.UUID) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.held[target]--; p.held[target] <= 0 {
		delete(p.held, target)
	}
	p.inUse--
	close(p.changed)
	p.changed = make(chan struct{})
}

// hookFirstRead is the size of the first buffer for a body of length (-1
// when not given): its length, but at most 64 KB, before a place is held and
// after. The buffer grows as bytes arrive, so senders that never send what
// they announce pin little memory, even holding a place (#1249 review of
// #1264, #1301).
func hookFirstRead(length int64) int64 {
	if length <= 0 {
		return 512
	}
	return min(length, 64<<10)
}

var (
	bigHookWait  = 5 * time.Second
	hookReadWait = 15 * time.Second // GitHub gives up after 10 seconds
)

// errHookBusy: two large deliveries are being read; nothing was deployed.
var errHookBusy = &Error{Status: http.StatusServiceUnavailable, Code: "busy", Message: "Stackstead is reading other large webhook deliveries. Nothing was deployed: redeliver this one from the webhook's Recent deliveries in GitHub."}

// errHookUnread: the body did not arrive whole in time; nothing was deployed.
var errHookUnread = &Error{Status: http.StatusBadRequest, Code: "unread", Message: "This webhook delivery did not arrive whole in time, so nothing was deployed. Redeliver it from the webhook's Recent deliveries in GitHub."}

// readHookBody reads the body of r, up to limit bytes. A body past
// maxHookBody (by its Content-Length, or once that much was read) first
// takes one of target's bigHooks places, held until release is called,
// once the body was checked and read. tooLarge reports a body over limit,
// refused unread when its Content-Length says so.
func readHookBody(r *http.Request, target uuid.UUID, limit int64) (body []byte, release func(), tooLarge bool, err error) {
	release = func() {}
	if r.ContentLength > limit {
		return nil, release, true, nil
	}
	take := func() error {
		give, err := bigHooks.take(r.Context(), target, bigHookWait)
		if err == nil {
			release = give
		}
		return err
	}
	if r.ContentLength > maxHookBody {
		if err := take(); err != nil {
			return nil, release, false, err
		}
	}
	buf := bytes.NewBuffer(make([]byte, 0, hookFirstRead(r.ContentLength)+1))
	if _, err := io.Copy(buf, io.LimitReader(r.Body, maxHookBody+1)); err != nil {
		release()
		return nil, func() {}, false, err
	}
	if int64(buf.Len()) <= maxHookBody {
		return buf.Bytes(), release, false, nil
	}
	if limit <= maxHookBody {
		release()
		return nil, func() {}, true, nil
	}
	if r.ContentLength <= maxHookBody { // no length given, or a wrong one
		if err := take(); err != nil {
			return nil, release, false, err
		}
	}
	if _, err := io.Copy(buf, io.LimitReader(r.Body, limit-int64(buf.Len())+1)); err != nil {
		release()
		return nil, func() {}, false, err
	}
	if int64(buf.Len()) > limit {
		release()
		return nil, func() {}, true, nil
	}
	return buf.Bytes(), release, false, nil
}

// gitHubSignature is the form of X-Hub-Signature-256: sha256= and 64 hex
// characters. Anything else is refused before the body is read (#1247).
var gitHubSignature = regexp.MustCompile(`^sha256=[0-9a-fA-F]{64}$`)

// hookSeen remembers the signed GitHub deliveries that deployed, for a day,
// so the same one sent again (GitHub signs no time, so an old delivery stays
// valid) deploys nothing (#1247). The key is the target and the signature,
// which only the body can change; the delivery id header is not signed. It
// lives in memory: a restart forgets it.
type hookSeen struct {
	mu   sync.Mutex
	at   map[string]time.Time
	keep time.Duration
	max  int
}

var deliveriesSeen = &hookSeen{at: map[string]time.Time{}, keep: 24 * time.Hour, max: 20000}

// take says whether key is new, and remembers it if so.
func (h *hookSeen) take(key string, now time.Time) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if at, ok := h.at[key]; ok && now.Sub(at) < h.keep {
		return false
	}
	if len(h.at) >= h.max {
		for k, at := range h.at {
			if now.Sub(at) >= h.keep {
				delete(h.at, k)
			}
		}
		for k := range h.at { // still full: the oldest is not known, any goes
			if len(h.at) < h.max {
				break
			}
			delete(h.at, k)
		}
	}
	h.at[key] = now
	return true
}

// forget lets key be taken again: its deploy did not start.
func (h *hookSeen) forget(key string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.at, key)
}

// statusOf records the status an answer was written with.
type statusOf struct {
	http.ResponseWriter
	code int
}

func (s *statusOf) WriteHeader(code int) {
	s.code = code
	s.ResponseWriter.WriteHeader(code)
}

// errHookRefused is every refusal of a signed delivery: no such target, no
// webhook secret, a missing, malformed or wrong signature. One answer, so a
// sender learns nothing about which, beyond whether the target has a
// webhook secret: without one, a GitHub delivery is refused before its body
// is read (#1247).
var errHookRefused = &Error{Status: 401, Code: "unauthenticated", Message: "This webhook delivery was refused. Check the webhook's secret: make one beside the deploy token in Settings, API tokens."}

// signedWebhook checks a GitHub or GitLab delivery and deploys the tag its
// event names, if any.
func (s *server) signedWebhook(w http.ResponseWriter, r *http.Request, target uuid.UUID) {
	ctx := r.Context()
	if s.Box == nil {
		WriteError(w, errHookRefused, s.Logf)
		return
	}
	// GitLab's token is checked before the body is read, so an unknown
	// sender cannot make the server read the body; GitHub signs the body, so
	// it has to be read first, but only once the signature has its form and
	// the target has a secret to check it with (#1247).
	github := r.Header.Get("X-Hub-Signature-256") != "" || r.Header.Get("X-GitHub-Event") != ""
	var t tokens.Token
	var err error
	if github {
		if !gitHubSignature.MatchString(r.Header.Get("X-Hub-Signature-256")) {
			s.hookRefused(w, tokens.ErrInvalid)
			return
		}
		has, err := tokens.HasWebhookSecret(ctx, s.Pool, target)
		if err == nil && !has {
			err = tokens.ErrInvalid
		}
		if err != nil {
			s.hookRefused(w, err)
			return
		}
	} else {
		if t, err = tokens.ByWebhookSecret(ctx, s.Pool, s.Box, target, tokens.GitLab, r.Header.Get("X-Gitlab-Token"), nil); err != nil {
			s.hookRefused(w, err)
			return
		}
	}
	limit, words := int64(maxHookBody), "1 MB"
	if github {
		limit, words = maxSignedHookBody, "25 MB"
	}
	// The whole body arrives in time, or the delivery is given up (#1249).
	_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(hookReadWait))
	body, release, tooLarge, err := readHookBody(r, target, limit)
	defer release()
	switch {
	case errors.Is(err, errHookBusy):
		w.Header().Set("Retry-After", "30")
		WriteError(w, errHookBusy, s.Logf)
		return
	case err != nil:
		if s.Logf != nil {
			s.Logf("deploy webhook: reading the delivery: %v", err)
		}
		WriteError(w, errHookUnread, s.Logf)
		return
	case tooLarge:
		WriteError(w, &Error{Status: http.StatusRequestEntityTooLarge, Code: "too_large", Message: "This webhook delivery is larger than " + words + ", so it was not read and nothing was deployed. A tag push, a release or a published package deploys."}, s.Logf)
		return
	}
	if github {
		if t, err = tokens.ByWebhookSecret(ctx, s.Pool, s.Box, target, tokens.GitHub, r.Header.Get("X-Hub-Signature-256"), body); err != nil {
			s.hookRefused(w, err)
			return
		}
	}
	tag, ping, why := hookTag(r.Header, body)
	// The body is not needed any more: its place goes to the next delivery
	// before the deploy is started (#1249 review of #1264).
	release()
	switch {
	case ping:
		writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "message": "Stackstead got the ping. A published release, a pushed tag or a published package deploys its tag."})
	case tag == "":
		writeJSON(w, http.StatusAccepted, map[string]any{"status": "ignored", "message": why})
	case github:
		// The same signed delivery deploys once (#1247).
		key := target.String() + " " + strings.ToLower(r.Header.Get("X-Hub-Signature-256"))
		if !deliveriesSeen.take(key, time.Now()) {
			writeJSON(w, http.StatusOK, map[string]any{"status": "ignored", "message": "Stackstead already got this delivery in the last day, so it deployed nothing again. Publish a new release or tag to deploy."})
			return
		}
		rec := &statusOf{ResponseWriter: w, code: http.StatusOK}
		s.deployFor(rec, r, t, target, nil, tag, "", false)
		if rec.code >= 300 {
			deliveriesSeen.forget(key) // it did not deploy: it may be sent again
		}
	default:
		s.deployFor(w, r, t, target, nil, tag, "", false)
	}
}

// hookRefused answers a delivery that did not prove itself. A database
// error is logged (an outage is not a wrong secret) but answered the same.
func (s *server) hookRefused(w http.ResponseWriter, err error) {
	if !errors.Is(err, tokens.ErrInvalid) && s.Logf != nil {
		s.Logf("deploy webhook: checking the secret: %v", err)
	}
	WriteError(w, errHookRefused, s.Logf)
}

// hookTag reads the tag to deploy from a provider's event: a published
// GitHub release, a pushed tag (GitHub or GitLab), a published GitHub
// package version, or a GitLab release made. ping is GitHub's hello when
// the webhook is made. Any other event deploys nothing, and why says so.
func hookTag(h http.Header, body []byte) (tag string, ping bool, why string) {
	if event := h.Get("X-GitHub-Event"); event != "" {
		payload := body
		if ct, _, _ := mime.ParseMediaType(h.Get("Content-Type")); ct == "application/x-www-form-urlencoded" {
			v, err := url.ParseQuery(string(body))
			if err != nil {
				return "", false, "Nothing to deploy: the delivery could not be read."
			}
			payload = []byte(v.Get("payload"))
		}
		type pkg struct {
			PackageVersion struct {
				ContainerMetadata struct {
					Tag struct {
						Name string `json:"name"`
					} `json:"tag"`
				} `json:"container_metadata"`
			} `json:"package_version"`
		}
		var ev struct {
			Action  string `json:"action"`
			Ref     string `json:"ref"`
			Deleted bool   `json:"deleted"`
			Release struct {
				TagName    string `json:"tag_name"`
				Prerelease bool   `json:"prerelease"`
			} `json:"release"`
			RegistryPackage *pkg `json:"registry_package"`
			Package         *pkg `json:"package"`
		}
		if json.Unmarshal(payload, &ev) != nil {
			return "", false, "Nothing to deploy: the delivery is not JSON."
		}
		switch event {
		case "ping":
			return "", true, ""
		case "push":
			if t, ok := strings.CutPrefix(ev.Ref, "refs/tags/"); ok && !ev.Deleted {
				return t, false, ""
			}
			return "", false, "Nothing to deploy: a push deploys only when it pushes a tag."
		case "release":
			// GitHub says published for a pre-release too; like registry
			// watching, a pre-release is not deployed.
			if ev.Action == "published" && ev.Release.Prerelease {
				return "", false, "Nothing to deploy: " + ev.Release.TagName + " is a pre-release."
			}
			if ev.Action == "published" && ev.Release.TagName != "" {
				return ev.Release.TagName, false, ""
			}
			return "", false, "Nothing to deploy: a release deploys when it is published, not when it is " + ev.Action + "."
		case "registry_package", "package":
			p := ev.Package
			if event == "registry_package" {
				p = ev.RegistryPackage
			}
			if ev.Action == "published" && p != nil && p.PackageVersion.ContainerMetadata.Tag.Name != "" {
				return p.PackageVersion.ContainerMetadata.Tag.Name, false, ""
			}
			return "", false, "Nothing to deploy: only a published container image with a tag deploys."
		}
		return "", false, "Nothing to deploy: GitHub sent a " + event + " event. Choose releases, pushes or packages for this webhook."
	}
	event := h.Get("X-Gitlab-Event")
	var ev struct {
		Action string `json:"action"`
		Ref    string `json:"ref"`
		After  string `json:"after"`
		Tag    string `json:"tag"`
	}
	if json.Unmarshal(body, &ev) != nil {
		return "", false, "Nothing to deploy: the delivery is not JSON."
	}
	switch event {
	case "Tag Push Hook":
		// A deleted tag comes with after all zeros.
		if t, ok := strings.CutPrefix(ev.Ref, "refs/tags/"); ok && strings.Trim(ev.After, "0") != "" {
			return t, false, ""
		}
		return "", false, "Nothing to deploy: the tag was deleted."
	case "Release Hook":
		if ev.Action == "create" && ev.Tag != "" {
			return ev.Tag, false, ""
		}
		return "", false, "Nothing to deploy: a release deploys when it is made, not on " + ev.Action + "."
	}
	return "", false, "Nothing to deploy: GitLab sent " + event + ". Choose tag push or release events for this webhook."
}
