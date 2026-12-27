package main

// Publishing a release to the release bucket (design
// 2026-11-20-control-server-updates, section 5): a manifest listing every
// file with its SHA-256 and the version's changelog, signed with Stackstead's
// signing key, uploaded with the files, and the channel indexes updated and
// signed. Control servers read the bucket with a read-only key and trust
// only what the signing key signed.

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/update"
)

// changelogFor returns the text of a version's section in CHANGELOG.md
// (under "## [0.3.0-rc.2] ..." up to the next "## ["). A version without a
// section is an error: a release always says what changed.
func changelogFor(changelog []byte, version string) (string, error) {
	num := strings.TrimPrefix(version, "v")
	head := regexp.MustCompile(`(?m)^## \[` + regexp.QuoteMeta(num) + `\][^\n]*\n`)
	loc := head.FindIndex(changelog)
	if loc == nil {
		return "", fmt.Errorf("CHANGELOG.md has no section for %s: add \"## [%s] - date\" before releasing", version, num)
	}
	rest := changelog[loc[1]:]
	if next := regexp.MustCompile(`(?m)^## \[`).FindIndex(rest); next != nil {
		rest = rest[:next[0]]
	}
	return strings.TrimSpace(string(rest)), nil
}

// minFromRe finds "Update from vX.Y.Z or newer." in a changelog section:
// the oldest version that may update straight to this release.
var minFromRe = regexp.MustCompile(`(?m)^Update from (\S+) or newer\.?\s*$`)

// minFromIn returns the version a release needs first, or "" when it says
// nothing; a line naming a version that does not parse is an error.
func minFromIn(section string) (string, error) {
	m := minFromRe.FindStringSubmatch(section)
	if m == nil {
		return "", nil
	}
	if _, err := update.ParseVersion(m[1]); err != nil {
		return "", fmt.Errorf("the changelog's \"Update from ... or newer.\" line: %w", err)
	}
	return m[1], nil
}

// buildManifest lists every file in dir (the manifest and its signature
// excepted) with its size and SHA-256.
func buildManifest(dir, version, date, changelog string) (update.Manifest, error) {
	v, err := update.ParseVersion(version)
	if err != nil {
		return update.Manifest{}, err
	}
	m := update.Manifest{Version: version, Channel: "final", Date: date, Changelog: changelog, Files: []update.File{}}
	if v.IsRC() {
		m.Channel = "rc"
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return m, err
	}
	for _, e := range entries {
		if e.IsDir() || e.Name() == "manifest.json" || e.Name() == "manifest.sig" || strings.HasPrefix(e.Name(), "channel-") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return m, err
		}
		sum := sha256.Sum256(b)
		m.Files = append(m.Files, update.File{Name: e.Name(), Size: int64(len(b)), SHA256: hex.EncodeToString(sum[:])})
	}
	sort.Slice(m.Files, func(i, j int) bool { return m.Files[i].Name < m.Files[j].Name })
	return m, nil
}

// mergeIndex adds a release to a channel's index, replacing an entry of the
// same version, oldest first.
func mergeIndex(idx update.Index, e update.Entry) update.Index {
	out := update.Index{Versions: []update.Entry{}}
	for _, x := range idx.Versions {
		if x.Version != e.Version {
			out.Versions = append(out.Versions, x)
		}
	}
	out.Versions = append(out.Versions, e)
	sort.SliceStable(out.Versions, func(i, j int) bool {
		a, errA := update.ParseVersion(out.Versions[i].Version)
		b, errB := update.ParseVersion(out.Versions[j].Version)
		if errA != nil || errB != nil {
			return false
		}
		return a.Less(b)
	})
	return out
}

// writeChannel puts a channel's list and its signature among the release's files.
func writeChannel(dir, channel string, list []byte, priv ed25519.PrivateKey) error {
	if err := os.WriteFile(filepath.Join(dir, update.ChannelAsset(channel, ".json")), list, 0o644); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, update.ChannelAsset(channel, ".sig")), ed25519.Sign(priv, list), 0o644)
}

// existingIndex reads a channel's index from the bucket. It is used only if
// our key signed it, so an index changed in the bucket is never signed
// again; a channel not published yet is empty.
func existingIndex(body, sig []byte, found bool, pub ed25519.PublicKey) (update.Index, error) {
	if !found {
		return update.Index{}, nil
	}
	if err := update.Verify(body, sig, []ed25519.PublicKey{pub}); err != nil {
		return update.Index{}, fmt.Errorf("the index in the bucket was not signed by this key; check the bucket before publishing")
	}
	var idx update.Index
	if err := json.Unmarshal(body, &idx); err != nil {
		return update.Index{}, err
	}
	return idx, nil
}

// s3Exists reports whether an object exists, telling "not found" apart from
// every other error (an unreachable bucket must not look like an empty one).
func s3Exists(endpoint, uri string) (bool, error) {
	c := exec.Command("aws", "s3", "ls", uri, "--endpoint-url", endpoint)
	c.Env = append(os.Environ(), "AWS_ACCESS_KEY_ID="+os.Getenv("RELEASE_KEY_ID"), "AWS_SECRET_ACCESS_KEY="+os.Getenv("RELEASE_KEY_SECRET"), "AWS_DEFAULT_REGION=auto")
	var errOut bytes.Buffer
	c.Stderr = &errOut
	out, err := c.Output()
	if err == nil {
		return len(bytes.TrimSpace(out)) > 0, nil
	}
	// `aws s3 ls` exits 1 with nothing on stderr when nothing matches.
	if ee, ok := err.(*exec.ExitError); ok && ee.ExitCode() == 1 && strings.TrimSpace(errOut.String()) == "" {
		return false, nil
	}
	return false, fmt.Errorf("could not reach the release bucket (%v): %s", err, strings.TrimSpace(errOut.String()))
}

// signingKey prints a new signing key pair: the private half for the GitHub
// secret STACKSTEAD_SIGNING_KEY, the public half for internal/update/keys.go.
func signingKey() error {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return err
	}
	fmt.Println("Private half: paste it into GitHub as the repository secret STACKSTEAD_SIGNING_KEY, and keep it nowhere else:")
	fmt.Println()
	fmt.Println("  " + base64.StdEncoding.EncodeToString(priv.Seed()))
	fmt.Println()
	fmt.Println("Public half: the line for TrustedKeys in internal/update/keys.go:")
	fmt.Println()
	fmt.Printf("  ed25519.PublicKey(mustHex(%q)),\n", hex.EncodeToString(pub))
	return nil
}

// signingKeyFromEnv reads STACKSTEAD_SIGNING_KEY. Without it, it says so and
// ok is false, so a release still works before the bucket is set up.
func signingKeyFromEnv() (ed25519.PrivateKey, bool, error) {
	seed64 := os.Getenv("STACKSTEAD_SIGNING_KEY")
	if seed64 == "" {
		fmt.Println("No STACKSTEAD_SIGNING_KEY: the release bucket is left as it is.")
		return nil, false, nil
	}
	seed, err := base64.StdEncoding.DecodeString(strings.TrimSpace(seed64))
	if err != nil || len(seed) != ed25519.SeedSize {
		return nil, false, fmt.Errorf("STACKSTEAD_SIGNING_KEY is not a signing key made by `go run ./tools/task signing-key`")
	}
	return ed25519.NewKeyFromSeed(seed), true, nil
}

// publish signs dist/release and uploads it to the release bucket, then
// prunes it. Without STACKSTEAD_SIGNING_KEY it says so and does nothing, so
// a release still works before the bucket is set up.
func publish() error {
	priv, ok, err := signingKeyFromEnv()
	if err != nil || !ok {
		return err
	}
	version := envOr("VERSION", os.Getenv("GITHUB_REF_NAME"))
	bucket, endpoint := os.Getenv("RELEASE_BUCKET"), os.Getenv("RELEASE_ENDPOINT")
	if version == "" || bucket == "" || endpoint == "" {
		return fmt.Errorf("set VERSION (or GITHUB_REF_NAME), RELEASE_BUCKET and RELEASE_ENDPOINT")
	}
	dir := filepath.Join("dist", "release")
	log, err := os.ReadFile("CHANGELOG.md")
	if err != nil {
		return err
	}
	notes, err := changelogFor(log, version)
	if err != nil {
		return err
	}
	m, err := buildManifest(dir, version, time.Now().UTC().Format("2006-01-02"), notes)
	if err != nil {
		return err
	}
	if m.MinFrom, err = minFromIn(notes); err != nil {
		return err
	}
	body, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), body, 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "manifest.sig"), ed25519.Sign(priv, body), 0o644); err != nil {
		return err
	}
	// Each file goes up in one request: R2 lost parts of multipart uploads
	// twice in a row for 1.11.4 ("InvalidPart"), and every release file is
	// far under R2's 5 GB single-upload limit.
	cfg := filepath.Join(os.TempDir(), "stackstead-release-aws.cfg")
	if err := os.WriteFile(cfg, []byte("[default]\ns3 =\n  multipart_threshold = 4GB\n  max_concurrent_requests = 4\n"), 0o600); err != nil {
		return err
	}
	s3 := func(stdin io.Reader, args ...string) ([]byte, error) {
		c := exec.Command("aws", append([]string{"s3"}, append(args, "--endpoint-url", endpoint)...)...)
		c.Env = append(os.Environ(), "AWS_ACCESS_KEY_ID="+os.Getenv("RELEASE_KEY_ID"), "AWS_SECRET_ACCESS_KEY="+os.Getenv("RELEASE_KEY_SECRET"), "AWS_DEFAULT_REGION=auto", "AWS_CONFIG_FILE="+cfg)
		c.Stdin, c.Stderr = stdin, os.Stderr
		return c.Output()
	}
	base := "s3://" + bucket
	fmt.Printf("Uploading %s to the release bucket...\n", version)
	var upErr error
	for try := 1; try <= 3; try++ {
		if _, upErr = s3(nil, "cp", dir, base+"/releases/"+version+"/", "--recursive", "--only-show-errors"); upErr == nil {
			break
		}
		fmt.Printf("Upload try %d failed; trying again.\n", try)
		time.Sleep(time.Duration(try*10) * time.Second)
	}
	if upErr != nil {
		return fmt.Errorf("uploading the files failed: %w", upErr)
	}
	channels := []string{"rc"}
	if m.Channel == "final" {
		channels = append(channels, "final")
	}
	pub := priv.Public().(ed25519.PublicKey)
	for _, ch := range channels {
		// The index already there is used only if our key signed it; only
		// "not there yet" counts as empty, never any other error.
		found, err := s3Exists(endpoint, base+"/channels/"+ch+".json")
		if err != nil {
			return err
		}
		var old, oldSig []byte
		if found {
			if old, err = s3(nil, "cp", base+"/channels/"+ch+".json", "-"); err != nil {
				return fmt.Errorf("reading channel %s failed: %w", ch, err)
			}
			if oldSig, err = s3(nil, "cp", base+"/channels/"+ch+".sig", "-"); err != nil {
				return fmt.Errorf("reading channel %s's signature failed: %w", ch, err)
			}
		}
		idx, err := existingIndex(old, oldSig, found, pub)
		if err != nil {
			return fmt.Errorf("channel %s: %w", ch, err)
		}
		idx = mergeIndex(idx, update.Entry{Version: m.Version, Date: m.Date, MinFrom: m.MinFrom})
		ib, err := json.MarshalIndent(idx, "", "  ")
		if err != nil {
			return err
		}
		// The same signed list goes with the GitHub release, where every
		// installation without a storage of its own reads it (#2496).
		if err := writeChannel(dir, ch, ib, priv); err != nil {
			return err
		}
		if _, err := s3(bytes.NewReader(ib), "cp", "-", base+"/channels/"+ch+".json"); err != nil {
			return fmt.Errorf("updating channel %s failed: %w", ch, err)
		}
		if _, err := s3(bytes.NewReader(ed25519.Sign(priv, ib)), "cp", "-", base+"/channels/"+ch+".sig"); err != nil {
			return fmt.Errorf("signing channel %s failed: %w", ch, err)
		}
	}
	fmt.Printf("Published %s on the %s channel.\n", version, strings.Join(channels, " and "))
	// Then the bucket keeps only what is needed (owner, 2026-12-03). The
	// release is published either way; a failed prune is said, and runs
	// again with the next release or `task prune`.
	// The version just published always stays, even an older patch.
	if err := runPrune(s3Bucket{base: base, endpoint: endpoint}, priv, false, version); err != nil {
		fmt.Fprintf(os.Stderr, "::warning::Pruning the release bucket failed: %v\n", err)
	}
	return nil
}
