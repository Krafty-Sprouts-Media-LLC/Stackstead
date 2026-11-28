package agent

// Checking a copy (Phase 6 design, section 7): the same counts taken on the
// Dokploy server and here. For Postgres, the table list comes from the
// Dokploy side and one query text, built from it with every name quoted,
// runs on both sides: each table's row count and the newest value of its
// first timestamp column. For files, the number of files and the sum of
// their sizes (directory sizes differ between filesystems, so du is not
// compared).

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent/docker"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// tablesQuery lists a database's tables with their first timestamp column,
// as JSON: [[schema, table, column or ""], ...].
const tablesQuery = `select coalesce(json_agg(json_build_array(n.nspname, c.relname, coalesce((select a.attname from pg_attribute a
 where a.attrelid = c.oid and a.attnum > 0 and not a.attisdropped and a.atttypid in ('timestamp'::regtype, 'timestamptz'::regtype)
 order by a.attnum limit 1), '')) order by n.nspname, c.relname), '[]') from pg_class c join pg_namespace n on n.oid = c.relnamespace
 where c.relkind in ('r', 'p') and n.nspname not in ('pg_catalog', 'information_schema') and n.nspname not like 'pg_toast%'`

// filesCount prints a folder's number of files and the sum of their sizes.
const filesCount = ` -type f -exec stat -c %s {} + | awk '{n++; s+=$1} END {print n+0, s+0}'`

func quoteIdent(s string) string   { return `"` + strings.ReplaceAll(s, `"`, `""`) + `"` }
func quoteLiteral(s string) string { return `'` + strings.ReplaceAll(s, `'`, `''`) + `'` }

// countsQuery is the one query both sides run: every table's label, row
// count and newest timestamp, as JSON.
func countsQuery(tables [][3]string) string {
	parts := make([]string, 0, len(tables))
	for _, t := range tables {
		newest := "null::text"
		if t[2] != "" {
			newest = "max(" + quoteIdent(t[2]) + ")::text"
		}
		parts = append(parts, "select "+quoteLiteral(t[0]+"."+t[1])+" as t, count(*) as n, "+newest+" as m from "+quoteIdent(t[0])+"."+quoteIdent(t[1]))
	}
	return "select coalesce(json_agg(json_build_array(t, n, m)), '[]') from (" + strings.Join(parts, " union all ") + ") x"
}

type tableCount struct {
	n      int64
	newest string
}

func parseCounts(out string) (map[string]tableCount, error) {
	var rows [][]any
	if err := json.Unmarshal([]byte(strings.TrimSpace(out)), &rows); err != nil {
		return nil, errors.New("the counts could not be read")
	}
	m := map[string]tableCount{}
	for _, r := range rows {
		if len(r) != 3 {
			continue
		}
		name, _ := r[0].(string)
		n, _ := r[1].(float64)
		newest, _ := r[2].(string)
		m[name] = tableCount{n: int64(n), newest: newest}
	}
	return m, nil
}

// check takes an item's counts on both sides.
func (c *copier) check(ctx context.Context, it proto.ImportItem) ([]proto.ImportCount, error) {
	var out []proto.ImportCount
	var err error
	switch it.Kind {
	case "postgres":
		if err = errors.Join(SafeName(it.Container), SafeName(it.User), SafeName(it.DBName)); err == nil {
			out, err = c.checkPostgres(ctx, it)
		}
	case "volume", "redis":
		if err = errors.Join(SafeName(it.Name), SafeName(it.Into)); err == nil {
			out, err = c.checkFiles(ctx, it, dockerVolumes+it.Name+"/_data")
		}
	case "bind":
		if err = errors.Join(SafePath(it.Name, "/"), SafeName(it.Into)); err == nil {
			out, err = c.checkFiles(ctx, it, it.Name)
		}
	case "compose-volume":
		var src string
		if src, err = c.composeVolume(ctx, it); err == nil {
			out, err = c.checkFiles(ctx, it, src)
		}
	default:
		return nil, nil // images and services have nothing to count
	}
	if err != nil {
		return nil, fmt.Errorf("checking %s: %w", it.Name, err)
	}
	return out, nil
}

func (c *copier) checkPostgres(ctx context.Context, it proto.ImportItem) ([]proto.ImportCount, error) {
	local, err := c.r.runningContainer(ctx, it.Into)
	if err != nil {
		return nil, errors.New("the new database is not running on this server")
	}
	there := func(db, q string) (string, error) {
		return c.l.run(ctx, "docker exec "+ShellQuote(it.Container)+" psql -U "+ShellQuote(it.User)+" -d "+ShellQuote(db)+" -Atc "+ShellQuote(q))
	}
	list, err := there(it.DBName, "select datname from pg_database where not datistemplate")
	if err != nil {
		return nil, fmt.Errorf("listing the databases: %w", err)
	}
	var out []proto.ImportCount
	for _, db := range strings.Fields(list) {
		if err := SafeName(db); err != nil {
			return nil, err
		}
		raw, err := there(db, tablesQuery)
		if err != nil {
			return nil, fmt.Errorf("listing the tables of %s: %w", db, err)
		}
		var tables [][3]string
		if err := json.Unmarshal([]byte(strings.TrimSpace(raw)), &tables); err != nil {
			return nil, fmt.Errorf("the tables of %s could not be read", db)
		}
		if len(tables) == 0 {
			continue
		}
		q := countsQuery(tables)
		// The query goes on standard input: with hundreds of tables it is
		// longer than one command-line argument may be.
		var outThere bytes.Buffer
		err = c.l.stream(ctx, "docker exec -i "+ShellQuote(it.Container)+" psql -U "+ShellQuote(it.User)+" -d "+ShellQuote(db)+" -At -f -",
			strings.NewReader(q), &outThere)
		rawThere := outThere.String()
		if err != nil {
			return nil, fmt.Errorf("counting %s on the Dokploy server: %w", db, err)
		}
		var here bytes.Buffer
		if stderr, err := c.d.ExecIn(ctx, local, []string{"psql", "-U", it.User, "-d", db, "-At", "-f", "-"}, strings.NewReader(q), &here); err != nil {
			return nil, fmt.Errorf("counting %s here: %s %w", db, strings.TrimSpace(stderr), err)
		}
		a, err := parseCounts(rawThere)
		if err != nil {
			return nil, err
		}
		b, err := parseCounts(here.String())
		if err != nil {
			return nil, err
		}
		for _, t := range tables {
			name := t[0] + "." + t[1]
			out = append(out, proto.ImportCount{Item: it.ID, What: db + "." + name, There: a[name].n, Here: b[name].n,
				NewestThere: a[name].newest, NewestHere: b[name].newest})
		}
	}
	return out, nil
}

func parsePair(s string) (int64, int64, error) {
	f := strings.Fields(s)
	if len(f) < 2 {
		return 0, 0, errors.New("the file count could not be read")
	}
	n, err1 := strconv.ParseInt(f[0], 10, 64)
	b, err2 := strconv.ParseInt(f[1], 10, 64)
	if err1 != nil || err2 != nil {
		return 0, 0, errors.New("the file count could not be read")
	}
	return n, b, nil
}

func (c *copier) checkFiles(ctx context.Context, it proto.ImportItem, src string) ([]proto.ImportCount, error) {
	there, err := c.l.run(ctx, "find "+ShellQuote(src)+filesCount)
	if err != nil {
		return nil, fmt.Errorf("counting the files on the Dokploy server: %w", err)
	}
	if err := c.image0(ctx); err != nil {
		return nil, err
	}
	var here bytes.Buffer
	if stderr, err := c.d.RunOnce(ctx, docker.OneShot{Image: RsyncImage, Entrypoint: []string{"/bin/sh", "-c"},
		Cmd: []string{"find /data" + filesCount}, Mounts: []docker.Mount{{Volume: it.Into, Target: "/data", ReadOnly: true}}}, nil, &here); err != nil {
		return nil, fmt.Errorf("counting the files here: %s %w", strings.TrimSpace(stderr), err)
	}
	fa, ba, err := parsePair(there)
	if err != nil {
		return nil, err
	}
	fb, bb, err := parsePair(here.String())
	if err != nil {
		return nil, err
	}
	return []proto.ImportCount{
		{Item: it.ID, What: "files", There: fa, Here: fb},
		{Item: it.ID, What: "bytes", There: ba, Here: bb},
	}, nil
}
