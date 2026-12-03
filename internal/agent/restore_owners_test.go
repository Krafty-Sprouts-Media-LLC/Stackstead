// A restore that keeps the tables' owners (#808) still restores when it
// cannot: without the dump's schema it runs as before, and when loading
// with the owners fails it loads again without them.
package agent_test

import (
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func ownersJob() proto.BackupJob {
	return proto.BackupJob{SnapshotID: "abcd1234",
		Into: &proto.RestoreTarget{Database: &proto.DBRef{ServiceID: "db1", Engine: "postgres", User: "app", Name: "app"}}}
}

// loads are the pg_restore commands that loaded the dump.
func loads(execs [][]string) [][]string {
	var out [][]string
	for _, c := range execs {
		if c[0] == "pg_restore" && !slices.Contains(c, "--schema-only") {
			out = append(out, c)
		}
	}
	return out
}

func TestRestoreWithoutTheSchemaRunsWithoutOwners(t *testing.T) {
	h := restoreWorld(t, 100<<30, 1<<30)
	h.d.execErr = func(cmd []string) error {
		if slices.Contains(cmd, "--schema-only") {
			return errors.New("pg_restore: error: could not read input file")
		}
		return nil
	}
	res := h.job(proto.JobBackupRestore, ownersJob())
	if !res.OK {
		t.Fatalf("restore failed: %s", res.Message)
	}
	l := loads(h.d.execs)
	if len(l) != 1 || !slices.Contains(l[0], "--no-owner") || !slices.Contains(l[0], "--no-acl") {
		t.Fatalf("loads = %q, want one without owners", l)
	}
	if b := res.Backup; b == nil || b.Owners != proto.OwnersNone || !strings.Contains(b.OwnersWhy, "could not be read") {
		t.Fatalf("owners = %+v, want none, with why", res.Backup)
	}
}

func TestRestoreWithOwnersThatFailsLoadsAgainWithout(t *testing.T) {
	h := restoreWorld(t, 100<<30, 1<<30)
	h.d.execOut = func(cmd []string) (string, bool) {
		if slices.Contains(cmd, "--schema-only") {
			return "ALTER TABLE public.items OWNER TO owner1;\n", true
		}
		return "", false
	}
	withOwners := func(cmd []string) bool {
		return cmd[0] == "pg_restore" && !slices.Contains(cmd, "--schema-only") && !slices.Contains(cmd, "--no-owner")
	}
	h.d.execErr = func(cmd []string) error {
		if withOwners(cmd) {
			return errors.New(`pg_restore: error: could not execute query: ERROR:  role "x TO y" does not exist`)
		}
		return nil
	}
	// It fails in the schema, before reading most of the dump, so the dump
	// it stopped reading fails too: not the cause.
	h.d.readsPart = withOwners
	res := h.job(proto.JobBackupRestore, ownersJob())
	if !res.OK {
		t.Fatalf("restore failed: %s", res.Message)
	}
	l := loads(h.d.execs)
	if len(l) != 2 || slices.Contains(l[0], "--no-owner") || !slices.Contains(l[1], "--no-owner") {
		t.Fatalf("loads = %q, want one with owners, then one without", l)
	}
	if b := res.Backup; b == nil || b.Owners != proto.OwnersNone || !strings.Contains(b.OwnersWhy, "does not exist") {
		t.Fatalf("owners = %+v, want none, with why", res.Backup)
	}
}

// A load that fails for another reason than an owner is not run again.
func TestRestoreFailingOtherwiseIsNotLoadedAgain(t *testing.T) {
	h := restoreWorld(t, 100<<30, 1<<30)
	h.d.execErr = func(cmd []string) error {
		if cmd[0] == "pg_restore" && !slices.Contains(cmd, "--schema-only") {
			return errors.New("pg_restore: error: could not execute query: ERROR:  could not extend file: No space left on device")
		}
		return nil
	}
	// It stops reading the dump, whose stream then fails: the person sees
	// the load's own error, not the dump's.
	h.d.readsPart = func(cmd []string) bool { return cmd[0] == "pg_restore" && !slices.Contains(cmd, "--schema-only") }
	res := h.job(proto.JobBackupRestore, ownersJob())
	if res.OK || len(loads(h.d.execs)) != 1 {
		t.Fatalf("result = %+v, loads = %q, want one failed load", res, loads(h.d.execs))
	}
	if !strings.Contains(res.Message, "No space left") {
		t.Fatalf("message = %q, want the load's own error", res.Message)
	}
}

// A dump that cannot be read is said, not the load's end of file.
func TestRestoreSaysTheDumpsOwnError(t *testing.T) {
	h := restoreWorld(t, 100<<30, 1<<30)
	h.f.answer = func(args []string, _ []byte) (string, error) {
		switch args[0] {
		case "stats":
			return `{"total_size":1024}`, nil
		case "dump":
			return "", errors.New("Fatal: wrong password or no key found")
		}
		return "", nil
	}
	h.d.execErr = func(cmd []string) error {
		if cmd[0] == "pg_restore" && !slices.Contains(cmd, "--schema-only") {
			return errors.New("pg_restore: error: could not read from input file: end of file")
		}
		return nil
	}
	res := h.job(proto.JobBackupRestore, ownersJob())
	if res.OK || !strings.Contains(res.Message, "Could not read the dump") {
		t.Fatalf("message = %q, want the dump's own error", res.Message)
	}
}

// #1268: a role the dump names that is made without a login (no live
// database to copy it from) is said, and the owners are kept.
func TestRestoreSaysRolesMadeWithoutALogin(t *testing.T) {
	h := restoreWorld(t, 100<<30, 1<<30)
	h.d.execOut = func(cmd []string) (string, bool) {
		if slices.Contains(cmd, "--schema-only") {
			return "ALTER TABLE public.items OWNER TO owner1;\n", true
		}
		if slices.Contains(cmd, "select rolname from pg_roles") {
			return "app\npostgres\n", true
		}
		return "", false
	}
	res := h.job(proto.JobBackupRestore, ownersJob())
	if !res.OK {
		t.Fatalf("restore failed: %s", res.Message)
	}
	if b := res.Backup; b == nil || b.Owners != proto.OwnersKept || !slices.Equal(b.NoLogin, []string{"owner1"}) {
		t.Fatalf("owners = %+v, want kept, owner1 without a login", res.Backup)
	}
}

// #1268: the restic run that feeds the schema read has ended before the
// load's own run starts, even when pg_restore stopped reading it early.
func TestRestoreWaitsForTheSchemaRead(t *testing.T) {
	h := restoreWorld(t, 100<<30, 1<<30)
	var mu sync.Mutex
	running, most := 0, 0
	h.f.answer = func(args []string, _ []byte) (string, error) {
		switch args[0] {
		case "stats":
			return `{"total_size":1024}`, nil
		case "dump":
			mu.Lock()
			running++
			most = max(most, running)
			mu.Unlock()
			time.Sleep(100 * time.Millisecond)
			mu.Lock()
			running--
			mu.Unlock()
			return "PGDMP-restored", nil
		}
		return "", nil
	}
	h.d.readsPart = func(cmd []string) bool { return slices.Contains(cmd, "--schema-only") }
	res := h.job(proto.JobBackupRestore, ownersJob())
	if !res.OK {
		t.Fatalf("restore failed: %s", res.Message)
	}
	if most != 1 {
		t.Fatalf("%d restic dumps ran at once, want 1", most)
	}
}
