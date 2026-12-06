// Tests for changing the backup key on the helper (#251): the new key is
// added beside the current one and never twice, proven on its own, and the
// key in use is never removed. No key is ever on a command line or in the
// environment.
package agent_test

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent/docker"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/keywrap"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// keyRepo plays a restic repository with several keys: each password
// opens it while its key is there.
type keyRepo struct {
	mu    sync.Mutex
	keys  map[string]string // id -> password
	next  int
	snaps string
	reads []string // the snapshots dump read back
	adds  int
}

func (k *keyRepo) answer(f *fakeRestic) func(args []string, _ []byte) (string, error) {
	return func(args []string, _ []byte) (string, error) {
		f.mu.Lock()
		files := f.calls[len(f.calls)-1].o.Files
		f.mu.Unlock()
		pw := string(files["/run/stackstead/password"])
		k.mu.Lock()
		defer k.mu.Unlock()
		opened := ""
		for id, p := range k.keys {
			if p == pw {
				opened = id
			}
		}
		if opened == "" {
			return "", &docker.ExitError{Code: 12, Stderr: "Fatal: wrong password or no key found"}
		}
		rest := slices.DeleteFunc(slices.Clone(args), func(a string) bool { return a == "--retry-lock" || a == "30m" })
		switch {
		case rest[0] == "cat":
			return "{}", nil
		case rest[0] == "key" && rest[1] == "add":
			k.next++
			k.adds++
			k.keys[fmt.Sprintf("%064x", k.next+0xb0)] = string(files["/run/stackstead/new-password"])
			return "", nil
		case rest[0] == "key" && rest[1] == "list":
			var out []map[string]any
			ids := make([]string, 0, len(k.keys))
			for id := range k.keys {
				ids = append(ids, id)
			}
			slices.Sort(ids)
			for _, id := range ids {
				out = append(out, map[string]any{"id": id, "current": id == opened})
			}
			b, _ := json.Marshal(out)
			return string(b), nil
		case rest[0] == "key" && rest[1] == "remove":
			if rest[2] == opened {
				return "", &docker.ExitError{Code: 1, Stderr: "Fatal: refusing to remove key currently used"}
			}
			delete(k.keys, rest[2])
			return "", nil
		case rest[0] == "snapshots":
			return k.snaps, nil
		case rest[0] == "dump":
			k.reads = append(k.reads, rest[3])
			return "", nil
		}
		return "", nil
	}
}

func hexPW(key []byte) string { return hex.EncodeToString(key) }

// newKeyWorld is a helper whose repository holds the current key only.
func newKeyWorld(t *testing.T) (*helperWorld, *keyRepo, []byte, []byte) {
	t.Helper()
	h := newHelperWorld(t)
	k := &keyRepo{keys: map[string]string{strings.Repeat("a", 64): hexPW(h.key)}, snaps: "[]"}
	h.f.answer = k.answer(h.f)
	priv, err := agent.LoadOrCreateBackupKey(h.dir)
	if err != nil {
		t.Fatal(err)
	}
	newKey := bytes.Repeat([]byte{0x77}, 32)
	nw, _ := keywrap.Wrap(priv.PublicKey(), newKey)
	return h, k, newKey, nw
}

func noKeyInCommands(t *testing.T, f *fakeRestic, keys ...[]byte) {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range f.calls {
		for _, s := range append(slices.Clone(c.o.Env), c.o.Cmd...) {
			for _, key := range keys {
				if strings.Contains(s, hexPW(key)) {
					t.Fatalf("a key is on the command line or in the environment: %q", s)
				}
			}
		}
	}
}

func TestKeyAddThenOnlyOnce(t *testing.T) {
	h, k, newKey, nw := newKeyWorld(t)
	res := h.job(proto.JobKeyAdd, proto.BackupJob{NewWrapped: nw})
	if !res.OK || res.Backup.Key == nil {
		t.Fatalf("add: %+v", res)
	}
	kr := res.Backup.Key
	if kr.Already || kr.OldID != strings.Repeat("a", 64) || kr.NewID == "" || kr.NewID == kr.OldID {
		t.Fatalf("add said %+v", kr)
	}
	if k.keys[kr.NewID] != hexPW(newKey) {
		t.Fatal("the new key is not the one that was added")
	}
	// The repository is still readable with the old key, and now with the new.
	if len(k.keys) != 2 {
		t.Fatalf("keys = %v", k.keys)
	}
	// Run again, as after a restart: the new key opens it, so nothing is added.
	res = h.job(proto.JobKeyAdd, proto.BackupJob{NewWrapped: nw})
	if !res.OK || !res.Backup.Key.Already || res.Backup.Key.NewID != kr.NewID || k.adds != 1 {
		t.Fatalf("second add: %+v, adds %d", res.Backup.Key, k.adds)
	}
	if !slices.ContainsFunc(h.f.find("key"), func(c call) bool {
		return string(c.o.Files["/run/stackstead/new-password"]) == hexPW(newKey)
	}) {
		t.Fatal("the new key did not reach restic in its file")
	}
	noKeyInCommands(t, h.f, h.key, newKey)
}

func TestKeyProveWithNewKeyAlone(t *testing.T) {
	h, k, newKey, nw := newKeyWorld(t)
	k.snaps = `[{"id":"1111111111111111","time":"2026-12-01T01:00:00Z","tags":["part:database","service:x"]},
		{"id":"2222222222222222","time":"2026-12-02T01:00:00Z","tags":["part:database","service:x"]},
		{"id":"3333333333333333","time":"2026-12-01T01:00:00Z","tags":["part:volumes","service:x"]}]`
	// Before the new key is added, it opens nothing.
	if res := h.job(proto.JobKeyProve, proto.BackupJob{Wrapped: nw}); res.OK {
		t.Fatal("proving a key the repository does not hold passed")
	}
	if res := h.job(proto.JobKeyAdd, proto.BackupJob{NewWrapped: nw}); !res.OK {
		t.Fatal(res.Message)
	}
	k.reads = nil
	res := h.job(proto.JobKeyProve, proto.BackupJob{Wrapped: nw})
	if !res.OK {
		t.Fatal(res.Message)
	}
	if !slices.Equal(k.reads, []string{"2222222222222222", "3333333333333333"}) {
		t.Fatalf("read back %v, want the newest of each part", k.reads)
	}
	if len(res.Backup.Key.Read) != 2 {
		t.Fatalf("read lines %v", res.Backup.Key.Read)
	}
	for _, c := range h.f.find("dump") {
		if string(c.o.Files["/run/stackstead/password"]) != hexPW(newKey) {
			t.Fatal("a point was read back with a key other than the new one")
		}
	}
	noKeyInCommands(t, h.f, h.key, newKey)
}

func TestKeyRemoveNeverTheOneInUse(t *testing.T) {
	h, k, newKey, nw := newKeyWorld(t)
	res := h.job(proto.JobKeyAdd, proto.BackupJob{NewWrapped: nw})
	oldID, newID := res.Backup.Key.OldID, res.Backup.Key.NewID
	// Opened with the new key, removing the new key is refused.
	if res := h.job(proto.JobKeyRemove, proto.BackupJob{Wrapped: nw, KeyID: newID}); res.OK {
		t.Fatal("removed the key in use")
	}
	// Removing the old one, opened with the new, works once.
	if res := h.job(proto.JobKeyRemove, proto.BackupJob{Wrapped: nw, KeyID: oldID}); !res.OK || res.Backup.Key.Gone {
		t.Fatalf("remove: %+v", res)
	}
	if _, ok := k.keys[oldID]; ok {
		t.Fatal("the old key is still there")
	}
	// Twice is not a second removal: it is already gone.
	if res := h.job(proto.JobKeyRemove, proto.BackupJob{Wrapped: nw, KeyID: oldID}); !res.OK || !res.Backup.Key.Gone {
		t.Fatalf("second remove: %+v", res)
	}
	// The old key now opens nothing; the new one still does.
	if res := h.job(proto.JobStorageCheck, proto.BackupJob{}); res.OK {
		t.Fatal("the old key still opens the storage")
	}
	if res := h.job(proto.JobKeyProve, proto.BackupJob{Wrapped: nw}); !res.OK {
		t.Fatal(res.Message)
	}
	if res := h.job(proto.JobKeyRemove, proto.BackupJob{Wrapped: nw, KeyID: "not-an-id; rm -rf"}); res.OK {
		t.Fatal("a key id that is not one reached restic")
	}
	noKeyInCommands(t, h.f, h.key, newKey)
}

func TestKeySame(t *testing.T) {
	h, _, _, nw := newKeyWorld(t)
	priv, _ := agent.LoadOrCreateBackupKey(h.dir)
	same, _ := keywrap.Wrap(priv.PublicKey(), bytes.Repeat([]byte{0x77}, 32))
	other, _ := keywrap.Wrap(priv.PublicKey(), bytes.Repeat([]byte{0x78}, 32))
	if res := h.job(proto.JobKeySame, proto.BackupJob{Wrapped: nw, Candidate: same}); !res.OK || !res.Backup.Key.Same {
		t.Fatalf("same key: %+v", res)
	}
	if res := h.job(proto.JobKeySame, proto.BackupJob{Wrapped: nw, Candidate: other}); !res.OK || res.Backup.Key.Same {
		t.Fatalf("other key: %+v", res)
	}
	if res := h.job(proto.JobKeySame, proto.BackupJob{Wrapped: nw, Candidate: []byte("junk")}); res.OK {
		t.Fatal("a candidate that does not open passed")
	}
}

// A cancel that never learned the new key's id (the add's answer was
// lost) still finds it by the new key and removes it, opened with the
// current one; with nothing added, it is gone already.
func TestKeyRemoveByNewKey(t *testing.T) {
	h, k, newKey, nw := newKeyWorld(t)
	if res := h.job(proto.JobKeyRemove, proto.BackupJob{NewWrapped: nw}); !res.OK || !res.Backup.Key.Gone {
		t.Fatalf("nothing added: %+v", res)
	}
	if res := h.job(proto.JobKeyAdd, proto.BackupJob{NewWrapped: nw}); !res.OK {
		t.Fatal(res.Message)
	}
	if res := h.job(proto.JobKeyRemove, proto.BackupJob{NewWrapped: nw}); !res.OK || res.Backup.Key.Gone {
		t.Fatalf("remove by key: %+v", res)
	}
	if len(k.keys) != 1 || k.keys[strings.Repeat("a", 64)] != hexPW(h.key) {
		t.Fatalf("keys left: %v", k.keys)
	}
	if res := h.job(proto.JobKeyProve, proto.BackupJob{Wrapped: nw}); res.OK || !res.Backup.Key.Refused {
		t.Fatalf("a removed key still proves: %+v", res)
	}
	noKeyInCommands(t, h.f, h.key, newKey)
}
