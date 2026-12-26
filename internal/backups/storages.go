package backups

// Storages (design, section 7): S3-compatible buckets, saved with their
// secret key sealed, tested on a helper before use. The first storage that
// passes its test brings the default policy, attached to every service.

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// checkTimeout bounds a storage test.
const checkTimeout = 2 * time.Minute

// The default policy (design, 6.1).
const (
	defaultPolicyName = "Daily"
	defaultPolicyAt   = "03:00"
)

var bucketName = regexp.MustCompile(`^[a-z0-9][a-z0-9.\-]{1,61}[a-z0-9]$`)

// storageAAD seals a storage's secret key to that storage.
func storageAAD(id uuid.UUID) string { return "backup-storage:" + id.String() }

// RepoFor is a storage's restic repository for a workspace, with its secret.
func RepoFor(s Storage, ws uuid.UUID, secret string) proto.Repo {
	ep := strings.TrimRight(s.Endpoint, "/")
	if !strings.HasPrefix(ep, "http://") && !strings.HasPrefix(ep, "https://") {
		ep = "https://" + ep
	}
	parts := []string{ep, s.Bucket}
	if p := strings.Trim(s.Prefix, "/"); p != "" {
		parts = append(parts, p)
	}
	tail := "platform"
	if ws != uuid.Nil {
		tail = ws.String()
	}
	parts = append(parts, "stackstead", tail)
	return proto.Repo{URL: "s3:" + strings.Join(parts, "/"), Region: s.Region, AccessKeyID: s.AccessKeyID, SecretKey: secret}
}

// StorageSecret opens a storage's sealed secret key with box (a rehearsal
// of a rebuild, #1307, proves the restored key opens it).
func StorageSecret(box *secrets.Box, s Storage) (string, error) {
	b, err := box.Open(s.SecretSealed, storageAAD(s.ID))
	if err != nil {
		return "", errors.New("the storage's secret key could not be opened")
	}
	return string(b), nil
}

// secretOf opens a storage's sealed secret key.
func (d *Deps) secretOf(s Storage) (string, error) {
	b, err := d.Box.Open(s.SecretSealed, storageAAD(s.ID))
	if err != nil {
		return "", errors.New("the storage's secret key could not be opened; save it again")
	}
	return string(b), nil
}

// PartsFor is what a service backs up by default: a database its dump and
// settings; an app whatever volumes it has at each run, and its settings.
// The migration that attaches new services (00020) says the same.
func PartsFor(ctx context.Context, q db.Querier, serviceID uuid.UUID) ([]string, error) {
	var kind string
	if err := q.QueryRow(ctx, `select kind from services where id = $1`, serviceID).Scan(&kind); err != nil {
		return nil, err
	}
	return partsOfKind(kind), nil
}

// partsOfKind is the parts a kind of service can back up.
// PartsOf are the parts of a service of kind that a backup can hold.
func PartsOf(kind string) []string { return partsOfKind(kind) }

func partsOfKind(kind string) []string {
	if kind == "database" {
		return []string{PartDatabase, PartSettings}
	}
	return []string{PartVolumes, PartSettings}
}

// DefaultPolicy is a workspace's default policy, or nil before its first
// storage passed a test.
func DefaultPolicy(ctx context.Context, q db.Querier, ws uuid.UUID) (*Policy, error) {
	p, err := scanPolicy(q.QueryRow(ctx, `select `+policyCols+` from backup_policies p where p.workspace_id = $1 and p.is_default`, ws))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

// makeDefault makes the default policy with a storage and attaches it to
// every service of the workspace that follows no policy.
func makeDefault(ctx context.Context, q db.Querier, ws, storage uuid.UUID) error {
	p := Policy{WorkspaceID: ws, Name: defaultPolicyName, Every: "day", At: defaultPolicyAt, KeepDaily: 7, KeepWeekly: 4, KeepMonthly: 6,
		StorageIDs: []uuid.UUID{storage}, IsDefault: true}
	if err := SavePolicy(ctx, q, &p); err != nil {
		return err
	}
	rows, err := q.Query(ctx, `select id from services s where workspace_id = $1 and restore_of is null
		and not exists (select 1 from service_backup b where b.service_id = s.id)`, ws)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return err
	}
	for _, id := range ids {
		parts, err := PartsFor(ctx, q, id)
		if err != nil {
			return err
		}
		if err := Attach(ctx, q, Attachment{ServiceID: id, PolicyID: p.ID, Parts: parts}); err != nil {
			return err
		}
	}
	return nil
}

type storageInput struct {
	ID          *uuid.UUID `json:"id"`
	Name        string     `json:"name"`
	Endpoint    string     `json:"endpoint"`
	Bucket      string     `json:"bucket"`
	Region      string     `json:"region"`
	Prefix      string     `json:"prefix"`
	AccessKeyID string     `json:"accessKeyId"`
	SecretKey   string     `json:"secretKey"`
	LimitGB     *float64   `json:"limitGb"`
}

func (in *storageInput) check() error {
	in.Name, in.Endpoint, in.Bucket = strings.TrimSpace(in.Name), strings.TrimSpace(in.Endpoint), strings.TrimSpace(in.Bucket)
	in.Region, in.Prefix, in.AccessKeyID = strings.TrimSpace(in.Region), strings.Trim(strings.TrimSpace(in.Prefix), "/"), strings.TrimSpace(in.AccessKeyID)
	switch {
	case in.Name == "" || len(in.Name) > 60:
		return actions.Invalid("Give the storage a name of up to 60 characters.")
	case in.Endpoint == "" || strings.ContainsAny(in.Endpoint, " \t"):
		return actions.Invalid("Enter the storage's address, for example s3.eu-central-003.backblazeb2.com.")
	case !bucketName.MatchString(in.Bucket):
		return actions.Invalid("Enter the bucket's name: 3 to 63 lowercase letters, numbers, dots or dashes.")
	case in.AccessKeyID == "":
		return actions.Invalid("Enter the access key ID the storage gave you.")
	case in.LimitGB != nil && (*in.LimitGB <= 0 || *in.LimitGB > 1e6):
		return actions.Invalid("A size limit is a number of GB above 0, or leave it empty.")
	}
	return nil
}

// RegisterActions adds the backups actions.
func RegisterActions(reg *actions.Registry, d *Deps) {
	registerPolicyActions(reg)
	registerRunActions(reg, d)
	registerKitActions(reg, d)
	registerRestoreActions(reg, d)
	registerApplyActions(reg, d)
	registerTestActions(reg)
	registerMomentActions(reg, d)
	registerDeletedActions(reg, d)
	registerKeyChangeActions(reg, d)
	registerKeyGive(reg, d)
	registerMoveActions(reg, d)
	reg.Register(actions.Definition{
		Name: "backup.storage.save", Risk: actions.RiskMedium, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in storageInput
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			if err := in.check(); err != nil {
				return actions.Result{}, err
			}
			// During a key change the new key must reach every storage
			// there is, and only those (#251).
			changing, err := keyChanging(ctx, tx, c.WorkspaceID)
			if err != nil {
				return actions.Result{}, err
			}
			if changing && in.ID == nil {
				return actions.Result{}, ErrKeyChanging
			}
			s := Storage{WorkspaceID: c.WorkspaceID}
			if in.ID != nil {
				old, err := GetStorage(ctx, tx, c.WorkspaceID, *in.ID)
				if err != nil {
					return actions.Result{}, err
				}
				s = old
			} else {
				s.ID = uuid.Must(uuid.NewV7())
				if in.SecretKey == "" {
					return actions.Result{}, actions.Invalid("Enter the secret key the storage gave you.")
				}
			}
			changed := s.Endpoint != in.Endpoint || s.Bucket != in.Bucket || s.Prefix != in.Prefix || s.AccessKeyID != in.AccessKeyID || in.SecretKey != ""
			if changing && (s.Endpoint != in.Endpoint || s.Bucket != in.Bucket || s.Prefix != in.Prefix) {
				return actions.Result{}, ErrKeyChanging
			}
			// Two storages on one bucket and folder would each prune the other's
			// backups (#1678). The lock makes two saves at once take turns.
			if _, err := tx.Exec(ctx, `select pg_advisory_xact_lock(hashtext('backup-storages:' || $1::text))`, c.WorkspaceID); err != nil {
				return actions.Result{}, err
			}
			if other, err := samePlace(ctx, tx, c.WorkspaceID, s.ID, in.Endpoint, in.Bucket, in.Prefix); err != nil {
				return actions.Result{}, err
			} else if other != "" {
				return actions.Result{}, actions.Invalid(other + " already uses this bucket and folder. Edit it instead of adding it again.")
			}
			// Its restore points so far stay where they were: the reconcile
			// never judges them by a listing of the new place (#1217). New
			// keys count too: a bucket of the same name may be another
			// account's.
			moved := in.ID != nil && changed
			s.Name, s.Endpoint, s.Bucket, s.Region, s.Prefix, s.AccessKeyID = in.Name, in.Endpoint, in.Bucket, in.Region, in.Prefix, in.AccessKeyID
			if in.SecretKey != "" {
				sealed, err := d.Box.Seal([]byte(in.SecretKey), storageAAD(s.ID))
				if err != nil {
					return actions.Result{}, err
				}
				s.SecretSealed = sealed
			}
			s.LimitBytes = nil
			if in.LimitGB != nil {
				b := int64(*in.LimitGB * (1 << 30))
				s.LimitBytes = &b
			}
			if changed {
				// Where it points changed, so it must pass a test again.
				s.CheckedAt, s.CheckError = nil, ""
				s.ExpiryState, s.ExpiryNote = "", ""
			}
			if err := SaveStorage(ctx, tx, &s); err != nil {
				return actions.Result{}, err
			}
			if moved {
				if _, err := tx.Exec(ctx, `update backup_storages set located_at = $2 where id = $1`, s.ID, d.now()); err != nil {
					return actions.Result{}, err
				}
			}
			return actions.Result{Output: map[string]any{"id": s.ID},
				Activity: activity.Entry{Summary: "Saved the backup storage " + s.Name, TargetKind: "backup-storage", TargetID: s.ID.String()}}, nil
		},
	})

	reg.Register(actions.Definition{
		Name: "backup.storage.test", Risk: actions.RiskSafe, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				ID uuid.UUID `json:"id"`
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			s, err := GetStorage(ctx, tx, c.WorkspaceID, in.ID)
			if err != nil {
				return actions.Result{}, err
			}
			used, expiry, why := d.check(ctx, tx, c.WorkspaceID, s)
			if why != "" {
				s.CheckError = why
				if err := SaveStorage(ctx, tx, &s); err != nil {
					return actions.Result{}, err
				}
				return actions.Result{Output: map[string]any{"ok": false, "message": why},
					Activity: activity.Entry{Summary: "Tested the backup storage " + s.Name + ": " + why, TargetKind: "backup-storage", TargetID: s.ID.String()}}, nil
			}
			now := d.now()
			s.CheckedAt, s.CheckError, s.UsedBytes = &now, "", used
			s.SetExpiry(expiry)
			if err := SaveStorage(ctx, tx, &s); err != nil {
				return actions.Result{}, err
			}
			def, err := DefaultPolicy(ctx, tx, c.WorkspaceID)
			if err != nil {
				return actions.Result{}, err
			}
			summary := "Tested the backup storage " + s.Name + ": it works"
			if def == nil {
				if err := makeDefault(ctx, tx, c.WorkspaceID, s.ID); err != nil {
					return actions.Result{}, err
				}
				summary += ". Every service now backs up daily to it (the Daily policy)."
			}
			out := map[string]any{"ok": true, "usedBytes": used}
			if s.ExpiryNote != "" {
				// A warning, not a failure: the storage works today, and the
				// person decides about the rule (#777).
				out["warning"], out["expiry"] = s.ExpiryNote, s.ExpiryState
				summary += ". Warning: " + s.ExpiryNote
			}
			return actions.Result{Output: out,
				Activity: activity.Entry{Summary: summary, TargetKind: "backup-storage", TargetID: s.ID.String()}}, nil
		},
	})

	reg.Register(actions.Definition{
		Name: "backup.storage.delete", Risk: actions.RiskHigh, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				ID uuid.UUID `json:"id"`
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			if changing, err := keyChanging(ctx, tx, c.WorkspaceID); err != nil {
				return actions.Result{}, err
			} else if changing {
				return actions.Result{}, ErrKeyChanging
			}
			s, err := GetStorage(ctx, tx, c.WorkspaceID, in.ID)
			if err != nil {
				return actions.Result{}, err
			}
			var policy string
			err = tx.QueryRow(ctx, `select p.name from backup_policy_storages ps join backup_policies p on p.id = ps.policy_id
				where ps.storage_id = $1 order by p.name limit 1`, s.ID).Scan(&policy)
			if err == nil {
				return actions.Result{}, actions.Invalid(fmt.Sprintf("The policy %s keeps backups in %s. Choose another storage for it first.", policy, s.Name))
			}
			if !errors.Is(err, pgx.ErrNoRows) {
				return actions.Result{}, err
			}
			if _, err := tx.Exec(ctx, `delete from backup_storages where id = $1`, s.ID); err != nil {
				return actions.Result{}, err
			}
			return actions.Result{Output: map[string]any{"ok": true},
				Activity: activity.Entry{Summary: "Removed the backup storage " + s.Name + ". The backups already in the bucket stay there.", TargetKind: "backup-storage", TargetID: s.ID.String()}}, nil
		},
	})
}

// SetExpiry keeps what a test found about the bucket's expiry rules on the
// storage: the state and the sentence the dashboard shows (#777).
func (s *Storage) SetExpiry(e *proto.ExpiryCheck) {
	s.ExpiryState, s.ExpiryNote = ExpiryNote(e)
}

// ExpiryNote turns a helper's reading of the bucket's lifecycle rules into the
// state kept on the storage and the sentence for it. "none" has no sentence;
// an older helper that did not read the rules leaves both empty.
func ExpiryNote(e *proto.ExpiryCheck) (state, note string) {
	if e == nil {
		return "", ""
	}
	prefix := e.Prefix
	if prefix == "" {
		prefix = "stackstead/"
	}
	switch e.State {
	case proto.ExpiryRules:
		return e.State, fmt.Sprintf("A rule on the bucket (%s) expires, deletes or archives objects under %s. Backups made here are at risk: once their files are removed or archived, the restore points that need them cannot be restored. Remove the rule, or limit it so it leaves %s alone, then test the storage again.",
			strings.Join(e.Rules, ", "), prefix, prefix)
	case proto.ExpiryUnchecked:
		why := ""
		if e.Reason != "" {
			why = " (" + e.Reason + ")"
		}
		hint := ""
		if e.Hint != "" {
			hint = " " + e.Hint
		}
		return e.State, "Could not check expiry rules: check by hand that nothing deletes " + prefix + why + "." + hint
	}
	return proto.ExpiryNone, ""
}

// check makes the key if needed and tests a storage on a helper. why is the
// reason it failed, for people, or empty.
func (d *Deps) check(ctx context.Context, q db.Querier, ws uuid.UUID, s Storage) (used int64, expiry *proto.ExpiryCheck, why string) {
	if err := d.EnsureKey(ctx, q, ws); err != nil {
		return 0, nil, err.Error()
	}
	// The current generation: a storage added after a key change is set up
	// (restic init) with the key in use, never a retired one (#251).
	gen, err := KeyGeneration(ctx, q, ws)
	if err != nil {
		return 0, nil, err.Error()
	}
	server, err := d.onlineHolder(ctx, q, ws, gen)
	if err != nil {
		return 0, nil, err.Error()
	}
	wrapped, err := wrapAt(ctx, q, ws, server, gen)
	if err != nil {
		return 0, nil, ErrNoWrap.Error()
	}
	secret, err := d.secretOf(s)
	if err != nil {
		return 0, nil, err.Error()
	}
	res, err := d.Jobs.RunJob(ctx, server, proto.Job{ID: uuid.NewString(), Kind: proto.JobStorageCheck, Timeout: checkTimeout,
		Backup: &proto.BackupJob{Repo: RepoFor(s, ws, secret), Wrapped: wrapped}}, nil)
	if err != nil {
		return 0, nil, "Could not reach the server to test the storage: " + err.Error()
	}
	if !res.OK {
		return 0, nil, res.Message
	}
	if res.Backup != nil {
		used, expiry = res.Backup.RepoBytes, res.Backup.Expiry
		if expiry != nil && expiry.State == proto.ExpiryUnchecked {
			// So the owner can see what the provider really answered (#1036).
			d.logf("storage %s (%s): expiry rules not read: %s; provider said: %s", s.Name, s.Endpoint, expiry.Reason, expiry.Detail)
		}
	}
	return used, expiry, ""
}

// placeKey is where a storage keeps backups, spelled one way: the endpoint
// without scheme, case or trailing slash, the bucket, and the folder.
func placeKey(endpoint, bucket, prefix string) string {
	e := strings.ToLower(strings.TrimSpace(endpoint))
	e = strings.TrimPrefix(strings.TrimPrefix(e, "https://"), "http://")
	return strings.TrimRight(e, "/") + "|" + strings.ToLower(strings.TrimSpace(bucket)) + "|" + strings.Trim(strings.TrimSpace(prefix), "/")
}

// samePlace names another storage of workspace ws that keeps backups where
// endpoint, bucket and prefix point, or "" when there is none.
func samePlace(ctx context.Context, q db.Querier, ws, self uuid.UUID, endpoint, bucket, prefix string) (string, error) {
	rows, err := q.Query(ctx, `select name, endpoint, bucket, prefix from backup_storages where workspace_id = $1 and id <> $2`, ws, self)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	want := placeKey(endpoint, bucket, prefix)
	for rows.Next() {
		var name, e, b, p string
		if err := rows.Scan(&name, &e, &b, &p); err != nil {
			return "", err
		}
		if placeKey(e, b, p) == want {
			return name, nil
		}
	}
	return "", rows.Err()
}
