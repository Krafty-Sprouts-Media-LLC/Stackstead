package agent

// Name this moment (Phase 9 point-in-time, design 5.4): a restore point,
// then the WAL file it is in is switched, so the spool can send it at once.
// The restore point's name is Stackstead's own (stackstead-<id>); the name a
// person gave stays on the control server and never reaches the database.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// momentSQL makes the restore point, says where it is and the database's
// time, then switches the WAL file. :'point' is psql's quoting of -v point.
const momentSQL = `/* stackstead */ select p.lsn, pg_walfile_name(p.lsn), to_char(clock_timestamp() at time zone 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"')
  from (select pg_create_restore_point(:'point') as lsn) p;
/* stackstead */ select pg_switch_wal();
`

func nameMoment(ctx context.Context, ex ContainerExec, name, owner, db, point string) (*proto.DBMoment, error) {
	if !proto.ValidMomentPoint(point) {
		return nil, errors.New("that is not a restore point Stackstead makes")
	}
	var out bytes.Buffer
	cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if se, err := ex.ExecIn(cctx, name, []string{"psql", "-X", "-q", "-tA", "-F", "\t", "-U", owner, "-d", db,
		"-v", "ON_ERROR_STOP=1", "-v", "point=" + point, "-f", "-"}, strings.NewReader(momentSQL), &out); err != nil {
		return nil, errors.New(pgError(se, err))
	}
	first, _, _ := strings.Cut(strings.TrimSpace(out.String()), "\n")
	f := strings.Split(first, "\t")
	if len(f) != 3 || len(f[1]) != 24 {
		return nil, fmt.Errorf("the database answered %q", first)
	}
	at, err := time.Parse(time.RFC3339Nano, f[2])
	if err != nil {
		return nil, fmt.Errorf("the database's time %q: %w", f[2], err)
	}
	return &proto.DBMoment{LSN: f[0], WALFile: f[1], At: at}, nil
}
