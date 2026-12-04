// Moving a PostgreSQL database to a new major version (Phase 9 database
// tools, task 11): pg_dump in the old container streamed into pg_restore
// in the new one, in one transaction, so a move that fails leaves the new
// database as it was and never touches the old. It needs room for the
// database plus 20% first.
package agent

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func (r *Reconciler) dbMove(ctx context.Context, j proto.Job) proto.JobResult {
	res := proto.JobResult{ID: j.ID, Step: string(j.Kind), OK: true}
	fail := func(format string, args ...any) proto.JobResult {
		res.OK, res.Message = false, fmt.Sprintf(format, args...)
		return res
	}
	m := j.DBMove
	if m == nil || m.From.Engine != "postgres" || !m.RoomOnly && m.Into.Engine != "postgres" {
		return fail("Only a PostgreSQL database can be moved.")
	}
	ex, ok := r.Driver.(ContainerExec)
	if !ok {
		return fail("This helper cannot reach into containers.")
	}
	from, err := r.runningContainer(ctx, m.From.ServiceID)
	if err != nil {
		return fail("The database is not running, so it could not be dumped.")
	}
	if m.RoomOnly {
		if msg := r.moveRoom(ctx, ex, from, m.From); msg != "" {
			return fail("%s", msg)
		}
		return res
	}
	into, err := r.runningContainer(ctx, m.Into.ServiceID)
	if err != nil {
		return fail("The new database is not running, so nothing could be restored into it.")
	}
	var owners ownersNote
	if msg := r.move(ctx, ex, from, into, m, &owners); msg != "" {
		return fail("%s", msg)
	}
	res.Backup = &proto.BackupResult{}
	owners.result(res.Backup)
	res.Detail = owners.words()
	return res
}

// move dumps the container from's database into into's; it is why it did
// not, or "".
// note says how the tables' owners came over (#1268).
func (r *Reconciler) move(ctx context.Context, ex ContainerExec, from, into string, m *proto.DBMoveJob, note *ownersNote) string {
	if msg := r.moveRoom(ctx, ex, from, m.From); msg != "" {
		return msg
	}
	// The roles the old version's tables are owned by (or granted to) are
	// made in the new one first, with their passwords, so the owners and
	// the app's logins come over too (#808).
	var schema bytes.Buffer
	var schemaErr error
	if se, err := ex.ExecIn(ctx, from, []string{"pg_dump", "-U", m.From.PGUser(), "-d", m.From.PGName(), "--schema-only"}, nil, &schema); err != nil {
		schemaErr = errors.New(strings.TrimSpace(lastLines(se, 3) + " " + err.Error()))
	}
	flags, owners := pgKeepOwners(ctx, execIn(ex, into), m.Into.PGUser(), m.Into.PGName(), schema.Bytes(), schemaErr, execIn(ex, from), m.From.PGUser())
	load := func(flags []string) (se, dumpErr string, err error) {
		pr, pw := io.Pipe()
		dumped := make(chan string, 1)
		go func() {
			se, err := ex.ExecIn(ctx, from, []string{"pg_dump", "-U", m.From.PGUser(), "-d", m.From.PGName(), "--format=custom"}, nil, pw)
			_ = pw.CloseWithError(err)
			if err != nil {
				dumped <- strings.TrimSpace(lastLines(se, 5) + " " + err.Error())
				return
			}
			dumped <- ""
		}()
		se, err = ex.ExecIn(ctx, into, append([]string{"pg_restore", "-U", m.Into.PGUser(), "-d", m.Into.PGName(),
			"--single-transaction", "--exit-on-error"}, flags...), pr, io.Discard)
		_ = pr.CloseWithError(io.ErrClosedPipe)
		return se, <-dumped, err
	}
	se, dumpErr, err := load(flags)
	// The dump's own error then is no cause: pg_restore stopped reading it.
	if flags == nil && ownersError(se, err) {
		// A role the schema names that was missed: the failed try changed
		// nothing, so the move runs as before #808, without owners.
		owners = ownersNote{none: ownersFailed(se, err)}
		se, dumpErr, err = load(noOwnerFlags)
	}
	*note = owners
	// A load that fails stops reading the dump, whose stream then breaks:
	// that is not the cause. Any other dump error is.
	if dumpErr != "" && (err == nil || !pipeClosed(dumpErr)) {
		return "The dump of the old version failed, so nothing was restored: " + dumpErr
	}
	if err != nil {
		return "The new version did not take the dump, so nothing was restored: " + strings.TrimSpace(lastLines(se, 5)+" "+err.Error())
	}
	return ""
}

// moveRoom is why a move does not fit on this server, or "": it needs the
// database's size plus 20% free.
func (r *Reconciler) moveRoom(ctx context.Context, ex ContainerExec, name string, db proto.DBRef) string {
	var out strings.Builder
	if _, err := ex.ExecIn(ctx, name, []string{"psql", "-X", "-tA", "-U", db.PGUser(), "-d", db.PGName(), "-c",
		"/* stackstead */ select pg_database_size(current_database())"}, nil, &out); err != nil {
		return "Could not measure the database: " + err.Error()
	}
	size, _ := strconv.ParseInt(strings.TrimSpace(out.String()), 10, 64)
	free := r.DiskFree
	if free == nil {
		free = func() (int64, error) {
			f, _, err := systemDisk()
			return f, err
		}
	}
	have, err := free()
	if err != nil {
		return "Could not measure the free space on this server: " + err.Error()
	}
	if need := size + size/5; have < need {
		server := r.desiredServerName()
		if server == "" {
			server = "this server"
		}
		return fmt.Sprintf("Not enough room: %s needs %s free, has %s. Free some space, then try again.", server, gbWords(need), gbWords(have))
	}
	return ""
}
