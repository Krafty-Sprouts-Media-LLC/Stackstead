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
		if e.IsDir() || e.Name() == "manifest.json" || e.Name() == "manifest.sig" {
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

// publish signs dist/release and uploads it to the release bucket. Without
// STACKSTEAD_SIGNING_KEY it says so and does nothing, so a release still
// works before the bucket is set up.
func publish() error {
	seed64 := os.Getenv("STACKSTEAD_SIGNING_KEY")
	if seed64 == "" {
		fmt.Println("No STACKSTEAD_SIGNING_KEY: not publishing to the release bucket.")
		return nil
	}
	seed, err := base64.StdEncoding.DecodeString(strings.TrimSpace(seed64))
	if err != nil || len(seed) != ed25519.SeedSize {
		return fmt.Errorf("STACKSTEAD_SIGNING_KEY is not a signing key made by `go run ./tools/task signing-key`")
	}
	priv := ed25519.NewKeyFromSeed(seed)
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
	s3 := func(stdin io.Reader, args ...string) ([]byte, error) {
		c := exec.Command("aws", append([]string{"s3"}, append(args, "--endpoint-url", endpoint)...)...)
		c.Env = append(os.Environ(), "AWS_ACCESS_KEY_ID="+os.Getenv("RELEASE_KEY_ID"), "AWS_SECRET_ACCESS_KEY="+os.Getenv("RELEASE_KEY_SECRET"), "AWS_DEFAULT_REGION=auto")
		c.Stdin, c.Stderr = stdin, os.Stderr
		return c.Output()
	}
	base := "s3://" + bucket
	fmt.Printf("Uploading %s to the release bucket...\n", version)
	if _, err := s3(nil, "cp", dir, base+"/releases/"+version+"/", "--recursive", "--only-show-errors"); err != nil {
		return fmt.Errorf("uploading the files failed: %w", err)
	}
	channels := []string{"rc"}
	if m.Channel == "final" {
		channels = append(channels, "final")
	}
	for _, ch := range channels {
		var idx update.Index
		if old, err := s3(nil, "cp", base+"/channels/"+ch+".json", "-"); err == nil {
			if err := json.Unmarshal(old, &idx); err != nil {
				return fmt.Errorf("channels/%s.json in the bucket cannot be read: %w", ch, err)
			}
		}
		idx = mergeIndex(idx, update.Entry{Version: m.Version, Date: m.Date, MinFrom: m.MinFrom})
		ib, err := json.MarshalIndent(idx, "", "  ")
		if err != nil {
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
	return nil
}
