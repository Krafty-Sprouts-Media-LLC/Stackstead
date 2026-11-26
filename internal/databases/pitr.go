// Going back to any second (Phase 9 point-in-time, design 5.1): a
// PostgreSQL database sends each change off the server as it happens, with
// WAL-G, into its storage under stackstead/wal/<database id>/<generation>/.
// New databases do from the start; one made before this gets it with Turn
// on, which restarts it once (together with where its time goes, when that
// is off too).
package databases

import (
	"context"
	"encoding/json"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// NewTimeline names a new history for a database (Settings.Timeline).
func NewTimeline() string { return uuid.Must(uuid.NewV7()).String() }

// WALPrefix is where a database's changes of one generation go, under its
// storage's own prefix.
func WALPrefix(serviceID uuid.UUID, generation string) string {
	return "stackstead/wal/" + serviceID.String() + "/" + generation
}

// Running is a database's settings as it runs: its live settings, or its
// settings before its first deploy.
func Running(s services.Service) (services.Settings, Settings, bool) {
	st := s.Settings
	if s.LiveSettings != nil {
		st = *s.LiveSettings
	}
	var d Settings
	if len(st.Database) == 0 || json.Unmarshal(st.Database, &d) != nil {
		return st, d, false
	}
	return st, d, true
}

// ArchiveOn reports whether a database sends its changes, by what it runs.
func ArchiveOn(s services.Service) bool {
	st, d, ok := Running(s)
	return ok && d.Engine == Postgres && d.Archive && proto.ValidTimeline(d.Timeline) && slices.Equal(st.Command, ArchiveCommand(d.Timeline))
}

// EnableArchive sets a PostgreSQL database to send its changes, in its
// settings and in what runs, so its next start has it; where its time goes
// comes with it, in the same start. The caller restarts it. A database that
// sends already, or is not PostgreSQL, is refused. withStatements says
// whether where its time goes comes on with it.
func EnableArchive(ctx context.Context, tx pgx.Tx, c actions.Call, id uuid.UUID) (s services.Service, withStatements bool, err error) {
	s, d, err := getDatabase(ctx, tx, c, id)
	if err != nil {
		return s, false, err
	}
	if d.Engine != Postgres {
		return s, false, actions.Invalid(s.Name + " is Redis, which cannot go back to any second.")
	}
	if ArchiveOn(s) {
		return s, false, actions.Invalid(s.Name + " already keeps every change.")
	}
	if s.LiveSettings == nil || s.LiveTag == "" {
		return s, false, actions.Invalid(s.Name + " has not started yet. It keeps every change from its first start.")
	}
	withStatements = !StatementsOn(s)
	d.Statements, d.Archive, d.Timeline = true, true, NewTimeline()
	raw, _ := json.Marshal(d)
	cmd, _ := json.Marshal(ArchiveCommand(d.Timeline))
	_, err = tx.Exec(ctx, `update services set
		settings = jsonb_set(jsonb_set(settings, '{database}', $3::jsonb), '{command}', $4::jsonb),
		live_settings = jsonb_set(jsonb_set(live_settings, '{database}', $3::jsonb), '{command}', $4::jsonb)
		where workspace_id = $1 and id = $2`, c.WorkspaceID, s.ID, raw, cmd)
	if err != nil {
		return s, false, err
	}
	s, err = services.Get(ctx, tx, c.Actor, c.WorkspaceID, s.ID)
	return s, withStatements, err
}
