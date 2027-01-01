// Tests for pruning the release bucket (owner, 2026-12-03): it keeps the
// channel indexes, the newest 3 final releases, the newest pre-release and
// any version the indexes' newest entries need first; every other version's
// folder goes, and its entries leave both indexes, signed again, before any
// folder is removed.
package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"errors"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/update"
)

// fakeBucket keeps objects in memory and logs every change, in order.
type fakeBucket struct {
	objects map[string][]byte
	log     []string
	failRm  string // a version whose removal fails
	failPut string // a key whose writes fail
	landPut bool   // a failed write lands anyway
}

func (b *fakeBucket) Versions() ([]string, error) {
	seen := map[string]bool{}
	for k := range b.objects {
		if rest, ok := strings.CutPrefix(k, "releases/"); ok {
			seen[strings.SplitN(rest, "/", 2)[0]] = true
		}
	}
	var out []string
	for v := range seen {
		out = append(out, v)
	}
	sort.Strings(out)
	return out, nil
}

func (b *fakeBucket) Get(key string) ([]byte, bool, error) {
	v, ok := b.objects[key]
	return v, ok, nil
}

func (b *fakeBucket) Put(key string, body []byte) error {
	if key == b.failPut {
		if b.landPut {
			b.objects[key] = body
			b.log = append(b.log, "put "+key)
		}
		return errors.New("the bucket refused")
	}
	b.objects[key] = body
	b.log = append(b.log, "put "+key)
	return nil
}

func (b *fakeBucket) RemoveVersion(v string) error {
	if v == b.failRm {
		return errors.New("the bucket refused")
	}
	for k := range b.objects {
		if strings.HasPrefix(k, "releases/"+v+"/") {
			delete(b.objects, k)
		}
	}
	b.log = append(b.log, "rm "+v)
	return nil
}

// bucketWith has a folder for each version and both channel indexes,
// signed by priv. minFrom gives a version's MinFrom.
func bucketWith(t *testing.T, priv ed25519.PrivateKey, versions []string, minFrom map[string]string) *fakeBucket {
	t.Helper()
	b := &fakeBucket{objects: map[string][]byte{}}
	var rc, final update.Index
	for _, v := range versions {
		b.objects["releases/"+v+"/manifest.json"] = []byte("{}")
		b.objects["releases/"+v+"/stackstead-brain-linux-amd64"] = []byte("bin")
		e := update.Entry{Version: v, Date: "2026-12-01", MinFrom: minFrom[v]}
		rc = mergeIndex(rc, e)
		if pv, _ := update.ParseVersion(v); !pv.IsRC() {
			final = mergeIndex(final, e)
		}
	}
	for ch, idx := range map[string]update.Index{"rc": rc, "final": final} {
		body, _ := json.MarshalIndent(idx, "", "  ")
		b.objects["channels/"+ch+".json"] = body
		b.objects["channels/"+ch+".sig"] = ed25519.Sign(priv, body)
	}
	b.log = nil
	return b
}

func indexOf(t *testing.T, b *fakeBucket, pub ed25519.PublicKey, ch string) []string {
	t.Helper()
	body, sig := b.objects["channels/"+ch+".json"], b.objects["channels/"+ch+".sig"]
	if err := update.Verify(body, sig, []ed25519.PublicKey{pub}); err != nil {
		t.Fatalf("channel %s is not signed: %v", ch, err)
	}
	var idx update.Index
	if err := json.Unmarshal(body, &idx); err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range idx.Versions {
		out = append(out, e.Version)
	}
	return out
}

var history = []string{
	"v1.4.0", "v1.5.0-rc.1", "v1.5.0", "v1.5.7", "v1.5.8",
	"v1.6.0-rc.1", "v1.6.0-rc.2", "v1.6.0", "v1.6.1-rc.1",
}

func TestPruneKeepsWhatIsNeeded(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	// v1.6.0 may be reached only from v1.5.0 on: v1.5.7, kept anyway, is
	// that step, so v1.5.0 is not needed.
	b := bucketWith(t, priv, history, map[string]string{"v1.6.0": "v1.5.0"})
	removed, err := prune(b, priv, false)
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(removed)
	if want := []string{"v1.4.0", "v1.5.0", "v1.5.0-rc.1", "v1.6.0-rc.1", "v1.6.0-rc.2"}; !slices.Equal(removed, want) {
		t.Fatalf("removed %v, want %v", removed, want)
	}
	left, _ := b.Versions()
	if want := []string{"v1.5.7", "v1.5.8", "v1.6.0", "v1.6.1-rc.1"}; !slices.Equal(left, want) {
		t.Fatalf("folders left %v, want %v", left, want)
	}
	if got := indexOf(t, b, pub, "final"); !slices.Equal(got, []string{"v1.5.7", "v1.5.8", "v1.6.0"}) {
		t.Fatalf("final index = %v", got)
	}
	if got := indexOf(t, b, pub, "rc"); !slices.Equal(got, []string{"v1.5.7", "v1.5.8", "v1.6.0", "v1.6.1-rc.1"}) {
		t.Fatalf("rc index = %v", got)
	}
}

func TestPruneWritesTheIndexesBeforeRemovingAnything(t *testing.T) {
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	b := bucketWith(t, priv, history, nil)
	if _, err := prune(b, priv, false); err != nil {
		t.Fatal(err)
	}
	firstRm := slices.IndexFunc(b.log, func(s string) bool { return strings.HasPrefix(s, "rm ") })
	lastPut := -1
	for i, s := range b.log {
		if strings.HasPrefix(s, "put channels/") {
			lastPut = i
		}
	}
	if firstRm < 0 || lastPut < 0 || lastPut > firstRm {
		t.Fatalf("order = %v: every index must be written before a folder is removed", b.log)
	}
}

func TestPruneAFailedRemovalLeavesTheIndexValid(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	b := bucketWith(t, priv, history, nil)
	b.failRm = "v1.5.0-rc.1"
	if _, err := prune(b, priv, false); err == nil {
		t.Fatal("a failed removal was not reported")
	}
	// Each index lists only versions whose folders are all there.
	left, _ := b.Versions()
	for _, ch := range []string{"rc", "final"} {
		for _, v := range indexOf(t, b, pub, ch) {
			if !slices.Contains(left, v) {
				t.Fatalf("channel %s lists %s, whose folder is gone", ch, v)
			}
		}
	}
	// Run again, it finishes the job.
	b.failRm = ""
	if _, err := prune(b, priv, false); err != nil {
		t.Fatal(err)
	}
	if left, _ := b.Versions(); slices.Contains(left, "v1.5.0-rc.1") {
		t.Fatal("the second run left the folder")
	}
}

func TestPruneDryRunChangesNothing(t *testing.T) {
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	b := bucketWith(t, priv, history, nil)
	before := len(b.objects)
	removed, err := prune(b, priv, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(removed) == 0 {
		t.Fatal("the dry run listed nothing to remove")
	}
	if len(b.log) != 0 || len(b.objects) != before {
		t.Fatalf("the dry run changed the bucket: %v", b.log)
	}
}

// An index not signed by this key is never signed again, and nothing goes.
func TestPruneRefusesAnIndexNotSignedByItsKey(t *testing.T) {
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	_, other, _ := ed25519.GenerateKey(rand.Reader)
	b := bucketWith(t, other, history, nil)
	if _, err := prune(b, priv, false); err == nil {
		t.Fatal("pruned with an index another key signed")
	}
	if len(b.log) != 0 {
		t.Fatalf("changed the bucket: %v", b.log)
	}
}

// A folder that is not a version, or a version that is in a folder but no
// index, is handled: the first is left alone, the second goes when not kept.
func TestPruneLeavesWhatItDoesNotKnow(t *testing.T) {
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	b := bucketWith(t, priv, history, nil)
	b.objects["releases/notes/readme.txt"] = []byte("x")
	b.objects["releases/v1.3.0/manifest.json"] = []byte("{}")
	removed, err := prune(b, priv, false)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(removed, "v1.3.0") || slices.Contains(removed, "notes") {
		t.Fatalf("removed %v", removed)
	}
	if _, ok := b.objects["releases/notes/readme.txt"]; !ok {
		t.Fatal("removed a folder that is not a version")
	}
}

// When no kept version is a step to a kept release's minFrom, the oldest
// version that is one stays, and what it needs in turn.
func TestPruneKeepsAStepWhenNoneIsKept(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	vs := []string{"v1.3.0", "v1.4.0", "v1.4.5", "v1.5.1", "v1.6.0", "v1.6.1", "v1.6.2"}
	mf := map[string]string{"v1.6.0": "v1.5.0", "v1.6.1": "v1.5.0", "v1.6.2": "v1.5.0", "v1.5.1": "v1.4.5"}
	b := bucketWith(t, priv, vs, mf)
	if _, err := prune(b, priv, false); err != nil {
		t.Fatal(err)
	}
	want := []string{"v1.4.5", "v1.5.1", "v1.6.0", "v1.6.1", "v1.6.2"}
	if left, _ := b.Versions(); !slices.Equal(left, want) {
		t.Fatalf("folders left %v, want %v", left, want)
	}
	if got := indexOf(t, b, pub, "final"); !slices.Equal(got, want) {
		t.Fatalf("final index = %v", got)
	}
}

// A signature that cannot be written puts the index back as it was, signed,
// and nothing is removed.
func TestPruneAFailedSignatureLeavesTheIndexAsItWas(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	b := bucketWith(t, priv, history, nil)
	b.failPut = "channels/final.sig"
	beforeFinal := indexOf(t, b, pub, "final")
	if _, err := prune(b, priv, false); err == nil {
		t.Fatal("a failed signature was not reported")
	}
	for _, s := range b.log {
		if strings.HasPrefix(s, "rm ") {
			t.Fatalf("removed a folder: %v", b.log)
		}
	}
	if got := indexOf(t, b, pub, "final"); !slices.Equal(got, beforeFinal) {
		t.Fatalf("final index = %v, want %v", got, beforeFinal)
	}
}

// An index write that fails but lands anyway is put back as it was.
func TestPruneAFailedIndexWriteThatLandedIsPutBack(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	b := bucketWith(t, priv, history, nil)
	b.failPut, b.landPut = "channels/rc.json", true
	before := indexOf(t, b, pub, "rc")
	if _, err := prune(b, priv, false); err == nil {
		t.Fatal("a failed index write was not reported")
	}
	b.failPut = ""
	if got := indexOf(t, b, pub, "rc"); !slices.Equal(got, before) {
		t.Fatalf("rc index = %v, want %v", got, before)
	}
	for _, s := range b.log {
		if strings.HasPrefix(s, "rm ") {
			t.Fatalf("removed a folder: %v", b.log)
		}
	}
}

// A bucket without channel indexes (a wrong bucket, or lost indexes) is
// never emptied.
func TestPruneWithoutIndexesRemovesNothing(t *testing.T) {
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	b := bucketWith(t, priv, history, nil)
	for _, k := range []string{"rc.json", "rc.sig", "final.json", "final.sig"} {
		delete(b.objects, "channels/"+k)
	}
	if _, err := prune(b, priv, false); err == nil {
		t.Fatal("pruned a bucket without indexes")
	}
	if len(b.log) != 0 {
		t.Fatalf("changed the bucket: %v", b.log)
	}
}

// #2309: a channel's index is only ever there with its own signature, also
// when it is the channel's first: a publish that failed is run again.
func TestPutSignedLeavesAPairOrNothing(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	pair := func(b *fakeBucket) string {
		body, ok := b.objects["channels/final.json"]
		if !ok {
			return ""
		}
		if !ed25519.Verify(pub, body, b.objects["channels/final.sig"]) {
			t.Fatalf("the index %s is not signed", body)
		}
		return string(body)
	}
	old := []byte("old")
	for _, key := range []string{"channels/final.json", "channels/final.sig"} {
		b := &fakeBucket{objects: map[string][]byte{}, failPut: key}
		if err := putSigned(b, priv, "final", []byte("first"), nil, nil); err == nil || pair(b) != "" {
			t.Fatalf("first index, %s failing: %v, left %q", key, err, pair(b))
		}
		b.failPut = ""
		if err := putSigned(b, priv, "final", []byte("first"), nil, nil); err != nil || pair(b) != "first" {
			t.Fatalf("run again: %v, %q", err, pair(b))
		}
	}
	b := &fakeBucket{objects: map[string][]byte{"channels/final.json": old, "channels/final.sig": ed25519.Sign(priv, old)}, failPut: "channels/final.sig"}
	if err := putSigned(b, priv, "final", []byte("new"), old, ed25519.Sign(priv, old)); err == nil || pair(b) != "old" {
		t.Fatalf("a failed signature left %q (%v)", pair(b), err)
	}
}
