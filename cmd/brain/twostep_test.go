package main

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/config"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tlsx"
)

// #1367: the only instance admin lost their phone. The command on the
// control server turns their two-step sign-in off, signs them out, and
// writes it in Activity; it changes no password and no one else.
func TestResetTwoStep(t *testing.T) {
	ctx := context.Background()
	cfg := config.Config{DatabaseURL: dbtest.URL(t), DataDir: t.TempDir(), TLS: tlsx.Off}
	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	admin, other := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	for _, u := range []struct {
		id    uuid.UUID
		email string
	}{{admin, "Owner@Example.com"}, {other, "dev@example.com"}} {
		if _, err := pool.Exec(ctx, `insert into users (id, email, password_hash, totp_secret_sealed, totp_enabled, is_instance_admin)
			values ($1, $2, 'the-hash', '\x01', true, $3)`, u.id, u.email, u.id == admin); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, `insert into sessions (token_hash, user_id, mfa_passed, expires_at) values ($1, $2, true, $3)`,
			[]byte(u.email), u.id, time.Now().Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	state := func(id uuid.UUID) (on bool, hasSecret bool, hash string, sessions int) {
		t.Helper()
		if err := pool.QueryRow(ctx, `select totp_enabled, totp_secret_sealed is not null, password_hash,
			(select count(*) from sessions where user_id = u.id) from users u where id = $1`, id).Scan(&on, &hasSecret, &hash, &sessions); err != nil {
			t.Fatal(err)
		}
		return
	}

	// An email nobody has: an error, and nothing changes.
	var out bytes.Buffer
	if err := resetTwoStep(ctx, cfg, []string{"nobody@example.com"}, &out); err == nil || !strings.Contains(err.Error(), "no account") {
		t.Fatalf("an unknown email: %v", err)
	}
	if err := resetTwoStep(ctx, cfg, nil, &out); err == nil {
		t.Fatal("no email was taken")
	}
	if on, _, _, n := state(admin); !on || n != 1 {
		t.Fatal("a refused run changed the account")
	}

	// The admin's own, typed in another letter case.
	out.Reset()
	if err := resetTwoStep(ctx, cfg, []string{"owner@example.com"}, &out); err != nil {
		t.Fatal(err)
	}
	on, hasSecret, hash, sessions := state(admin)
	if on || hasSecret || sessions != 0 {
		t.Fatalf("after the reset: two-step on %v, secret kept %v, %d sessions", on, hasSecret, sessions)
	}
	if hash != "the-hash" {
		t.Fatal("the password was changed")
	}
	if !strings.Contains(out.String(), "Owner@Example.com") || !strings.Contains(out.String(), "Activity") {
		t.Fatalf("it said: %q", out.String())
	}
	// No one else is touched.
	if on, _, _, n := state(other); !on || n != 1 {
		t.Fatal("another account was changed")
	}
	// It is in the installation's Activity, with where it came from.
	var summary string
	var ws *uuid.UUID
	if err := pool.QueryRow(ctx, `select summary, workspace_id from activity where action = 'user.reset_2fa' and target_id = 'Owner@Example.com'`).Scan(&summary, &ws); err != nil {
		t.Fatalf("no Activity line: %v", err)
	}
	if ws != nil || !strings.Contains(summary, "command line") {
		t.Fatalf("activity: workspace %v, %q", ws, summary)
	}

	// Again: already off, nothing changes, no second Activity line.
	out.Reset()
	if err := resetTwoStep(ctx, cfg, []string{"owner@example.com"}, &out); err != nil || !strings.Contains(out.String(), "already off") {
		t.Fatalf("a second run: %v, %q", err, out.String())
	}
	var lines int
	_ = pool.QueryRow(ctx, `select count(*) from activity where action = 'user.reset_2fa'`).Scan(&lines)
	if lines != 1 {
		t.Fatalf("%d Activity lines, want 1", lines)
	}
}
