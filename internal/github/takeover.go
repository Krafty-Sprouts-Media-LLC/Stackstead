package github

// Use an app you already have (#1657): a fresh control server whose
// database was lost takes over the GitHub App the repositories already
// have, so nothing has to be installed again.

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
)

// TakeOver is what the person enters: the app's ID and client ID, and a
// private key and client secret they generate on the app's GitHub page.
type TakeOver struct {
	AppID        int64
	ClientID     string
	PrivateKey   string
	ClientSecret string
}

// SaveFailedWords say the one state where GitHub and Stackstead differ:
// trying again repeats the whole step with a new secret.
const SaveFailedWords = "GitHub now sends pushes here but the app could not be saved: try again."

// missingNeeds lists the permissions and events Stackstead needs that the
// app lacks ("write" covers "read").
func missingNeeds(info AppInfo) []string {
	var out []string
	for name, want := range Permissions {
		have := info.Permissions[name]
		if have == "" || (want == "write" && have != "write" && have != "admin") {
			out = append(out, name+": "+want)
		}
	}
	sort.Strings(out)
	for _, ev := range Events {
		if !slices.Contains(info.Events, ev) {
			out = append(out, "the "+ev+" event")
		}
	}
	return out
}

// takeOver checks in, points the app's webhook here with a fresh secret,
// and saves the app sealed. Nothing changes on GitHub until every check
// has passed.
func takeOver(ctx context.Context, tx pgx.Tx, box *secrets.Box, o Options, in TakeOver) (AppInfo, uuid.UUID, error) {
	// One take-over at a time: a second waits here, then finds the app and
	// is refused before it changes GitHub, so GitHub and this server never
	// hold different secrets.
	if _, err := tx.Exec(ctx, `lock table github_apps in exclusive mode`); err != nil {
		return AppInfo{}, uuid.Nil, err
	}
	var n int
	if err := tx.QueryRow(ctx, `select count(*) from github_apps`).Scan(&n); err != nil {
		return AppInfo{}, uuid.Nil, err
	}
	if n > 0 {
		return AppInfo{}, uuid.Nil, actions.Invalid("This control server already has a GitHub App. Replace it from Settings first.")
	}
	in.ClientID, in.ClientSecret = strings.TrimSpace(in.ClientID), strings.TrimSpace(in.ClientSecret)
	if in.AppID <= 0 || in.ClientID == "" || in.ClientSecret == "" || strings.TrimSpace(in.PrivateKey) == "" {
		return AppInfo{}, uuid.Nil, actions.Invalid("Enter the app's ID, its client ID, a private key and a client secret, all from the app's page on GitHub.")
	}
	key, err := parseKey(strings.TrimSpace(in.PrivateKey))
	if err != nil {
		return AppInfo{}, uuid.Nil, actions.Invalid("That private key could not be read. Paste the whole .pem file GitHub gave you, from -----BEGIN to -----END.")
	}
	c := o.client()
	probe := &App{AppID: in.AppID, Client: c, Now: time.Now, key: key}
	jwt, err := probe.JWT()
	if err != nil {
		return AppInfo{}, uuid.Nil, err
	}
	info, err := c.AppInfo(ctx, jwt)
	if Permanent(err) {
		return AppInfo{}, uuid.Nil, actions.Invalid("GitHub refused that key for app " + strconv.FormatInt(in.AppID, 10) + ". Check the app ID, and that the key is one of this app's.")
	}
	if err != nil {
		return AppInfo{}, uuid.Nil, actions.Invalid("GitHub could not be reached (" + err.Error() + "). Try again in a minute.")
	}
	if info.ID != in.AppID || info.ClientID != in.ClientID {
		return AppInfo{}, uuid.Nil, actions.Invalid("That key belongs to the app " + info.Slug + " (ID " + strconv.FormatInt(info.ID, 10) + ", client ID " + info.ClientID + "), not the one you entered.")
	}
	ok, err := c.ClientSecretOK(ctx, in.ClientID, in.ClientSecret)
	if err != nil {
		return AppInfo{}, uuid.Nil, actions.Invalid("GitHub could not check the client secret (" + err.Error() + "). Try again in a minute.")
	}
	if !ok {
		return AppInfo{}, uuid.Nil, actions.Invalid("GitHub says that client secret is not this app's. Generate a new one on the app's page and paste it.")
	}
	if miss := missingNeeds(info); len(miss) > 0 {
		return AppInfo{}, uuid.Nil, actions.Invalid("The app " + info.Slug + " is missing what Stackstead needs: " + strings.Join(miss, ", ") + ". Add them on the app's page on GitHub (Permissions & events), then try again.")
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return AppInfo{}, uuid.Nil, err
	}
	secret := hex.EncodeToString(raw)
	if err := c.SetHookConfig(ctx, jwt, HookConfig{URL: HookURL(o.PublicURL()), ContentType: "json", Secret: secret}); err != nil {
		return AppInfo{}, uuid.Nil, actions.Invalid("GitHub did not take this control server's address for the app's webhook (" + err.Error() + "). Nothing was changed; try again.")
	}
	// From here GitHub signs with the new secret: a failure to save says so,
	// and trying again repeats every step with another new secret.
	id, err := SaveApp(ctx, tx, box, Conversion{ID: info.ID, Slug: info.Slug, ClientID: info.ClientID, ClientSecret: in.ClientSecret,
		WebhookSecret: secret, PEM: strings.TrimSpace(in.PrivateKey), Owner: info.Owner}, o.base())
	if err != nil {
		return AppInfo{}, uuid.Nil, actions.Invalid(SaveFailedWords)
	}
	if _, err := tx.Exec(ctx, `update github_apps set taken_over_at = now(), hook_url = $2, hook_checked_at = now(), hook_error = '' where id = $1`, id, HookURL(o.PublicURL())); err != nil {
		return AppInfo{}, uuid.Nil, actions.Invalid(SaveFailedWords)
	}
	return info, id, nil
}

func registerTakeOver(reg *actions.Registry, box *secrets.Box, o Options) {
	reg.Register(actions.Definition{
		Name: "github.take_over", Risk: actions.RiskNeverAI, InstanceLevel: true,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			if !actions.Reauthed(ctx) {
				return actions.Result{}, actions.Invalid("Use an app you already have from Settings, GitHub: it asks for your password again.")
			}
			var in TakeOver
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			info, id, err := takeOver(ctx, tx, box, o, in)
			if err != nil {
				return actions.Result{}, err
			}
			return actions.Result{
				Output: map[string]any{"slug": info.Slug},
				Activity: activity.Entry{Summary: "Took over the GitHub app " + info.Slug + " (owner " + info.Owner.Login +
					"): its pushes now come to this control server. If another control server still used it, its pushes have stopped.", TargetKind: "github_app", TargetID: id.String()},
			}, nil
		},
	})
}
