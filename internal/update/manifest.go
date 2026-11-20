package update

// Release manifests and channel indexes, as the release workflow signs and
// uploads them to the release bucket (design section 5), and choosing what
// to offer from an index.

import (
	"crypto/ed25519"
	"errors"
)

// File is one file of a release.
type File struct {
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

// Manifest describes one release. Its signature covers its exact bytes.
type Manifest struct {
	Version   string `json:"version"`
	Channel   string `json:"channel"` // rc or final
	Date      string `json:"date"`
	MinFrom   string `json:"minFrom,omitempty"` // the oldest version that may update straight to this one
	Changelog string `json:"changelog"`
	Files     []File `json:"files"`
}

// Entry is one release in a channel's index.
type Entry struct {
	Version string `json:"version"`
	Date    string `json:"date"`
	MinFrom string `json:"minFrom,omitempty"`
}

// Index lists every release on a channel.
type Index struct {
	Versions []Entry `json:"versions"`
}

// ErrUntrusted is a manifest or index that no trusted key signed.
var ErrUntrusted = errors.New("what came back was not signed by Stackstead")

// Verify checks that one of keys signed body.
func Verify(body, sig []byte, keys []ed25519.PublicKey) error {
	for _, k := range keys {
		if len(k) == ed25519.PublicKeySize && ed25519.Verify(k, body, sig) {
			return nil
		}
	}
	return ErrUntrusted
}

// Choice is what to offer a running version.
type Choice struct {
	Offer      Entry  // the version to update to now
	Newest     Entry  // the newest version on the channel newer than the running one
	NeedsFirst string // when Newest cannot be reached straight away: the version it needs first
	OK         bool   // an update is offered
}

// Pick chooses, from a channel's index, the newest version the running one
// may update to straight away. An older or equal version is never offered,
// nor a pre-release on the finals channel.
func Pick(running Version, channel string, idx Index) Choice {
	var c Choice
	var offer, newest *Version
	for _, e := range idx.Versions {
		ev, err := ParseVersion(e.Version)
		if err != nil || !running.Less(ev) || (channel == "final" && ev.IsRC()) {
			continue
		}
		if newest == nil || newest.Less(ev) {
			x := ev
			newest, c.Newest = &x, e
		}
		if e.MinFrom != "" {
			min, err := ParseVersion(e.MinFrom)
			if err != nil || running.Less(min) {
				continue
			}
		}
		if offer == nil || offer.Less(ev) {
			x := ev
			offer, c.Offer = &x, e
		}
	}
	c.OK = offer != nil
	if newest != nil && (offer == nil || offer.Less(*newest)) {
		c.NeedsFirst = c.Newest.MinFrom
	}
	return c
}
