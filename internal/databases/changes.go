// An owner's 15 minutes of changes to a database (Phase 9 database tools,
// design 5.3). Owners only. A snapshot is taken first (a database over the
// snapshot limit asks first, naming the newest backup instead); then for 15
// minutes the owner who opened it may change data, one statement at a time,
// as the database's owner user. Each statement is tried first in a
// transaction that is rolled back, so the owner sees how many rows it would
// change; a statement that would change every row of a table (no WHERE, or
// TRUNCATE) needs the table's name typed. The time ends at 15 minutes, on End
// now, or when the owner's page stops saying it is open. Activity records
// the start and its snapshot, each statement tried and run, and the end; never a
// result.
package databases

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/moves"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// ChangesFor is how long changes stay allowed.
const ChangesFor = 15 * time.Minute

// ChangesPageGone is how long without word from the owner's page before
// the changes end: the page says it is open every 30 seconds.
const ChangesPageGone = 90 * time.Second

// ErrChangesOwnersOnly refuses changes to anyone but an owner.
var ErrChangesOwnersOnly = errors.New("Only owners can change data here. Ask an owner of the workspace.") //nolint:staticcheck // a sentence for people

// Window is a time changes are or were allowed to a database.
type Window struct {
	ID            uuid.UUID  `json:"id"`
	ServiceID     uuid.UUID  `json:"-"`
	OpenedBy      *uuid.UUID `json:"-"`
	OpenedByLabel string     `json:"openedBy"`
	OpenedAt      time.Time  `json:"openedAt"`
	Until         time.Time  `json:"until"`
	SeenAt        time.Time  `json:"-"`
	SnapshotID    *uuid.UUID `json:"snapshotId"`
	SnapshotAt    *time.Time `json:"snapshotAt"`
	TooLargeBytes int64      `json:"tooLargeBytes,omitempty"`
	// Mine says the person asking opened it: only they may change data.
	Mine bool `json:"mine"`
}

// over reports why a window has run out at now, or "".
func (w Window) over(now time.Time) string {
	switch {
	case !now.Before(w.Until):
		return "15 minutes passed"
	case now.Sub(w.SeenAt) > ChangesPageGone:
		return "the page that allowed them was closed"
	}
	return ""
}

const windowCols = `w.id, w.service_id, w.opened_by, w.opened_by_label, w.opened_at, w.until, w.seen_at, w.snapshot_id, s.taken_at, w.too_large_bytes`

func scanWindow(r pgx.Row) (Window, error) {
	var w Window
	err := r.Scan(&w.ID, &w.ServiceID, &w.OpenedBy, &w.OpenedByLabel, &w.OpenedAt, &w.Until, &w.SeenAt, &w.SnapshotID, &w.SnapshotAt, &w.TooLargeBytes)
	return w, err
}

// OpenWindow is the database's window that has not ended, if any (it may
// have run out and not be recorded as ended yet). Mine is set for c.
func OpenWindow(ctx context.Context, q db.Querier, c actions.Call, serviceID uuid.UUID) (*Window, error) {
	w, err := scanWindow(q.QueryRow(ctx, `select `+windowCols+` from database_change_windows w
		left join snapshots s on s.id = w.snapshot_id
		where w.workspace_id = $1 and w.service_id = $2 and w.ended_at is null`, c.WorkspaceID, serviceID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	w.Mine = w.OpenedBy != nil && *w.OpenedBy == c.Actor.UserID && c.Actor.UserID != uuid.Nil
	return &w, nil
}

// ChangesTarget checks that the caller may start changes to the database
// id: an owner, PostgreSQL, MariaDB or MySQL, and nothing already open.
func ChangesTarget(ctx context.Context, tx pgx.Tx, c actions.Call, id uuid.UUID) (Inside, error) {
	if !c.Actor.Role.AtLeast(tenancy.RoleOwner) {
		return Inside{}, ErrChangesOwnersOnly
	}
	in, err := LookInsideForChanges(ctx, tx, c, id)
	if err != nil {
		return Inside{}, err
	}
	w, err := OpenWindow(ctx, tx, c, id)
	if err != nil {
		return Inside{}, err
	}
	if w != nil && w.over(time.Now()) == "" {
		if w.Mine {
			return Inside{}, actions.Invalid("Changes to " + in.Service.Name + " are already allowed.")
		}
		return Inside{}, actions.Invalid(w.OpenedByLabel + " is changing " + in.Service.Name + " now, for up to 15 minutes. One person at a time.")
	}
	return in, nil
}

// ChangesOpen checks that the caller opened the database's changes and that
// they are still allowed, and keeps them open: the page said it is there.
func ChangesOpen(ctx context.Context, tx pgx.Tx, c actions.Call, id uuid.UUID) (Inside, Window, error) {
	if !c.Actor.Role.AtLeast(tenancy.RoleOwner) {
		return Inside{}, Window{}, ErrChangesOwnersOnly
	}
	in, err := LookInsideForChanges(ctx, tx, c, id)
	if err != nil {
		return Inside{}, Window{}, err
	}
	w, err := OpenWindow(ctx, tx, c, id)
	if err != nil {
		return Inside{}, Window{}, err
	}
	switch {
	case w == nil || w.over(time.Now()) != "":
		return Inside{}, Window{}, actions.Invalid("Changes to " + in.Service.Name + " are not allowed now. Allow changes for 15 minutes first; a snapshot is taken.")
	case !w.Mine:
		return Inside{}, Window{}, actions.Invalid(w.OpenedByLabel + " allowed these changes, so only they can change data until they end.")
	}
	return in, *w, nil
}

// TouchChanges records that the owner's page is still open. Someone who is
// no longer an owner keeps nothing open: their window runs out with the
// page's time.
func TouchChanges(ctx context.Context, q db.Querier, c actions.Call, serviceID uuid.UUID) error {
	if !c.Actor.Role.AtLeast(tenancy.RoleOwner) {
		return ErrChangesOwnersOnly
	}
	_, err := q.Exec(ctx, `update database_change_windows set seen_at = now()
		where workspace_id = $1 and service_id = $2 and ended_at is null and opened_by = $3`, c.WorkspaceID, serviceID, c.Actor.UserID)
	return err
}

// NewestBackupAt is when the database's newest backup that worked finished,
// or nil.
func NewestBackupAt(ctx context.Context, q db.Querier, wsID, serviceID uuid.UUID) (*time.Time, error) {
	var at *time.Time
	err := q.QueryRow(ctx, `select max(finished_at) from backup_runs where workspace_id = $1 and service_id = $2
		and status = 'succeeded' and snapshot_id <> ''`, wsID, serviceID).Scan(&at)
	return at, err
}

// A Change is what a statement does, read from its text: Table is the table
// it would change every row of (no WHERE, or TRUNCATE), as written.
type Change struct {
	Table string
}

// NeedsTableName reports whether the table's name must be typed to run it.
func (c Change) NeedsTableName() bool { return c.Table != "" }

// Matches reports whether typed names the table, with or without its schema.
func (c Change) Matches(typed string) bool {
	typed = strings.Trim(strings.TrimSpace(typed), "\"`")
	if typed == "" {
		return false
	}
	short := c.Table
	if i := strings.LastIndex(short, "."); i >= 0 {
		short = short[i+1:]
	}
	return strings.EqualFold(typed, c.Table) || strings.EqualFold(typed, short)
}

// ReadChange reads one statement: it refuses none or more than one (the
// rows one statement changes can be counted; several cannot), and finds a
// change to every row of a table.
func ReadChange(sql string) (Change, error) {
	return readChange(sql, maskSQL)
}

func readChange(sql string, mask func(string) string) (Change, error) {
	masked := mask(sql)
	var stmts []string
	for _, s := range strings.Split(masked, ";") {
		if strings.TrimSpace(s) != "" {
			stmts = append(stmts, s)
		}
	}
	switch {
	case len(stmts) == 0:
		return Change{}, actions.Invalid("Type a statement in SQL first.")
	case len(stmts) > 1:
		return Change{}, actions.Invalid("One statement at a time, so the rows it changes can be counted first. Run them one after another.")
	case len(sql) > MaxQueryText:
		return Change{}, actions.Invalid("The statement is over 20,000 characters. Run a shorter one.")
	case strings.HasPrefix(strings.TrimSpace(sql), `\`):
		return Change{}, actions.Invalid("Only SQL runs here. psql's own commands, which start with a backslash, do not.")
	case roleRe.MatchString(stmts[0]):
		return Change{}, actions.Invalid("Users and their passwords are not changed here. Each app's own user is under the database's Settings.")
	}
	return Change{Table: everyRow(stmts[0])}, nil
}

// roleRe finds a statement about users or roles, which may carry a password.
var roleRe = regexp.MustCompile(`(?i)\b(?:create|alter|drop)\s+(?:role|user|group)\b|\bpassword\b\s*(?:''|null)`)

// secretWords are words that say a statement may carry a secret.
var secretWords = regexp.MustCompile(`(?i)password|passwd|pwd|secret|token|api_?key|credential|role|user|salt|hash`)

// ActivitySQL is a statement as Activity records it. A statement that
// mentions passwords, secrets, users or roles has its quoted values and
// comments blanked to '…', so a password typed in it never reaches
// Activity; any other is recorded as typed.
func ActivitySQL(sql string) string {
	sql = strings.TrimSpace(sql)
	if !secretWords.MatchString(maskSQL(sql)) && !secretWords.MatchString(sql) {
		return sql
	}
	return strings.TrimSpace(strings.ReplaceAll(maskSQL(sql), "''", "'…'"))
}

// ident is a table name: plain, "quoted" (PostgreSQL) or `quoted` (MariaDB, MySQL).
const ident = `(?:"(?:[^"]|"")+"|` + "`(?:[^`]|``)+`" + `|[\pL_][\pL\pN_$]*)`

var (
	dropRe     = regexp.MustCompile(`(?i)\bdrop\s+(?:table|materialized\s+view|view)\s+(?:if\s+exists\s+)?(` + ident + `(?:\s*\.\s*` + ident + `)?)`)
	mergeRe    = regexp.MustCompile(`(?i)\bmerge\s+into\s+(?:only\s+)?(` + ident + `(?:\s*\.\s*` + ident + `)?)`)
	alwaysRe   = regexp.MustCompile(`(?i)^\s*(?:true|not\s+false|'t'|(\d+)\s*=\s*(\d+))\s*(?:$|returning\b|\))`)
	truncateRe = regexp.MustCompile(`(?i)\btruncate\s+(?:table\s+)?(?:only\s+)?(` + ident + `(?:\s*\.\s*` + ident + `)?)`)
	changeRe   = regexp.MustCompile(`(?i)\b(?:delete\s+from|update)\s+(?:only\s+)?(` + ident + `(?:\s*\.\s*` + ident + `)?)`)
)

// everyRow is the table a masked statement changes every row of, or "".
func everyRow(stmt string) string {
	for _, re := range []*regexp.Regexp{truncateRe, dropRe, mergeRe} {
		if m := re.FindStringSubmatch(stmt); m != nil {
			return tableName(m[1])
		}
	}
	plain := blankNames(stmt)
	for _, loc := range changeRe.FindAllStringSubmatchIndex(stmt, -1) {
		name := stmt[loc[2]:loc[3]]
		if strings.EqualFold(name, "set") { // INSERT ... ON CONFLICT DO UPDATE SET
			continue
		}
		depth := strings.Count(plain[:loc[0]], "(") - strings.Count(plain[:loc[0]], ")")
		at := whereAt(plain[loc[1]:], depth)
		if at < 0 || always(plain[loc[1]+at+5:]) {
			return tableName(name)
		}
	}
	return ""
}

// always reports whether a WHERE's condition is plainly true for every row.
func always(cond string) bool {
	m := alwaysRe.FindStringSubmatch(cond)
	return m != nil && m[1] == m[2]
}

// blankNames blanks the inside of quoted names, keeping every position, so
// a column named "where" or a bracket in a name is not read as SQL.
func blankNames(s string) string {
	b := []byte(s)
	in := false
	for i := 0; i < len(b); i++ {
		switch {
		case b[i] == '"' || b[i] == '`':
			in = !in
		case in:
			b[i] = 'x'
		}
	}
	return string(b)
}

// whereAt is where rest has a WHERE at the statement's own depth of
// brackets (a WHERE inside a subquery does not limit the rows changed), or
// -1.
func whereAt(rest string, depth int) int {
	d := depth
	for i := 0; i < len(rest); i++ {
		switch rest[i] {
		case '(':
			d++
		case ')':
			d--
			if d < depth {
				return -1 // the end of the statement in its brackets
			}
		default:
			if d == depth && i+5 <= len(rest) && strings.EqualFold(rest[i:i+5], "where") &&
				(i == 0 || !isWord(rune(rest[i-1]))) && (i+5 >= len(rest) || !isWord(rune(rest[i+5]))) {
				return i
			}
		}
	}
	return -1
}

func isWord(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '$' }

// tableName writes a matched table name plainly: no quotes, no spaces.
func tableName(s string) string {
	var parts []string
	for _, p := range strings.Split(s, ".") {
		p = strings.TrimSpace(p)
		switch {
		case strings.HasPrefix(p, `"`):
			p = strings.ReplaceAll(strings.Trim(p, `"`), `""`, `"`)
		case strings.HasPrefix(p, "`"):
			p = strings.ReplaceAll(strings.Trim(p, "`"), "``", "`")
		default:
			p = strings.ToLower(p)
		}
		parts = append(parts, p)
	}
	return strings.Join(parts, ".")
}

// maskSQL blanks out comments and string literals (including dollar-quoted
// ones), so semicolons and words inside them are not read as SQL.
func maskSQL(s string) string {
	var b strings.Builder
	r := []rune(s)
	for i := 0; i < len(r); i++ {
		switch {
		case r[i] == '-' && i+1 < len(r) && r[i+1] == '-':
			for i < len(r) && r[i] != '\n' {
				i++
			}
			b.WriteRune(' ')
		case r[i] == '/' && i+1 < len(r) && r[i+1] == '*':
			depth := 0
			for ; i < len(r); i++ {
				if r[i] == '/' && i+1 < len(r) && r[i+1] == '*' {
					depth++
					i++
				} else if r[i] == '*' && i+1 < len(r) && r[i+1] == '/' {
					depth--
					i++
					if depth == 0 {
						break
					}
				}
			}
			b.WriteRune(' ')
		case r[i] == '\'':
			escapes := i > 0 && (r[i-1] == 'e' || r[i-1] == 'E') && (i == 1 || !isWord(r[i-2]))
			for i++; i < len(r); i++ {
				if escapes && r[i] == '\\' {
					i++
					continue
				}
				if r[i] == '\'' {
					if i+1 < len(r) && r[i+1] == '\'' {
						i++
						continue
					}
					break
				}
			}
			b.WriteString("''")
		case r[i] == '"':
			b.WriteRune('"')
			for i++; i < len(r); i++ {
				b.WriteRune(r[i])
				if r[i] == '"' {
					if i+1 < len(r) && r[i+1] == '"' {
						i++
						b.WriteRune('"')
						continue
					}
					break
				}
			}
		case r[i] == '$' && (i == 0 || !isWord(r[i-1])):
			tag, ok := dollarTag(r[i:])
			if !ok {
				b.WriteRune(r[i])
				continue
			}
			end := indexRunes(r[i+len(tag):], tag)
			if end < 0 {
				i = len(r)
			} else {
				i += len(tag) + end + len(tag) - 1
			}
			b.WriteString("''")
		default:
			b.WriteRune(r[i])
		}
	}
	return b.String()
}

// indexRunes is where sub first starts in r, or -1.
func indexRunes(r, sub []rune) int {
	for i := 0; i+len(sub) <= len(r); i++ {
		if string(r[i:i+len(sub)]) == string(sub) {
			return i
		}
	}
	return -1
}

// dollarTag reads a dollar quote's opening tag ($$ or $name$) at r's start.
func dollarTag(r []rune) ([]rune, bool) {
	for j := 1; j < len(r); j++ {
		switch {
		case r[j] == '$':
			return r[:j+1], true
		case j == 1 && !unicode.IsLetter(r[j]) && r[j] != '_':
			return nil, false
		case !isWord(r[j]) || r[j] == '$':
			return nil, false
		}
	}
	return nil, false
}

// registerChangesActions adds database.changes.start, .try, .run and .end.
func registerChangesActions(reg *actions.Registry) {
	reg.Register(actions.Definition{
		// The snapshot is taken and recorded by the caller first (a helper
		// job, too long for a transaction); this checks it and opens the
		// window.
		Name: "database.changes.start", Risk: actions.RiskHigh, MinRole: tenancy.RoleOwner,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var i struct {
				DatabaseID    uuid.UUID
				SnapshotID    *uuid.UUID
				TooLargeBytes int64
				// MariaDB and MySQL have no snapshot: the caller takes a fresh
				// backup first (BackedUp), or the owner said to go on when the
				// database follows no backup plan (WithoutBackup).
				BackedUp      bool
				WithoutBackup bool
			}
			if err := c.Decode(&i); err != nil {
				return actions.Result{}, err
			}
			// One start at a time per database: a second waits here and then
			// sees the first one's window.
			if _, err := tx.Exec(ctx, `select pg_advisory_xact_lock(hashtextextended('database_change_windows:' || $1::text, 0))`, i.DatabaseID); err != nil {
				return actions.Result{}, err
			}
			in, err := ChangesTarget(ctx, tx, c, i.DatabaseID)
			if err != nil {
				return actions.Result{}, err
			}
			// A change made during a move would be written on the old
			// server after the last copy and lost (#546).
			if err := moves.Refuse(ctx, tx, "Database changes open again when the move ends.", in.Service.ID); err != nil {
				return actions.Result{}, err
			}
			now := time.Now()
			var snap string
			switch {
			case MySQLLike(in.Ref.Engine) && i.BackedUp:
				at, err := NewestBackupAt(ctx, tx, c.WorkspaceID, in.Service.ID)
				if err != nil {
					return actions.Result{}, err
				}
				if at == nil || now.Sub(*at) > 30*time.Minute {
					return actions.Result{}, actions.Invalid("Back it up first: its newest backup is not from the last 30 minutes.")
				}
				snap = "after a backup (" + at.UTC().Format("15:04") + " UTC)"
			case MySQLLike(in.Ref.Engine) && i.WithoutBackup:
				snap = "without a backup first, so going back to before them is not possible"
			case MySQLLike(in.Ref.Engine):
				return actions.Result{}, actions.Invalid("A backup is taken before changes are allowed.")
			case i.SnapshotID != nil:
				s, err := GetSnapshot(ctx, tx, c.WorkspaceID, *i.SnapshotID)
				if err != nil || s.DatabaseID != in.Service.ID || now.Sub(s.TakenAt) > 30*time.Minute || s.RemovedAt != nil {
					return actions.Result{}, actions.Invalid("Take a new snapshot first: the one given is not this database's latest.")
				}
				snap = "after a snapshot (" + sizeWords(s.Size) + ")"
			case i.TooLargeBytes > SnapshotMaxBytes:
				at, err := NewestBackupAt(ctx, tx, c.WorkspaceID, in.Service.ID)
				if err != nil {
					return actions.Result{}, err
				}
				snap = "without a snapshot: it is " + sizeWords(i.TooLargeBytes) + ", too large for one. Going back would use " + backupWords(at)
			default:
				return actions.Result{}, actions.Invalid("A snapshot is taken before changes are allowed.")
			}
			// A window that ran out without being recorded as ended ends now;
			// one still open is never ended by someone else's start.
			if _, err := tx.Exec(ctx, `update database_change_windows set ended_at = now(), ended_why = 'it ran out'
				where workspace_id = $1 and service_id = $2 and ended_at is null and (until <= $3 or seen_at < $4)`,
				c.WorkspaceID, in.Service.ID, now, now.Add(-ChangesPageGone)); err != nil {
				return actions.Result{}, err
			}
			id := uuid.Must(uuid.NewV7())
			var by *uuid.UUID
			if c.Actor.UserID != uuid.Nil {
				by = &c.Actor.UserID
			}
			until := now.Add(ChangesFor)
			if _, err := tx.Exec(ctx, `insert into database_change_windows (id, workspace_id, service_id, opened_by, opened_by_label, opened_at, until, seen_at, snapshot_id, too_large_bytes)
				values ($1, $2, $3, $4, $5, $6, $7, $6, $8, $9)`, id, c.WorkspaceID, in.Service.ID, by, c.Actor.Label, now, until, i.SnapshotID, max(i.TooLargeBytes, 0)); err != nil {
				if pe := (*pgconn.PgError)(nil); errors.As(err, &pe) && pe.Code == "23505" {
					return actions.Result{}, actions.Invalid("Someone else is changing " + in.Service.Name + " now, for up to 15 minutes. One person at a time.")
				}
				return actions.Result{}, err
			}
			return actions.Result{
				Output: map[string]any{"id": id, "until": until},
				Activity: activity.Entry{
					Summary:    "Allowed changes to " + in.Service.Name + " for 15 minutes, " + snap + ".",
					TargetKind: "service", TargetID: in.Service.ID.String(),
				},
			}, nil
		},
	})

	// Both are recorded before they run: the statement, never what it
	// returns. A try is recorded too: it is rolled back, but a statement can
	// reach outside its transaction (ending a session, a server setting).
	for _, try := range []bool{true, false} {
		name, says := "database.changes.run", "Changing %s (tried first): %s"
		if try {
			name, says = "database.changes.try", "Tried a change on %s (rolled back): %s"
		}
		reg.Register(actions.Definition{
			Name: name, Risk: actions.RiskHigh, MinRole: tenancy.RoleOwner,
			Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
				var i struct {
					DatabaseID uuid.UUID
					SQL        string
					TableName  string
				}
				if err := c.Decode(&i); err != nil {
					return actions.Result{}, err
				}
				in, w, err := ChangesOpen(ctx, tx, c, i.DatabaseID)
				if err != nil {
					return actions.Result{}, err
				}
				// A window opened before a move started stays open; a statement
				// run during the move would be written on the old server after
				// the last copy and lost (#1527 item 4).
				if err := moves.Refuse(ctx, tx, "Database changes open again when the move ends.", in.Service.ID); err != nil {
					return actions.Result{}, err
				}
				// Read by its own engine's quoting: MariaDB and MySQL quote strings in "..." too.
				ch, err := ReadChangeFor(in.Ref.Engine, i.SQL)
				if err != nil {
					return actions.Result{}, err
				}
				if !try && ch.NeedsTableName() && !ch.Matches(i.TableName) {
					return actions.Result{}, actions.Invalid("This changes every row of " + ch.Table + ". Type the table's name to run it.")
				}
				return actions.Result{
					Output: map[string]any{"serverId": in.ServerID, "ref": in.Ref, "name": in.Service.Name, "table": ch.Table, "until": w.Until},
					Activity: activity.Entry{
						Summary:    fmt.Sprintf(says, in.Service.Name, ActivitySQLFor(in.Ref.Engine, i.SQL)),
						TargetKind: "service", TargetID: in.Service.ID.String(),
					},
				}, nil
			},
		})
	}

	reg.Register(actions.Definition{
		// Ending only takes a power away, so Stackstead itself ends windows
		// that ran out.
		Name: "database.changes.end", Risk: actions.RiskSafe, MinRole: tenancy.RoleOwner,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var i struct {
				DatabaseID uuid.UUID
				Why        string // set by Stackstead when it ran out
			}
			if err := c.Decode(&i); err != nil {
				return actions.Result{}, err
			}
			s, _, err := getDatabase(ctx, tx, c, i.DatabaseID)
			if err != nil {
				return actions.Result{}, err
			}
			w, err := OpenWindow(ctx, tx, c, s.ID)
			if err != nil {
				return actions.Result{}, err
			}
			if w == nil {
				return actions.Result{}, actions.Invalid("Changes to " + s.Name + " are not allowed now, so there is nothing to end.")
			}
			why := "ended by " + c.Actor.Label
			if c.Actor.Kind == actions.ActorSystem {
				why = i.Why
				if why == "" {
					why = w.over(time.Now())
				}
				if why == "" {
					return actions.Result{}, actions.Invalid("These changes are still allowed.")
				}
			}
			if _, err := tx.Exec(ctx, `update database_change_windows set ended_at = now(), ended_why = $2 where id = $1`, w.ID, why); err != nil {
				return actions.Result{}, err
			}
			// Where to stop a change still running (the caller sends the stop).
			out := map[string]any{"ended": true}
			if in, err := LookInsideForChanges(ctx, tx, c, s.ID); err == nil {
				out["serverId"], out["ref"] = in.ServerID, in.Ref
			}
			return actions.Result{
				Output: out,
				Activity: activity.Entry{
					Summary:    "Changes to " + s.Name + " ended: " + why + ". It reads only again.",
					TargetKind: "service", TargetID: s.ID.String(),
				},
			}, nil
		},
	})
}

// StopChanges ends every change still running in a database, on its server.
type StopChanges func(ctx context.Context, serverID uuid.UUID, ref proto.DBRef) error

// JobRunner runs a helper job on a server.
type JobRunner interface {
	RunJob(ctx context.Context, server uuid.UUID, j proto.Job, logs func(proto.JobLog)) (proto.JobResult, error)
}

// StopChangesWith stops changes through the helper's stop job.
func StopChangesWith(jobs JobRunner) StopChanges {
	return func(ctx context.Context, serverID uuid.UUID, ref proto.DBRef) error {
		res, err := jobs.RunJob(ctx, serverID, proto.Job{ID: uuid.NewString(), Kind: proto.JobDBQuery,
			Service: proto.DesiredService{ID: ref.ServiceID}, Timeout: 30 * time.Second,
			DBQuery: &proto.DBQueryJob{Database: ref, Mode: proto.DBQueryStop}}, nil)
		if err == nil && !res.OK {
			err = errors.New(res.Message)
		}
		return err
	}
}

// StopAfterEnd sends the stop for an ended window, from
// database.changes.end's output.
func StopAfterEnd(ctx context.Context, stop StopChanges, out any) error {
	o, _ := out.(map[string]any)
	sid, ok1 := o["serverId"].(uuid.UUID)
	ref, ok2 := o["ref"].(proto.DBRef)
	if stop == nil || !ok1 || !ok2 {
		return nil
	}
	return stop(ctx, sid, ref)
}

// EndRunOut ends every window that ran out (15 minutes passed, or the page
// went away), through database.changes.end as Stackstead, so each end is in
// Activity, and stops any change of it still running. It runs every 15
// seconds until ctx ends.
func EndRunOut(ctx context.Context, q db.Querier, reg *actions.Registry, stop StopChanges, logf func(string, ...any)) {
	t := time.NewTicker(15 * time.Second)
	defer t.Stop()
	for {
		if err := endRunOut(ctx, q, reg, stop, time.Now()); err != nil && ctx.Err() == nil && logf != nil {
			logf("database changes: could not end the ones that ran out: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func endRunOut(ctx context.Context, q db.Querier, reg *actions.Registry, stop StopChanges, now time.Time) error {
	rows, err := q.Query(ctx, `select workspace_id, service_id, until, seen_at from database_change_windows
		where ended_at is null and (until <= $1 or seen_at < $2)`, now, now.Add(-ChangesPageGone))
	if err != nil {
		return err
	}
	type due struct {
		ws, svc uuid.UUID
		w       Window
	}
	var all []due
	for rows.Next() {
		var d due
		if err := rows.Scan(&d.ws, &d.svc, &d.w.Until, &d.w.SeenAt); err != nil {
			rows.Close()
			return err
		}
		all = append(all, d)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	var errs []error
	for _, d := range all {
		call := actions.Call{Actor: actions.Actor{Kind: actions.ActorSystem, Label: "Stackstead", Role: tenancy.RoleOwner}, WorkspaceID: d.ws,
			Input: []byte(fmt.Sprintf(`{"databaseId":%q,"why":%q}`, d.svc, d.w.over(now)))}
		out, err := reg.Execute(ctx, "database.changes.end", call)
		if err == nil {
			err = StopAfterEnd(ctx, stop, out)
		}
		if err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// sizeWords says a size in MB under a gigabyte, else in GB with its tenth
// when it has one: "1.5 GB", "2 GB" (#2439).
func sizeWords(n int64) string {
	if n >= 1<<30 {
		return strings.TrimSuffix(fmt.Sprintf("%.1f", float64(n)/(1<<30)), ".0") + " GB"
	}
	return fmt.Sprintf("%d MB", (n+(1<<20)-1)/(1<<20))
}

// backupWords names the newest backup for a sentence.
func backupWords(at *time.Time) string {
	if at == nil {
		return "nothing: it has no backup yet"
	}
	return "its newest backup, from " + at.UTC().Format("2 Jan 15:04") + " UTC"
}

// maskMySQL is maskSQL by MariaDB's and MySQL's rules: '...' and "..." are
// both strings, a backslash escapes inside them, and `...` is a name (#96
// review: a password in "..." reached Activity under PostgreSQL's rules).
// Comments are blanked as maskSQL does; Database changes refuses them anyway.
func maskMySQL(s string) string {
	var b strings.Builder
	r := []rune(s)
	for i := 0; i < len(r); i++ {
		switch c := r[i]; {
		case c == '-' && i+1 < len(r) && r[i+1] == '-', c == '#':
			for i < len(r) && r[i] != '\n' {
				i++
			}
			b.WriteRune(' ')
		case c == '/' && i+1 < len(r) && r[i+1] == '*':
			for i += 2; i < len(r) && (r[i] != '*' || i+1 >= len(r) || r[i+1] != '/'); i++ {
			}
			i++
			b.WriteRune(' ')
		case c == '\'' || c == '"':
			for i++; i < len(r); i++ {
				if r[i] == '\\' {
					i++
					continue
				}
				if r[i] == c {
					if i+1 < len(r) && r[i+1] == c {
						i++
						continue
					}
					break
				}
			}
			b.WriteString("''")
		case c == '`':
			b.WriteRune(c)
			for i++; i < len(r); i++ {
				b.WriteRune(r[i])
				if r[i] == '`' {
					if i+1 < len(r) && r[i+1] == '`' {
						i++
						b.WriteRune('`')
						continue
					}
					break
				}
			}
		default:
			b.WriteRune(c)
		}
	}
	return b.String()
}

// maskFor is the mask for a database's engine.
func maskFor(engine string) func(string) string {
	if MySQLLike(engine) {
		return maskMySQL
	}
	return maskSQL
}

// ReadChangeFor is ReadChange by the quoting rules of the database's engine.
func ReadChangeFor(engine, sql string) (Change, error) {
	return readChange(sql, maskFor(engine))
}

// ActivitySQLFor is ActivitySQL by the quoting rules of the database's engine.
func ActivitySQLFor(engine, sql string) string {
	sql = strings.TrimSpace(sql)
	mask := maskFor(engine)
	if !secretWords.MatchString(mask(sql)) && !secretWords.MatchString(sql) {
		return sql
	}
	return strings.TrimSpace(strings.ReplaceAll(mask(sql), "''", "'…'"))
}
