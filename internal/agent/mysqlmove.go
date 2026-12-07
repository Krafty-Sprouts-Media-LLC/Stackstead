package agent

// A MariaDB database's move to a newer line (#96, decision 0020 section 5,
// as the owner decided on 2026-12-07): the control server stops the
// database, this copies its data volume file for file into a new volume,
// and the new line, started on the copy as a hidden copy with
// MARIADB_AUTO_UPGRADE, upgrades it. The old volume is mounted read-only
// and never written to, so going back is starting the old line on it.

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent/docker"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// copyDataVolume does a JobDBMove's Volume; it is why it did not, or "".
func (r *Reconciler) copyDataVolume(ctx context.Context, m *proto.DBMoveJob) string {
	v := m.Volume
	d, ok := r.Driver.(mysqlImportDriver)
	if !ok {
		return "This helper cannot copy volumes."
	}
	if err := SafeName(v.From); err != nil {
		return "The volume " + err.Error() + "."
	}
	if err := SafeName(v.To); err != nil {
		return "The new volume " + err.Error() + "."
	}
	if v.From == v.To {
		return "The new volume has the old one's name."
	}
	dir, err := d.VolumeDir(ctx, v.From)
	if err != nil {
		return "Could not read the database's volume " + v.From + ": " + err.Error()
	}
	size, measured := volumeSize(dir)
	if !measured {
		var b bytes.Buffer
		if _, err := d.RunOnce(ctx, docker.OneShot{Image: v.Image, User: "0", Network: "none", Entrypoint: []string{"sh", "-c", "du -sk /from | cut -f1"},
			Mounts: []docker.Mount{{Volume: v.From, Target: "/from", ReadOnly: true}}}, nil, &b); err != nil {
			return "Could not measure the database's volume: " + err.Error()
		}
		kb, _ := strconv.ParseInt(strings.TrimSpace(b.String()), 10, 64)
		size = kb << 10
	}
	// The copy, and room for the new line's upgrade to write beside it.
	if msg := r.importRoom(ctx, v.From, size+size/5); msg != "" {
		return msg
	}
	if m.RoomOnly {
		return ""
	}
	// Only stopped data is copied: a running server's files are not a
	// consistent copy.
	holders, err := d.VolumeHolders(ctx, v.From)
	if err != nil {
		return "Could not see what holds the volume " + v.From + ": " + err.Error()
	}
	for _, h := range holders {
		if h.Running {
			return "The database still runs on its volume (" + h.Name + "), so its files were not copied."
		}
	}
	if _, err := d.VolumeDir(ctx, v.To); err == nil {
		return "The new volume " + v.To + " is already there, so nothing was copied over it."
	} else if !docker.IsNotFound(err) {
		return "Could not look for the new volume " + v.To + ": " + err.Error()
	}
	if err := d.EnsureVolume(ctx, v.To, map[string]string{"stackstead.restore": "true"}); err != nil {
		return "Could not make the new volume: " + err.Error()
	}
	if se, err := d.RunOnce(ctx, docker.OneShot{Image: v.Image, User: "0", Network: "none", Entrypoint: []string{"sh", "-c", "cp -a /from/. /to/"},
		Mounts: []docker.Mount{{Volume: v.From, Target: "/from", ReadOnly: true}, {Volume: v.To, Target: "/to"}}}, nil, io.Discard); err != nil {
		_ = d.RemoveVolume(context.WithoutCancel(ctx), v.To)
		return "Could not copy the database's files: " + strings.TrimSpace(lastLines(se, 3)+" "+err.Error())
	}
	return ""
}

// mysqlDBCheckMaxRows is the largest table whose contents are checksummed.
const mysqlDBCheckMaxRows = 1_000_000

// mysqlDBCheck is what a MariaDB move to a newer line compares before and
// after (databases.CompareChecks): every table's rows, read end to end, its
// columns and indexes and, up to a million rows, a checksum of its
// contents; and the views. Tables are named database/table.
func mysqlDBCheck(ctx context.Context, run DBExec, engine string) (*proto.DBCheck, error) {
	_, counts, err := mysqlCheck(ctx, run, engine)
	if err != nil {
		return nil, err
	}
	sys := mysqlSystemSQL()
	cols, err := mysqlQuery(ctx, run, engine, `SET SESSION group_concat_max_len = 1048576; SELECT TABLE_SCHEMA, TABLE_NAME,
  GROUP_CONCAT(CONCAT(COLUMN_NAME, ' ', DATA_TYPE, IF(IS_NULLABLE = 'YES', ' null', '')) ORDER BY ORDINAL_POSITION SEPARATOR ', ')
FROM information_schema.COLUMNS WHERE TABLE_SCHEMA NOT IN `+sys+` GROUP BY TABLE_SCHEMA, TABLE_NAME`)
	if err != nil {
		return nil, fmt.Errorf("its columns could not be read: %w", err)
	}
	columns := map[string]string{}
	for _, c := range cols {
		if len(c) == 3 {
			columns[c[0]+"/"+c[1]] = c[2]
		}
	}
	idx, err := mysqlQuery(ctx, run, engine, `SELECT TABLE_SCHEMA, TABLE_NAME, COUNT(DISTINCT INDEX_NAME) FROM information_schema.STATISTICS
WHERE TABLE_SCHEMA NOT IN `+sys+` GROUP BY TABLE_SCHEMA, TABLE_NAME`)
	if err != nil {
		return nil, fmt.Errorf("its indexes could not be read: %w", err)
	}
	indexes := map[string]int64{}
	for _, x := range idx {
		if len(x) == 3 {
			indexes[x[0]+"/"+x[1]], _ = strconv.ParseInt(x[2], 10, 64)
		}
	}
	out := &proto.DBCheck{Tables: []proto.DBCheckTable{}, Sequences: []proto.DBCheckSeq{}}
	for _, c := range counts {
		t := proto.DBCheckTable{Name: c.Name, Rows: c.N, Columns: columns[c.Name], Indexes: indexes[c.Name]}
		if c.N <= mysqlDBCheckMaxRows {
			db, table, _ := strings.Cut(c.Name, "/")
			ident := "`" + strings.ReplaceAll(db, "`", "``") + "`.`" + strings.ReplaceAll(table, "`", "``") + "`"
			sum, err := mysqlQuery(ctx, run, engine, "CHECKSUM TABLE "+ident+" EXTENDED")
			if err != nil || len(sum) != 1 || len(sum[0]) != 2 {
				return nil, fmt.Errorf("the table %s.%s could not be checksummed: %v", db, table, err)
			}
			t.Hash = sum[0][1]
		}
		out.Tables = append(out.Tables, t)
	}
	views, err := mysqlQuery(ctx, run, engine, "SELECT COUNT(*) FROM information_schema.VIEWS WHERE TABLE_SCHEMA NOT IN "+sys)
	if err != nil || len(views) != 1 {
		return nil, fmt.Errorf("its views could not be counted: %v", err)
	}
	out.Views, _ = strconv.ParseInt(views[0][0], 10, 64)
	return out, nil
}
