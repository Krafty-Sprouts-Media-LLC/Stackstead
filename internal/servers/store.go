// Package servers stores the machines in each workspace and the actions that
// add (join codes), rename and remove them.
package servers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrNotFound means no such server in this workspace (or it was removed).
var ErrNotFound = errors.New("server not found")

// Server is one machine in a workspace.
type Server struct {
	ID             uuid.UUID
	WorkspaceID    uuid.UUID
	Name           string
	Hostname       string
	OS             string
	OSVersion      string
	Arch           string
	AgentVersion   string
	CPUCount       int
	MemTotalBytes  int64
	DiskTotalBytes int64
	LastSeenAt     *time.Time
	CreatedAt      time.Time
	RemovedAt      *time.Time
	CertSerial     string
	DockerVersion  string
	CaddyVersion   string
	// SavedBuildLimits is the build limits someone chose for this server;
	// nil means every limit follows the default for the server's size.
	SavedBuildLimits *SavedBuildLimits
	// BuildCacheBytes is how big its build cache was when its helper last said.
	BuildCacheBytes int64
	// SecurityUpdates is whether the server installs security updates by
	// itself, as its helper last said; nil when it could not tell (#863).
	SecurityUpdates *proto.SecurityUpdates
	// Firewall is the server's own firewall as its helper found it at its
	// last start; nil until a helper that looks has connected (issue 456).
	Firewall *proto.Firewall
	// Reach is whether visitors reached it on ports 80 and 443 when the
	// control server last checked from outside (internal/reach), as stored;
	// nil until then.
	Reach json.RawMessage
	// TerminalsOn is whether terminals may be opened on the server and its
	// apps. TerminalsChangedBy (an email, "" if unknown) and
	// TerminalsChangedAt say who last switched them, and when.
	TerminalsOn        bool
	TerminalsChangedBy string
	TerminalsChangedAt *time.Time
	// PublicIP is the server's public address, or nil when it has none yet.
	PublicIP *string
	// ControlApps: an instance admin allowed apps on this server while it
	// is the control server's own machine (#1448). Read only for that one.
	ControlApps bool
	// ControlMachine: its helper said once that the control server runs on
	// it; kept while the helper is away (#1462 items 1 and 11).
	ControlMachine bool
}

// Store reads and writes servers.
type Store struct {
	pool *pgxpool.Pool
}

// NewStore returns a Store.
func NewStore(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

const cols = `id, workspace_id, name, coalesce(hostname, ''), coalesce(os, ''), coalesce(os_version, ''), coalesce(arch, ''),
	coalesce(agent_version, ''), coalesce(cpu_count, 0), coalesce(mem_total_bytes, 0), coalesce(disk_total_bytes, 0),
	last_seen_at, created_at, removed_at, coalesce(cert_serial, ''), coalesce(docker_version, ''), coalesce(caddy_version, ''), build_limits, build_cache_bytes, firewall, reach,
	terminals_on, coalesce((select u.email from users u where u.id = servers.terminals_changed_by), ''), terminals_changed_at, public_ip::text, security_updates, control_apps, control_machine`

func scan(r pgx.Row) (Server, error) {
	var s Server
	var limits, firewall, reach, security []byte
	err := r.Scan(&s.ID, &s.WorkspaceID, &s.Name, &s.Hostname, &s.OS, &s.OSVersion, &s.Arch, &s.AgentVersion,
		&s.CPUCount, &s.MemTotalBytes, &s.DiskTotalBytes, &s.LastSeenAt, &s.CreatedAt, &s.RemovedAt, &s.CertSerial, &s.DockerVersion, &s.CaddyVersion, &limits, &s.BuildCacheBytes, &firewall, &reach,
		&s.TerminalsOn, &s.TerminalsChangedBy, &s.TerminalsChangedAt, &s.PublicIP, &security, &s.ControlApps, &s.ControlMachine)
	if errors.Is(err, pgx.ErrNoRows) {
		return Server{}, ErrNotFound
	}
	if err != nil {
		return Server{}, err
	}
	if limits != nil {
		s.SavedBuildLimits = &SavedBuildLimits{}
		if err := json.Unmarshal(limits, s.SavedBuildLimits); err != nil {
			return Server{}, err
		}
	}
	if reach != nil {
		s.Reach = reach
	}
	if security != nil {
		s.SecurityUpdates = &proto.SecurityUpdates{}
		if err := json.Unmarshal(security, s.SecurityUpdates); err != nil {
			s.SecurityUpdates = nil
		}
	}
	if firewall != nil {
		s.Firewall = &proto.Firewall{}
		if err := json.Unmarshal(firewall, s.Firewall); err != nil {
			return Server{}, err
		}
	}
	return s, nil
}

// List returns the workspace's servers (not removed), by name.
func (st *Store) List(ctx context.Context, wsID uuid.UUID) ([]Server, error) {
	rows, err := st.pool.Query(ctx, `select `+cols+` from servers where workspace_id = $1 and removed_at is null order by name`, wsID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Server, error) { return scan(r) })
}

// Get returns one server in the workspace, or ErrNotFound.
func (st *Store) Get(ctx context.Context, wsID, id uuid.UUID) (Server, error) {
	return getIn(ctx, st.pool, wsID, id)
}

func getIn(ctx context.Context, q db.Querier, wsID, id uuid.UUID) (Server, error) {
	return scan(q.QueryRow(ctx, `select `+cols+` from servers where workspace_id = $1 and id = $2 and removed_at is null`, wsID, id))
}

// GetAny returns a server by id regardless of workspace or removal. Only the
// helper connection uses it: the helper's certificate already proves which
// server it is.
func (st *Store) GetAny(ctx context.Context, id uuid.UUID) (Server, error) {
	return scan(st.pool.QueryRow(ctx, `select `+cols+` from servers where id = $1`, id))
}

// ApplyHello records the facts a helper reports when it connects. It returns
// ErrNotFound if the server has been removed.
func (st *Store) ApplyHello(ctx context.Context, id uuid.UUID, h proto.Hello, now time.Time) error {
	tag, err := st.pool.Exec(ctx,
		`update servers set hostname = $2, os = $3, os_version = $4, arch = $5, cpu_count = $6,
		 mem_total_bytes = $7, disk_total_bytes = $8, agent_version = $9, last_seen_at = $10, docker_version = nullif($11, ''),
		 security_updates = $12,
		 control_machine = control_machine or $13
		 where id = $1 and removed_at is null`,
		id, h.Hostname, h.OS, h.OSVersion, h.Arch, h.CPUCount, int64(h.MemTotalBytes), int64(h.DiskTotalBytes), h.AgentVersion, now, h.DockerVersion, securityJSON(h.SecurityUpdates),
		// A helper on the control server's own machine marks it so for good
		// (#1462): the guard on apps there then holds while it is offline.
		h.ControlMachine)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// SaveFirewall records the firewall a helper found when it started. A helper
// sends the same report on every reconnect; only a new check (a new
// CheckedAt) is stored, and when it opened web rules in ufw, Activity on
// the server says so, once.
func (st *Store) SaveFirewall(ctx context.Context, id uuid.UUID, fw proto.Firewall) error {
	return pgx.BeginFunc(ctx, st.pool, func(tx pgx.Tx) error {
		var ws uuid.UUID
		var name string
		var old []byte
		err := tx.QueryRow(ctx, `select workspace_id, name, firewall from servers where id = $1 and removed_at is null for update`, id).Scan(&ws, &name, &old)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if old != nil {
			var prev proto.Firewall
			if json.Unmarshal(old, &prev) == nil && prev.CheckedAt.Equal(fw.CheckedAt) {
				return nil
			}
		}
		raw, err := json.Marshal(fw)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update servers set firewall = $2 where id = $1`, id, raw); err != nil {
			return err
		}
		if len(fw.Opened) == 0 {
			return nil
		}
		return activity.Insert(ctx, tx, activity.Entry{
			WorkspaceID: &ws, ActorKind: "system", ActorLabel: "Stackstead", Action: "server.firewall.open",
			TargetKind: "server", TargetID: id.String(),
			Summary: "Opened the web ports in " + name + "'s firewall (ufw: " + strings.Join(fw.Opened, ", ") +
				") so visitors reach its apps. Every other rule, SSH included, is unchanged.",
			Detail: map[string]any{"firewall": fw.Kind, "opened": fw.Opened},
		})
	})
}

// SaveBackupKey records the public half of a server's backup key pair. A
// server keeps its first key until it is removed: kept is false when the
// helper sent a different one, which is ignored.
func (st *Store) SaveBackupKey(ctx context.Context, id uuid.UUID, key []byte) (kept bool, err error) {
	var saved []byte
	err = st.pool.QueryRow(ctx, `insert into helper_backup_keys (server_id, public_key) values ($1, $2)
		on conflict (server_id) do update set server_id = excluded.server_id
		returning public_key`, id, key).Scan(&saved)
	if err != nil {
		return false, err
	}
	return bytes.Equal(saved, key), nil
}

// Touch records that the helper was heard from and reports whether the server
// still exists (false once it has been removed).
func (st *Store) Touch(ctx context.Context, id uuid.UUID, now time.Time) (bool, error) {
	tag, err := st.pool.Exec(ctx, `update servers set last_seen_at = $2 where id = $1 and removed_at is null`, id, now)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

// SaveCacheUsed records how big a server's build cache is, as its helper last
// reported it, and keeps it as an hourly figure beside the disk's (#1798), so the disk
// forecast can leave the cache out of every day, not only of now. A 0 does not wipe
// the figure, nor starts an hour: a helper that has just restarted says 0 before it has looked.
// Clearing the cache says 0 through ForgetCacheUsed.
func (st *Store) SaveCacheUsed(ctx context.Context, id uuid.UUID, bytes int64) error {
	bytes = max(bytes, 0)
	if bytes == 0 {
		var cur int64
		if err := st.pool.QueryRow(ctx, `select build_cache_bytes from servers where id = $1`, id).Scan(&cur); err == nil && cur > 0 {
			return nil // no new hour starts at 0, and the figure stays, until clearing says so
		}
	}
	return st.putCacheUsed(ctx, id, bytes)
}

// ForgetCacheUsed records that the build cache was cleared: the one time a 0 is believed at once.
func (st *Store) ForgetCacheUsed(ctx context.Context, id uuid.UUID) error {
	return st.putCacheUsed(ctx, id, 0)
}

// putCacheUsed stores the figure on the server and in the hour's row.
func (st *Store) putCacheUsed(ctx context.Context, id uuid.UUID, bytes int64) error {
	if _, err := st.pool.Exec(ctx, `update servers set build_cache_bytes = $2 where id = $1 and build_cache_bytes <> $2`, id, bytes); err != nil {
		return err
	}
	_, err := st.pool.Exec(ctx, `insert into metric_rollups (step, kind, subject, name, at, avg, peak, sum)
		values (3600, 'server', $1::text, 'cache', $3, $2::float8, $2::float8, $2::float8)
		on conflict (step, kind, subject, name, at) do update
		set avg = excluded.avg, peak = excluded.peak, sum = excluded.sum
		where metric_rollups.avg is distinct from excluded.avg`, id.String(), float64(bytes), time.Now().UTC().Truncate(time.Hour))
	return err
}

// securityJSON is what a hello says about security updates as stored: null
// when the helper could not tell, so an old answer is not kept.
func securityJSON(s *proto.SecurityUpdates) []byte {
	if s == nil {
		return nil
	}
	b, _ := json.Marshal(s)
	return b
}
