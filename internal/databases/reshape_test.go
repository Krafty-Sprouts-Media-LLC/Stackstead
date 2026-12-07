// Tests for reshaping a database before its first start, to take a copy
// from Dokploy (Add an app, its data from Dokploy: review C1 and I6).
package databases_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
)

func TestReshapeTakesDokploysUserNameVersionAndExtensions(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	id := f.db(t, "postgres", "postgres", "17", nil)
	_, _ = f.pool.Exec(ctx, `update services set settings = jsonb_set(settings, '{memoryBytes}', '536870912') where id = $1`, id)
	err := pgx.BeginFunc(ctx, f.pool, func(tx pgx.Tx) error {
		return databases.Reshape(ctx, tx, f.box, f.ws, id, databases.Settings{Engine: "postgres", Version: "18", User: "telema", DBName: "telema", Extensions: []string{"pgvector"}})
	})
	if err != nil {
		t.Fatal(err)
	}
	s, _ := services.Get(ctx, f.pool, actions.Actor{Kind: actions.ActorSystem}, f.ws, id)
	d, _ := databases.Of(s)
	if d.User != "telema" || d.DBName != "telema" || d.Version != "18" || s.Image != "pgvector/pgvector" || s.Tag != "pg18-trixie" || s.Settings.MemoryBytes != 512<<20 {
		t.Fatalf("reshaped %+v image %s:%s memory %d", d, s.Image, s.Tag, s.Settings.MemoryBytes)
	}
	for name, want := range map[string]string{"POSTGRES_USER": "telema", "POSTGRES_DB": "telema"} {
		if v, err := variables.ValueOf(ctx, f.pool, f.box, f.ws, id, name); err != nil || v != want {
			t.Errorf("%s = %q %v, want %q", name, v, err, want)
		}
	}
	// A database that has started keeps what it has: its files are made.
	_, _ = f.pool.Exec(ctx, `update services set live_settings = settings where id = $1`, id)
	err = pgx.BeginFunc(ctx, f.pool, func(tx pgx.Tx) error {
		return databases.Reshape(ctx, tx, f.box, f.ws, id, databases.Settings{Engine: "postgres", Version: "18", User: "other"})
	})
	if err == nil {
		t.Fatal("a started database was reshaped")
	}
}
