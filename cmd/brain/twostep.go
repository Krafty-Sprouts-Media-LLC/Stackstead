// reset-two-step: the way back in for someone who lost the phone their
// two-step sign-in codes come from, when no instance admin is left to
// reset it from the dashboard (#1367). It runs on the control server
// itself, so it needs what only the server's owner has: a shell there and
// the control server's own settings (its database address). It never asks
// for, prints or changes a password.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/user"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/auth"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/config"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/notify"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// resetTwoStep turns two-step sign-in off for the account with this email,
// signs it out everywhere and ends the keys that act as it, and writes it
// in the installation's Activity. The person signs in with their password
// and sets two-step sign-in up again.
func resetTwoStep(ctx context.Context, cfg config.Config, args []string, stdout io.Writer) error {
	if len(args) != 1 || args[0] == "" {
		return errors.New("usage: brain reset-two-step EMAIL")
	}
	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("could not connect to the database: %w", err)
	}
	defer pool.Close()
	store := tenancy.NewStore(pool)
	u, _, err := store.UserByEmail(ctx, args[0])
	if errors.Is(err, tenancy.ErrNotFound) {
		return fmt.Errorf("no account has the email %s; nothing changed", args[0])
	}
	if err != nil {
		return err
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	// Only when it is on, so two runs at once reset it once.
	email, err := store.DisableTOTP(ctx, tx, u.ID)
	if errors.Is(err, tenancy.ErrTOTPOff) {
		_, _ = fmt.Fprintf(stdout, "Two-step sign-in is already off for %s. Nothing changed.\n", u.Email)
		return nil
	}
	if err != nil {
		return err
	}
	ended, err := auth.EndAccessForUserIn(ctx, tx, u.ID)
	if err != nil {
		return err
	}
	who := "the control server's command line"
	if name := os.Getenv("SUDO_USER"); name != "" {
		who += " (as " + name + ")" // the person, not the root they became
	} else if cu, uerr := user.Current(); uerr == nil && cu.Username != "" {
		who += " (as " + cu.Username + ")"
	}
	if err := activity.Insert(ctx, tx, activity.Entry{
		ActorKind: "system", ActorLabel: "Control server", Action: "user.reset_2fa",
		TargetKind: "user", TargetID: email,
		Summary: "Reset two-step sign-in for " + email + " from " + who + ". They were signed out everywhere, and can turn it on again after signing in.",
		Detail:  map[string]any{"from": "command line", "keysEnded": ended},
	}); err != nil {
		return err
	}
	// The running control server sends the notices it finds waiting.
	at := time.Now()
	if _, err := (&notify.Deps{Pool: pool}).TellOwners(ctx, tx, u.ID, func(ws *uuid.UUID) notify.Message {
		return notify.TwoStepResetMessage(email, who, at, ws)
	}); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(stdout, "Two-step sign-in is off for %s, and they are signed out everywhere.\nThey sign in with their password and set it up again in Settings, Two-step sign-in.\nThis is written in the installation's Activity.\n", email)
	return nil
}
