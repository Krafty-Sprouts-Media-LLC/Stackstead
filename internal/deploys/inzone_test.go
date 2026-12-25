// A test helper: the fixture on a database that hands times back in a zone
// that is not UTC (#1806).
package deploys_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
)

// setupInZone is setup with times read back from the database in zone z, as
// they come on a control server whose own zone is not UTC. The zone belongs to
// this pool's connections: setting time.Local instead changes it for the whole
// program while timers of other goroutines read it, which is a data race.
func setupInZone(t *testing.T, z *time.Location) *fixture {
	t.Helper()
	cfg := dbtest.New(t).Config()
	cfg.AfterConnect = func(_ context.Context, c *pgx.Conn) error {
		c.TypeMap().RegisterType(&pgtype.Type{
			Name: "timestamptz", OID: pgtype.TimestamptzOID, Codec: &pgtype.TimestamptzCodec{ScanLocation: z},
		})
		return nil
	}
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	var at time.Time
	if err := pool.QueryRow(context.Background(), "select now()").Scan(&at); err != nil {
		t.Fatal(err)
	}
	if at.Location() != z {
		t.Fatalf("the database hands times back in %s, want %s", at.Location(), z)
	}
	return setupOn(t, pool)
}
