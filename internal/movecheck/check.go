// Package movecheck is the check before a move of an app's environment to
// another server starts (#546, docs/superpowers/specs/2026-12-03-move-an-
// app-design.md, "Before it starts"): whether it fits on the new server,
// how long the quiet time would be, and every reason the move is refused,
// warned about or must take something away for the quiet time. It reads
// Stackstead's own database and asks the old server's helper to look
// inside the running databases (proto.JobMoveCheck); it changes nothing.
package movecheck

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/moves"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/room"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// Limits from the design.
const (
	// QuietLimit is the longest quiet time a move allows.
	QuietLimit = 30 * time.Minute
	// QuietLong is where the confirm warns that the quiet time is long.
	QuietLong = 5 * time.Minute
	// deployDefault is the deploy's usual time when the app has none yet.
	deployDefault = time.Minute
	// checkTimeout is how long the helper's look inside may take.
	checkTimeout = 2 * time.Minute
	// resolveTimeout is how long a storage's name may take to look up.
	resolveTimeout = 3 * time.Second
	// listMost is how many names a sentence lists before "and N more".
	listMost = 5
)

// Jobs sends a job to a server's helper and waits for its result.
type Jobs interface {
	RunJob(ctx context.Context, server uuid.UUID, j proto.Job, logs func(proto.JobLog)) (proto.JobResult, error)
}

// Checker checks moves.
type Checker struct {
	Pool db.Querier
	Jobs Jobs
	// Hello is a connected server's hello, and whether it is connected.
	Hello func(uuid.UUID) (proto.Hello, bool)
	// Resolve looks up a storage's host name; nil uses the system's
	// resolver.
	Resolve func(ctx context.Context, host string) ([]net.IP, error)
}

// Report is what the check found. The move may start only when Refusals
// is empty.
type Report struct {
	From     uuid.UUID `json:"from"`
	FromName string    `json:"fromName"`
	To       uuid.UUID `json:"to"`
	ToName   string    `json:"toName"`
	// Memory and disk B needs, and what it has free. Disk free is unknown
	// (0, DiskKnown false) until B has reported its disk.
	// Memory is what the parts book, not their ceilings (#1619): B's free
	// memory is its total less what its own parts book and MarginMemory,
	// which it keeps free for the system, the helper and builds.
	NeedMemory   int64 `json:"needMemory"`
	FreeMemory   int64 `json:"freeMemory"`
	MarginMemory int64 `json:"marginMemory"`
	NeedDisk     int64 `json:"needDisk"`
	FreeDisk     int64 `json:"freeDisk"`
	DiskKnown    bool  `json:"diskKnown"`
	Fits         bool  `json:"fits"`
	// Quiet is the quiet time estimate, in seconds; Long when it is past
	// QuietLong.
	Quiet int  `json:"quietSeconds"`
	Long  bool `json:"long"`
	// Storage is the backup storage the data travels through: the first
	// checked one not on A. A move starts with it, checked again
	// (StorageOK).
	Storage uuid.UUID `json:"storageId"`
	// Refusals say why the move cannot start, each a sentence.
	Refusals []string `json:"refusals"`
	// Owned are the parts whose own users own something, for "Give them
	// to the data role" beside the refusal that names them.
	Owned []Owned `json:"owned"`
	// Definers are the functions that can't be called during the quiet
	// time, as the confirm says them; Warnings the rest it warns about.
	Definers []string `json:"definers"`
	Warnings []string `json:"warnings"`
}

// Owned is one app whose own user owns something in a database.
type Owned struct {
	DatabaseID uuid.UUID `json:"databaseId"`
	AppID      uuid.UUID `json:"appId"`
	App        string    `json:"app"`
	Words      string    `json:"words"`
}

// part is one service of the environment.
type part struct {
	id      uuid.UUID
	name    string
	kind    string
	volumes int
	paused  bool
	// inUse is the most the part's copies really used this week (its
	// limits before it has run); ceiling its memory limit, 0 for none (#2050).
	inUse, ceiling int64
	db             *databases.Settings
}

func (p part) hasData() bool { return p.db != nil || p.volumes > 0 }

// Check checks a move of environment env to server to.
func (c *Checker) Check(ctx context.Context, ws, env, to uuid.UUID) (Report, error) {
	r := Report{To: to, Refusals: []string{}, Owned: []Owned{}, Definers: []string{}, Warnings: []string{}}
	var app string
	var from *uuid.UUID
	err := c.Pool.QueryRow(ctx, `select p.name, e.server_id, coalesce(sv.name, '') from environments e join projects p on p.id = e.project_id
		left join servers sv on sv.id = e.server_id where e.workspace_id = $1 and e.id = $2`, ws, env).Scan(&app, &from, &r.FromName)
	if errors.Is(err, pgx.ErrNoRows) {
		return r, ErrNotFound
	}
	if err != nil {
		return r, err
	}
	if from == nil {
		r.Refusals = append(r.Refusals, app+" runs on no server yet, so there is nothing to move.")
		return r, nil
	}
	r.From = *from
	var removed bool
	var toIP string
	err = c.Pool.QueryRow(ctx, `select name, removed_at is not null, coalesce(public_ip, '') from servers where workspace_id = $1 and id = $2`, ws, to).Scan(&r.ToName, &removed, &toIP)
	if errors.Is(err, pgx.ErrNoRows) || removed {
		return r, ErrNotFound
	}
	if err != nil {
		return r, err
	}
	if to == *from {
		r.Refusals = append(r.Refusals, app+" runs on "+r.ToName+" already.")
		return r, nil
	}
	parts, err := c.parts(ctx, ws, env)
	if err != nil {
		return r, err
	}
	refuse := func(s string) { r.Refusals = append(r.Refusals, s) }

	// The servers.
	if h, ok := c.Hello(to); !ok {
		refuse(r.ToName + " is not connected. Check it in Servers first.")
	} else if !h.ChecksMoves() || !h.RestoresOver() {
		// B's helper restores the last copy over the first (#546).
		refuse("Update " + r.ToName + "'s helper first: it is older than moving apps.")
	}
	fromHello, fromOK := c.Hello(*from)
	switch {
	case !fromOK:
		refuse(r.FromName + " is not connected, so its data can't be copied now.")
	case !fromHello.ChecksMoves() || !fromHello.HoldsMoveLeases() || !fromHello.ForwardsMoves():
		// A's helper holds the quiet time as a lease, and forwards the
		// addresses after the switch (#546).
		refuse("Update " + r.FromName + "'s helper first: it is older than moving apps.")
	}

	// A forwards visitors to B's public address after the switch
	// (domains.MoveForwards). Without one there is nowhere to send them: a
	// warning, not a refusal, as B may be reached another way (#1434 item 2).
	if net.ParseIP(toIP) == nil {
		r.Warnings = append(r.Warnings, r.ToName+" has no public address, so "+r.FromName+" cannot forward visitors to it after the switch. "+
			"Visitors whose DNS still points at "+r.FromName+" reach no app until it points at "+r.ToName+".")
	}

	// Room on B.
	if err := c.room(ctx, ws, env, to, parts, &r, refuse); err != nil {
		return r, err
	}

	// The storage the data travels through.
	if r.Storage, err = c.storage(ctx, ws, *from, r.FromName, refuse); err != nil {
		return r, err
	}

	// Nothing else under way.
	busy, err := c.busy(ctx, ws, env)
	if err != nil {
		return r, err
	}
	r.Refusals = append(r.Refusals, busy...)

	// Parts stopped by hand, and parts that sign in as a main user.
	for _, p := range parts {
		if p.paused {
			refuse(p.name + " is stopped. Start it again first, so its data can be checked while it runs.")
		}
		// A move copies PostgreSQL, Redis and Valkey by their own steps; a
		// MariaDB or MySQL part has none yet, and would arrive empty (#96).
		if p.db != nil && databases.MySQLLike(p.db.Engine) {
			refuse(p.name + " is a MariaDB or MySQL database, which a move does not copy yet, so this app cannot be moved for now.")
		}
		// The same for ClickHouse (#2086): its data would stay behind.
		if p.db != nil && p.db.Engine == databases.ClickHouse {
			refuse(p.name + " is a ClickHouse database, which a move does not copy yet, so this app cannot be moved for now.")
		}
	}
	users, err := c.mainUsers(ctx, ws, env, &r)
	if err != nil {
		return r, err
	}

	// The quiet time.
	if err := c.estimate(ctx, ws, env, parts, &r, refuse); err != nil {
		return r, err
	}

	// Inside the databases, on A.
	if fromOK && fromHello.ChecksMoves() {
		if err := c.inside(ctx, *from, parts, users, &r, refuse); err != nil {
			return r, err
		}
	}
	return r, nil
}

// ErrNotFound is an environment or server the workspace does not have.
var ErrNotFound = errors.New("not found")

func (c *Checker) parts(ctx context.Context, ws, env uuid.UUID) ([]part, error) {
	rows, err := c.Pool.Query(ctx, `select s.id, s.name, s.kind, coalesce(jsonb_array_length(s.settings->'volumes'), 0),
			coalesce((coalesce(s.live_settings, s.settings)->>'paused')::boolean, false), -- deployed, as booking reads it (#1756)
			`+room.InUse("s", "e")+`, `+room.Ceiling("s", "e")+`,
			s.settings->'database'
		from services s join environments e on e.id = s.environment_id
		where s.workspace_id = $1 and s.environment_id = $2 and s.restore_of is null order by s.name, s.id`, ws, env)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (part, error) {
		var p part
		var raw []byte
		if err := row.Scan(&p.id, &p.name, &p.kind, &p.volumes, &p.paused, &p.inUse, &p.ceiling, &raw); err != nil {
			return p, err
		}
		if p.kind == "database" && len(raw) > 0 {
			var d databases.Settings
			if err := json.Unmarshal(raw, &d); err != nil {
				return p, err
			}
			p.db = &d
		}
		return p, nil
	})
}

// room fills in what B needs and has, and refuses what cannot fit: a part's
// limit past what B can give, or disk for the data as its last backups read
// it, plus 20%. Memory short of what the app really used this week is said,
// not refused (#2050): B's room is measured, and limits are ceilings.
func (c *Checker) room(ctx context.Context, ws, env, to uuid.UUID, parts []part, r *Report, refuse func(string)) error {
	var largest part
	for _, p := range parts {
		r.NeedMemory += p.inUse
		if p.ceiling > largest.ceiling {
			largest = p
		}
	}
	// What a backup read is the data's own size; what it added is compressed
	// and only what changed since the one before, so it is used only for a
	// backup from a helper that did not say (#1395 item 3). A database's
	// backup is a dump, smaller than the database once restored: said, not
	// counted as more (review of #1608).
	var stored int64
	var guessed, dumps bool
	if err := c.Pool.QueryRow(ctx, `select coalesce(sum(coalesce(b.source_bytes, b.bytes)), 0), coalesce(bool_or(b.source_bytes is null), false),
			coalesce(bool_or(b.part = 'database'), false) from (
			select distinct on (r.service_id, r.part) r.part, r.bytes, r.source_bytes from backup_runs r join services s on s.id = r.service_id
			where s.workspace_id = $1 and s.environment_id = $2 and s.restore_of is null and r.status = 'succeeded'
				and r.part in ('database', 'volumes')
			order by r.service_id, r.part, r.finished_at desc nulls last) b`, ws, env).Scan(&stored, &guessed, &dumps); err != nil {
		return err
	}
	r.NeedDisk = stored + stored/5
	var total, used int64
	var diskTotal, diskUsed *int64
	if err := c.Pool.QueryRow(ctx, `select coalesce(v.mem_total_bytes, 0),
			`+room.Used("v.id")+`,
			v.disk_total_bytes,
			(select m.disk_used_bytes from server_metrics m where m.server_id = v.id and m.disk_used_bytes is not null order by m.at desc limit 1)
		from servers v where v.workspace_id = $1 and v.id = $2`, ws, to).Scan(&total, &used, &diskTotal, &diskUsed); err != nil {
		return err
	}
	mem := room.New(total, used)
	r.MarginMemory, r.FreeMemory = mem.MarginBytes, mem.RoomBytes
	if diskTotal != nil && diskUsed != nil {
		r.DiskKnown, r.FreeDisk = true, max(*diskTotal-*diskUsed, 0)
	}
	tooBig := total > 0 && largest.ceiling > 0 && largest.ceiling > total-r.MarginMemory
	r.Fits = total > 0 && !tooBig && (!r.DiskKnown || r.NeedDisk <= r.FreeDisk)
	if total > 0 && !tooBig && r.NeedMemory > r.FreeMemory {
		r.Warnings = append(r.Warnings, "Tight: "+r.ToName+" has "+Size(r.FreeMemory)+" of room for new apps, and the app used up to "+Size(r.NeedMemory)+
			" this week. It can move; it may run short when every app on "+r.ToName+" is busy.")
	}
	switch {
	case total == 0:
		refuse(r.ToName + " has not said yet how much memory it has. Check it in Servers first.")
	case tooBig:
		refuse(largest.name + " may use up to " + Size(largest.ceiling) + ", more than " + r.ToName + " can give.")
	}
	if total > 0 && !r.Fits && !tooBig {
		refuse(r.ToName + " needs " + lacks(*r) + ".")
	}
	// Not checked, or counted low, is said, not passed over (#1395 item 3).
	more := ""
	if guessed {
		more += " Part of it is counted from what backups added to the storage, which is compressed and leaves out what did not change, so the data may need much more." +
			" Update the helper on " + r.FromName + ", back the app up, then check again."
	}
	if dumps {
		more += " Databases are counted by the size of their backups, and take more room once restored: leave room to spare."
	}
	switch {
	case !r.DiskKnown && (r.NeedDisk > 0 || guessed):
		r.Warnings = append(r.Warnings, "Stackstead does not know yet how much disk "+r.ToName+" has free (its helper has not reported it), so the room for about "+
			Size(r.NeedDisk)+" of data was not checked."+more+" Check "+r.ToName+"'s free disk first.")
	case r.DiskKnown && more != "":
		r.Warnings = append(r.Warnings, "The data is counted as about "+Size(r.NeedDisk)+", and "+r.ToName+" has "+Size(r.FreeDisk)+" free."+more)
	}
	return nil
}

// lacks says what B lacks: "20 GB of disk and has 12 GB free".
func lacks(r Report) string {
	var out []string
	if r.DiskKnown && r.NeedDisk > r.FreeDisk {
		out = append(out, Size(r.NeedDisk)+" of disk and has "+Size(r.FreeDisk)+" free")
	}
	return strings.Join(out, ", and ")
}

// Size is a size as people say it: "512 MB", "1.5 GB".
func Size(b int64) string {
	switch {
	case b >= 1<<30:
		g := float64(b) / (1 << 30)
		if g == float64(int64(g)) {
			return fmt.Sprintf("%d GB", int64(g))
		}
		return fmt.Sprintf("%.1f GB", g)
	default:
		return fmt.Sprintf("%d MB", b>>20)
	}
}

// storage refuses a move with no storage for the data to travel through,
// or with every storage on A: A would hold both copies of the data. It
// gives the storage the move uses: the first checked one not on A.
func (c *Checker) storage(ctx context.Context, ws, from uuid.UUID, fromName string, refuse func(string)) (uuid.UUID, error) {
	rows, err := c.Pool.Query(ctx, `select id, endpoint from backup_storages where workspace_id = $1
		and checked_at is not null and check_error = '' order by created_at, id`, ws)
	if err != nil {
		return uuid.Nil, err
	}
	type st struct {
		id       uuid.UUID
		endpoint string
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (st, error) {
		var x st
		return x, r.Scan(&x.id, &x.endpoint)
	})
	if err != nil {
		return uuid.Nil, err
	}
	if len(list) == 0 {
		refuse("Connect backup storage first: the data travels through it.")
		return uuid.Nil, nil
	}
	var ip string
	if err := c.Pool.QueryRow(ctx, `select coalesce(public_ip, '') from servers where id = $1`, from).Scan(&ip); err != nil {
		return uuid.Nil, err
	}
	onA := false // some storage is A's own, not only reached from A
	for _, x := range list {
		where, err := c.onServer(ctx, ws, from, ip, x.endpoint)
		if err != nil {
			return uuid.Nil, err
		}
		if where == notOnServer {
			return x.id, nil // one storage not on A is enough: the move uses it
		}
		onA = onA || where == onTheServer
	}
	refuse(storageWords(onA, fromName) + ". Use storage that is not on this server.")
	return uuid.Nil, nil
}

// StorageOK checks again, as a move starts, the storage the check gave
// (Report.Storage): it is the workspace's, its last check passed, and it
// is not on the server the app leaves. It says why not, as a sentence.
func (c *Checker) StorageOK(ctx context.Context, ws, from, storage uuid.UUID) error {
	var endpoint, ip, fromName string
	var checked bool
	var checkErr string
	err := c.Pool.QueryRow(ctx, `select endpoint, checked_at is not null, check_error from backup_storages where workspace_id = $1 and id = $2`,
		ws, storage).Scan(&endpoint, &checked, &checkErr)
	if errors.Is(err, pgx.ErrNoRows) {
		return errors.New("the backup storage it was to use is gone. Check the move again")
	}
	if err != nil {
		return err
	}
	if !checked || checkErr != "" {
		return errors.New("the backup storage it was to use failed its last check. Check the storage, then the move again")
	}
	if err := c.Pool.QueryRow(ctx, `select coalesce(public_ip, ''), name from servers where id = $1`, from).Scan(&ip, &fromName); err != nil {
		return err
	}
	where, err := c.onServer(ctx, ws, from, ip, endpoint)
	if err != nil {
		return err
	}
	if where != notOnServer {
		return errors.New("the backup storage it was to use " + strings.TrimPrefix(storageWords(where == onTheServer, fromName), "The backup storage ") +
			". Use storage that is not on this server")
	}
	return nil
}

// storageWords says where a refused storage is. A storage on the server
// itself "is on" it; one that only the server can reach (a container's
// name, localhost, a loopback address) is "only reachable on" it, as its
// own machine may be elsewhere (#1395, review of #1552).
func storageWords(onServer bool, serverName string) string {
	if onServer {
		return "The backup storage is on " + serverName
	}
	return "The backup storage is only reachable on " + serverName
}

// placement is where a storage's endpoint is, from the server the app leaves.
type placement int

const (
	notOnServer  placement = iota // B can reach it too
	onTheServer                   // the server's own address, or a domain it serves
	onlyReachedA                  // a name or address only that server can reach
)

// onServer says whether a storage's endpoint is served by server: its
// address is the server's, a domain one of the server's parts serves, or
// a name that looks up to the server's address. A name that does not look
// up is not counted as on the server.
func (c *Checker) onServer(ctx context.Context, ws, server uuid.UUID, ip, endpoint string) (placement, error) {
	host := endpoint
	if u, err := url.Parse(endpoint); err == nil && u.Host != "" {
		host = u.Hostname()
	} else if h, _, err := net.SplitHostPort(endpoint); err == nil {
		host = h
	}
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	if host == "" {
		return notOnServer, nil
	}
	serverIP := net.ParseIP(ip)
	// Reached only on A itself: a loopback or unspecified address,
	// localhost, or a name with no dot (a container's name on A's network,
	// "minio:9000"). B could not read it, and A would hold both copies
	// (#1395 item 2). A private address may be a storage on a network A
	// and B share, and is judged as before.
	if a := net.ParseIP(host); a != nil {
		if onlyHere(a) {
			return onlyReachedA, nil
		}
		return isOn(serverIP != nil && a.Equal(serverIP)), nil
	}
	if host == "localhost" || strings.HasSuffix(host, ".localhost") || !strings.Contains(host, ".") {
		return onlyReachedA, nil
	}
	var served bool
	if err := c.Pool.QueryRow(ctx, `select exists (select 1 from domains d join services s on s.id = d.service_id
		join environments e on e.id = s.environment_id where d.workspace_id = $1 and e.server_id = $2 and lower(d.host) = $3)`,
		ws, server, host).Scan(&served); err != nil {
		return notOnServer, err
	}
	if served {
		return isOn(true), nil
	}
	resolve := c.Resolve
	if resolve == nil {
		resolve = func(ctx context.Context, host string) ([]net.IP, error) {
			return net.DefaultResolver.LookupIP(ctx, "ip", host)
		}
	}
	lctx, cancel := context.WithTimeout(ctx, resolveTimeout)
	defer cancel()
	ips, err := resolve(lctx, host)
	if err != nil {
		return notOnServer, nil //nolint:nilerr // a name that does not look up is not on the server
	}
	for _, a := range ips {
		if onlyHere(a) {
			return onlyReachedA, nil
		}
	}
	return isOn(slices.ContainsFunc(ips, serverIP.Equal)), nil
}

// onlyHere is an address that reaches whichever server dials it: a loopback
// one, or 0.0.0.0 and :: (#1395 item 2).
func onlyHere(a net.IP) bool { return a.IsLoopback() || a.IsUnspecified() }

// busy is the work under way in the environment that a move can't start
// beside: another move, a restore, an upgrade, a deploy, a backup, a
// restore test or an open Database change.
func (c *Checker) busy(ctx context.Context, ws, env uuid.UUID) ([]string, error) {
	var out []string
	if l, err := moves.OfEnv(ctx, c.Pool, env); err != nil {
		return nil, err
	} else if l != nil {
		out = append(out, l.App+" is moving to "+l.To+" already.")
	}
	var restoring, upgrading, deploying, backingUp, testing string
	if err := c.Pool.QueryRow(ctx, `with p as (select id, name from services where workspace_id = $1 and environment_id = $2 and restore_of is null)
		select
			coalesce((select string_agg(distinct p.name, ', ') from restores x join p on p.id = x.service_id
				where not x.test and x.state in ('preparing', 'checking', 'ready', 'applying')), ''),
			coalesce((select string_agg(distinct p.name, ', ') from database_upgrade_runs u join p on p.id = u.database_id where u.state = 'running'), ''),
			coalesce((select string_agg(distinct p.name, ', ') from deployments d join p on p.id = d.service_id or p.id = any(d.service_ids)
				where d.status in ('queued', 'running', 'waiting')), ''),
			coalesce((select string_agg(distinct p.name, ', ') from backup_runs b join p on p.id = b.service_id
				where b.status in ('queued', 'running') and b.trigger <> 'undo'), ''),
			coalesce((select string_agg(distinct p.name, ', ') from restore_tests t join p on p.id = t.service_id where t.ended_at is null), '')`,
		ws, env).Scan(&restoring, &upgrading, &deploying, &backingUp, &testing); err != nil {
		return nil, err
	}
	for _, b := range []struct{ names, words string }{
		{restoring, "A restore of %s is open. Apply or discard it first."},
		{upgrading, "%s is moving to a new version. Wait for that to end."},
		{deploying, "%s is being deployed. Wait for the deploy to end."},
		{backingUp, "%s is being backed up. Wait for the backup to end."},
		{testing, "A restore test of %s is running. Wait for it to end."},
	} {
		if b.names != "" {
			out = append(out, fmt.Sprintf(b.words, b.names))
		}
	}
	rows, err := c.Pool.Query(ctx, `select s.name from database_change_windows w join services s on s.id = w.service_id
		where s.workspace_id = $1 and s.environment_id = $2 and w.ended_at is null order by s.name`, ws, env)
	if err != nil {
		return nil, err
	}
	open, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	for _, n := range open {
		out = append(out, "A database change is open on "+n+". Finish or stop it first.")
	}
	return out, nil
}

// mainUsers refuses a part that signs in to a PostgreSQL database of the
// environment as its main user, warns about one that sets its own
// address, and gives each database's part users by name, with their apps.
func (c *Checker) mainUsers(ctx context.Context, ws, env uuid.UUID, r *Report) (map[uuid.UUID]map[string]appRef, error) {
	rows, err := c.Pool.Query(ctx, `select d.id, d.name, a.id, a.name,
			(select x.name from database_users x where x.database_id = d.id and x.service_id = a.id and x.active and x.made_at is not null and x.unlinked_at is null limit 1)
		from database_links l join services d on d.id = l.database_id join services a on a.id = l.service_id
		where d.workspace_id = $1 and d.environment_id = $2 and d.restore_of is null and d.settings->'database'->>'engine' = 'postgres'
		order by d.name, a.name`, ws, env)
	if err != nil {
		return nil, err
	}
	type link struct {
		db, app         uuid.UUID
		dbName, appName string
		user            *string
	}
	links, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (link, error) {
		var l link
		return l, row.Scan(&l.db, &l.dbName, &l.app, &l.appName, &l.user)
	})
	if err != nil {
		return nil, err
	}
	users := map[uuid.UUID]map[string]appRef{}
	for _, l := range links {
		if l.user != nil {
			if users[l.db] == nil {
				users[l.db] = map[string]appRef{}
			}
			users[l.db][*l.user] = appRef{id: l.app, name: l.appName}
			continue
		}
		own, err := databases.OwnAddress(ctx, c.Pool, ws, l.db, l.app)
		if err != nil {
			return nil, err
		}
		if own {
			r.Warnings = append(r.Warnings, l.appName+" sets its own address for "+l.dbName+". If it signs in as the database's main user, its writes during the quiet time are not stopped, and are lost when visitors move.")
			continue
		}
		r.Refusals = append(r.Refusals, l.appName+" connects as the database's main user. Give it its own user first.")
	}
	return users, nil
}

type appRef struct {
	id   uuid.UUID
	name string
}

// estimate is the quiet time: for each data part its last backup's time
// plus its last restore test's (or the backup's again), the longest of
// them, plus the deploy's usual time.
func (c *Checker) estimate(ctx context.Context, ws, env uuid.UUID, parts []part, r *Report, refuse func(string)) error {
	var longest time.Duration
	for _, p := range parts {
		if !p.hasData() {
			continue
		}
		var backup, test *float64
		if err := c.Pool.QueryRow(ctx, `select
				(select extract(epoch from b.finished_at - b.started_at)::float8 from backup_runs b
					where b.service_id = $1 and b.status = 'succeeded' and b.part in ('database', 'volumes') and b.started_at is not null and b.finished_at is not null
					order by b.finished_at desc limit 1),
				(select extract(epoch from t.ended_at - t.started_at)::float8 from restore_tests t
					where t.service_id = $1 and t.state = 'passed' and t.ended_at is not null
					order by t.ended_at desc limit 1)`, p.id).Scan(&backup, &test); err != nil {
			return err
		}
		if backup == nil {
			refuse("Back up " + p.name + " once first, so the quiet time can be estimated.")
			continue
		}
		d := *backup * 2
		if test != nil {
			d = *backup + *test
		}
		longest = max(longest, time.Duration(d*float64(time.Second)))
	}
	deploy := deployDefault
	var last *float64
	if err := c.Pool.QueryRow(ctx, `select extract(epoch from d.finished_at - d.started_at)::float8 from deployments d
		join services s on s.id = d.service_id or s.id = any(d.service_ids)
		where s.workspace_id = $1 and s.environment_id = $2 and d.status = 'succeeded' and d.started_at is not null and d.finished_at is not null
		order by d.finished_at desc limit 1`, ws, env).Scan(&last); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if last != nil {
		deploy = time.Duration(*last * float64(time.Second))
	}
	quiet := (longest + deploy).Round(time.Second)
	r.Quiet, r.Long = int(quiet/time.Second), quiet > QuietLong
	if quiet > QuietLimit {
		refuse(fmt.Sprintf("The quiet time would be about %d minutes, longer than the %d minutes a move allows.", minutes(quiet), int(QuietLimit/time.Minute)))
	}
	return nil
}

func minutes(d time.Duration) int { return int((d + time.Minute - 1) / time.Minute) }

// inside asks A's helper to look inside the running databases.
func (c *Checker) inside(ctx context.Context, from uuid.UUID, parts []part, users map[uuid.UUID]map[string]appRef, r *Report, refuse func(string)) error {
	job := &proto.MoveCheckJob{}
	names := map[string]string{}
	several := map[string]bool{} // a part with more than one database names it
	for _, p := range parts {
		if p.db == nil || p.paused {
			continue
		}
		ref := databases.Ref(p.id.String(), *p.db)
		names[p.id.String()] = p.name
		several[p.id.String()] = len(p.db.Databases) > 0
		switch {
		case p.db.Engine == databases.Postgres:
			var us []string
			for u := range users[p.id] {
				us = append(us, u)
			}
			sort.Strings(us)
			job.Postgres = append(job.Postgres, proto.MoveCheckPG{Database: *ref, Users: us})
		case databases.RedisLike(p.db.Engine):
			job.Redis = append(job.Redis, *ref)
		}
	}
	if len(job.Postgres) == 0 && len(job.Redis) == 0 {
		return nil
	}
	jctx, cancel := context.WithTimeout(ctx, checkTimeout+30*time.Second)
	defer cancel()
	res, err := c.Jobs.RunJob(jctx, from, proto.Job{ID: uuid.NewString(), Kind: proto.JobMoveCheck, Timeout: checkTimeout, MoveCheck: job}, nil)
	switch {
	case err != nil:
		refuse("Could not look inside the databases on " + r.FromName + ": it did not answer. Try again in a moment.")
		return nil
	case !res.OK || res.MoveCheck == nil:
		msg := res.Message
		if msg == "" {
			msg = "update its helper"
		}
		refuse("Could not look inside the databases on " + r.FromName + ": " + strings.TrimSuffix(msg, ".") + ".")
		return nil
	}
	for _, p := range res.MoveCheck.Postgres {
		name := names[p.ServiceID]
		if p.Error != "" {
			refuse("Could not look inside " + name + ": " + strings.TrimSuffix(p.Error, ".") + ".")
			continue
		}
		dbID, _ := uuid.Parse(p.ServiceID)
		byUser := map[string][]string{}
		var order []string
		for _, o := range p.Owned {
			if _, seen := byUser[o.User]; !seen {
				order = append(order, o.User)
			}
			obj := o.Object
			if several[p.ServiceID] {
				obj += " (in " + o.Database + ")"
			}
			byUser[o.User] = append(byUser[o.User], obj)
		}
		for _, u := range order {
			a := users[dbID][u]
			words := a.name + " owns " + listed(byUser[u]) + ". Give them to the data role first."
			refuse(words)
			r.Owned = append(r.Owned, Owned{DatabaseID: dbID, AppID: a.id, App: a.name, Words: words})
		}
		for _, d := range p.Definers {
			if db, sig, ok := strings.Cut(d, ": "); ok && !several[p.ServiceID] {
				d = sig
			} else if ok {
				d = sig + " (in " + db + ")"
			}
			r.Definers = append(r.Definers, d)
		}
		for _, a := range p.Outside {
			r.Warnings = append(r.Warnings, "Something at "+a+" logs in to "+name+" as its main user. Its writes during the quiet time are not stopped, and are lost when visitors move to "+r.ToName+".")
		}
	}
	for _, x := range res.MoveCheck.Redis {
		name := names[x.ServiceID]
		switch {
		case x.Error != "":
			refuse("Could not look inside " + name + ": " + strings.TrimSuffix(x.Error, ".") + ".")
		case !x.CanPause:
			refuse(name + " runs a Redis too old to pause writes. Upgrade it first.")
		}
	}
	if len(r.Definers) > 0 {
		r.Definers = []string{"During the quiet time " + listed(r.Definers) + " can't be called. Parts that call it fail until the move ends."}
	}
	return nil
}

// listed names at most listMost, then "and N more".
func listed(names []string) string {
	if len(names) <= listMost {
		return strings.Join(names, ", ")
	}
	return strings.Join(names[:listMost], ", ") + fmt.Sprintf(" and %d more", len(names)-listMost)
}

// isOn is onTheServer when on, else notOnServer.
func isOn(on bool) placement {
	if on {
		return onTheServer
	}
	return notOnServer
}
