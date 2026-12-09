// Tests for the sign-in hardening from the Phase 1 review (issue 46): setup
// completes once, its link is logged once, enrolment cannot restart while
// two-step sign-in is on, and expired sessions, invites and password links
// are swept.
package auth_test

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/auth"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"

	"github.com/pquerna/otp/totp"
)

// Two setup requests racing with the same link make one instance admin, not two.
func TestSetup_CompleteRacesOnlyOnce(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.New(t)
	s := auth.NewSetup(pool, tenancy.NewStore(pool), t.TempDir(), "https://c.example", func(string, ...any) {})
	tok, _, _ := s.EnsureToken(ctx)
	var wg sync.WaitGroup
	errs := make([]error, 4)
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			n := string(rune('a' + i))
			_, _, errs[i] = s.Complete(ctx, tok, "k"+n+"@example.com", "a long password", "Workspace "+n)
		}()
	}
	wg.Wait()
	ok := 0
	for _, err := range errs {
		switch {
		case err == nil:
			ok++
		case errors.Is(err, auth.ErrSetupDone), errors.Is(err, auth.ErrSetupToken):
		default:
			t.Fatalf("unexpected error: %v", err)
		}
	}
	var users int
	_ = pool.QueryRow(ctx, `select count(*) from users`).Scan(&users)
	if ok != 1 || users != 1 {
		t.Fatalf("%d setups succeeded, %d people exist; want 1 and 1", ok, users)
	}
}

// GET /setup/status calls EnsureToken on every page load; the link is
// written to the log once, not every time.
func TestSetup_LinkLoggedOnce(t *testing.T) {
	pool := dbtest.New(t)
	var n atomic.Int32
	s := auth.NewSetup(pool, tenancy.NewStore(pool), t.TempDir(), "https://c.example", func(string, ...any) { n.Add(1) })
	for range 3 {
		if _, _, err := s.EnsureToken(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if n.Load() != 1 {
		t.Fatalf("setup link logged %d times, want 1", n.Load())
	}
}

// Begin must not wipe a working authenticator while two-step sign-in is on,
// even if a caller skips the handler's own check.
func TestTOTP_BeginRefusedWhileOn(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.New(t)
	box, _ := secrets.LoadOrCreateKey(filepath.Join(t.TempDir(), "k"))
	u, _ := tenancy.NewStore(pool).CreateUser(ctx, pool, "k@example.com", "h", false)
	tt := auth.NewTOTP(box, pool)
	url, _ := tt.Begin(ctx, u.ID, u.Email)
	code, _ := totp.GenerateCode(secretFromURL(t, url), time.Now().Add(-30*time.Second))
	if err := tt.Confirm(ctx, u.ID, code); err != nil {
		t.Fatal(err)
	}
	if _, err := tt.Begin(ctx, u.ID, u.Email); !errors.Is(err, auth.ErrTOTPOn) {
		t.Fatalf("Begin while on = %v, want ErrTOTPOn", err)
	}
	var enabled bool
	_ = pool.QueryRow(ctx, `select totp_enabled from users where id = $1`, u.ID).Scan(&enabled)
	if !enabled {
		t.Fatal("Begin switched two-step sign-in off")
	}
	now, _ := totp.GenerateCode(secretFromURL(t, url), time.Now())
	if ok, err := tt.Verify(ctx, u.ID, now); !ok || err != nil {
		t.Fatalf("the original authenticator stopped working: %v %v", ok, err)
	}
}

func TestSweepExpired(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.New(t)
	store := tenancy.NewStore(pool)
	u, _ := store.CreateUser(ctx, pool, "k@example.com", "h", false)
	w, _ := store.CreateWorkspace(ctx, pool, "W")
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	past, future := time.Now().Add(-time.Hour), time.Now().Add(time.Hour)
	exec(`insert into sessions (token_hash, user_id, mfa_passed, expires_at) values ('old', $1, true, $2), ('new', $1, true, $3)`, u.ID, past, future)
	exec(`insert into invites (token_hash, workspace_id, email, role, expires_at) values ('old', $1, 'a@x', 'viewer', $2), ('new', $1, 'b@x', 'viewer', $3)`, w.ID, past, future)
	// An accepted invite is kept, expired or not: it says who joined.
	exec(`insert into invites (token_hash, workspace_id, email, role, expires_at, accepted_at) values ('done', $1, 'c@x', 'viewer', $2, now())`, w.ID, past)
	exec(`insert into password_resets (token_hash, user_id, expires_at) values ('old', $1, $2), ('new', $1, $3)`, u.ID, past, future)
	exec(`insert into password_resets (token_hash, user_id, expires_at, used_at) values ('used', $1, $2, now())`, u.ID, past)

	n, err := auth.SweepExpired(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	if n != 4 {
		t.Fatalf("swept %d rows, want 4 (1 session, 1 invite, 2 password links)", n)
	}
	for _, c := range []struct {
		table string
		want  []string
	}{{"sessions", []string{"new"}}, {"invites", []string{"done", "new"}}, {"password_resets", []string{"new"}}} {
		rows, _ := pool.Query(ctx, `select convert_from(token_hash, 'UTF8') from `+c.table+` order by 1`)
		var got []string
		for rows.Next() {
			var s string
			_ = rows.Scan(&s)
			got = append(got, s)
		}
		rows.Close()
		if len(got) != len(c.want) || (len(got) > 0 && got[0] != c.want[0]) || (len(got) > 1 && got[1] != c.want[1]) {
			t.Errorf("%s left %v, want %v", c.table, got, c.want)
		}
	}
}

// #1455 item 10: a confirmation code that expired on an earlier day is
// swept; one of today stays even when expired, since its row counts the
// day's sends (the daily cap).
func TestSweepExpiredConfirmationCodes(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.New(t)
	store := tenancy.NewStore(pool)
	old, _ := store.CreateUser(ctx, pool, "old@example.com", "h", false)
	today, _ := store.CreateUser(ctx, pool, "today@example.com", "h", false)
	live, _ := store.CreateUser(ctx, pool, "live@example.com", "h", false)
	past, future := time.Now().Add(-time.Hour), time.Now().Add(time.Hour)
	for _, r := range []struct {
		user    uuid.UUID
		expires time.Time
		day     string
	}{{old.ID, past, "current_date - 1"}, {today.ID, past, "current_date"}, {live.ID, future, "current_date"}} {
		if _, err := pool.Exec(ctx, `insert into email_confirmations (user_id, code_hash, expires_at, sends, sends_day)
			values ($1, 'x', $2, 3, `+r.day+`)`, r.user, r.expires); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := auth.SweepExpired(ctx, pool); err != nil {
		t.Fatal(err)
	}
	var left []uuid.UUID
	rows, _ := pool.Query(ctx, `select user_id from email_confirmations`)
	for rows.Next() {
		var id uuid.UUID
		_ = rows.Scan(&id)
		left = append(left, id)
	}
	rows.Close()
	if len(left) != 2 || slices.Contains(left, old.ID) {
		t.Fatalf("left %v; want today's and the live one, not the old one", left)
	}
}

// #1455 item 2: an account is confirmed only when the code that makes it
// says so; the column no longer fills itself.
func TestEmailConfirmedHasNoDefault(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.New(t)
	u, err := tenancy.NewStore(pool).CreateUser(ctx, pool, "made@example.com", "h", false)
	if err != nil {
		t.Fatal(err)
	}
	var made, raw bool
	_ = pool.QueryRow(ctx, `select email_confirmed_at is not null from users where id = $1`, u.ID).Scan(&made)
	if _, err := pool.Exec(ctx, `insert into users (id, email, password_hash) values ($1, 'raw@example.com', 'h')`, uuid.New()); err != nil {
		t.Fatal(err)
	}
	_ = pool.QueryRow(ctx, `select email_confirmed_at is not null from users where email = 'raw@example.com'`).Scan(&raw)
	if !made || raw {
		t.Fatalf("CreateUser confirmed = %v, a row made another way confirmed = %v", made, raw)
	}
}
