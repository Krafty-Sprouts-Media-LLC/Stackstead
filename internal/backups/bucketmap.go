package backups

// The bucket's map (#1097): README.txt and contents.json files Stackstead
// writes beside its backups, so a person who opens the bucket by hand (the
// day the control server is lost is exactly when they will) can tell which
// folder and which restore point is which app and part, and restore it
// without Stackstead. The helper writes them after each backup it makes
// (proto.BackupJob.Map); the control server writes the platform's own.
//
// Restic's folders (data/, index/, keys/, snapshots/) and WAL-G's keep their
// names: they are content hashes, and restic finds an app's backups by the
// host and tags on its snapshots. Nothing is moved, so every bucket made
// before keeps working; the map only adds files beside them.

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// mapMaxDatabases bounds how many databases' WAL README files one job
// writes; a larger workspace still gets its own README with every one.
const mapMaxDatabases = 100

// MapPart is one service in a storage, as the bucket's map names it.
type MapPart struct {
	ServiceID   uuid.UUID `json:"serviceId"`
	App         string    `json:"app"`
	Environment string    `json:"environment"`
	Name        string    `json:"name"`
	Kind        string    `json:"kind"`
	Engine      string    `json:"engine,omitempty"`
	Version     string    `json:"version,omitempty"`
	Parts       []string  `json:"parts"`
	// ResticHost is the host every restore point of the service carries in
	// restic (its id); each also has the tag part:<part>.
	ResticHost string   `json:"resticHost"`
	WAL        []MapGen `json:"wal,omitempty"`
	// RemovedAt is when the service was removed: its restore points stay in
	// the storage until they are deleted, and the map keeps naming them (#1142).
	RemovedAt *time.Time `json:"removedAt,omitempty"`
	// KeptUntil is when Stackstead deletes the restore points of a deleted
	// app's part (#1031); until then it can restore them into a new app.
	KeptUntil *time.Time `json:"keptUntil,omitempty"`
}

// keepRemoved remembers each part the map lists in storage, and adds back
// those whose service is gone: deleting an app deletes its backup records,
// not its restore points, and an app deleted by mistake is exactly when a
// person restores by hand.
func keepRemoved(ctx context.Context, q db.Querier, ws, storage uuid.UUID, parts []MapPart, now time.Time) ([]MapPart, error) {
	for _, p := range parts {
		b, err := json.Marshal(p)
		if err != nil {
			return nil, err
		}
		if _, err := q.Exec(ctx, `insert into backup_map_entries (workspace_id, storage_id, service_id, entry, updated_at)
			values ($1, $2, $3, $4, $5)
			on conflict (storage_id, service_id) do update set entry = $4, updated_at = $5, removed_at = null`,
			ws, storage, p.ServiceID, b, now); err != nil {
			return nil, err
		}
	}
	rows, err := q.Query(ctx, `select service_id, entry, removed_at from backup_map_entries e
		where e.workspace_id = $1 and e.storage_id = $2 and not exists (select 1 from services s where s.id = e.service_id)
		order by e.updated_at, e.service_id`, ws, storage)
	if err != nil {
		return nil, err
	}
	type gone struct {
		id      uuid.UUID
		entry   []byte
		removed *time.Time
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (gone, error) {
		var g gone
		err := r.Scan(&g.id, &g.entry, &g.removed)
		return g, err
	})
	if err != nil {
		return nil, err
	}
	for _, g := range list {
		var p MapPart
		if json.Unmarshal(g.entry, &p) != nil {
			continue
		}
		// Its change history ends when it goes and is deleted a week later:
		// name only what is still there, never what it saved while it lived.
		p.WAL = nil
		gr, err := q.Query(ctx, `select id, prefix, timeline, started_at, ended_at from pitr_generations
			where service_id = $1 and storage_id = $2 and removed_at is null order by started_at, id`, g.id, storage)
		if err != nil {
			return nil, err
		}
		for gr.Next() {
			var m MapGen
			if err := gr.Scan(&m.ID, &m.Prefix, &m.Timeline, &m.StartedAt, &m.EndedAt); err != nil {
				gr.Close()
				return nil, err
			}
			m.StartedAt = m.StartedAt.UTC()
			p.WAL = append(p.WAL, m)
		}
		gr.Close()
		if err := gr.Err(); err != nil {
			return nil, err
		}
		at := now.UTC()
		if g.removed != nil {
			at = g.removed.UTC()
		} else if _, err := q.Exec(ctx, `update backup_map_entries set removed_at = $3 where storage_id = $1 and service_id = $2`,
			storage, g.id, now); err != nil {
			return nil, err
		}
		p.RemovedAt = &at
		p.KeptUntil = nil
		var until time.Time
		switch err := q.QueryRow(ctx, `select a.keep_until from deleted_app_points pt join deleted_apps a on a.id = pt.deleted_app_id
			where a.workspace_id = $1 and pt.service_id = $2 and a.state = 'kept' order by a.keep_until desc limit 1`, ws, g.id).Scan(&until); {
		case err == nil:
			until = until.UTC()
			p.KeptUntil = &until
		case !errors.Is(err, pgx.ErrNoRows):
			return nil, err
		}
		parts = append(parts, p)
	}
	return parts, nil
}

// MapGen is one generation of a database's changes in this storage.
type MapGen struct {
	ID        uuid.UUID  `json:"id"`
	Prefix    string     `json:"prefix"` // under the storage's prefix: stackstead/wal/<database>/<generation>
	Timeline  string     `json:"timeline"`
	StartedAt time.Time  `json:"startedAt"`
	EndedAt   *time.Time `json:"endedAt,omitempty"`
}

// mapContents is contents.json: the same as the workspace's README.txt, for
// programs.
type mapContents struct {
	About       string    `json:"about"`
	WorkspaceID uuid.UUID `json:"workspaceId"`
	Workspace   string    `json:"workspace"`
	Storage     string    `json:"storage"`
	Repository  string    `json:"repository"`
	WrittenAt   time.Time `json:"writtenAt"`
	Services    []MapPart `json:"services"`
}

// mapParts lists the services of ws whose backups are in storage: those
// whose policy writes there, and those with restore points there from
// before. A database's WAL generations there come with it.
func mapParts(ctx context.Context, q db.Querier, ws, storage uuid.UUID) ([]MapPart, error) {
	rows, err := q.Query(ctx, `select s.id, p.name, e.name, s.name, s.kind, coalesce(s.settings->'database'->>'engine', ''), coalesce(s.settings->'database'->>'version', ''),
			coalesce((select array_agg(distinct r.part order by r.part) from backup_runs r
				where r.service_id = s.id and r.storage_id = $2 and r.status = 'succeeded' and r.snapshot_id <> ''), '{}'),
			coalesce(b.parts, '{}'),
			exists (select 1 from service_backup sb join backup_policy_storages ps on ps.policy_id = sb.policy_id
				where sb.service_id = s.id and ps.storage_id = $2)
		from services s join environments e on e.id = s.environment_id join projects p on p.id = e.project_id
		left join service_backup b on b.service_id = s.id
		where s.workspace_id = $1 and s.restore_of is null
		order by lower(p.name), lower(e.name), lower(s.name), s.id`, ws, storage)
	if err != nil {
		return nil, err
	}
	type row struct {
		m        MapPart
		stored   []string
		attached []string
		writes   bool
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (row, error) {
		var x row
		err := r.Scan(&x.m.ServiceID, &x.m.App, &x.m.Environment, &x.m.Name, &x.m.Kind, &x.m.Engine, &x.m.Version, &x.stored, &x.attached, &x.writes)
		return x, err
	})
	if err != nil {
		return nil, err
	}
	gens := map[uuid.UUID][]MapGen{}
	grows, err := q.Query(ctx, `select id, service_id, prefix, timeline, started_at, ended_at from pitr_generations
		where workspace_id = $1 and storage_id = $2 and removed_at is null order by started_at, id`, ws, storage)
	if err != nil {
		return nil, err
	}
	for grows.Next() {
		var g MapGen
		var svc uuid.UUID
		if err := grows.Scan(&g.ID, &svc, &g.Prefix, &g.Timeline, &g.StartedAt, &g.EndedAt); err != nil {
			grows.Close()
			return nil, err
		}
		g.StartedAt = g.StartedAt.UTC()
		if g.EndedAt != nil {
			t := g.EndedAt.UTC()
			g.EndedAt = &t
		}
		gens[svc] = append(gens[svc], g)
	}
	grows.Close()
	if err := grows.Err(); err != nil {
		return nil, err
	}
	out := []MapPart{}
	for _, x := range list {
		m := x.m
		m.WAL = gens[m.ServiceID]
		// The parts it has restore points of here; before its first one,
		// the parts its policy will write.
		parts := map[string]bool{}
		for _, p := range x.stored {
			parts[p] = true
		}
		if len(parts) == 0 && x.writes {
			for _, p := range x.attached {
				parts[p] = true
			}
		}
		if len(parts) == 0 && len(m.WAL) == 0 {
			continue
		}
		for _, p := range []string{PartDatabase, PartVolumes, PartSettings} {
			if parts[p] {
				m.Parts = append(m.Parts, p)
			}
		}
		if m.Parts == nil {
			m.Parts = []string{}
		}
		m.ResticHost = m.ServiceID.String()
		out = append(out, m)
	}
	return out, nil
}

// MapFiles is the bucket's map for one storage of a workspace: the README at
// the storage's stackstead/ folder and at wal/, the workspace's README.txt
// and contents.json in its restic folder, and a README.txt in each
// database's WAL folder there.
func MapFiles(ctx context.Context, q db.Querier, ws uuid.UUID, st Storage, now time.Time) ([]proto.BucketFile, error) {
	var wsName string
	if err := q.QueryRow(ctx, `select name from workspaces where id = $1`, ws).Scan(&wsName); err != nil {
		return nil, err
	}
	parts, err := mapParts(ctx, q, ws, st.ID)
	if err != nil {
		return nil, err
	}
	if parts, err = keepRemoved(ctx, q, ws, st.ID, parts, now); err != nil {
		return nil, err
	}
	repo := RepoFor(st, ws, "").URL
	files := []proto.BucketFile{
		{Key: "stackstead/README.txt", Body: []byte(topReadme)},
		{Key: "stackstead/wal/README.txt", Body: []byte(walReadme)},
		{Key: "stackstead/" + ws.String() + "/README.txt", Body: []byte(workspaceReadme(wsName, ws, st, repo, parts, now))},
	}
	contents, err := json.MarshalIndent(mapContents{
		About:       "What this restic repository holds, by app and part. Written by Stackstead after each backup; README.txt says the same in words.",
		WorkspaceID: ws, Workspace: wsName, Storage: st.Name, Repository: repo, WrittenAt: now.UTC(), Services: parts,
	}, "", "  ")
	if err != nil {
		return nil, err
	}
	files = append(files, proto.BucketFile{Key: "stackstead/" + ws.String() + "/contents.json", Body: contents})
	n := 0
	for _, p := range parts {
		if len(p.WAL) == 0 || n >= mapMaxDatabases {
			continue
		}
		n++
		files = append(files, proto.BucketFile{Key: "stackstead/wal/" + p.ServiceID.String() + "/README.txt",
			Body: []byte(walDatabaseReadme(wsName, ws, st, p))})
	}
	return files, nil
}

// topReadme is the same for every workspace that writes into a storage's
// folder, so whichever writes last says the same.
const topReadme = `Stackstead backups

This folder holds backups made by Stackstead. Every backup is encrypted: it
can be read only with the workspace's backup key (64 hex characters, in the
workspace's recovery kit: Backups, Where the key lives, Show recovery key) and
the storage's own access keys.

What is where

  <workspace id>/
      One workspace's backups: a restic repository (https://restic.net).
      Its README.txt names the workspace and every app and part kept in it,
      with the commands to restore each by hand; contents.json says the same
      for programs. The folders data/, index/, keys/, snapshots/ and the file
      config are restic's own: encrypted pieces named by their content, which
      cannot have readable names. restic finds each app's restore points by
      the host (the service's id) and the tags (part:database, part:volumes,
      part:settings) on them.

  wal/<database id>/<generation id>/
      Every change of a PostgreSQL database since its last base backup, kept
      by WAL-G (https://github.com/wal-g/wal-g), so it can go back to any
      second. Each database's README.txt names it and says how to restore it.

  platform/
      Stackstead's own backup (the control server), when this bucket keeps it.
      Its README.txt says how to restore it.

Never rename, move or delete anything in these folders by hand: restic and
WAL-G need every file they wrote. The README.txt and contents.json files are
written by Stackstead after each backup and only describe what is here;
removing them loses no backup.
`

const walReadme = `Every change of Stackstead's PostgreSQL databases, kept by WAL-G
(https://github.com/wal-g/wal-g) so a database can go back to any second.

Each folder here is one database, named by its id. Its README.txt names the
database, its app and workspace, and says how to restore it by hand. Inside,
each folder is one generation: a database starts a new one when a restore, an
Undo or an upgrade replaces its data, when its storage changes, or when the
workspace's backup key changes. Everything is encrypted with a key made from
the workspace's backup key; after a key change, a generation's folder ends in
g<n>, the key generation it was written with (none means generation 1).
`

// placeOf is where a key of the storage is in its bucket, for people:
// bucket/prefix/key.
func placeOf(st Storage, key string) string {
	return path.Join(st.Bucket, strings.Trim(st.Prefix, "/"), key) + "/"
}

// endpointOf is the storage's address with its scheme.
func endpointOf(st Storage) string {
	ep := strings.TrimRight(st.Endpoint, "/")
	if !strings.HasPrefix(ep, "http://") && !strings.HasPrefix(ep, "https://") {
		ep = "https://" + ep
	}
	return ep
}

func workspaceReadme(wsName string, ws uuid.UUID, st Storage, repo string, parts []MapPart, now time.Time) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Stackstead backups of the workspace %q\n\n", wsName)
	fmt.Fprintf(&b, "Workspace id: %s\nStorage: %s\nThis folder: %s\nWritten: %s\n\n", ws, st.Name,
		placeOf(st, "stackstead/"+ws.String()), now.UTC().Format("2006-01-02 15:04 UTC"))
	b.WriteString("This folder is a restic repository (https://restic.net). Its folders data/, index/,\n")
	b.WriteString("keys/ and snapshots/ are restic's own and are named by content, so you find an\n")
	b.WriteString("app's restore points by their host (the service's id) and their tag part:<part>.\n\n")
	b.WriteString("To restore by hand, install restic, then on Linux or macOS:\n\n")
	if st.Region != "" {
		fmt.Fprintf(&b, "  export AWS_DEFAULT_REGION=%s\n", st.Region)
	}
	fmt.Fprintf(&b, "  export AWS_ACCESS_KEY_ID=%s\n", st.AccessKeyID)
	b.WriteString("  export AWS_SECRET_ACCESS_KEY='the storage's secret key'\n")
	b.WriteString("  export RESTIC_PASSWORD='the backup key from the recovery kit'\n")
	fmt.Fprintf(&b, "  export RESTIC_REPOSITORY=%s\n", repo)
	b.WriteString("  restic snapshots   # every restore point, with its host and tags\n\n")
	if len(parts) == 0 {
		b.WriteString("Nothing is kept here yet.\n")
		return b.String()
	}
	b.WriteString("What is kept here, by app\n")
	app := ""
	for _, p := range parts {
		if p.App != app {
			app = p.App
			fmt.Fprintf(&b, "\n== %s ==\n", app)
		}
		what := "app"
		if p.Kind == "database" {
			what = engineWord(p.Engine) + " database"
		}
		fmt.Fprintf(&b, "\n%s (%s, environment %s)\n  id %s\n", p.Name, what, p.Environment, p.ServiceID)
		switch {
		case p.RemovedAt != nil && p.KeptUntil != nil:
			fmt.Fprintf(&b, "  deleted with its app on %s; its restore points are kept until %s, then Stackstead deletes them\n",
				p.RemovedAt.Format("2006-01-02"), p.KeptUntil.Format("2006-01-02"))
			b.WriteString("  (until then, Backups in Stackstead can restore the app into a new app)\n")
		case p.RemovedAt != nil:
			fmt.Fprintf(&b, "  removed from Stackstead on %s; its restore points stay here until they are deleted\n",
				p.RemovedAt.Format("2006-01-02"))
		}
		if len(p.Parts) > 0 {
			fmt.Fprintf(&b, "  restic snapshots --host %s\n", p.ServiceID)
		}
		for _, part := range p.Parts {
			sel := fmt.Sprintf("latest --host %s --tag part:%s", p.ServiceID, part)
			switch part {
			case PartDatabase:
				switch {
				case p.Engine == "mariadb" || p.Engine == "mysql":
					fmt.Fprintf(&b, "  restic dump %s database.sql > database.sql\n", sel)
					fmt.Fprintf(&b, "  %s -u root -p < database.sql   # into an empty %s, of the same version or later\n", p.Engine, engineWord(p.Engine))
					b.WriteString("  # It holds no users: make your app's user again, with rights on its database.\n")
				case p.Engine == databases.ClickHouse:
					fmt.Fprintf(&b, "  restic dump %s clickhouse.tar > clickhouse.tar\n", sel)
					b.WriteString("  # On the machine of an empty ClickHouse, of the same version or later:\n")
					b.WriteString("  mkdir -p /var/lib/clickhouse/backups/restore && tar -C /var/lib/clickhouse/backups/restore -xf clickhouse.tar\n")
					b.WriteString("  chown -R clickhouse:clickhouse /var/lib/clickhouse/backups\n")
					b.WriteString("  clickhouse-client -q \"RESTORE ALL EXCEPT DATABASES system, INFORMATION_SCHEMA, information_schema FROM File('restore')\"\n")
					b.WriteString("  # It holds no users: make your app's user again, with rights on its database.\n")
				case proto.RedisLike(p.Engine):
					// A Redis set to keep every write (aof, appendonly yes) ignores a
					// lone dump.rdb: the data goes in as the base of its
					// append-only file, as Stackstead's own restore does (#1142).
					word := engineWord(p.Engine)
					fmt.Fprintf(&b, "  restic dump %s database.rdb > dump.rdb\n", sel)
					fmt.Fprintf(&b, "  # Put both in: a %s set to keep every write (aof) ignores dump.rdb alone:\n", word)
					b.WriteString("  mkdir -p appendonlydir && cp dump.rdb appendonlydir/appendonly.aof.1.base.rdb\n")
					b.WriteString("  : > appendonlydir/appendonly.aof.1.incr.aof\n")
					b.WriteString("  printf 'file appendonly.aof.1.base.rdb seq 1 type b\\nfile appendonly.aof.1.incr.aof seq 1 type i\\n' > appendonlydir/appendonly.aof.manifest\n")
					fmt.Fprintf(&b, "  # With %s stopped, put dump.rdb and appendonlydir/ in its data folder (/data),\n", word)
					// The version it ran, or one that reads its data (#1288).
					runs := "Redis 7 or later"
					if p.Engine == proto.EngineValkey {
						runs = "Valkey " + cmp.Or(strings.SplitN(p.Version, ".", 2)[0], "8 or later")
					}
					fmt.Fprintf(&b, "  # replacing what is there, then start it (%s).\n", runs)
				default:
					fmt.Fprintf(&b, "  restic dump %s database.dump > database.dump   # load it with pg_restore\n", sel)
					fmt.Fprintf(&b, "  # A part with more than one database keeps them all in databases.tar (#733):\n")
					fmt.Fprintf(&b, "  restic dump %s databases.tar | tar x   # then README.txt says how to join each database's parts\n", sel)
				}
			case PartVolumes:
				fmt.Fprintf(&b, "  restic restore %s --target ./restored   # its volumes, in restored/data/<volume>\n", sel)
			case PartSettings:
				fmt.Fprintf(&b, "  restic dump %s settings.json > settings.json   # its settings and variables\n", sel)
			}
		}
		if len(p.WAL) > 0 {
			fmt.Fprintf(&b, "  Every change since its last base backup: %s (its README.txt says how to restore to a second)\n",
				placeOf(st, "stackstead/wal/"+p.ServiceID.String()))
		}
	}
	b.WriteString("\nReplace latest with a snapshot id from restic snapshots for an older restore point.\n")
	b.WriteString("A restore point whose host is not listed here belongs to a service that was removed.\n")
	return b.String()
}

func walDatabaseReadme(wsName string, ws uuid.UUID, st Storage, p MapPart) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Every change of the PostgreSQL database %q of the app %q\n\n", p.Name, p.App)
	fmt.Fprintf(&b, "Workspace: %s (%s)\nEnvironment: %s\nDatabase id: %s\nEngine: %s\n", wsName, ws, p.Environment, p.ServiceID, engineWord(p.Engine))
	fmt.Fprintf(&b, "Its nightly backups: %s (restic host %s)\n\n", placeOf(st, "stackstead/"+ws.String()), p.ServiceID)
	b.WriteString("Generations (one stretch of changes each; the newest is the one in use):\n")
	for _, g := range p.WAL {
		end := "now"
		if g.EndedAt != nil {
			end = g.EndedAt.Format("2006-01-02 15:04 UTC")
		}
		folder := strings.TrimPrefix(g.Prefix, "stackstead/wal/"+p.ServiceID.String()+"/")
		key := "backup key generation 1"
		if n := proto.KeyGenOf(g.Prefix); n > 1 {
			key = fmt.Sprintf("backup key generation %d: the kit of that key", n)
		}
		fmt.Fprintf(&b, "  %s/   %s to %s (%s)\n", folder, g.StartedAt.Format("2006-01-02 15:04 UTC"), end, key)
	}
	last := p.WAL[len(p.WAL)-1]
	region := st.Region
	if region == "" {
		region = "us-east-1"
	}
	b.WriteString("\nTo restore by hand, install WAL-G for PostgreSQL (https://github.com/wal-g/wal-g)\n")
	b.WriteString("and the same PostgreSQL major version, stop PostgreSQL, empty its data folder, then:\n\n")
	// The official images keep data in a versioned folder from PostgreSQL 18
	// on; a restore into the wrong one starts an empty database that looks
	// restored (#1150). Stackstead's own restore uses $PGDATA too.
	fmt.Fprintf(&b, "  PGDATA=%s   # PostgreSQL's data folder (its PGDATA)\n", pgDataFor(p.Version))
	b.WriteString("  KEY='the backup key from the recovery kit'\n")
	fmt.Fprintf(&b, "  export WALG_S3_PREFIX=s3://%s\n", path.Join(st.Bucket, strings.Trim(st.Prefix, "/"), last.Prefix))
	fmt.Fprintf(&b, "  export AWS_ENDPOINT=%s AWS_REGION=%s AWS_S3_FORCE_PATH_STYLE=true\n", endpointOf(st), region)
	fmt.Fprintf(&b, "  export AWS_ACCESS_KEY_ID=%s AWS_SECRET_ACCESS_KEY='the storage's secret key'\n", st.AccessKeyID)
	b.WriteString("  # This database's own key, made from the backup key (HKDF-SHA256, OpenSSL 3):\n")
	fmt.Fprintf(&b, "  export WALG_LIBSODIUM_KEY=$(openssl kdf -keylen 32 -kdfopt digest:SHA256 -kdfopt hexkey:$KEY -kdfopt 'info:stackstead wal-g v1 %s' HKDF | tr -d :)\n", p.ServiceID)
	b.WriteString("  export WALG_LIBSODIUM_KEY_TRANSFORM=hex\n")
	b.WriteString("  wal-g backup-list   # the base backups, each with when it was taken\n")
	b.WriteString("  # Pick the newest base backup taken before the second you go back to\n")
	b.WriteString("  # (LATEST only for the newest second): an earlier second cannot be reached\n")
	b.WriteString("  # from a later base.\n")
	b.WriteString("  wal-g backup-fetch \"$PGDATA\" <its name from backup-list>\n")
	b.WriteString("  echo \"restore_command = 'wal-g wal-fetch %f %p'\" >> \"$PGDATA/postgresql.auto.conf\"\n")
	b.WriteString("  echo \"recovery_target_time = '2026-01-31 14:05:00+00'\" >> \"$PGDATA/postgresql.auto.conf\"   # leave out for the newest second\n")
	b.WriteString("  echo \"recovery_target_action = 'promote'\" >> \"$PGDATA/postgresql.auto.conf\"\n")
	b.WriteString("  touch \"$PGDATA/recovery.signal\"\n")
	b.WriteString("  # then start PostgreSQL: it replays the changes up to that second and opens.\n\n")
	b.WriteString("For an older generation, put its folder in WALG_S3_PREFIX instead.\n")
	return b.String()
}

// pgDataFor is the data folder of the official PostgreSQL image of version v.
func pgDataFor(v string) string {
	if v >= "18" {
		return "/var/lib/postgresql/" + v + "/docker"
	}
	return "/var/lib/postgresql/data"
}

// engineWord is how the map names an engine.
func engineWord(engine string) string {
	switch engine {
	case proto.EngineRedis:
		return "Redis"
	case proto.EngineValkey:
		return "Valkey"
	case "postgres", "":
		return "PostgreSQL"
	case "mariadb":
		return "MariaDB"
	case "mysql":
		return "MySQL"
	case databases.ClickHouse:
		return "ClickHouse"
	}
	return engine
}

// Place is where one storage keeps a service's backups, for the dashboard
// (#1097): its restic folder and the host its restore points carry, and its
// WAL folder when it keeps every change.
type Place struct {
	StorageID uuid.UUID `json:"storageId"`
	Storage   string    `json:"storage"`
	// Folder is bucket/prefix/stackstead/<workspace>/; Host is the restic
	// host of the service's restore points there.
	Folder string `json:"folder"`
	Host   string `json:"host"`
	// WAL is bucket/prefix/stackstead/wal/<database>/, or "".
	WAL string `json:"wal,omitempty"`
}

// placesOf is where each of a workspace's storages keeps each of its
// services' backups, by service.
func placesOf(ctx context.Context, q db.Querier, ws uuid.UUID, policyStorages map[uuid.UUID][]uuid.UUID) (map[uuid.UUID][]Place, error) {
	list, err := Storages(ctx, q, ws)
	if err != nil {
		return nil, err
	}
	byID := map[uuid.UUID]Storage{}
	for _, s := range list {
		byID[s.ID] = s
	}
	wal := map[[2]uuid.UUID]bool{}
	rows, err := q.Query(ctx, `select distinct service_id, storage_id from pitr_generations where workspace_id = $1 and removed_at is null`, ws)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var svc, st uuid.UUID
		if err := rows.Scan(&svc, &st); err != nil {
			rows.Close()
			return nil, err
		}
		wal[[2]uuid.UUID{svc, st}] = true
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := map[uuid.UUID][]Place{}
	for svc, ids := range policyStorages {
		for _, id := range ids {
			st, ok := byID[id]
			if !ok {
				continue
			}
			p := Place{StorageID: id, Storage: st.Name, Folder: placeOf(st, "stackstead/"+ws.String()), Host: svc.String()}
			if wal[[2]uuid.UUID{svc, id}] {
				p.WAL = placeOf(st, "stackstead/wal/"+svc.String())
			}
			out[svc] = append(out[svc], p)
		}
	}
	return out, nil
}
