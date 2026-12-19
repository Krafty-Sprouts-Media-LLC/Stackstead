package alerts

// One cause, one alert (#1951). A night when a server's backups were all
// skipped, or a storage that refuses every part, raised an alert and an email
// per part. Parts of one server whose latest backups failed or were skipped
// for the same reason are now one alert about the server and that reason: one
// card, one email, a reminder once a day, and it ends when the parts back up.
// A part that fails for its own reason keeps its own alert, and the per-part
// records (coverage, the run list) are not touched. Who is in a group is not
// stored: it is worked out from the parts' latest runs each time.

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
)

// groupWindow is how far back a part's failed or skipped run still counts: a
// part that has not backed up since is still not backed up.
const groupWindow = 7 * 24 * time.Hour

// GroupMember is a part in a grouped backup alert.
type GroupMember struct {
	Service uuid.UUID
	App     uuid.UUID
	AppName string
	Name    string
}

// groupSubject is what a group is about: its server and its reason.
func groupSubject(server uuid.UUID, reason string) uuid.UUID {
	return uuid.NewSHA1(server, []byte(reason))
}

// GroupMembers are the parts of server whose newest backup run failed or was
// skipped with reason, with those in extra whatever their runs say.
func GroupMembers(ctx context.Context, q db.Querier, ws, server uuid.UUID, reason string, now time.Time, extra []uuid.UUID) []GroupMember {
	rows, err := q.Query(ctx, `select s.id, p.id, p.name, s.name
		from services s join environments e on e.id = s.environment_id join projects p on p.id = e.project_id
		where s.workspace_id = $1 and e.server_id = $2
			and not exists (select 1 from alert_mutes m where m.workspace_id = s.workspace_id and m.kind = 'backup-failing' and m.subject_id = s.id)
			and (s.id = any($5) or exists (
			select 1 from (select distinct on (r.storage_id, r.part) r.status, r.reason from backup_runs r
				where r.service_id = s.id and r.status in ('succeeded', 'failed', 'skipped') and coalesce(r.finished_at, r.queued_at) > $4
				order by r.storage_id, r.part, coalesce(r.finished_at, r.queued_at) desc) l
			where l.status in ('failed', 'skipped') and l.reason = $3))
		order by p.name, s.name`, ws, server, reason, now.Add(-groupWindow), extra)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []GroupMember
	for rows.Next() {
		var m GroupMember
		if rows.Scan(&m.Service, &m.App, &m.AppName, &m.Name) == nil {
			out = append(out, m)
		}
	}
	return out
}

// GroupMembersOf are the parts an open grouped alert is about.
func GroupMembersOf(ctx context.Context, q db.Querier, id uuid.UUID, now time.Time) []GroupMember {
	var ws, server uuid.UUID
	var reason string
	if err := q.QueryRow(ctx, `select workspace_id, server_id, detail from alerts
		where id = $1 and kind = $2 and state = 'open' and server_id is not null and workspace_id is not null`, id, KindBackupGroup).Scan(&ws, &server, &reason); err != nil {
		return nil
	}
	return GroupMembers(ctx, q, ws, server, reason, now, nil)
}

func count(n int, one string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %ss", n, one)
}

// naming lists the apps and their parts, the first few in full.
func naming(ms []GroupMember) (apps, parts int, list string) {
	var order []string
	byApp := map[string][]string{}
	for _, m := range ms {
		if _, ok := byApp[m.AppName]; !ok {
			order = append(order, m.AppName)
		}
		byApp[m.AppName] = append(byApp[m.AppName], m.Name)
	}
	const shown = 8
	var out []string
	for i, a := range order {
		if i == shown {
			out = append(out, fmt.Sprintf("and %d more", len(order)-shown))
			break
		}
		out = append(out, a+" ("+strings.Join(byApp[a], ", ")+")")
	}
	return len(order), len(ms), strings.Join(out, ", ")
}

// GroupWords are the title, what and what to do of a group of parts, from
// the parts given. With none (a person who may see none of its apps) it names
// no app: only the server and how many parts there are in all.
func GroupWords(server, reason string, ms []GroupMember, total int) (title, what, todo string) {
	skipped := strings.HasPrefix(reason, "Skipped:")
	cause := strings.TrimSpace(strings.TrimPrefix(reason, "Skipped:"))
	if cause != "" {
		cause = strings.ToUpper(cause[:1]) + cause[1:]
	}
	size, list := " for "+count(total, "part"), ""
	if total == 0 && len(ms) == 0 {
		size = "" // nothing to count or name: an ended group read by someone who sees none of it
	}
	if len(ms) > 0 {
		apps, parts, l := naming(ms)
		size, list = " for "+count(apps, "app")+" ("+count(parts, "part")+")", l
	}
	if skipped {
		if len(ms) == 0 {
			return "Backups skipped on " + server + size, server + " skipped backups" + size + ". " + cause,
				"Check that " + server + " is online and not overloaded; its next scheduled backups run on their own."
		}
		return "Backups skipped on " + server + ":" + size[len(" for"):], server + " skipped backups" + size + ": " + list + ". " + cause,
			"Check that " + server + " is online and not overloaded; its next scheduled backups run on their own, or choose Back up now on Backups."
	}
	todo = "Open Backups to read the reason, put it right, then choose Back up now. They back up again on their own once it is."
	if len(ms) == 0 {
		return "Backups failing on " + server + size, "Backups on " + server + " failed" + size + ", all for the same reason. " + reason, todo
	}
	return "Backups failing on " + server + ":" + size[len(" for"):], "Backups on " + server + " failed" + size + ", all for the same reason: " + list + ". " + reason, todo
}

func groupAlert(ws, server uuid.UUID, serverName, reason string, ms []GroupMember) Alert {
	title, what, todo := GroupWords(serverName, reason, ms, len(ms))
	return Alert{WorkspaceID: &ws, Kind: KindBackupGroup, SubjectKind: "server", SubjectID: groupSubject(server, reason), Name: serverName, Severity: Action,
		Title: title, What: what, Todo: todo, ServerID: &server,
		Matters: "Until their backups run again, the newest restore points of these apps grow older, and more would be lost if you had to restore.",
		Detail:  reason,
		Link:    "/w/" + ws.String() + "/backups",
		Cause:   &Cause{Strength: Known, Text: reason, Short: reason},
	}
}

// noKeySkip is what a skip for a missing backup key says; the waiting-for-the-key
// alert of the server tells the same story.
const noKeySkip = "Skipped: this server has not been given the backup key"

// explained points a group of no-key skips at its server's key alert, so the
// two are one story and the group says nothing while that one stands.
func (b *Backups) explained(ctx context.Context, ws, server uuid.UUID, a *Alert) {
	if !strings.HasPrefix(a.Detail, noKeySkip) {
		return
	}
	if id, ok := OpenID(ctx, b.E.Pool, &ws, KindBackupKeyWaiting, server); ok {
		a.Cause.CausedBy = &id
	}
}

// partServer is the server a part is on, and the part as a member.
func (b *Backups) partServer(ctx context.Context, ws, svc uuid.UUID) (server uuid.UUID, name string, m GroupMember, ok bool) {
	m.Service = svc
	err := b.E.Pool.QueryRow(ctx, `select e.server_id, sv.name, p.id, p.name, s.name
		from services s join environments e on e.id = s.environment_id join projects p on p.id = e.project_id
		join servers sv on sv.id = e.server_id where s.id = $1 and s.workspace_id = $2`, svc, ws).Scan(&server, &name, &m.App, &m.AppName, &m.Name)
	return server, name, m, err == nil
}

// group says a part's failing backup as part of its server's alert for the
// reason, when it belongs there: always when force is set (the cause is the
// server's own), else once a second part of the server fails the same way or
// a group for it is open. It reports whether it did; false means the part
// keeps its own alert. quiet opens a new group without an email, for parts
// whose own alerts were already said. alsoIn are parts that count whatever
// their runs say.
func (b *Backups) group(ctx context.Context, ws, svc uuid.UUID, reason string, force, quiet bool, alsoIn []uuid.UUID) bool {
	server, sname, self, ok := b.partServer(ctx, ws, svc)
	if !ok || reason == "" {
		return false
	}
	subject := groupSubject(server, reason)
	if Muted(ctx, b.E.Pool, &ws, KindBackupFailing, svc) {
		return true // its backups are muted: no alert of any kind
	}
	_, open := OpenID(ctx, b.E.Pool, &ws, KindBackupGroup, subject)
	ms := GroupMembers(ctx, b.E.Pool, ws, server, reason, b.E.now(), append([]uuid.UUID{svc}, alsoIn...))
	if len(ms) == 0 {
		ms = []GroupMember{self}
	}
	if !force && !open && len(ms) < 2 {
		return false
	}
	if Muted(ctx, b.E.Pool, &ws, KindBackupGroup, subject) {
		return true
	}
	a := groupAlert(ws, server, sname, reason, ms)
	a.Quiet = quiet
	b.explained(ctx, ws, server, &a)
	if err := b.E.Raise(ctx, a); err != nil {
		b.E.logf("alerts: could not raise %q: %v", a.Title, err)
		return true
	}
	for _, m := range ms {
		b.fold(ctx, ws, m.Service, a.Title, reason)
	}
	return true
}

// fold ends the part's own alerts, now said by a group: its failing alert if
// it is for the group's reason (one for its own reason stays), and its late one.
func (b *Backups) fold(ctx context.Context, ws, svc uuid.UUID, into, reason string) {
	var same bool
	_ = b.E.Pool.QueryRow(ctx, `select exists (select 1 from alerts where workspace_id = $1 and kind = $2 and subject_id = $3 and state = 'open' and detail = $4)`,
		ws, KindBackupFailing, svc, reason).Scan(&same)
	if same {
		if err := b.E.ClearInto(ctx, &ws, KindBackupFailing, svc, into); err != nil {
			b.E.logf("alerts: could not fold a failing backup into %q: %v", into, err)
		}
	}
	if err := b.E.ClearInto(ctx, &ws, KindBackupLate, svc, into); err != nil {
		b.E.logf("alerts: could not fold a late backup into %q: %v", into, err)
	}
}

// FailingOnServer reports a backup that failed or was skipped for a reason of
// its server's (busy or offline, no key yet): one alert for the server and
// the reason, however many parts it holds.
func (b *Backups) FailingOnServer(ctx context.Context, ws, svc uuid.UUID, name, reason string) {
	if !b.group(ctx, ws, svc, reason, true, false, nil) {
		b.Failing(ctx, ws, svc, name, reason)
	}
}

// covered reports whether an open alert already says a part's backups fail:
// its own, or its server's group that has it.
func (b *Backups) covered(ctx context.Context, ws, svc uuid.UUID) bool {
	if _, ok := OpenID(ctx, b.E.Pool, &ws, KindBackupFailing, svc); ok {
		return true
	}
	server, _, _, ok := b.partServer(ctx, ws, svc)
	if !ok {
		return false
	}
	rows, err := b.E.Pool.Query(ctx, `select detail from alerts where workspace_id = $1 and kind = $2 and state = 'open' and server_id = $3`, ws, KindBackupGroup, server)
	if err != nil {
		return false
	}
	var reasons []string
	for rows.Next() {
		var r string
		if rows.Scan(&r) == nil {
			reasons = append(reasons, r)
		}
	}
	rows.Close()
	for _, r := range reasons {
		for _, m := range GroupMembers(ctx, b.E.Pool, ws, server, r, b.E.now(), nil) {
			if m.Service == svc {
				return true
			}
		}
	}
	return false
}

// refresh brings one open group up to date with its parts: it names those
// still failing, and ends, with its "working again" message, when none is. The
// check and the ending are one transaction, so a failure arriving meanwhile
// is never ended with it.
func (b *Backups) refresh(ctx context.Context, ws, server, subject uuid.UUID, name, reason string) error {
	ms := GroupMembers(ctx, b.E.Pool, ws, server, reason, b.E.now(), nil)
	if len(ms) == 0 {
		empty := func(ctx context.Context, q db.Querier) bool {
			return len(GroupMembers(ctx, q, ws, server, reason, b.E.now(), nil)) == 0
		}
		// "Working again" only when a part really backed up since it opened.
		// Its parts muted, removed or not run for a week end it quietly (#1958).
		var backedUp bool
		_ = b.E.Pool.QueryRow(ctx, `select exists (select 1 from backup_runs r join alerts a on a.workspace_id = r.workspace_id
			where a.workspace_id = $1 and a.kind = $2 and a.subject_id = $3 and a.state = 'open'
			and r.server_id = $4 and r.status = 'succeeded' and r.finished_at > a.opened_at)`, ws, KindBackupGroup, subject, server).Scan(&backedUp)
		if !backedUp {
			return b.E.ClearQuietWhen(ctx, &ws, KindBackupGroup, subject, "Ended with no part left in it: its parts were turned off, removed, or have not run for a week.", empty)
		}
		return b.E.ClearWhen(ctx, &ws, KindBackupGroup, subject, empty)
	}
	if Muted(ctx, b.E.Pool, &ws, KindBackupGroup, subject) {
		return nil
	}
	a := groupAlert(ws, server, name, reason, ms)
	b.explained(ctx, ws, server, &a)
	return b.E.Raise(ctx, a)
}

type openGroup struct {
	ws, server, subject uuid.UUID
	name, reason        string
}

// openGroups are the open group alerts, of one server or (nil) of all.
func (b *Backups) openGroups(ctx context.Context, server *uuid.UUID) []openGroup {
	rows, err := b.E.Pool.Query(ctx, `select workspace_id, server_id, subject_id, name, detail from alerts
		where kind = $1 and state = 'open' and server_id is not null and workspace_id is not null and ($2::uuid is null or server_id = $2)`, KindBackupGroup, server)
	if err != nil {
		b.E.logf("alerts: could not read the open backup groups: %v", err)
		return nil
	}
	defer rows.Close()
	var out []openGroup
	for rows.Next() {
		var g openGroup
		if rows.Scan(&g.ws, &g.server, &g.subject, &g.name, &g.reason) == nil {
			out = append(out, g)
		}
	}
	return out
}

// regroup brings the groups of a part's server up to date after it backed up.
func (b *Backups) regroup(ctx context.Context, ws, svc uuid.UUID) {
	server, _, _, ok := b.partServer(ctx, ws, svc)
	if !ok {
		return
	}
	for _, g := range b.openGroups(ctx, &server) {
		if err := b.refresh(ctx, g.ws, g.server, g.subject, g.name, g.reason); err != nil {
			b.E.logf("alerts: could not update the backup group of %s: %v", g.name, err)
		}
	}
}

// checkGroups looks at every open group once a look: a part deleted, moved or
// detached, or a server removed, no longer holds one open.
func (b *Backups) checkGroups(ctx context.Context) {
	for _, g := range b.openGroups(ctx, nil) {
		if err := b.refresh(ctx, g.ws, g.server, g.subject, g.name, g.reason); err != nil {
			b.E.logf("alerts: could not update the backup group of %s: %v", g.name, err)
		}
	}
}

// foldOpen gathers the per-part failing alerts that share a server and a
// reason into one group each, without a word: they were already said, so an
// update sends no burst of emails.
func (b *Backups) foldOpen(ctx context.Context) {
	rows, err := b.E.Pool.Query(ctx, `select a.workspace_id, a.detail, array_agg(a.subject_id)
		from alerts a join services s on s.id = a.subject_id join environments e on e.id = s.environment_id
		where a.kind = $1 and a.state = 'open' and a.subject_kind = 'service' and a.workspace_id is not null and a.detail <> ''
		group by a.workspace_id, e.server_id, a.detail
		having count(*) >= 2 or exists (select 1 from alerts g where g.kind = $2 and g.state = 'open' and g.workspace_id = a.workspace_id
			and g.server_id = e.server_id and g.detail = a.detail)`, KindBackupFailing, KindBackupGroup)
	if err != nil {
		b.E.logf("alerts: could not look for backup alerts to fold: %v", err)
		return
	}
	type found struct {
		ws     uuid.UUID
		reason string
		ids    []uuid.UUID
	}
	var list []found
	for rows.Next() {
		var f found
		if rows.Scan(&f.ws, &f.reason, &f.ids) == nil {
			list = append(list, f)
		}
	}
	rows.Close()
	for _, f := range list {
		b.group(ctx, f.ws, f.ids[0], f.reason, true, true, f.ids)
	}
}
