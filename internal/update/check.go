package update

// The hourly check (design section 6): read the channel's signed index from
// GitHub, or from a release bucket when one is set (#2496), choose what to offer, read and verify that version's
// signed manifest, and keep the result for the screen.

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"math/rand/v2"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
)

// releaseKeyAAD names the sealed read-only key.
const releaseKeyAAD = "release-source"

// What the screen is told when a check finds nothing usable.
const (
	untrustedText = "The last check could not be trusted."
	devText       = "This is a development build; it does not update itself."
)

// State is what the Updates screen shows. It never holds the bucket key.
type State struct {
	Running    string     `json:"running"`
	Channel    string     `json:"channel"` // rc or final, after the default rule
	CheckedAt  *time.Time `json:"checkedAt"`
	CheckError string     `json:"checkError"`
	Offer      *Manifest  `json:"offer"`
	Newest     string     `json:"newest"`
	NeedsFirst string     `json:"needsFirst"`
	Undone     string     `json:"undone"`
	Auto       bool       `json:"auto"`
	Hour       int        `json:"hour"`
	Days       []int      `json:"days"`
	TimeZone   string     `json:"timeZone"`
	Last       *Result    `json:"last"` // how the last update ended, until dismissed
	// OwnStorage: updates come from a release bucket set here, not from GitHub.
	OwnStorage bool   `json:"ownStorage"`
	Endpoint   string `json:"endpoint"`
	Bucket     string `json:"bucket"`
	KeyID      string `json:"keyId"`
}

// defaultChannel is rc when the running version is a pre-release, final
// otherwise.
func defaultChannel(running string) string {
	if v, err := ParseVersion(running); err == nil && v.IsRC() {
		return "rc"
	}
	return "final"
}

// LoadState reads the update settings and the last check's result. Running
// and the default channel are filled in by the Checker.
func LoadState(ctx context.Context, q db.Querier) (State, error) {
	var st State
	var offer, last []byte
	err := q.QueryRow(ctx, `select release_endpoint, release_bucket, release_key_id, release_key_sealed is not null,
			update_channel, update_auto, update_hour, update_days, update_time_zone, update_checked_at, update_check_error,
			update_offer, update_newest, update_needs_first, update_undone, update_last
		from instance where id = 1`).Scan(&st.Endpoint, &st.Bucket, &st.KeyID, &st.OwnStorage,
		&st.Channel, &st.Auto, &st.Hour, &st.Days, &st.TimeZone, &st.CheckedAt, &st.CheckError,
		&offer, &st.Newest, &st.NeedsFirst, &st.Undone, &last)
	if err != nil {
		return st, err
	}
	if len(last) > 0 {
		var r Result
		if err := json.Unmarshal(last, &r); err == nil {
			st.Last = &r
		}
	}
	st.OwnStorage = st.OwnStorage && st.Endpoint != "" && st.Bucket != ""
	if len(offer) > 0 {
		var m Manifest
		if err := json.Unmarshal(offer, &m); err == nil {
			st.Offer = &m
		}
	}
	return st, nil
}

// Checker checks for a newer version.
type Checker struct {
	Pool    *pgxpool.Pool
	Box     *secrets.Box
	Running string // this build's version; "dev" never checks
	Keys    []ed25519.PublicKey
	Now     func() time.Time
	// NewSource opens the bucket (NewS3Source when nil).
	NewSource func(endpoint, bucket, keyID, secret string) Source
	// NewGitHub opens Stackstead's public releases (NewGitHubSource when nil).
	NewGitHub func() Source
	Logf      func(string, ...any)
	// Retry waits before asking once more when the channel file and its
	// signature do not match (a release may be uploading them); a few
	// seconds when nil.
	Retry func()
}

func (c *Checker) now() time.Time {
	if c.Now != nil {
		return c.Now()
	}
	return time.Now()
}

// State is the stored state with this build's version and channel.
func (c *Checker) State(ctx context.Context) (State, error) {
	st, err := LoadState(ctx, c.Pool)
	if err != nil {
		return st, err
	}
	st.Running = c.Running
	if st.Channel == "" {
		st.Channel = defaultChannel(c.Running)
	}
	// An offer that is not newer than what runs (just installed) is over.
	if st.Offer != nil {
		run, err1 := ParseVersion(c.Running)
		off, err2 := ParseVersion(st.Offer.Version)
		if err1 != nil || err2 != nil || !run.Less(off) {
			st.Offer, st.NeedsFirst, st.Newest = nil, "", ""
		}
	}
	return st, nil
}

// errUnreachable wraps releases that could not be read.
type errUnreachable struct{ err error }

func (e errUnreachable) Error() string {
	return "Could not read the releases: " + e.err.Error()
}

// Check reads the releases now and stores what it found. Errors about where
// they come from are stored for the screen,
// not returned.
func (c *Checker) Check(ctx context.Context) (State, error) {
	st, err := c.State(ctx)
	if err != nil {
		return st, err
	}
	running, perr := ParseVersion(c.Running)
	var choice Choice
	var offer *Manifest
	switch {
	case perr != nil:
		err = sentence(devText)
	default:
		choice, offer, err = c.find(ctx, running, st.Channel)
	}
	text := ""
	switch {
	case err == nil:
	case errors.Is(err, ErrUntrusted):
		text = untrustedText
	default:
		text = err.Error()
	}
	if text != "" {
		choice, offer = Choice{}, nil
		if c.Logf != nil {
			c.Logf("update check: %s", text)
		}
	}
	var offerJSON []byte
	if offer != nil {
		offerJSON, _ = json.Marshal(offer)
	}
	if _, err := c.Pool.Exec(ctx, `update instance set update_checked_at = $1, update_check_error = $2, update_offer = $3,
		update_newest = $4, update_needs_first = $5 where id = 1`,
		c.now(), text, offerJSON, choice.Newest.Version, choice.NeedsFirst); err != nil {
		return st, err
	}
	return c.State(ctx)
}

// find reads and verifies the channel's index, chooses, then reads and
// verifies the chosen version's manifest.
func (c *Checker) find(ctx context.Context, running Version, channel string) (Choice, *Manifest, error) {
	src, err := c.source(ctx)
	if err != nil {
		return Choice{}, nil, err
	}
	body, sig, err := signedPair(ctx, src, "channels/"+channel)
	if err != nil {
		return Choice{}, nil, err
	}
	if Verify(body, sig, c.Keys) != nil {
		// Possibly caught between a release's two uploads: ask once more.
		if c.Retry != nil {
			c.Retry()
		} else {
			time.Sleep(5 * time.Second)
		}
		if body, sig, err = signedPair(ctx, src, "channels/"+channel); err != nil {
			return Choice{}, nil, err
		}
		if err := Verify(body, sig, c.Keys); err != nil {
			return Choice{}, nil, err
		}
	}
	var idx Index
	if err := json.Unmarshal(body, &idx); err != nil {
		return Choice{}, nil, ErrUntrusted
	}
	choice := Pick(running, channel, idx)
	if !choice.OK {
		return choice, nil, nil
	}
	m, err := ReadManifest(ctx, src, choice.Offer.Version, c.Keys)
	if err != nil {
		return Choice{}, nil, err
	}
	return choice, &m, nil
}

// ReadManifest reads a version's manifest and checks its signature and that
// it is the version asked for.
func ReadManifest(ctx context.Context, src Source, version string, keys []ed25519.PublicKey) (Manifest, error) {
	body, sig, err := signedPair(ctx, src, "releases/"+version+"/manifest")
	if err != nil {
		return Manifest{}, err
	}
	if err := Verify(body, sig, keys); err != nil {
		return Manifest{}, err
	}
	var m Manifest
	if err := json.Unmarshal(body, &m); err != nil || m.Version != version {
		return Manifest{}, ErrUntrusted
	}
	return m, nil
}

// signedPair reads base+".json" and base+".sig".
func signedPair(ctx context.Context, src Source, base string) ([]byte, []byte, error) {
	body, err := src.Get(ctx, base+".json")
	if err != nil {
		return nil, nil, errUnreachable{err}
	}
	sig, err := src.Get(ctx, base+".sig")
	if err != nil {
		return nil, nil, errUnreachable{err}
	}
	return body, sig, nil
}

// source opens where updates come from: GitHub, or the bucket set here, with
// its sealed read-only key.
func (c *Checker) source(ctx context.Context) (Source, error) {
	st, err := LoadState(ctx, c.Pool)
	if err != nil {
		return nil, err
	}
	if !st.OwnStorage {
		if c.NewGitHub != nil {
			return c.NewGitHub(), nil
		}
		return NewGitHubSource(Repository), nil
	}
	return OpenSource(ctx, c.Pool, c.Box, c.NewSource)
}

// OpenSource opens the release bucket set for the installation.
func OpenSource(ctx context.Context, q db.Querier, box *secrets.Box, open func(endpoint, bucket, keyID, secret string) Source) (Source, error) {
	var endpoint, bucket, keyID string
	var sealed []byte
	if err := q.QueryRow(ctx, `select release_endpoint, release_bucket, release_key_id, release_key_sealed from instance where id = 1`).
		Scan(&endpoint, &bucket, &keyID, &sealed); err != nil {
		return nil, err
	}
	secret, err := box.Open(sealed, releaseKeyAAD)
	if err != nil {
		return nil, errors.New("the release bucket's key cannot be opened; save it again under Settings, Control server")
	}
	if open == nil {
		open = NewS3Source
	}
	return open(endpoint, bucket, keyID, string(secret)), nil
}

// NextCheck is the first time after now at minute past an hour.
func NextCheck(now time.Time, minute int) time.Time {
	next := now.Truncate(time.Hour).Add(time.Duration(minute) * time.Minute)
	if !next.After(now) {
		next = next.Add(time.Hour)
	}
	return next
}

// Run checks once an hour at a fixed random minute (so many servers do not
// ask at once, and the check never drifts past the automatic window's
// hour), until ctx ends. After each check, after runs (automatic updates).
func (c *Checker) Run(ctx context.Context, after func(ctx context.Context, st State)) {
	minute := rand.IntN(60)
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Until(NextCheck(time.Now(), minute))):
		}
		st, err := c.Check(ctx)
		if err != nil {
			if c.Logf != nil {
				c.Logf("update check: %v", err)
			}
			continue
		}
		if after != nil {
			after(ctx, st)
		}
	}
}
