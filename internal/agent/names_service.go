// The name answerer as its own service (#134). Caddy keeps no last good
// answer: when nothing answers app names, every app on the server returns
// 503. So the answerer must not stop when the helper does (an update, a
// crash, systemd's restart delay). The helper writes the names table to a
// file, and "stackstead-agent names", a small systemd service of its own,
// answers from that file. It keeps its last good table if the file goes
// missing or is broken, and answers the saved table as soon as it starts.
package agent

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
)

// NamesTable is where the helper keeps the names table for the answerer. It
// is outside the helper's own state folder (which only root may read), since
// the answerer runs as an unprivileged user. It holds private addresses only.
const NamesTable = "/var/lib/stackstead-names/table.json"

// NamesPoll is how often the answerer reads the table file again.
const NamesPoll = 100 * time.Millisecond

// NameTable is where the proxy publishes which addresses answer each app's
// stable name: the answerer in the helper itself (Names), or the table file
// of the answerer service (NamesFile).
type NameTable interface {
	Address() string
	// Set replaces the table and reports whether any answer changed.
	Set(table map[string][]string) (bool, error)
}

// cleanTable sorts each name's addresses and lower-cases the names, so equal
// tables compare equal.
func cleanTable(table map[string][]string) map[string][]string {
	clean := make(map[string][]string, len(table))
	for k, v := range table {
		ips := slices.Clone(v)
		slices.Sort(ips)
		clean[strings.ToLower(strings.TrimSuffix(k, "."))] = ips
	}
	return clean
}

// NamesFile publishes the table to the answerer service's file.
type NamesFile struct {
	Path string // default NamesTable

	mu     sync.Mutex
	loaded bool
	table  map[string][]string
}

func (f *NamesFile) path() string {
	if f.Path == "" {
		return NamesTable
	}
	return f.Path
}

// Address is where the answerer service listens.
func (f *NamesFile) Address() string { return NamesAddr }

// Set writes the table when it changed. The file is replaced whole, so the
// answerer never reads half of it.
func (f *NamesFile) Set(table map[string][]string) (bool, error) {
	clean := cleanTable(table)
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.loaded {
		// A helper that starts again compares with what is already there.
		if b, err := os.ReadFile(f.path()); err == nil {
			var old map[string][]string
			if json.Unmarshal(b, &old) == nil {
				f.table = cleanTable(old)
			}
		}
		f.loaded = true
	}
	if f.table != nil && maps.EqualFunc(f.table, clean, slices.Equal[[]string]) {
		return false, nil
	}
	b, err := json.Marshal(clean)
	if err != nil {
		return false, err
	}
	if err := writeWhole(f.path(), b, 0o644); err != nil {
		return false, fmt.Errorf("could not save app names for the web proxy: %w", err)
	}
	f.table = clean
	return true, nil
}

// writeWhole replaces path with b through a temporary file and a rename.
func writeWhole(path string, b []byte, mode os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, filepath.Base(path)+".tmp*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	_, err = tmp.Write(b)
	if err == nil {
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chmod(name, mode)
	}
	if err == nil {
		err = renameRetrying(os.Rename, name, path, runtime.GOOS == "windows")
	}
	if err != nil {
		_ = os.Remove(name)
	}
	return err
}

// renameRetrying renames from to to. On Windows a reader that has the old file
// open (the answerer polls it) makes the rename fail with "Access is denied"
// for a moment, so it tries a few times, a little longer apart each time
// (#324). Elsewhere a rename over an open file just works, and one try is made.
func renameRetrying(rename func(from, to string) error, from, to string, retry bool) error {
	tries := 1
	if retry {
		tries = 6
	}
	var err error
	for i := range tries {
		if err = rename(from, to); err == nil {
			return nil
		}
		time.Sleep(time.Duration(i+1) * 10 * time.Millisecond)
	}
	return err
}

// Serve answers names from the table file: it loads the file, starts
// listening, and reads the file again every poll until ctx ends. A missing
// or broken file keeps the last good table.
func (n *Names) Serve(ctx context.Context, path string, poll time.Duration) error {
	var last []byte
	load := func() {
		b, err := os.ReadFile(path)
		if err != nil || bytes.Equal(b, last) {
			return
		}
		var table map[string][]string
		if json.Unmarshal(b, &table) != nil {
			return
		}
		last = b
		_, _ = n.Set(table)
	}
	load()
	if err := n.Start(ctx); err != nil {
		return err
	}
	go func() {
		t := time.NewTicker(poll)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				load()
			}
		}
	}()
	return nil
}

// NamesUnit installs the answerer as the systemd service stackstead-names.
type NamesUnit struct {
	UnitPath string // default /etc/systemd/system/stackstead-names.service
	Exec     string // the helper's executable
	// Run runs a command; default exec.CommandContext.
	Run func(ctx context.Context, args ...string) error
}

// namesUnitText is the service. It runs as a throwaway user with only the
// right to listen on the privileged names port, and restarts at once.
func namesUnitText(exe string) string {
	return `[Unit]
Description=Stackstead app names for the web proxy
Documentation=https://github.com/Krafty-Sprouts-Media-LLC/Stackstead
After=network.target

[Service]
ExecStart=` + exe + ` names
Restart=always
RestartSec=1
DynamicUser=yes
AmbientCapabilities=CAP_NET_BIND_SERVICE
CapabilityBoundingSet=CAP_NET_BIND_SERVICE
NoNewPrivileges=yes
ProtectSystem=strict
ProtectHome=yes
PrivateTmp=yes

[Install]
WantedBy=multi-user.target
`
}

// Install writes the service when it changed, makes sure it runs, and
// restarts it only when the service itself changed.
func (u NamesUnit) Install(ctx context.Context) error {
	path := cmp.Or(u.UnitPath, "/etc/systemd/system/stackstead-names.service")
	run := u.Run
	if run == nil {
		run = func(ctx context.Context, args ...string) error {
			out, err := exec.CommandContext(ctx, args[0], args[1:]...).CombinedOutput()
			if err != nil {
				return fmt.Errorf("%s: %w: %s", strings.Join(args, " "), err, bytes.TrimSpace(out))
			}
			return nil
		}
	}
	want := []byte(namesUnitText(u.Exec))
	old, err := os.ReadFile(path)
	existed := err == nil
	changed := !bytes.Equal(old, want)
	if changed {
		if err := writeWhole(path, want, 0o644); err != nil {
			return err
		}
		if err := run(ctx, "systemctl", "daemon-reload"); err != nil {
			return err
		}
	}
	if err := run(ctx, "systemctl", "enable", "--now", "stackstead-names"); err != nil {
		return err
	}
	if changed && existed {
		return run(ctx, "systemctl", "restart", "stackstead-names")
	}
	return nil
}
