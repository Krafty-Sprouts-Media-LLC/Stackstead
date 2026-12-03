// The Cloudflare connector: with an API token, Stackstead creates and fixes
// the DNS records of its own domains, and proves domains through DNS for
// their HTTPS certificates. It only ever changes records it made itself,
// which carry the comment "managed by Stackstead".
package integrations

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

// CloudflareAPI is Cloudflare's API address.
const CloudflareAPI = "https://api.cloudflare.com/client/v4"

// ManagedComment marks the DNS records Stackstead made.
const ManagedComment = "managed by Stackstead"

// ErrNotOurs means a record of that name exists that Stackstead did not make.
var ErrNotOurs = errors.New("a DNS record of that name exists that Stackstead did not make")

// NotOursError is ErrNotOurs (errors.Is matches it) with what the record
// left alone is: where it points, and whether it carries Stackstead's mark,
// that is, Stackstead made it and the owner pointed it elsewhere since
// (#1245), rather than one Stackstead never made.
type NotOursError struct {
	Content string // where it points (an address, or a name for a CNAME)
	Changed bool   // Stackstead's mark is on it: made by Stackstead, changed by the owner
}

// Error is ErrNotOurs's text.
func (e *NotOursError) Error() string { return ErrNotOurs.Error() }

// Is makes errors.Is(err, ErrNotOurs) true.
func (e *NotOursError) Is(target error) bool { return target == ErrNotOurs }

// notOurs is the error for record r, left alone.
func notOurs(r Record) error {
	return &NotOursError{Content: r.Content, Changed: r.Comment == ManagedComment}
}

// Cloudflare talks to Cloudflare's API with one token.
type Cloudflare struct {
	BaseURL string // empty means CloudflareAPI
	Token   string
	HTTP    *http.Client
}

// Zone is a Cloudflare zone (a domain).
type Zone struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Record is a DNS record.
type Record struct {
	ID      string `json:"id,omitempty"`
	Type    string `json:"type"`
	Name    string `json:"name"`
	Content string `json:"content"`
	TTL     int    `json:"ttl,omitempty"`
	Proxied bool   `json:"proxied"`
	Comment string `json:"comment"`
}

type cfError struct {
	status int
	msg    string
}

func (e *cfError) Error() string { return e.msg }

func (c Cloudflare) do(ctx context.Context, method, path string, body, out any) error {
	base := c.BaseURL
	if base == "" {
		base = CloudflareAPI
	}
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = strings.NewReader(string(b))
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, base+path, rd)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("Content-Type", "application/json")
	hc := c.HTTP
	if hc == nil {
		hc = http.DefaultClient
	}
	res, err := hc.Do(req)
	if err != nil {
		return fmt.Errorf("could not reach Cloudflare: %w", err)
	}
	defer func() { _ = res.Body.Close() }()
	var env struct {
		Success bool
		Errors  []struct{ Message string }
		Result  json.RawMessage
	}
	_ = json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(&env)
	if res.StatusCode >= 300 || !env.Success {
		msg := res.Status
		if len(env.Errors) > 0 {
			msg = env.Errors[0].Message
		}
		return &cfError{status: res.StatusCode, msg: msg}
	}
	if out != nil {
		return json.Unmarshal(env.Result, out)
	}
	return nil
}

// Test checks the token: it works, sees at least one zone, and may edit DNS
// there (by adding and removing a TXT record). Every zone is tried (#604):
// it returns the zones the token may edit, and fails only when there are
// none.
func (c Cloudflare) Test(ctx context.Context) ([]Zone, error) {
	var v struct{ Status string }
	if err := c.do(ctx, http.MethodGet, "/user/tokens/verify", nil, &v); err != nil || v.Status != "active" {
		return nil, errors.New("Cloudflare does not accept this token. Check that it was copied whole and has not expired.") //nolint:staticcheck // a sentence for people
	}
	zones, err := c.Zones(ctx)
	if err != nil || len(zones) == 0 {
		return nil, errors.New("This token cannot see any domains. Create one with Zone, Zone, Read and Zone, DNS, Edit.") //nolint:staticcheck // a sentence for people
	}
	var editable []Zone
	for _, z := range zones {
		if c.canEdit(ctx, z) {
			editable = append(editable, z)
		}
	}
	if len(editable) == 0 {
		return nil, fmt.Errorf("This token cannot edit DNS for %s. Create one with Zone, DNS, Edit.", zones[0].Name) //nolint:staticcheck // a sentence for people
	}
	return editable, nil
}

// canEdit adds and removes a TXT record in z.
func (c Cloudflare) canEdit(ctx context.Context, z Zone) bool {
	var rec Record
	if err := c.do(ctx, http.MethodPost, "/zones/"+z.ID+"/dns_records", Record{Type: "TXT", Name: "_stackstead-check." + z.Name, Content: "stackstead token check", TTL: 60, Comment: ManagedComment}, &rec); err != nil {
		return false
	}
	_ = c.do(ctx, http.MethodDelete, "/zones/"+z.ID+"/dns_records/"+rec.ID, nil, nil)
	return true
}

// zonePages caps how many pages of 50 zones are read (#604: before, only
// the first 50 were).
const zonePages = 20

// Zones lists every domain the token can see, page by page.
func (c Cloudflare) Zones(ctx context.Context) ([]Zone, error) {
	var all []Zone
	for page := 1; page <= zonePages; page++ {
		var zones []Zone
		if err := c.do(ctx, http.MethodGet, "/zones?per_page=50&page="+strconv.Itoa(page), nil, &zones); err != nil {
			return all, err
		}
		all = append(all, zones...)
		if len(zones) < 50 {
			break
		}
	}
	return all, nil
}

// ZoneFor finds the zone a host belongs to (the longest matching name).
func ZoneFor(zones []Zone, host string) (Zone, bool) {
	var best Zone
	for _, z := range zones {
		if (host == z.Name || strings.HasSuffix(host, "."+z.Name)) && len(z.Name) > len(best.Name) {
			best = z
		}
	}
	return best, best.ID != ""
}

// Ensure makes host point to ip with a record Stackstead manages: it adds
// one, or fixes its own. Any A, AAAA or CNAME of that name it did not make
// is left alone (ErrNotOurs), whatever its type (#562). Updating changes only
// where the record points: its proxy setting stays as the owner left it, so
// a name proxied through Cloudflare stays proxied (#558); proxied applies
// to a new record only. Its own record of the other address type (an A left
// from before an IPv6 move) is removed. It says what it did: created,
// updated or unchanged.
func (c Cloudflare) Ensure(ctx context.Context, z Zone, host, ip string, proxied bool) (string, error) {
	what, _, err := c.ensure(ctx, z, host, nil, ip, &proxied)
	return what, err
}

// EnsureFrom is Ensure for a record Stackstead already keeps track of at
// from, the addresses it set (#1140): one of its own records moves only
// while it still points at one of them, or already at ip (from may be
// empty: then only a record already at ip is its own). One the owner pointed elsewhere
// by hand is theirs now (ErrNotOurs, #559), and is never moved back. With no
// record at all, one is made, as Ensure does, proxied as asked, or not at
// all when proxied is nil (not known): then it says "missing". A record of
// the other address type it replaces passes on its proxy setting (#1245):
// Stackstead never turns one off. It also says whether the record it leaves
// is proxied, for the caller to keep.
func (c Cloudflare) EnsureFrom(ctx context.Context, z Zone, host string, from []string, ip string, proxied *bool) (what string, proxiedNow bool, err error) {
	if from == nil {
		from = []string{}
	}
	return c.ensure(ctx, z, host, from, ip, proxied)
}

// RemoveOwn deletes host's A or AAAA record if Stackstead made it and it
// still points to ip (#559): a record the owner changed or took over is
// theirs and is left. It says whether one was removed.
func (c Cloudflare) RemoveOwn(ctx context.Context, z Zone, host, ip string) (bool, error) {
	var recs []Record
	if err := c.do(ctx, http.MethodGet, "/zones/"+z.ID+"/dns_records?name="+url.QueryEscape(host), nil, &recs); err != nil {
		return false, err
	}
	removed := false
	for _, r := range recs {
		if (r.Type != "A" && r.Type != "AAAA") || r.Comment != ManagedComment || r.Content != ip {
			continue
		}
		if err := c.do(ctx, http.MethodDelete, "/zones/"+z.ID+"/dns_records/"+r.ID, nil, nil); err != nil {
			return removed, err
		}
		removed = true
	}
	return removed, nil
}

// MoveOwn moves host's record from an address Stackstead set (from) to its
// server's new one (to), and never makes one (#1140): only a record of
// Stackstead's that still points at from (or already at to) moves; one the
// owner pointed elsewhere is theirs (ErrNotOurs, #559). When to is of the
// other family (IPv4 to IPv6), the A record is replaced by an AAAA record,
// keeping its proxy setting, rather than forgotten. It says what it did:
// updated, unchanged, or none when there is no such record.
//
// It returns without error only once no record of Stackstead's is left at
// from (a failed delete is an error, so the caller keeps tracking from and
// the next run tries again): a record left on an old address, untracked, is
// a takeover (#1155 review).
func (c Cloudflare) MoveOwn(ctx context.Context, z Zone, host string, from []string, to string) (string, error) {
	typ := "A"
	if parsed := net.ParseIP(to); parsed != nil && parsed.To4() == nil {
		typ = "AAAA"
	}
	var recs []Record
	if err := c.do(ctx, http.MethodGet, "/zones/"+z.ID+"/dns_records?name="+url.QueryEscape(host), nil, &recs); err != nil {
		return "", err
	}
	var target *Record // the record of the new family that ends at to
	var old []Record   // Stackstead's records still at from
	proxied, found := false, false
	for i, r := range recs {
		if r.Type != "A" && r.Type != "AAAA" && r.Type != "CNAME" {
			continue
		}
		if r.Comment != ManagedComment || (r.Content != to && !slices.Contains(from, r.Content)) {
			return "", notOurs(r)
		}
		found = true
		proxied = proxied || r.Proxied
		switch {
		case r.Type == typ && r.Content == to:
			target = &recs[i]
		case slices.Contains(from, r.Content):
			old = append(old, r)
		}
	}
	if !found {
		return "none", nil
	}
	what := "unchanged"
	if target == nil {
		// One of its own records of the new family at from is moved;
		// otherwise a new one is made first, so the name is never left
		// without one.
		for i, r := range old {
			if r.Type == typ {
				if err := c.do(ctx, http.MethodPatch, "/zones/"+z.ID+"/dns_records/"+r.ID, map[string]any{"content": to}, nil); err != nil {
					return "", err
				}
				old = append(old[:i], old[i+1:]...)
				target = &r
				break
			}
		}
		if target == nil {
			if err := c.do(ctx, http.MethodPost, "/zones/"+z.ID+"/dns_records", Record{Type: typ, Name: host, Content: to, TTL: 1, Proxied: proxied, Comment: ManagedComment}, nil); err != nil {
				return "", err
			}
		}
		what = "updated"
	}
	for _, r := range old {
		if err := c.do(ctx, http.MethodDelete, "/zones/"+z.ID+"/dns_records/"+r.ID, nil, nil); err != nil {
			return "", fmt.Errorf("its old record at %s could not be removed yet: %w", r.Content, err)
		}
		what = "updated"
	}
	return what, nil
}

// ensure is Ensure and EnsureFrom: a nil from trusts any record of
// Stackstead's; otherwise only one still at one of them or already at ip.
func (c Cloudflare) ensure(ctx context.Context, z Zone, host string, from []string, ip string, proxied *bool) (string, bool, error) {
	typ := "A"
	if parsed := net.ParseIP(ip); parsed != nil && parsed.To4() == nil {
		typ = "AAAA"
	}
	var recs []Record
	if err := c.do(ctx, http.MethodGet, "/zones/"+z.ID+"/dns_records?name="+url.QueryEscape(host), nil, &recs); err != nil {
		return "", false, err
	}
	var ours *Record
	var stale []Record
	for i, r := range recs {
		if r.Type != "A" && r.Type != "AAAA" && r.Type != "CNAME" {
			continue
		}
		if r.Comment != ManagedComment || (from != nil && r.Content != ip && !slices.Contains(from, r.Content)) {
			return "", false, notOurs(r)
		}
		// One record of its own is kept; any other of its own (another
		// type, or a second of the same type left by a move cut short) goes.
		if ours == nil && (r.Type == typ || r.Type == "CNAME") {
			ours = &recs[i]
		} else {
			stale = append(stale, r)
		}
	}
	what, now := "unchanged", false
	if ours != nil {
		now = ours.Proxied // a change of address keeps it
	}
	switch {
	case ours == nil:
		// A record of its own it replaces (an A, on a move to IPv6) passes
		// on the owner's proxy setting: turned off, the server's address
		// would be exposed and Cloudflare's protection skipped (#1245).
		// Stackstead never turns a proxy off by itself.
		if proxied == nil && len(stale) == 0 {
			return "missing", false, nil // how to make it is not known
		}
		on := proxied != nil && *proxied
		for _, r := range stale {
			on = on || r.Proxied
		}
		if err := c.do(ctx, http.MethodPost, "/zones/"+z.ID+"/dns_records", Record{Type: typ, Name: host, Content: ip, TTL: 1, Proxied: on, Comment: ManagedComment}, nil); err != nil {
			return "", false, err
		}
		what, now = "created", on
	case ours.Content != ip:
		if err := c.do(ctx, http.MethodPatch, "/zones/"+z.ID+"/dns_records/"+ours.ID, map[string]any{"content": ip}, nil); err != nil {
			return "", false, err
		}
		what = "updated"
	}
	for _, r := range stale {
		if err := c.do(ctx, http.MethodDelete, "/zones/"+z.ID+"/dns_records/"+r.ID, nil, nil); err != nil {
			return what, now, err
		}
		what = "updated"
	}
	return what, now, nil
}
