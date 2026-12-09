package tenancy_test

import (
	"context"
	"errors"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// #1455 item 8: each new code has its own tries, so the codes a person is
// sent are capped per day, in the database, where a restart does not
// forget them; the next day the count starts again.
func TestEmailCodesAreCappedPerDay(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.New(t)
	s := tenancy.NewStore(pool)
	u, err := s.CreateUser(ctx, pool, "a@x.com", "h", false)
	if err != nil {
		t.Fatal(err)
	}
	for i := range tenancy.EmailCodesPerDay {
		if _, err := s.NewEmailCode(ctx, pool, u.ID); err != nil {
			t.Fatalf("code %d: %v", i+1, err)
		}
	}
	if _, err := s.NewEmailCode(ctx, pool, u.ID); !errors.Is(err, tenancy.ErrEmailCodesToday) {
		t.Fatalf("code %d: %v, want ErrEmailCodesToday", tenancy.EmailCodesPerDay+1, err)
	}
	if _, err := pool.Exec(ctx, `update email_confirmations set sends_day = current_date - 1 where user_id = $1`, u.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.NewEmailCode(ctx, pool, u.ID); err != nil {
		t.Fatalf("the next day: %v", err)
	}
	var sends int
	_ = pool.QueryRow(ctx, `select sends from email_confirmations where user_id = $1`, u.ID).Scan(&sends)
	if sends != 1 {
		t.Fatalf("sends = %d on a new day, want 1", sends)
	}
}

// #1455 item 6: the session's user (UserByID) carries emailConfirmed, so /me
// needs no second query for it.
func TestUserByIDCarriesEmailConfirmed(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.New(t)
	s := tenancy.NewStore(pool)
	u, err := s.CreateUser(ctx, pool, "a@x.com", "h", false)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []bool{false, true} {
		if _, err := pool.Exec(ctx, `update users set email_confirmed_at = case when $2 then now() end where id = $1`, u.ID, want); err != nil {
			t.Fatal(err)
		}
		got, err := s.UserByID(ctx, u.ID)
		if err != nil || got.EmailConfirmed != want {
			t.Fatalf("confirmed=%v err=%v, want %v", got.EmailConfirmed, err, want)
		}
	}
}
