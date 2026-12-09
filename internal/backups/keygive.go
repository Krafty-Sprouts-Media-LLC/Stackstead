package backups

// Giving a server the backup key from the recovery kit (#1629,
// docs/superpowers/specs/2026-12-08-backup-key-from-kit-design.md). A
// server that joins gets the key from one that holds it, both online
// (ShareKey). When no holder is online, or every holder is lost, the owner
// gives it from the recovery kit instead: the browser reads the key from
// the kit and wraps it to the waiting server's own public key, so the
// control server only ever sees that wrap. The server proves the key by
// opening every tested storage with it (open only: it never starts a store),
// and only then is the wrap kept.

import (
	"context"
	"encoding/base64"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"golang.org/x/mod/semver"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// helperOpensOnly says whether a helper of version runs a storage check
// open only (1.11.3): an older one would start a store in an empty bucket
// with whatever key it was given.
func helperOpensOnly(version string) bool {
	if version == "dev" {
		return true
	}
	v := version
	if !strings.HasPrefix(v, "v") {
		v = "v" + v
	}
	// "-0" so a 1.11.3 release candidate counts: a pre-release sorts below
	// its release, and the rcs carry open-only too.
	return semver.IsValid(v) && semver.Compare(v, "v1.11.3-0") >= 0
}

func registerKeyGive(reg *actions.Registry, d *Deps) {
	reg.Register(actions.Definition{
		Name: "backup.key.give", Risk: actions.RiskNeverAI, MinRole: tenancy.RoleOwner,
		Run: d.giveKey,
	})
}

// giveKey keeps, for one waiting server, the key the owner's browser read
// from the recovery kit and wrapped to that server, once the server has
// opened every tested storage with it.
func (d *Deps) giveKey(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
	if !reauthed(ctx) {
		return actions.Result{}, actions.Invalid("Enter your password again to give the backup key.")
	}
	var in struct {
		Server  uuid.UUID `json:"server"`
		Wrapped string    `json:"wrapped"`
	}
	if err := c.Decode(&in); err != nil {
		return actions.Result{}, err
	}
	wrapped, err := base64.StdEncoding.DecodeString(in.Wrapped)
	if err != nil || len(wrapped) == 0 {
		return actions.Result{}, actions.Invalid("The kit file could not be read. Upload your recovery kit.")
	}
	ws := c.WorkspaceID
	// Two owners giving at once wait for each other. "for no key update",
	// not "for update": the proofs below take minutes, and "for update"
	// would hold up every insert that points at the workspace (Activity,
	// backup runs, deploys) and with them the scheduler's tick for every
	// workspace. A key change starting meanwhile is caught by the second
	// check after the proofs. "nowait": a second give is refused at once
	// rather than holding a connection open for minutes behind the first.
	if _, err := tx.Exec(ctx, `select 1 from workspaces where id = $1 for no key update nowait`, ws); err != nil {
		var pe *pgconn.PgError
		if errors.As(err, &pe) && pe.Code == "55P03" {
			return actions.Result{}, actions.Invalid("The kit is being checked already. Wait for that to finish.")
		}
		return actions.Result{}, err
	}
	if err := d.keySteady(ctx, tx, ws); err != nil {
		return actions.Result{}, err
	}
	gen, err := KeyGeneration(ctx, tx, ws)
	if err != nil {
		return actions.Result{}, err
	}
	var name, version string
	err = tx.QueryRow(ctx, `select s.name, coalesce(s.agent_version, '') from servers s join helper_backup_keys k on k.server_id = s.id
		where s.id = $1 and s.workspace_id = $2 and s.removed_at is null`, in.Server, ws).Scan(&name, &version)
	if errors.Is(err, pgx.ErrNoRows) {
		return actions.Result{}, actions.Invalid("That server is not one of this workspace's, or its helper has not joined yet.")
	}
	if err != nil {
		return actions.Result{}, err
	}
	if _, err := wrapAt(ctx, tx, ws, in.Server, gen); err == nil {
		return actions.Result{}, actions.Invalid(name + " holds the backup key already.")
	} else if !errors.Is(err, ErrNoWrap) {
		return actions.Result{}, err
	}
	if holder, err := d.onlineHolder(ctx, tx, ws, gen); err == nil {
		var hn string
		_ = tx.QueryRow(ctx, `select name from servers where id = $1`, holder).Scan(&hn)
		return actions.Result{}, actions.Invalid(hn + " holds the backup key and is online: it gives it to " + name + " within a minute.")
	}
	if !d.online(in.Server) {
		return actions.Result{}, actions.Invalid(name + " must be online to check the kit.")
	}
	if !helperOpensOnly(version) {
		return actions.Result{}, actions.Invalid("Update " + name + "'s helper first: an older helper cannot check the kit safely.")
	}
	// Proof: every storage that passed its test opens with this key. A
	// storage never tested may hold no backups, so it proves nothing.
	storages, err := Storages(ctx, tx, ws)
	if err != nil {
		return actions.Result{}, err
	}
	var tested []Storage
	for _, s := range storages {
		if s.CheckedAt != nil && s.CheckError == "" {
			tested = append(tested, s)
		}
	}
	if len(tested) == 0 {
		return actions.Result{}, actions.Invalid("No storage has passed its test, so there is nothing to check the kit against.")
	}
	for _, s := range tested {
		secret, err := d.secretOf(s)
		if err != nil {
			return actions.Result{}, err
		}
		res, err := d.Jobs.RunJob(ctx, in.Server, proto.Job{ID: uuid.NewString(), Kind: proto.JobStorageCheck, Timeout: checkTimeout,
			Backup: &proto.BackupJob{Repo: RepoFor(s, ws, secret), Wrapped: wrapped, OpenOnly: true}}, nil)
		if err != nil {
			return actions.Result{}, actions.Invalid("Could not reach " + name + " to check the kit: " + err.Error())
		}
		if !res.OK {
			if strings.Contains(strings.ToLower(res.Message), "wrong password") || strings.Contains(strings.ToLower(res.Message), "no key found") {
				return actions.Result{}, actions.Invalid("This kit does not open your backups in " + s.Name + ". Use the newest recovery kit you saved.")
			}
			return actions.Result{}, actions.Invalid("Could not check the kit against " + s.Name + ": " + res.Message)
		}
	}
	// Checked again: a key change may have started, or ended, while the
	// storages were being opened (each statement reads what is committed).
	if err := d.keySteady(ctx, tx, ws); err != nil {
		return actions.Result{}, err
	}
	if now, err := KeyGeneration(ctx, tx, ws); err != nil {
		return actions.Result{}, err
	} else if now != gen {
		return actions.Result{}, actions.Invalid("The backup key changed while the kit was being checked. Use the newest recovery kit you saved.")
	}
	tag, err := tx.Exec(ctx, `insert into backup_key_wraps (workspace_id, server_id, generation, wrapped) values ($1, $2, $3, $4)
		on conflict do nothing`, ws, in.Server, gen, wrapped)
	if err != nil {
		return actions.Result{}, err
	}
	if tag.RowsAffected() == 0 {
		return actions.Result{}, actions.Invalid(name + " holds the backup key already.")
	}
	d.keyGiven(ctx, ws, gen, []helperKey{{server: in.Server}})
	if d.kick != nil {
		d.kick()
	}
	return actions.Result{Output: map[string]any{"ok": true},
		Activity: activity.Entry{Summary: "Gave " + name + " the backup key from the recovery kit. Its backups start within a minute.", TargetKind: "server", TargetID: in.Server.String()}}, nil
}

// keySteady refuses while a backup key change is open.
func (d *Deps) keySteady(ctx context.Context, tx pgx.Tx, ws uuid.UUID) error {
	var changing bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from backup_key_changes c where c.workspace_id = $1 and c.`+keyOpen+`)`, ws).Scan(&changing); err != nil {
		return err
	}
	if changing {
		return actions.Invalid("A backup key change is going on. Finish or cancel it first.")
	}
	return nil
}
