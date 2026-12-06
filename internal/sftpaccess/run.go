package sftpaccess

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// Ends turns off every SFTP that has ended: its 7 days are up, its part
// moved to another server, or its volume is no longer the part's. Each is
// one Activity entry, and its server is sent its desired state again, which
// removes the container. It gives the servers it sent.
func Ends(ctx context.Context, pool *pgxpool.Pool, push func(ctx context.Context, server uuid.UUID), now time.Time) ([]uuid.UUID, error) {
	rows, err := pool.Query(ctx, `select a.id, a.workspace_id, a.service_id, a.server_id, a.volume, a.docker_volume, a.expires_at,
			s.name, e.server_id, s.environment_id, s.settings, s.live_settings
		from sftp_access a join services s on s.id = a.service_id join environments e on e.id = s.environment_id
		where a.turned_off_at is null`)
	if err != nil {
		return nil, err
	}
	type ended struct {
		id, ws, service, server uuid.UUID
		volume, part, why       string
	}
	var ends []ended
	for rows.Next() {
		var x ended
		var dockerVolume string
		var until time.Time
		var envServer, env uuid.UUID
		var next, live *services.Settings
		if err := rows.Scan(&x.id, &x.ws, &x.service, &x.server, &x.volume, &dockerVolume, &until, &x.part, &envServer, &env, &next, &live); err != nil {
			rows.Close()
			return nil, err
		}
		st := next
		if live != nil {
			st = live
		}
		switch {
		case !until.After(now):
			x.why = "ended by itself after 7 days"
		case envServer != x.server:
			x.why = "ended: the app moved to another server"
		case !hasVolume(env, st, x.volume, dockerVolume):
			x.why = "ended: the volume is no longer the app's"
		default:
			continue
		}
		ends = append(ends, x)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	servers := []uuid.UUID{}
	for _, x := range ends {
		tag, err := pool.Exec(ctx, `update sftp_access set turned_off_at = $2 where id = $1 and turned_off_at is null`, x.id, now)
		if err != nil {
			return servers, err
		}
		if tag.RowsAffected() == 0 {
			continue
		}
		ws := x.ws
		_ = activity.Insert(ctx, pool, activity.Entry{WorkspaceID: &ws, ActorKind: "system", ActorLabel: "Stackstead", Action: "sftp.ended",
			TargetKind: "service", TargetID: x.service.String(),
			Summary: fmt.Sprintf("SFTP for volume %s of %s %s", x.volume, x.part, x.why), Detail: map[string]any{"volume": x.volume}})
		if !slices.Contains(servers, x.server) {
			servers = append(servers, x.server)
		}
	}
	for _, s := range servers {
		if push != nil {
			push(ctx, s)
		}
	}
	return servers, nil
}

func hasVolume(env uuid.UUID, st *services.Settings, name, docker string) bool {
	if st == nil {
		return false
	}
	for _, v := range st.Volumes {
		if v.Name == name && deploys.PartVolume(env, v) == docker {
			return true
		}
	}
	return false
}

// Run turns off ended SFTP every minute and records refused sign-ins, until
// ctx ends.
func Run(ctx context.Context, pool *pgxpool.Pool, rec *Recorder, push func(ctx context.Context, server uuid.UUID), logf func(string, ...any)) {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		if _, err := Ends(ctx, pool, push, time.Now()); err != nil && ctx.Err() == nil {
			logf("sftp: turning off what has ended: %v", err)
		}
		if rec != nil {
			rec.Flush(ctx)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// Recorder records what SFTP containers say in Activity: each sign-in and
// each change at once; refused sign-ins at most once a minute for each
// volume, with their count (Flush), so a stranger's guessing can't flood it.
type Recorder struct {
	Pool *pgxpool.Pool
	Logf func(string, ...any)

	mu      sync.Mutex
	refused map[uuid.UUID]*refusals
}

type refusals struct {
	n       int
	from    map[string]bool
	server  uuid.UUID
	firstAt time.Time
}

// Handle takes one helper message; it uses only TypeSFTPEvent.
func (r *Recorder) Handle(ctx context.Context, server uuid.UUID, env proto.Envelope) {
	if env.Type != proto.TypeSFTPEvent {
		return
	}
	var e proto.SFTPEvent
	if json.Unmarshal(env.Body, &e) != nil {
		return
	}
	if err := r.Record(ctx, server, e); err != nil && r.Logf != nil {
		r.Logf("sftp: could not record what server %s said: %v", server, err)
	}
}

// accessOf is the access an event names, when it is on server: a helper
// never records Activity for another server's SFTP.
func (r *Recorder) accessOf(ctx context.Context, server uuid.UUID, id string) (ws, service uuid.UUID, volume, part, user string, ok bool, err error) {
	aid, perr := uuid.Parse(id)
	if perr != nil {
		return ws, service, "", "", "", false, nil
	}
	err = r.Pool.QueryRow(ctx, `select a.workspace_id, a.service_id, a.volume, s.name, a.username from sftp_access a join services s on s.id = a.service_id
		where a.id = $1 and a.server_id = $2`, aid, server).Scan(&ws, &service, &volume, &part, &user)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ws, service, "", "", "", false, nil
		}
		return ws, service, "", "", "", false, err
	}
	return ws, service, volume, part, user, true, nil
}

// Record writes one event (a refused sign-in is only counted; Flush
// writes it).
func (r *Recorder) Record(ctx context.Context, server uuid.UUID, e proto.SFTPEvent) error {
	ws, service, volume, part, user, ok, err := r.accessOf(ctx, server, e.AccessID)
	if err != nil || !ok {
		return err
	}
	aid := uuid.MustParse(e.AccessID)
	at := time.Unix(e.At, 0).UTC()
	where := fmt.Sprintf("volume %s of %s", volume, part)
	entry := activity.Entry{WorkspaceID: &ws, ActorKind: "system", ActorLabel: "SFTP (" + user + ")",
		TargetKind: "service", TargetID: service.String()}
	detail := map[string]any{"volume": volume, "at": at}
	switch e.Kind {
	case "refused":
		r.mu.Lock()
		if r.refused == nil {
			r.refused = map[uuid.UUID]*refusals{}
		}
		x := r.refused[aid]
		if x == nil {
			x = &refusals{from: map[string]bool{}, server: server, firstAt: at}
			r.refused[aid] = x
		}
		x.n++
		if e.Remote != "" && len(x.from) < 10 {
			x.from[e.Remote] = true
		}
		r.mu.Unlock()
		return nil
	case "signin":
		entry.Action = "sftp.signin"
		entry.Summary = "Signed in to SFTP for " + where
		if e.Remote != "" {
			entry.Summary += " from " + e.Remote
			detail["from"] = e.Remote
		}
	case "change":
		entry.Action = "sftp.change"
		p := e.Path
		detail["path"], detail["op"] = p, e.Op
		switch e.Op {
		case "write":
			entry.Summary = "Uploaded or changed " + p + " in " + where + " over SFTP"
		case "mkdir":
			entry.Summary = "Made folder " + p + " in " + where + " over SFTP"
		case "rename":
			entry.Summary = "Renamed " + p + " to " + e.To + " in " + where + " over SFTP"
			detail["to"] = e.To
		case "delete":
			entry.Summary = "Deleted " + p + " in " + where + " over SFTP"
		case "rmdir":
			entry.Summary = "Removed folder " + p + " in " + where + " over SFTP"
		case "setstat":
			entry.Summary = "Changed the rights or times of " + p + " in " + where + " over SFTP"
		default:
			return nil
		}
	default:
		return nil
	}
	entry.Detail = detail
	return activity.Insert(ctx, r.Pool, entry)
}

// Flush writes the refused sign-ins counted since the last Flush, one entry
// for each volume.
func (r *Recorder) Flush(ctx context.Context) {
	r.mu.Lock()
	taken := r.refused
	r.refused = nil
	r.mu.Unlock()
	ids := make([]uuid.UUID, 0, len(taken))
	for id := range taken {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i].String() < ids[j].String() })
	for _, id := range ids {
		x := taken[id]
		ws, service, volume, part, user, ok, err := r.accessOf(ctx, x.server, id.String())
		if err != nil || !ok {
			continue
		}
		from := make([]string, 0, len(x.from))
		for f := range x.from {
			from = append(from, f)
		}
		sort.Strings(from)
		summary := fmt.Sprintf("Refused %d sign-in to SFTP for volume %s of %s", x.n, volume, part)
		if x.n != 1 {
			summary = fmt.Sprintf("Refused %d sign-ins to SFTP for volume %s of %s", x.n, volume, part)
		}
		if len(from) > 0 {
			summary += " from " + strings.Join(from, ", ")
		}
		entry := activity.Entry{WorkspaceID: &ws, ActorKind: "system", ActorLabel: "SFTP (" + user + ")", Action: "sftp.refused",
			TargetKind: "service", TargetID: service.String(), Summary: summary,
			Detail: map[string]any{"volume": volume, "count": x.n, "from": from, "since": x.firstAt}}
		if err := activity.Insert(ctx, r.Pool, entry); err != nil && r.Logf != nil {
			r.Logf("sftp: could not record refused sign-ins: %v", err)
		}
	}
}
