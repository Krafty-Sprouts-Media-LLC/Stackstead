package backups

// The recovery kit (design, section 5): the backup key and the steps to
// restore without Stackstead. Showing it is for owners and is kept in
// Activity. The browser makes a one-time key pair and sends its public half;
// a helper wraps the backup key to it; only the browser opens it. The
// control server relays bytes it can't read.

import (
	"context"
	"encoding/base64"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/keywrap"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// KitText is the recovery kit without the key: the browser puts the key
// (64 hex characters, restic's password) where <YOUR KEY> stands.
func KitText(storages []Storage, ws uuid.UUID) string {
	var b strings.Builder
	b.WriteString("Stackstead backup recovery kit\n")
	b.WriteString("Workspace: " + ws.String() + "\n\n")
	b.WriteString("Keep this file somewhere other than Stackstead and its servers: a password manager, or a printed copy in a safe place.\n")
	b.WriteString("Anyone with it and a storage's keys can read your backups.\n\n")
	b.WriteString("Backup key (restic's password): <YOUR KEY>\n\n")
	b.WriteString("Where the backups are:\n")
	for _, s := range storages {
		repo := RepoFor(s, ws, "")
		fmt.Fprintf(&b, "  %s: %s\n    access key ID %s; the secret key is the one your storage provider gave you.\n", s.Name, repo.URL, s.AccessKeyID)
	}
	repo := "s3:https://YOUR-STORAGE/YOUR-BUCKET/stackstead/" + ws.String()
	if len(storages) > 0 {
		repo = RepoFor(storages[0], ws, "").URL
	}
	b.WriteString("\nTo restore by hand, install restic (https://restic.net), then on Linux or macOS:\n\n")
	if len(storages) > 0 && storages[0].Region != "" {
		fmt.Fprintf(&b, "  export AWS_DEFAULT_REGION=%s\n", storages[0].Region)
	}
	if len(storages) > 0 {
		fmt.Fprintf(&b, "  export AWS_ACCESS_KEY_ID=%s\n", storages[0].AccessKeyID)
	}
	b.WriteString("  export AWS_SECRET_ACCESS_KEY='the storage's secret key'\n")
	b.WriteString("  export RESTIC_PASSWORD='<YOUR KEY>'\n\n")
	fmt.Fprintf(&b, "  restic -r %s snapshots                          (every restore point)\n", repo)
	fmt.Fprintf(&b, "  restic -r %s snapshots --tag part:database      (only database dumps)\n", repo)
	fmt.Fprintf(&b, "  restic -r %s restore SNAPSHOT --target ./restored   (a service's files: its volumes)\n", repo)
	fmt.Fprintf(&b, "  restic -r %s dump SNAPSHOT database.dump > database.dump   (PostgreSQL; load it with pg_restore)\n", repo)
	fmt.Fprintf(&b, "  restic -r %s dump SNAPSHOT databases.tar | tar x   (PostgreSQL with more than one database; README.txt inside says how)\n", repo)
	fmt.Fprintf(&b, "  restic -r %s dump SNAPSHOT database.sql > database.sql   (MariaDB or MySQL; load it with mariadb or mysql, as root)\n", repo)
	fmt.Fprintf(&b, "  restic -r %s dump SNAPSHOT clickhouse.tar > clickhouse.tar   (ClickHouse; unpack it in its backups folder, then RESTORE)\n", repo)
	fmt.Fprintf(&b, "  restic -r %s dump SNAPSHOT database.rdb > dump.rdb   (Redis or Valkey; put it in its data folder)\n", repo)
	fmt.Fprintf(&b, "  restic -r %s dump SNAPSHOT settings.json > settings.json   (a service's settings and variables)\n", repo)
	b.WriteString("\nEach restore point is tagged service:ID and part:database, part:volumes or part:settings. Points kept for good are tagged keep.\n")
	return b.String()
}

func registerKitActions(reg *actions.Registry, d *Deps) {
	reg.Register(actions.Definition{
		Name: "backup.key.show", Risk: actions.RiskHigh, MinRole: tenancy.RoleOwner,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				PublicKey string `json:"publicKey"`
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			raw, err := base64.StdEncoding.DecodeString(in.PublicKey)
			if err != nil {
				raw, err = base64.RawURLEncoding.DecodeString(in.PublicKey)
			}
			if err != nil {
				return actions.Result{}, actions.Invalid("The page's one-time key is not valid. Reload and try again.")
			}
			if _, err := keywrap.ParsePublic(raw); err != nil {
				return actions.Result{}, actions.Invalid("The page's one-time key is not valid. Reload and try again.")
			}
			if ok, err := HasKey(ctx, tx, c.WorkspaceID); err != nil {
				return actions.Result{}, err
			} else if !ok {
				return actions.Result{}, actions.Invalid("There is no backup key yet: it is made when the first storage passes its test.")
			}
			gen, err := KeyGeneration(ctx, tx, c.WorkspaceID)
			if err != nil {
				return actions.Result{}, err
			}
			server, err := d.onlineHolder(ctx, tx, c.WorkspaceID, gen)
			if err != nil {
				return actions.Result{}, actions.Invalid(err.Error())
			}
			wrapped, err := d.WrappedFor(ctx, c.WorkspaceID, server, gen)
			if err != nil {
				return actions.Result{}, err
			}
			res, err := d.Jobs.RunJob(ctx, server, proto.Job{ID: uuid.NewString(), Kind: proto.JobKeyWrap, Timeout: keyJobTimeout,
				Backup: &proto.BackupJob{Wrapped: wrapped, WrapTo: [][]byte{raw}}}, nil)
			if err != nil {
				return actions.Result{}, actions.Invalid("Could not reach the server that holds the key: " + err.Error())
			}
			if !res.OK || res.Backup == nil || len(res.Backup.Wraps) != 1 {
				return actions.Result{}, actions.Invalid("The server could not share the key: " + res.Message)
			}
			storages, err := Storages(ctx, tx, c.WorkspaceID)
			if err != nil {
				return actions.Result{}, err
			}
			return actions.Result{Output: map[string]any{"wrapped": res.Backup.Wraps[0], "kit": KitText(storages, c.WorkspaceID)},
				Activity: activity.Entry{Summary: "Showed the backup recovery key", TargetKind: "workspace", TargetID: c.WorkspaceID.String()}}, nil
		},
	})
}
