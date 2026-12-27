package update

// The update settings, as actions so every change is in Activity: where
// releases come from, and the channel and automatic window. Instance admins
// only; never for an AI client.

import (
	"context"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
)

// RegisterActions adds the update settings' actions.
func RegisterActions(reg *actions.Registry, box *secrets.Box) {
	registerStart(reg)
	reg.Register(actions.Definition{
		Name: "platform.dismiss_update_result", Risk: actions.RiskNeverAI, InstanceLevel: true,
		Run: func(ctx context.Context, tx pgx.Tx, _ actions.Call) (actions.Result, error) {
			if _, err := tx.Exec(ctx, `update instance set update_last = null where id = 1`); err != nil {
				return actions.Result{}, err
			}
			return actions.Result{Output: map[string]any{"ok": true},
				Activity: activity.Entry{Summary: "Dismissed how the last update ended", TargetKind: "installation"}}, nil
		},
	})
	reg.Register(actions.Definition{
		Name: "platform.set_release_source", Risk: actions.RiskNeverAI, InstanceLevel: true,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct{ Endpoint, Bucket, KeyID, Secret string }
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			in.Endpoint, in.Bucket, in.KeyID = strings.TrimSpace(in.Endpoint), strings.TrimSpace(in.Bucket), strings.TrimSpace(in.KeyID)
			if in.Endpoint == "" || in.Bucket == "" || in.KeyID == "" {
				return actions.Result{}, actions.Invalid("Give the bucket's address, its name and the read-only key's ID.")
			}
			if s := strings.TrimSpace(in.Secret); s != "" {
				sealed, err := box.Seal([]byte(s), releaseKeyAAD)
				if err != nil {
					return actions.Result{}, err
				}
				if _, err := tx.Exec(ctx, `update instance set release_key_sealed = $1 where id = 1`, sealed); err != nil {
					return actions.Result{}, err
				}
			} else {
				var has bool
				if err := tx.QueryRow(ctx, `select release_key_sealed is not null from instance where id = 1`).Scan(&has); err != nil {
					return actions.Result{}, err
				}
				if !has {
					return actions.Result{}, actions.Invalid("Paste the read-only key.")
				}
			}
			if _, err := tx.Exec(ctx, `update instance set release_endpoint = $1, release_bucket = $2, release_key_id = $3,
				update_offer = null, update_check_error = '' where id = 1`, in.Endpoint, in.Bucket, in.KeyID); err != nil {
				return actions.Result{}, err
			}
			return actions.Result{Output: map[string]any{"ok": true},
				Activity: activity.Entry{Summary: "Set where updates come from: " + in.Bucket, TargetKind: "installation"}}, nil
		},
	})
	reg.Register(actions.Definition{
		// Stackstead's public releases in place of a bucket set here (#2496):
		// its address and its key are forgotten.
		Name: "platform.use_github_releases", Risk: actions.RiskNeverAI, InstanceLevel: true,
		Run: func(ctx context.Context, tx pgx.Tx, _ actions.Call) (actions.Result, error) {
			if _, err := tx.Exec(ctx, `update instance set release_endpoint = '', release_bucket = '', release_key_id = '', release_key_sealed = null,
				update_offer = null, update_check_error = '' where id = 1`); err != nil {
				return actions.Result{}, err
			}
			return actions.Result{Output: map[string]any{"ok": true},
				Activity: activity.Entry{Summary: "Updates come from GitHub now, and the release storage's key was removed", TargetKind: "installation"}}, nil
		},
	})
	reg.Register(actions.Definition{
		Name: "platform.set_updates", Risk: actions.RiskNeverAI, InstanceLevel: true,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				Channel  string
				Auto     bool
				Hour     int
				Days     []int
				TimeZone string
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			if in.Channel != "" && in.Channel != "rc" && in.Channel != "final" {
				return actions.Result{}, actions.Invalid("Choose pre-releases too, or final versions only.")
			}
			if in.TimeZone == "" {
				in.TimeZone = "UTC"
			}
			if _, err := time.LoadLocation(in.TimeZone); err != nil {
				return actions.Result{}, actions.Invalid("Choose a time zone such as Europe/Helsinki or UTC.")
			}
			if in.Hour < 0 || in.Hour > 23 {
				return actions.Result{}, actions.Invalid("Choose an hour from 0 to 23.")
			}
			seen := map[int]bool{}
			days := []int{}
			for _, d := range in.Days {
				if d < 0 || d > 6 {
					return actions.Result{}, actions.Invalid("Days run from 0 (Sunday) to 6 (Saturday).")
				}
				if !seen[d] {
					seen[d] = true
					days = append(days, d)
				}
			}
			if in.Auto && len(days) == 0 {
				return actions.Result{}, actions.Invalid("Choose at least one day to update on.")
			}
			if _, err := tx.Exec(ctx, `update instance set update_channel = $1, update_auto = $2, update_hour = $3, update_days = $4,
				update_time_zone = $5, update_offer = case when $1 <> update_channel then null else update_offer end where id = 1`,
				in.Channel, in.Auto, in.Hour, days, in.TimeZone); err != nil {
				return actions.Result{}, err
			}
			summary := "Turned automatic updates off"
			if in.Auto {
				summary = "Turned automatic updates on"
			}
			return actions.Result{Output: map[string]any{"ok": true},
				Activity: activity.Entry{Summary: summary, TargetKind: "installation"}}, nil
		},
	})
}
