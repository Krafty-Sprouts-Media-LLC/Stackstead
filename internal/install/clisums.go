package install

// The sums of the stackstead command's builds, written into install-cli.sh
// so the script checks what it downloads (#1494 item 8). The script and the
// builds come from the same control server, so this catches a corrupted or
// cut-short download and a build swapped on the way by something between
// that cannot also change the script; https is what keeps the two together.

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// cliBuilds are the os-arch pairs the script installs (Windows is a manual
// download).
var cliBuilds = []string{"linux-amd64", "linux-arm64", "darwin-amd64", "darwin-arm64"}

type sumEntry struct {
	size int64
	mod  time.Time
	sum  string
}

// sums hashes each build once per change of its size or time.
type sums struct {
	mu   sync.Mutex
	seen map[string]sumEntry
}

// line is "linux-amd64=<hex> darwin-arm64=<hex>" for the builds present.
func (s *sums) line(dataDir string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.seen == nil {
		s.seen = map[string]sumEntry{}
	}
	var out []string
	for _, b := range cliBuilds {
		path := filepath.Join(dataDir, "downloads", "cli-"+b)
		info, err := os.Stat(path)
		if err != nil {
			delete(s.seen, b)
			continue
		}
		e, ok := s.seen[b]
		if !ok || e.size != info.Size() || !e.mod.Equal(info.ModTime()) {
			sum, err := fileSum(path)
			if err != nil {
				continue
			}
			e = sumEntry{size: info.Size(), mod: info.ModTime(), sum: sum}
			s.seen[b] = e
		}
		out = append(out, b+"="+e.sum)
	}
	sort.Strings(out)
	return strings.Join(out, " ")
}

func fileSum(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
