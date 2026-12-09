package apps

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// #1611: the repository's name is offered while it is free; when an app has
// it (ignoring case), the next free numbered name is.
func TestFreeName(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.New(t)
	st := tenancy.NewStore(pool)
	ws, _ := st.CreateWorkspace(ctx, pool, "W")
	other, _ := st.CreateWorkspace(ctx, pool, "Other")
	add := func(w uuid.UUID, name string) {
		if _, err := pool.Exec(ctx, `insert into projects (id, workspace_id, name) values ($1, $2, $3)`, uuid.New(), w, name); err != nil {
			t.Fatal(err)
		}
	}
	free := func(name string) string {
		got, err := FreeName(ctx, pool, ws.ID, name)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if got := free("stacksteadpress"); got != "stacksteadpress" {
		t.Fatalf("free name = %q", got)
	}
	add(other.ID, "stacksteadpress") // another workspace's does not count
	add(ws.ID, "StacksteadPress")
	if got := free("stacksteadpress"); got != "stacksteadpress-2" {
		t.Fatalf("taken ignoring case = %q", got)
	}
	add(ws.ID, "stacksteadpress-2")
	add(ws.ID, "Stacksteadpress-3")
	if got := free("stacksteadpress"); got != "stacksteadpress-4" {
		t.Fatalf("after -2 and -3 = %q", got)
	}
}
