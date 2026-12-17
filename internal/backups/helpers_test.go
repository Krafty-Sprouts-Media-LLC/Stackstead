// A fake fleet of helpers for the backups tests: each server holds a real
// backup key pair and answers key and storage jobs the way a helper does, so
// the tests can prove the control server only ever sees wrapped keys.
package backups_test

import (
	"bytes"
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/backups"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/keywrap"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// fleet plays every helper.
type fleet struct {
	mu      sync.Mutex
	keys    map[uuid.UUID]*ecdh.PrivateKey
	online  map[uuid.UUID]bool
	sent    []proto.Job           // every job, as sent
	byKind  map[proto.JobKind]int // how many of each kind
	order   []proto.JobKind
	plain   [][]byte // every plain backup key a helper made or opened
	answer  func(server uuid.UUID, j proto.Job) (proto.JobResult, bool)
	checkOK bool
	expiry  *proto.ExpiryCheck // what a storage test says about the bucket's expiry rules (#777)
	backups atomic.Int32       // backup jobs that reached a helper
	gate    chan struct{}      // when set, backup jobs wait for it
	// hang makes every backup job and base backup wait until its context
	// ends, as one stuck on its helper does; cancelled lists the jobs a
	// JobCancel named.
	hang      atomic.Bool
	cancelled []string
	// restoreGate, when set, holds a restore into a copy until it is closed
	// or the job is cancelled; held lists those jobs (#866).
	restoreGate chan struct{}
	held        []string
}

func newFleet() *fleet {
	return &fleet{keys: map[uuid.UUID]*ecdh.PrivateKey{}, online: map[uuid.UUID]bool{}, byKind: map[proto.JobKind]int{}, checkOK: true}
}

// join gives a server a key pair, saves its public half as a hello would,
// and marks it online.
func (f *fleet) join(t *testing.T, w *world, server uuid.UUID) {
	t.Helper()
	k, err := keywrap.NewPair()
	if err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	f.keys[server], f.online[server] = k, true
	f.mu.Unlock()
	if _, err := w.pool.Exec(context.Background(), `insert into helper_backup_keys (server_id, public_key) values ($1, $2)`, server, k.PublicKey().Bytes()); err != nil {
		t.Fatal(err)
	}
}

func (f *fleet) Online(server uuid.UUID) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.online[server]
}

func (f *fleet) RunJob(ctx context.Context, server uuid.UUID, j proto.Job, _ func(proto.JobLog)) (proto.JobResult, error) {
	if j.Kind == proto.JobBackupRestore && f.restoreGate != nil && j.Backup != nil && j.Backup.Into != nil {
		f.mu.Lock()
		f.held = append(f.held, j.ID)
		f.mu.Unlock()
		select {
		case <-f.restoreGate:
		case <-ctx.Done():
			return proto.JobResult{}, ctx.Err()
		}
	}
	if j.Kind == proto.JobCancel {
		f.mu.Lock()
		f.cancelled = append(f.cancelled, j.Target)
		f.mu.Unlock()
	}
	if f.hang.Load() && (j.Kind == proto.JobBackup || j.Kind == proto.JobPITRBase) {
		f.mu.Lock()
		f.sent = append(f.sent, j)
		f.byKind[j.Kind]++
		f.mu.Unlock()
		<-ctx.Done()
		return proto.JobResult{}, ctx.Err()
	}
	if j.Kind == proto.JobBackup {
		f.backups.Add(1)
		if f.gate != nil {
			<-f.gate
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, j)
	f.byKind[j.Kind]++
	f.order = append(f.order, j.Kind)
	if !f.online[server] {
		return proto.JobResult{}, errors.New("not connected")
	}
	res := proto.JobResult{ID: j.ID, Step: string(j.Kind), OK: true, Backup: &proto.BackupResult{}}
	if f.answer != nil {
		if r, ok := f.answer(server, j); ok {
			return r, nil
		}
	}
	wrapAll := func(key []byte) {
		for _, raw := range j.Backup.WrapTo {
			pub, _ := keywrap.ParsePublic(raw)
			w, _ := keywrap.Wrap(pub, key)
			res.Backup.Wraps = append(res.Backup.Wraps, w)
		}
	}
	switch j.Kind {
	case proto.JobKeyMake:
		key := make([]byte, 32)
		_, _ = rand.Read(key)
		f.plain = append(f.plain, key)
		wrapAll(key)
	case proto.JobKeyWrap:
		key, err := keywrap.Unwrap(f.keys[server], j.Backup.Wrapped)
		if err != nil {
			return proto.JobResult{ID: j.ID, Message: "Could not open the backup key on this server"}, nil
		}
		f.plain = append(f.plain, key)
		wrapAll(key)
	case proto.JobStorageCheck:
		if _, err := keywrap.Unwrap(f.keys[server], j.Backup.Wrapped); err != nil {
			return proto.JobResult{ID: j.ID, Message: "Could not open the backup key on this server"}, nil
		}
		if !f.checkOK {
			return proto.JobResult{ID: j.ID, Message: "The Access Key Id you provided does not exist in our records."}, nil
		}
		res.Backup.RepoBytes = 4096
		res.Backup.Expiry = f.expiry
	case proto.JobBackup:
		res.Backup.SnapshotIDs = map[string]string{}
		for _, p := range j.Backup.Parts {
			res.Backup.SnapshotIDs[p] = strings.ReplaceAll(j.ID, "-", "") // hex, like restic's
		}
		res.Backup.Bytes = 100
		res.Backup.SourceBytes = 1000 // what it read: more than it added
	}
	return res, nil
}

// leaked reports whether any plain key appears in b, raw, hex or base64.
func (f *fleet) leaked(b []byte) bool {
	for _, k := range f.plain {
		raw, _ := json.Marshal(k) // base64, as JSON writes bytes
		if bytes.Contains(b, k) || bytes.Contains(b, raw[1:len(raw)-1]) || bytes.Contains(bytes.ToLower(b), []byte(hexString(k))) {
			return true
		}
	}
	return false
}

func hexString(b []byte) string {
	const digits = "0123456789abcdef"
	out := make([]byte, 0, len(b)*2)
	for _, x := range b {
		out = append(out, digits[x>>4], digits[x&15])
	}
	return string(out)
}

// withBackups registers the backups actions on the world, with the fleet.
func (w *world) withBackups(t *testing.T, f *fleet) *backups.Deps {
	t.Helper()
	box, err := secrets.LoadOrCreateKey(filepath.Join(t.TempDir(), "master.key"))
	if err != nil {
		t.Fatal(err)
	}
	d := &backups.Deps{Pool: w.pool, Box: box, Jobs: f, Online: f.Online, Logf: t.Logf}
	backups.RegisterActions(w.reg, d)
	return d
}
