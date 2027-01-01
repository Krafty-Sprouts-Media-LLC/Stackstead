package main

// Pruning the release bucket (owner, 2026-12-03): every gigabyte there is
// paid, so it keeps only what control servers need. Kept: channels/, the
// newest 3 final releases, the newest pre-release, each channel's newest
// entry, and every version those need first (their minFrom, in turn).
// Every other releases/<version>/ folder goes, and its entries leave both
// channel indexes, signed again, before any folder is removed, so an index
// never lists a version whose files are gone. GitHub releases are never
// touched: installs and rebuilds download from there.

import (
	"bytes"
	"crypto/ed25519"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/update"
)

// releaseBucket is what pruning needs of the bucket.
type releaseBucket interface {
	// Versions are the folder names under releases/.
	Versions() ([]string, error)
	// Get reads an object; found is false only when it is not there.
	Get(key string) (body []byte, found bool, err error)
	Put(key string, body []byte) error
	// RemoveVersion deletes releases/<v>/ and everything in it.
	RemoveVersion(v string) error
}

// pruneChannels are the channel indexes, each signed.
var pruneChannels = []string{"rc", "final"}

// keepFinals is how many final releases stay.
const keepFinals = 3

// keptVersions is what the bucket keeps of versions (folders and index
// entries), as described above. Only a version with its folder and an
// index entry (whole) counts toward the newest releases kept; also is kept
// whatever it is (the version being published).
func keptVersions(versions []string, whole func(string) bool, indexes map[string]update.Index, also ...string) map[string]bool {
	keep := map[string]bool{}
	for _, v := range also {
		keep[v] = true
	}
	type pv struct {
		s string
		v update.Version
	}
	var finals, rcs []pv
	for _, s := range versions {
		v, err := update.ParseVersion(s)
		if err != nil || !whole(s) {
			continue
		}
		if v.IsRC() {
			rcs = append(rcs, pv{s, v})
		} else {
			finals = append(finals, pv{s, v})
		}
	}
	newestFirst := func(a, b pv) int {
		switch {
		case b.v.Less(a.v):
			return -1
		case a.v.Less(b.v):
			return 1
		}
		return 0
	}
	slices.SortFunc(finals, newestFirst)
	slices.SortFunc(rcs, newestFirst)
	for i := 0; i < len(finals) && i < keepFinals; i++ {
		keep[finals[i].s] = true
	}
	if len(rcs) > 0 {
		keep[rcs[0].s] = true
	}
	minFrom := map[string]string{}
	finalIdx := map[string]bool{}
	for _, e := range indexes["final"].Versions {
		finalIdx[e.Version] = true
	}
	for _, idx := range indexes {
		var newest *update.Version
		newestS := ""
		for _, e := range idx.Versions {
			if e.MinFrom != "" {
				minFrom[e.Version] = e.MinFrom
			}
			if v, err := update.ParseVersion(e.Version); err == nil && (newest == nil || newest.Less(v)) {
				newest, newestS = &v, e.Version
			}
		}
		if newestS != "" {
			keep[newestS] = true
		}
	}
	// A server older than a kept version's minFrom must first update to a
	// version from minFrom up (update.Pick): one such step stays, the
	// oldest whole one below the kept version (a final one for a final
	// release, which is all a server on the final channel sees), unless one
	// is kept already; and what that one needs, in turn.
	for changed := true; changed; {
		changed = false
		for k := range keep {
			m := minFrom[k]
			if m == "" {
				continue
			}
			kv, err1 := update.ParseVersion(k)
			mv, err2 := update.ParseVersion(m)
			if err1 != nil || err2 != nil {
				continue
			}
			var step string
			var stepV update.Version
			covered := false
			for _, s := range versions {
				v, err := update.ParseVersion(s)
				if err != nil || v.Less(mv) || !v.Less(kv) || !whole(s) || (!kv.IsRC() && (v.IsRC() || !finalIdx[s])) {
					continue
				}
				if keep[s] {
					covered = true
					break
				}
				if step == "" || v.Less(stepV) {
					step, stepV = s, v
				}
			}
			if !covered && step != "" {
				keep[step] = true
				changed = true
			}
		}
	}
	return keep
}

// prune removes from the bucket what keptVersions does not keep, and
// returns the versions removed (or, with dryRun, those it would remove,
// changing nothing). The indexes, read only if priv's key signed them, are
// written first; a folder whose removal fails is reported, and the indexes
// stay valid, since they no longer list it.
func prune(b releaseBucket, priv ed25519.PrivateKey, dryRun bool, also ...string) ([]string, error) {
	pub := priv.Public().(ed25519.PublicKey)
	folders, err := b.Versions()
	if err != nil {
		return nil, fmt.Errorf("listing the releases failed: %w", err)
	}
	indexes := map[string]update.Index{}
	raw := map[string][2][]byte{} // each index's body and signature as read
	for _, ch := range pruneChannels {
		body, found, err := b.Get("channels/" + ch + ".json")
		if err != nil {
			return nil, fmt.Errorf("reading channel %s failed: %w", ch, err)
		}
		var sig []byte
		if found {
			if sig, _, err = b.Get("channels/" + ch + ".sig"); err != nil {
				return nil, fmt.Errorf("reading channel %s's signature failed: %w", ch, err)
			}
		}
		idx, err := existingIndex(body, sig, found, pub)
		if err != nil {
			return nil, fmt.Errorf("channel %s: %w", ch, err)
		}
		if found {
			indexes[ch] = idx
			raw[ch] = [2][]byte{body, sig}
		}
	}
	// Without an index nothing counts as published, so nothing would be
	// kept: a wrong bucket or lost indexes must never empty the bucket.
	if len(indexes) == 0 {
		return nil, fmt.Errorf("no channel index in the bucket (channels/rc.json, channels/final.json), so nothing was removed; check RELEASE_BUCKET")
	}
	// Every version the bucket knows of: its folders and index entries.
	all := slices.Clone(folders)
	for _, idx := range indexes {
		for _, e := range idx.Versions {
			if !slices.Contains(all, e.Version) {
				all = append(all, e.Version)
			}
		}
	}
	listed := map[string]bool{}
	for _, idx := range indexes {
		for _, e := range idx.Versions {
			listed[e.Version] = true
		}
	}
	whole := func(v string) bool { return listed[v] && slices.Contains(folders, v) }
	keep := keptVersions(all, whole, indexes, also...)
	var gone []string
	for _, v := range all {
		if _, err := update.ParseVersion(v); err == nil && !keep[v] {
			gone = append(gone, v)
		}
	}
	slices.Sort(gone)
	if dryRun || len(gone) == 0 {
		return gone, nil
	}
	// The indexes first, so none ever lists a version whose files are gone.
	for _, ch := range pruneChannels {
		idx, ok := indexes[ch]
		if !ok {
			continue
		}
		out := update.Index{Versions: []update.Entry{}}
		for _, e := range idx.Versions {
			if keep[e.Version] {
				out.Versions = append(out.Versions, e)
			}
		}
		if len(out.Versions) == len(idx.Versions) {
			continue
		}
		body, err := json.MarshalIndent(out, "", "  ")
		if err != nil {
			return nil, err
		}
		if err := putSigned(b, priv, ch, body, raw[ch][0], raw[ch][1]); err != nil {
			return nil, err
		}
	}
	var failed []string
	var removed []string
	for _, v := range gone {
		if !slices.Contains(folders, v) {
			continue // only in an index, which no longer lists it
		}
		if err := b.RemoveVersion(v); err != nil {
			failed = append(failed, v+" ("+err.Error()+")")
			continue
		}
		removed = append(removed, v)
	}
	if len(failed) > 0 {
		return removed, fmt.Errorf("could not remove %s; the channel indexes no longer list them, so run the prune again", strings.Join(failed, ", "))
	}
	return gone, nil
}

// putSigned writes a channel's index and then its signature, trying each a
// few times. Should either write fail, the old index and signature go back
// exactly as they were, so the bucket always holds a signed pair: an index
// signed by nothing would stop every control server's updates and every
// later publish.
func putSigned(b releaseBucket, priv ed25519.PrivateKey, ch string, body, oldBody, oldSig []byte) error {
	try := func(key string, data []byte) error {
		var err error
		for range 3 {
			if err = b.Put(key, data); err == nil {
				return nil
			}
		}
		return err
	}
	if oldBody == nil {
		// A channel's first index: its signature goes first, as a signature
		// alone is no index yet and the next publish starts again.
		if err := try("channels/"+ch+".sig", ed25519.Sign(priv, body)); err != nil {
			return fmt.Errorf("signing channel %s failed: %w", ch, err)
		}
		if err := try("channels/"+ch+".json", body); err != nil {
			return fmt.Errorf("updating channel %s failed: %w", ch, err)
		}
		return nil
	}
	err := try("channels/"+ch+".json", body)
	if err == nil {
		if err = try("channels/"+ch+".sig", ed25519.Sign(priv, body)); err == nil {
			return nil
		}
	}
	// A failed write may still have landed: put back exactly what was
	// there, which its old signature still matches.
	if try("channels/"+ch+".json", oldBody) == nil && try("channels/"+ch+".sig", oldSig) == nil {
		return fmt.Errorf("updating channel %s failed, so it was put back as it was and nothing was removed: %w", ch, err)
	}
	return fmt.Errorf("updating channel %s failed, and putting it back failed too: control servers cannot update until channels/%s.json and .sig match. Run the prune again: %w", ch, ch, err)
}

// s3Bucket is the release bucket through the aws command line.
type s3Bucket struct{ base, endpoint string }

func (s s3Bucket) aws(stdin []byte, args ...string) ([]byte, error) {
	c := exec.Command("aws", append([]string{"s3"}, append(args, "--endpoint-url", s.endpoint)...)...)
	c.Env = append(os.Environ(), "AWS_ACCESS_KEY_ID="+os.Getenv("RELEASE_KEY_ID"), "AWS_SECRET_ACCESS_KEY="+os.Getenv("RELEASE_KEY_SECRET"), "AWS_DEFAULT_REGION=auto")
	if stdin != nil {
		c.Stdin = bytes.NewReader(stdin)
	}
	c.Stderr = os.Stderr
	return c.Output()
}

func (s s3Bucket) Versions() ([]string, error) {
	found, err := s3Exists(s.endpoint, s.base+"/releases/")
	if err != nil || !found {
		return nil, err
	}
	out, err := s.aws(nil, "ls", s.base+"/releases/")
	if err != nil {
		return nil, err
	}
	var vs []string
	for _, line := range strings.Split(string(out), "\n") {
		if f := strings.Fields(line); len(f) == 2 && f[0] == "PRE" {
			vs = append(vs, strings.TrimSuffix(f[1], "/"))
		}
	}
	return vs, nil
}

func (s s3Bucket) Get(key string) ([]byte, bool, error) {
	found, err := s3Exists(s.endpoint, s.base+"/"+key)
	if err != nil || !found {
		return nil, false, err
	}
	body, err := s.aws(nil, "cp", s.base+"/"+key, "-")
	return body, err == nil, err
}

func (s s3Bucket) Put(key string, body []byte) error {
	_, err := s.aws(body, "cp", "-", s.base+"/"+key)
	return err
}

func (s s3Bucket) RemoveVersion(v string) error {
	if _, err := update.ParseVersion(v); err != nil {
		return fmt.Errorf("%q is not a version folder", v)
	}
	_, err := s.aws(nil, "rm", s.base+"/releases/"+v+"/", "--recursive", "--only-show-errors")
	return err
}

// pruneTask is `task prune`: the prune on its own. It only lists what it
// would remove unless DRY_RUN=false.
func pruneTask() error {
	dryRun := true
	if v := os.Getenv("DRY_RUN"); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return fmt.Errorf("DRY_RUN is %q: set it to true (only list) or false (remove)", v)
		}
		dryRun = b
	}
	priv, b, ok, err := releaseBucketFromEnv()
	if err != nil || !ok {
		return err
	}
	return runPrune(b, priv, dryRun)
}

func runPrune(b releaseBucket, priv ed25519.PrivateKey, dryRun bool, also ...string) error {
	gone, err := prune(b, priv, dryRun, also...)
	verb := "Removed"
	if dryRun {
		verb = "Would remove"
	}
	if len(gone) == 0 && err == nil {
		fmt.Println("The release bucket keeps only what is needed: nothing to remove.")
		return nil
	}
	if len(gone) > 0 {
		fmt.Printf("%s from the release bucket: %s\n", verb, strings.Join(gone, ", "))
	}
	return err
}

// releaseBucketFromEnv reads the signing key and the bucket from the
// environment. Without the signing key it says so: ok is false.
func releaseBucketFromEnv() (ed25519.PrivateKey, releaseBucket, bool, error) {
	priv, ok, err := signingKeyFromEnv()
	if err != nil || !ok {
		return nil, nil, ok, err
	}
	bucket, endpoint := os.Getenv("RELEASE_BUCKET"), os.Getenv("RELEASE_ENDPOINT")
	if bucket == "" || endpoint == "" {
		return nil, nil, false, fmt.Errorf("set RELEASE_BUCKET and RELEASE_ENDPOINT")
	}
	return priv, s3Bucket{base: "s3://" + bucket, endpoint: endpoint}, true, nil
}
