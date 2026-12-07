// An owner's 15 minutes of changes to a database (Phase 9 database tools,
// design 5.3). Starting takes a snapshot on the database's server first,
// then opens the time through database.changes.start; each statement is
// tried (rolled back) through database.changes.try and then run through
// database.changes.run, each recorded before it runs. Results go only to
// the owner who asked.
package api

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/fleet"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// changesSnapshotWait is the longest a snapshot before changes may take.
const changesSnapshotWait = 30 * time.Minute

// snapshotHold is how long Stop waits for a snapshot whose answer never
// came: the job's time limit, plus a margin, since the helper's clock
// starts only when it receives the job (#1034).
var snapshotHold = changesSnapshotWait + 30*time.Second

// changeWait is how long a try or run may take on the server, with room.
const changeWait = 3 * time.Minute

// inTx runs fn in a read-only transaction.
func (s *server) inTx(r *http.Request, fn func(pgx.Tx) error) error {
	tx, err := s.Pool.BeginTx(r.Context(), pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(r.Context())) }()
	return fn(tx)
}

func serviceID(r *http.Request) (uuid.UUID, error) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		return id, errNotFound
	}
	return id, nil
}

// changesState says whether changes are allowed now, until when, and who
// allowed them.
func (s *server) changesState(w http.ResponseWriter, r *http.Request) {
	id, err := serviceID(r)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	var win *databases.Window
	err = s.inTx(r, func(tx pgx.Tx) error {
		c := callFor(r, nil)
		if _, err := databases.LookInsideForChanges(r.Context(), tx, c, id); err != nil {
			return err
		}
		win, err = databases.OpenWindow(r.Context(), tx, c, id)
		return err
	})
	if err != nil {
		s.insideError(w, err)
		return
	}
	if win != nil && !time.Now().Before(win.Until) {
		win = nil // ran out; Stackstead records the end shortly
	}
	writeJSON(w, 200, map[string]any{"window": win})
}

// changesStart takes a snapshot and allows changes for 15 minutes. A
// database over the snapshot limit answers tooLarge, with its size and its
// newest backup, unless the owner already said to go on.
func (s *server) changesStart(w http.ResponseWriter, r *http.Request) {
	id, err := serviceID(r)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	var body struct{ GoOnWithoutSnapshot bool }
	if r.ContentLength != 0 {
		if err := decode(r, &body); err != nil {
			WriteError(w, err, s.Logf)
			return
		}
	}
	c := callFor(r, nil)
	var in databases.Inside
	if err := s.inTx(r, func(tx pgx.Tx) (err error) {
		in, err = databases.ChangesTarget(r.Context(), tx, c, id)
		return err
	}); err != nil {
		s.insideError(w, err)
		return
	}
	ref := in.Ref
	if databases.MySQLLike(ref.Engine) {
		s.changesStartMySQL(w, r, c, id, in, body.GoOnWithoutSnapshot)
		return
	}
	done := databases.Snapshotting(in.Service.ID) // Stop waits for it (#1034 review)
	sentAt := time.Now()
	res, err := s.LogJobs.RunJob(r.Context(), in.ServerID, proto.Job{ID: uuid.NewString(), Kind: proto.JobSnapshot,
		Service: proto.DesiredService{ID: in.Service.ID.String(), Name: in.Service.Name},
		Snapshot: &proto.SnapshotJob{DeploymentID: "changes-" + uuid.NewString(), Keep: databases.KeepSnapshots,
			MaxBytes: databases.SnapshotMaxBytes, Database: &ref}, Timeout: changesSnapshotWait}, nil)
	if err != nil && !errors.Is(err, fleet.ErrNotConnected) {
		// No answer (the page closed, or the connection dropped): the
		// helper may still be dumping, until the job's own time limit
		// stops it. Stop waits that long (#1034 re-review).
		time.AfterFunc(time.Until(sentAt.Add(snapshotHold)), done)
	} else {
		done()
	}
	input := map[string]any{"databaseId": id}
	switch {
	case err != nil:
		WriteError(w, &Error{Status: 503, Code: "server_offline", Message: "The database's server is not connected, so no snapshot was taken and changes stay off."}, s.Logf)
		return
	case res.TooBig && !body.GoOnWithoutSnapshot:
		at, err := databases.NewestBackupAt(r.Context(), s.Pool, c.WorkspaceID, id)
		if err != nil {
			WriteError(w, err, s.Logf)
			return
		}
		writeJSON(w, 200, map[string]any{"tooLarge": true, "sizeBytes": res.SizeBytes, "backupAt": at})
		return
	case res.TooBig:
		input["tooLargeBytes"] = res.SizeBytes
	case !res.OK || res.Snapshot == nil:
		msg := res.Message
		if msg == "" {
			msg = "The snapshot failed."
		}
		WriteError(w, invalid(msg+" Changes stay off."), s.Logf)
		return
	default:
		snap := res.Snapshot
		bg := context.WithoutCancel(r.Context())
		sid, err := databases.RecordSnapshot(bg, s.Pool, databases.Snapshot{WorkspaceID: c.WorkspaceID, DatabaseID: id, ServerID: in.ServerID,
			Path: snap.Path, Size: snap.Size, SHA256: snap.SHA256, PGVersion: snap.PGVersion, TakenAt: snap.TakenAt})
		if err == nil {
			err = databases.SnapshotsRemoved(bg, s.Pool, in.ServerID, snap.Removed)
		}
		if err != nil {
			WriteError(w, err, s.Logf)
			return
		}
		input["snapshotId"] = sid
	}
	out, err := s.Actions.Execute(r.Context(), "database.changes.start", callFor(r, mustJSON(input)))
	if err != nil {
		s.insideError(w, err)
		return
	}
	// A change left running by a window that ran out is stopped before the
	// new one's first.
	if err := databases.StopChangesWith(s.LogJobs)(r.Context(), in.ServerID, ref); err != nil {
		s.Logf("database changes: could not stop earlier changes: %v", err)
	}
	writeJSON(w, 200, out)
}

// changesStartMySQL starts changes to a MariaDB or MySQL database: they have
// no snapshot, so a fresh backup is taken first and waited for (decision
// 0020 section 3). A database that follows no backup plan asks first
// (noBackup), unless the owner already said to go on.
func (s *server) changesStartMySQL(w http.ResponseWriter, r *http.Request, c actions.Call, id uuid.UUID, in databases.Inside, goOn bool) {
	input := map[string]any{"databaseId": id}
	err := errors.New("backups are not available on this control server")
	if s.Backups != nil {
		err = s.Backups.BackupBeforeUpdate(r.Context(), c.WorkspaceID, id)
	}
	switch {
	case errors.Is(err, deploys.ErrNoBackupPolicy) && !goOn:
		writeJSON(w, 200, map[string]any{"noBackup": true})
		return
	case errors.Is(err, deploys.ErrNoBackupPolicy):
		input["withoutBackup"] = true
	case err != nil:
		WriteError(w, invalid("The backup before changes failed: "+strings.TrimSuffix(err.Error(), ".")+". Changes stay off."), s.Logf)
		return
	default:
		input["backedUp"] = true
	}
	out, err := s.Actions.Execute(r.Context(), "database.changes.start", callFor(r, mustJSON(input)))
	if err != nil {
		s.insideError(w, err)
		return
	}
	// A change left running by a window that ran out is stopped first.
	if err := databases.StopChangesWith(s.LogJobs)(r.Context(), in.ServerID, in.Ref); err != nil {
		s.Logf("database changes: could not stop earlier changes: %v", err)
	}
	writeJSON(w, 200, out)
}

// changesPing keeps the owner's changes open while their page is.
func (s *server) changesPing(w http.ResponseWriter, r *http.Request) {
	id, err := serviceID(r)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	if err := databases.TouchChanges(r.Context(), s.Pool, callFor(r, nil), id); err != nil {
		s.insideError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// changesTry records the statement and runs it in a transaction that is
// rolled back, and says how many rows it would change and whether the
// table's name is needed to run it.
func (s *server) changesTry(w http.ResponseWriter, r *http.Request) { s.change(w, r, true) }

// changesRun records the statement and runs it for real.
func (s *server) changesRun(w http.ResponseWriter, r *http.Request) { s.change(w, r, false) }

func (s *server) change(w http.ResponseWriter, r *http.Request, try bool) {
	id, err := serviceID(r)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	var body struct{ SQL, TableName string }
	if err := decode(r, &body); err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	name, mode := "database.changes.run", proto.DBQueryRun
	if try {
		name, mode = "database.changes.try", proto.DBQueryTry
	}
	out, err := s.Actions.Execute(r.Context(), name, callFor(r, mustJSON(map[string]any{"databaseId": id, "sql": body.SQL, "tableName": body.TableName})))
	if err != nil {
		s.insideError(w, err)
		return
	}
	_ = databases.TouchChanges(r.Context(), s.Pool, callFor(r, nil), id)
	o := out.(map[string]any)
	until, _ := o["until"].(time.Time)
	res, err := s.runInside(r, o["serverId"].(uuid.UUID), proto.DBQueryJob{Database: o["ref"].(proto.DBRef), Mode: mode, SQL: body.SQL,
		TimeoutMs: time.Until(until).Milliseconds()}, changeWait)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	resp := map[string]any{"rowsAffected": res.Affected, "ms": res.Ms}
	if try {
		table, _ := o["table"].(string)
		resp["needsTableName"] = table != ""
		if table != "" {
			resp["table"] = table
		}
	}
	if res.Error != "" {
		resp["error"] = res.Error
	}
	writeJSON(w, 200, resp)
}

// changesEnd ends the changes now.
func (s *server) changesEnd(w http.ResponseWriter, r *http.Request) {
	id, err := serviceID(r)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	out, err := s.Actions.Execute(r.Context(), "database.changes.end", callFor(r, mustJSON(map[string]any{"databaseId": id})))
	var inv *actions.InvalidError
	if errors.As(err, &inv) {
		writeJSON(w, 200, map[string]any{"ended": true}) // already ended
		return
	}
	if err != nil {
		s.insideError(w, err)
		return
	}
	if err := databases.StopAfterEnd(r.Context(), databases.StopChangesWith(s.LogJobs), out); err != nil {
		s.Logf("database changes: could not stop a running change: %v", err)
	}
	writeJSON(w, 200, map[string]any{"ended": true})
}
