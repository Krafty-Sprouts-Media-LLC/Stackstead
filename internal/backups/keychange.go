package backups

// Changing a workspace's backup key (#251 part 2,
// docs/superpowers/specs/2026-12-04-change-backup-key-design.md). This
// changes the password every storage opens with, never a restore point:
//
//  1. making: a helper makes the new key, generation n+1, wrapped to every
//     server at once (offline ones too) and to the owner's browser, which
//     saves it as the new kit;
//  2. the owner uploads that kit file again, and a helper checks it holds
//     the new key: the control server never sees it;
//  3. adding: each storage gets the new key beside the current one;
//  4. proving: each storage is opened with the new key alone, and the
//     newest point of each part is read back with it;
//  5. switching: backups pause, the current generation becomes n+1, and
//     each database that keeps every change sends to a new place written
//     with the new key (its old generation of changes ends there), then
//     takes a base backup there; backups resume;
//  5b. platform: a control server backup taken after the switch must
//     succeed, so a restored control server has the new key.
//
// Removing the old key from every storage (step 6) comes after 5b and is
// built in the next part. Every step can run again safely: a control
// server that restarts resumes from what backup_key_changes records. Until
// step 4 has passed everywhere, Cancel takes the new key out of each
// storage again, and nothing was ever removed.

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/bucketrules"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/keywrap"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/notify"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// A key change's states.
const (
	KeyMaking     = "making"
	KeyAdding     = "adding"
	KeyProving    = "proving"
	KeySwitching  = "switching"
	KeyPlatform   = "platform"
	KeyRemoving   = "removing"
	KeyDone       = "done"
	KeyCancelling = "cancelling"
	KeyCancelled  = "cancelled"
	KeyFailed     = "failed"
)

// GenStartKey and GenEndKey: a generation of changes ended, and the next
// started, because the backup key changed.
const (
	GenStartKey = "key"
	GenEndKey   = "key"
)

// How a key change waits.
const (
	// keyRetryGap is how long a storage that did not answer waits before
	// it is tried again.
	keyRetryGap = 10 * time.Minute
	// keyDownTell is how long a storage may not answer before the owners
	// are told (a notice only: nothing goes on by itself).
	keyDownTell = 24 * time.Hour
	// platformAskGap is how often a control server backup is asked for
	// while step 5b waits for one.
	platformAskGap = time.Hour
	// keyAddTimeout bounds adding or removing a key in one storage.
	keyAddTimeout = 10 * time.Minute
)

// keyOpen is SQL true for a change that has not ended.
const keyOpen = `state not in ('done', 'cancelled', 'failed')`

// ErrKeyChanging refuses what a key change does not allow meanwhile.
var ErrKeyChanging = actions.Invalid("Finish or cancel the key change first.")

// errPlatformOff is the refusal to start while the control server's own
// backup is off (owner, 2026-12-04, "Refuse to start").
var errPlatformOff = actions.Invalid("Changing the key needs the control server's own backup, so a restore of the control server has the new key. An instance admin turns it on in Control server settings, Backup.")

// reauthKey marks a call whose person gave their password (and code)
// again, in the handler, just before it (#251, as #36).
type reauthKey struct{}

// WithReauth marks ctx as carrying a call whose person signed in again.
func WithReauth(ctx context.Context) context.Context {
	return context.WithValue(ctx, reauthKey{}, true)
}

func reauthed(ctx context.Context) bool { ok, _ := ctx.Value(reauthKey{}).(bool); return ok }

// keyChanging reports whether workspace ws has a key change going on.
func keyChanging(ctx context.Context, q db.Querier, ws uuid.UUID) (bool, error) {
	var ok bool
	err := q.QueryRow(ctx, `select exists (select 1 from backup_key_changes where workspace_id = $1 and `+keyOpen+`)`, ws).Scan(&ok)
	return ok, err
}

// keySwitching is SQL true when workspace ws (an expression) is in a key
// change's switch: backups wait then (owner, Q2: they pause only here).
func keySwitching(ws string) string {
	return `exists (select 1 from backup_key_changes kc where kc.workspace_id = ` + ws + ` and kc.state = 'switching')`
}

// keyChangeGenerations is the SQL of the new generation of a change going
// on in workspace ws (an expression): wrapped to every server while it
// goes on, cancelling included, so a server that joins meanwhile gets both.
func keyChangeGenerations(ws string) string {
	return `select c.to_generation from backup_key_changes c where c.workspace_id = ` + ws + ` and c.` + keyOpen
}

// KeyChange is a key change as the page shows it.
type KeyChange struct {
	ID             uuid.UUID          `json:"id"`
	State          string             `json:"state"`
	FromGeneration int                `json:"fromGeneration"`
	ToGeneration   int                `json:"toGeneration"`
	StartedBy      string             `json:"startedBy"`
	RotateAccess   bool               `json:"rotateAccess"`
	StartedAt      time.Time          `json:"startedAt"`
	SavedAt        *time.Time         `json:"savedAt"`
	SwitchedAt     *time.Time         `json:"switchedAt"`
	PlatformAt     *time.Time         `json:"platformAt"`
	FinishedAt     *time.Time         `json:"finishedAt"`
	Message        string             `json:"message"`
	FailedReason   string             `json:"failedReason,omitempty"`
	Cancellable    bool               `json:"cancellable"`
	Storages       []KeyChangeStorage `json:"storages"`
	Databases      []KeyChangeDB      `json:"databases"`

	wsID uuid.UUID
}

// KeyChangeStorage is one storage's part of a change.
type KeyChangeStorage struct {
	ID        uuid.UUID  `json:"id"`
	Name      string     `json:"name"`
	Status    string     `json:"status"`
	Proof     string     `json:"proof,omitempty"`
	Removed   bool       `json:"newRemoved"`
	LastError string     `json:"lastError,omitempty"`
	LastTryAt *time.Time `json:"lastTryAt"`
	DownSince *time.Time `json:"downSince"`
	// Waiting says, for people, what this storage waits for.
	Waiting string `json:"waiting,omitempty"`
}

// KeyChangeDB is one database's switch.
type KeyChangeDB struct {
	ServiceID  uuid.UUID  `json:"serviceId"`
	Name       string     `json:"name"`
	SwitchedAt time.Time  `json:"switchedAt"`
	BaseAt     *time.Time `json:"baseAt"`
}

const keyChangeCols = `c.id, c.workspace_id, c.state, c.from_generation, c.to_generation, c.started_by_label, c.rotate_access, c.started_at, c.saved_at,
	c.switched_at, c.platform_at, c.finished_at, c.message, c.failed_reason`

func scanKeyChange(r pgx.Row) (KeyChange, error) {
	var c KeyChange
	err := r.Scan(&c.ID, &c.wsID, &c.State, &c.FromGeneration, &c.ToGeneration, &c.StartedBy, &c.RotateAccess, &c.StartedAt, &c.SavedAt,
		&c.SwitchedAt, &c.PlatformAt, &c.FinishedAt, &c.Message, &c.FailedReason)
	c.Cancellable = c.State == KeyMaking || c.State == KeyAdding || c.State == KeyProving
	return c, err
}

// LatestKeyChange is the workspace's change going on, else its newest, or
// nil when it never changed its key.
func LatestKeyChange(ctx context.Context, q db.Querier, ws uuid.UUID) (*KeyChange, error) {
	c, err := scanKeyChange(q.QueryRow(ctx, `select `+keyChangeCols+` from backup_key_changes c where c.workspace_id = $1
		order by (c.`+keyOpen+`) desc, c.started_at desc limit 1`, ws))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	rows, err := q.Query(ctx, `select storage_id, name, status, proof, new_removed, last_error, last_try_at, down_since
		from backup_key_change_storages where change_id = $1 order by name, storage_id`, c.ID)
	if err != nil {
		return nil, err
	}
	if c.Storages, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (KeyChangeStorage, error) {
		var s KeyChangeStorage
		err := r.Scan(&s.ID, &s.Name, &s.Status, &s.Proof, &s.Removed, &s.LastError, &s.LastTryAt, &s.DownSince)
		if err == nil && s.LastError != "" && s.LastTryAt != nil {
			s.Waiting = fmt.Sprintf("Waiting for %s: it did not answer at %s. Trying again every 10 minutes.", s.Name, s.LastTryAt.UTC().Format("15:04"))
		}
		return s, err
	}); err != nil {
		return nil, err
	}
	rows, err = q.Query(ctx, `select d.service_id, coalesce(s.name, ''), d.switched_at, d.base_at from backup_key_change_databases d
		left join services s on s.id = d.service_id where d.change_id = $1 order by s.name, d.service_id`, c.ID)
	if err != nil {
		return nil, err
	}
	if c.Databases, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (KeyChangeDB, error) {
		var x KeyChangeDB
		return x, r.Scan(&x.ServiceID, &x.Name, &x.SwitchedAt, &x.BaseAt)
	}); err != nil {
		return nil, err
	}
	return &c, nil
}

// platformBackupOn reports whether the control server's own backup is on.
func platformBackupOn(ctx context.Context, q db.Querier) (bool, error) {
	var on bool
	err := q.QueryRow(ctx, `select coalesce((select enabled and storage_id is not null and key_sealed is not null
		from instance_backup where id = 1), false)`).Scan(&on)
	return on, err
}

// highestKeyGeneration is one storage's highest key generation in its
// bucket (bucketrules.HighestKeyGeneration unless a test swaps it).
func (d *Deps) highestKeyGeneration(ctx context.Context, repo proto.Repo) (int, error) {
	if d.HighestKeyGen != nil {
		return d.HighestKeyGen(ctx, repo)
	}
	lctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	return bucketrules.HighestKeyGeneration(lctx, repo)
}

// nextKeyGeneration is one more than the highest generation the workspace
// has used anywhere: its records, and every storage's point-in-time
// prefixes. A storage that does not answer holds the start back.
func (d *Deps) nextKeyGeneration(ctx context.Context, q db.Querier, ws uuid.UUID, storages []Storage) (int, error) {
	var highest int
	if err := q.QueryRow(ctx, `select greatest(x.backup_key_generation, coalesce(x.backup_key_earlier, 1),
			coalesce((select max(generation) from backup_key_wraps w where w.workspace_id = x.id), 1),
			coalesce((select max(to_generation) from backup_key_changes c where c.workspace_id = x.id), 1),
			coalesce((select max(`+prefixKeyGen("g.prefix")+`) from pitr_generations g where g.workspace_id = x.id), 1))
		from workspaces x where x.id = $1`, ws).Scan(&highest); err != nil {
		return 0, err
	}
	for _, s := range storages {
		secret, err := d.secretOf(s)
		if err != nil {
			return 0, actions.Invalid(fmt.Sprintf("%s: %s", s.Name, sentence(err)))
		}
		n, err := d.highestKeyGeneration(ctx, RepoFor(s, ws, secret))
		if err != nil {
			return 0, actions.Invalid(fmt.Sprintf("Waiting for %s: it did not answer (%s). Nothing changed; start again when it answers.", s.Name, sentence(err)))
		}
		highest = max(highest, n)
	}
	return highest + 1, nil
}

// onlineHolderOf is a server of ws that is online and holds a wrap of
// every one of gens.
func (d *Deps) onlineHolderOf(ctx context.Context, q db.Querier, ws uuid.UUID, gens ...int) (uuid.UUID, error) {
	var common map[uuid.UUID]bool
	var order []uuid.UUID
	for i, g := range gens {
		hs, err := holders(ctx, q, ws, g)
		if err != nil {
			return uuid.Nil, err
		}
		next := map[uuid.UUID]bool{}
		for _, s := range hs {
			if i == 0 || common[s] {
				next[s] = true
				if i == 0 {
					order = append(order, s)
				}
			}
		}
		common = next
	}
	for _, s := range order {
		if common[s] && d.online(s) {
			return s, nil
		}
	}
	return uuid.Nil, errNoHolder
}

// tellOwners queues a notice to the workspace's owners, when one is set.
func (d *Deps) tellOwners(ctx context.Context, q db.Querier, ws uuid.UUID, m notify.Message) error {
	if d.TellOwners == nil {
		return nil
	}
	return d.TellOwners(ctx, q, ws, m)
}

// keyActivity records a step of a change in the workspace's Activity, as
// Stackstead.
func keyActivity(ctx context.Context, q db.Querier, ws, change uuid.UUID, summary string) error {
	return activity.Insert(ctx, q, activity.Entry{WorkspaceID: &ws, ActorKind: "system", ActorLabel: "Stackstead",
		Action: "backup.key.change", TargetKind: "backup-key-change", TargetID: change.String(), Summary: summary})
}

// ChangeKitText is the new kit of a change: the usual kit, and what the
// previous kit is still for.
func ChangeKitText(storages []Storage, ws uuid.UUID, gen int, started time.Time) string {
	var b strings.Builder
	b.WriteString(KitText(storages, ws))
	fmt.Fprintf(&b, "\nThis kit holds the new key (generation %d) of the key change started at %s.\n", gen, started.UTC().Format("15:04 UTC on 2 January 2006"))
	b.WriteString("Until the change finishes, your previous kit still opens these backups. After it finishes, only this kit does.\n")
	b.WriteString("To go back by hand to a second before the change, use your previous kit, until Stackstead says the earlier key is no longer needed (7 days after the change, at the latest after every database's first base backup with the new key).\n")
	return b.String()
}

func registerKeyChangeActions(reg *actions.Registry, d *Deps) {
	reg.Register(actions.Definition{
		Name: "backup.key.change.start", Risk: actions.RiskNeverAI, MinRole: tenancy.RoleOwner,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			return d.startKeyChange(ctx, tx, c)
		},
	})
	reg.Register(actions.Definition{
		Name: "backup.key.change.confirm", Risk: actions.RiskNeverAI, MinRole: tenancy.RoleOwner,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			return d.confirmKeyChange(ctx, tx, c)
		},
	})
	reg.Register(actions.Definition{
		Name: "backup.key.change.cancel", Risk: actions.RiskNeverAI, MinRole: tenancy.RoleOwner,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			return d.cancelKeyChange(ctx, tx, c)
		},
	})
}

// rotation is a storage's new access keys, when someone may also have
// read the storage.
type rotation struct {
	ID          uuid.UUID `json:"id"`
	AccessKeyID string    `json:"accessKeyId"`
	SecretKey   string    `json:"secretKey"`
}

func parsePublic(in string) ([]byte, error) {
	raw, err := base64.StdEncoding.DecodeString(in)
	if err != nil {
		raw, err = base64.RawURLEncoding.DecodeString(in)
	}
	if err != nil {
		return nil, err
	}
	if _, err := keywrap.ParsePublic(raw); err != nil {
		return nil, err
	}
	return raw, nil
}

// startKeyChange is step 1: checks, the new access keys when asked, and
// the new key, wrapped to every server and to the owner's browser.
func (d *Deps) startKeyChange(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
	if !reauthed(ctx) {
		return actions.Result{}, actions.Invalid("Enter your password again to change the key.")
	}
	var in struct {
		PublicKey    string     `json:"publicKey"`
		RotateAccess bool       `json:"rotateAccess"`
		Rotate       []rotation `json:"rotate"`
	}
	if err := c.Decode(&in); err != nil {
		return actions.Result{}, err
	}
	browser, err := parsePublic(in.PublicKey)
	if err != nil {
		return actions.Result{}, actions.Invalid("The page's one-time key is not valid. Reload and try again.")
	}
	ws := c.WorkspaceID
	if ok, err := HasKey(ctx, tx, ws); err != nil {
		return actions.Result{}, err
	} else if !ok {
		return actions.Result{}, actions.Invalid("There is no backup key yet: it is made when the first storage passes its test.")
	}
	if busy, err := keyChanging(ctx, tx, ws); err != nil {
		return actions.Result{}, err
	} else if busy {
		return actions.Result{}, actions.Invalid("A key change is already going on. Finish or cancel it first.")
	}
	if on, err := platformBackupOn(ctx, tx); err != nil {
		return actions.Result{}, err
	} else if !on {
		return actions.Result{}, errPlatformOff
	}
	// One earlier key at a time: the last change's is kept, wrapped to
	// helpers, until no point-in-time archive needs it.
	var keptUntil *time.Time
	var kept bool
	if err := tx.QueryRow(ctx, `select backup_key_earlier is not null and (backup_key_earlier_until is null or backup_key_earlier_until > $2),
		backup_key_earlier_until from workspaces where id = $1`, ws, d.now()).Scan(&kept, &keptUntil); err != nil {
		return actions.Result{}, err
	}
	if kept {
		msg := "The key from the last change is still needed to go back to a second before it. Start the next change once it is no longer needed"
		if keptUntil != nil {
			msg += ", after " + keptUntil.UTC().Format("2 January 15:04 UTC")
		}
		return actions.Result{}, actions.Invalid(msg + ".")
	}
	from, err := KeyGeneration(ctx, tx, ws)
	if err != nil {
		return actions.Result{}, err
	}
	storages, err := Storages(ctx, tx, ws)
	if err != nil {
		return actions.Result{}, err
	}
	now := d.now()
	// New access keys first, each checked with a list before anything else.
	if in.RotateAccess {
		given := map[uuid.UUID]rotation{}
		for _, r := range in.Rotate {
			given[r.ID] = r
		}
		for i, s := range storages {
			r, ok := given[s.ID]
			if !ok || strings.TrimSpace(r.AccessKeyID) == "" || r.SecretKey == "" {
				return actions.Result{}, actions.Invalid("Enter the new access key ID and secret key for " + s.Name + ".")
			}
			sealed, err := d.Box.Seal([]byte(r.SecretKey), storageAAD(s.ID))
			if err != nil {
				return actions.Result{}, err
			}
			s.AccessKeyID, s.SecretSealed = strings.TrimSpace(r.AccessKeyID), sealed
			if _, _, why := d.check(ctx, tx, ws, s); why != "" {
				return actions.Result{}, actions.Invalid(fmt.Sprintf("The new access keys for %s did not work: %s Nothing changed.", s.Name, strings.TrimSuffix(why, ".")+"."))
			}
			s.CheckedAt, s.CheckError = &now, ""
			if err := SaveStorage(ctx, tx, &s); err != nil {
				return actions.Result{}, err
			}
			// Restore points are never judged by a listing made with
			// keys that may be another account's (#1217).
			if _, err := tx.Exec(ctx, `update backup_storages set located_at = $2 where id = $1`, s.ID, now); err != nil {
				return actions.Result{}, err
			}
			storages[i] = s
		}
	}
	to, err := d.nextKeyGeneration(ctx, tx, ws, storages)
	if err != nil {
		return actions.Result{}, err
	}
	maker, err := d.onlineHolder(ctx, tx, ws, from)
	if err != nil {
		return actions.Result{}, actions.Invalid(err.Error())
	}
	hs, err := helperKeys(ctx, tx, ws)
	if err != nil {
		return actions.Result{}, err
	}
	var makerPublic []byte
	for _, h := range hs {
		if h.server == maker {
			makerPublic = h.public
		}
	}
	if makerPublic == nil {
		return actions.Result{}, actions.Invalid(errNoHolder.Error())
	}
	res, err := d.Jobs.RunJob(ctx, maker, proto.Job{ID: uuid.NewString(), Kind: proto.JobKeyMake, Timeout: keyJobTimeout,
		Backup: &proto.BackupJob{WrapTo: append(publics(hs), browser)}}, nil)
	if err != nil {
		return actions.Result{}, actions.Invalid("Could not reach the server to make the new key: " + err.Error())
	}
	if !res.OK || res.Backup == nil || len(res.Backup.Wraps) != len(hs)+1 {
		return actions.Result{}, actions.Invalid("The server could not make the new key: " + res.Message)
	}
	// Every server, offline ones too, gets the new key now.
	if err := saveWraps(ctx, tx, ws, to, hs, res.Backup.Wraps[:len(hs)]); err != nil {
		return actions.Result{}, err
	}
	id := uuid.Must(uuid.NewV7())
	var by *uuid.UUID
	if c.Actor.UserID != uuid.Nil {
		u := c.Actor.UserID
		by = &u
	}
	if _, err := tx.Exec(ctx, `insert into backup_key_changes (id, workspace_id, state, from_generation, to_generation, started_by, started_by_label,
			rotate_access, started_at, message)
		values ($1, $2, 'making', $3, $4, $5, $6, $7, $8, 'Waiting for the new kit to be uploaded again.')`,
		id, ws, from, to, by, c.Actor.Label, in.RotateAccess, now); err != nil {
		var pe *pgconn.PgError
		if errors.As(err, &pe) && pe.Code == "23505" {
			return actions.Result{}, actions.Invalid("A key change is already going on. Finish or cancel it first.")
		}
		return actions.Result{}, err
	}
	for _, s := range storages {
		if _, err := tx.Exec(ctx, `insert into backup_key_change_storages (change_id, storage_id, name) values ($1, $2, $3)`, id, s.ID, s.Name); err != nil {
			return actions.Result{}, err
		}
	}
	if err := d.tellOwners(ctx, tx, ws, notify.Message{
		Subject: "Backup key change started",
		What: fmt.Sprintf("%s started changing this workspace's backup key at %s. Backups go on with the current key until the change finishes.",
			c.Actor.Label, now.UTC().Format("15:04 UTC on 2 January 2006")),
		Todo: "If this was not you or someone you trust: cancel it in Settings, Backups, and change your password.",
	}); err != nil {
		return actions.Result{}, err
	}
	summary := "Started changing the backup key: the new key was made and given to every server"
	if in.RotateAccess {
		summary += ", and every storage was given new access keys"
	}
	return actions.Result{
		Output: map[string]any{"id": id, "generation": to, "wrapped": res.Backup.Wraps[len(hs)],
			"kit": ChangeKitText(storages, ws, to, now), "checkServer": maker, "checkPublicKey": makerPublic},
		Activity: activity.Entry{Summary: summary + ".", TargetKind: "backup-key-change", TargetID: id.String()},
	}, nil
}

// openChange locks workspace ws's change going on, or says there is none.
func openChange(ctx context.Context, tx pgx.Tx, ws uuid.UUID) (KeyChange, error) {
	c, err := scanKeyChange(tx.QueryRow(ctx, `select `+keyChangeCols+` from backup_key_changes c where c.workspace_id = $1 and c.`+keyOpen+`
		for update`, ws))
	if errors.Is(err, pgx.ErrNoRows) {
		return c, actions.Invalid("No key change is going on.")
	}
	return c, err
}

// confirmKeyChange is step 2: the owner's browser read the key from the
// kit file uploaded again and sent it wrapped to the server that made it;
// that server says whether it is the new key.
func (d *Deps) confirmKeyChange(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
	var in struct {
		Server    uuid.UUID `json:"server"`
		Candidate string    `json:"candidate"`
	}
	if err := c.Decode(&in); err != nil {
		return actions.Result{}, err
	}
	candidate, err := base64.StdEncoding.DecodeString(in.Candidate)
	if err != nil || len(candidate) == 0 {
		return actions.Result{}, actions.Invalid("The kit file could not be read. Upload the kit you downloaded in this change.")
	}
	ch, err := openChange(ctx, tx, c.WorkspaceID)
	if err != nil {
		return actions.Result{}, err
	}
	if ch.State != KeyMaking {
		return actions.Result{}, actions.Invalid("The new kit was saved already.")
	}
	if !d.online(in.Server) {
		return actions.Result{}, actions.Invalid("The server that checks the kit is offline. Reload and try again.")
	}
	wrapped, err := wrapAt(ctx, tx, c.WorkspaceID, in.Server, ch.ToGeneration)
	if err != nil {
		return actions.Result{}, actions.Invalid("That server does not hold the new key. Reload and try again.")
	}
	res, err := d.Jobs.RunJob(ctx, in.Server, proto.Job{ID: uuid.NewString(), Kind: proto.JobKeySame, Timeout: keyJobTimeout,
		Backup: &proto.BackupJob{Wrapped: wrapped, Candidate: candidate}}, nil)
	if err != nil {
		return actions.Result{}, actions.Invalid("Could not reach the server to check the kit: " + err.Error())
	}
	if !res.OK || res.Backup == nil || res.Backup.Key == nil {
		return actions.Result{}, actions.Invalid("The kit could not be checked: " + res.Message)
	}
	if !res.Backup.Key.Same {
		return actions.Result{}, actions.Invalid("This file is not the kit for the new key. Upload the kit you downloaded in this change.")
	}
	if _, err := tx.Exec(ctx, `update backup_key_changes set state = 'adding', saved_at = $2, message = 'Adding the new key to every storage.'
		where id = $1`, ch.ID, d.now()); err != nil {
		return actions.Result{}, err
	}
	if d.kick != nil {
		d.kick()
	}
	return actions.Result{Output: map[string]any{"ok": true},
		Activity: activity.Entry{Summary: "Saved the new backup recovery kit. The new key is being added to every storage.", TargetKind: "backup-key-change", TargetID: ch.ID.String()}}, nil
}

// cancelKeyChange stops a change in steps 1 to 4. Before the kit is saved
// nothing is in any storage, so it ends at once; after, the new key is
// taken out of each storage it may be in, and only then are its wraps
// dropped.
func (d *Deps) cancelKeyChange(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
	ch, err := openChange(ctx, tx, c.WorkspaceID)
	if err != nil {
		return actions.Result{}, err
	}
	if !ch.Cancellable {
		return actions.Result{}, actions.Invalid("The change can no longer be cancelled: the new key has been proven on every storage, and the rest only finishes it.")
	}
	now := d.now()
	summary := "Cancelled the backup key change"
	if ch.State == KeyMaking {
		if err := d.endKeyChange(ctx, tx, ch, KeyCancelled, "", now); err != nil {
			return actions.Result{}, err
		}
		summary += ". The new key was not in any storage yet, so it was dropped. The current key and kit stay as they were."
	} else {
		if _, err := tx.Exec(ctx, `update backup_key_changes set state = 'cancelling', message = 'Taking the new key out of every storage again.'
			where id = $1`, ch.ID); err != nil {
			return actions.Result{}, err
		}
		summary += ". The new key is being taken out of every storage; the current key and kit stay as they were."
		if d.kick != nil {
			d.kick()
		}
	}
	return actions.Result{Output: map[string]any{"ok": true},
		Activity: activity.Entry{Summary: summary, TargetKind: "backup-key-change", TargetID: ch.ID.String()}}, nil
}

// endKeyChange ends a cancelled or failed change: the new key's wraps go
// (it is in no storage any more), and the owners are told.
func (d *Deps) endKeyChange(ctx context.Context, q db.Querier, ch KeyChange, state, reason string, now time.Time) error {
	if _, err := q.Exec(ctx, `delete from backup_key_wraps w using workspaces x where w.workspace_id = $1 and x.id = w.workspace_id
		and w.generation = $2 and w.generation <> x.backup_key_generation`, ch.wsID, ch.ToGeneration); err != nil {
		return err
	}
	msg := "Cancelled. The current key and kit stay as they were."
	if state == KeyFailed {
		msg = "Stopped: " + reason + " The new key was taken out of every storage again; the current key and kit stay as they were."
	}
	if _, err := q.Exec(ctx, `update backup_key_changes set state = $2, finished_at = $3, message = $4, failed_reason = $5 where id = $1`,
		ch.ID, state, now, msg, reason); err != nil {
		return err
	}
	subject, what := "Backup key change cancelled", "The change of this workspace's backup key was cancelled. The current key and kit stay as they were."
	if state == KeyFailed {
		subject, what = "Backup key change stopped", "The change of this workspace's backup key stopped: "+reason+" The new key was taken out of every storage again, and the current key and kit stay as they were."
	}
	return d.tellOwners(ctx, q, ch.wsID, notify.Message{Subject: subject, What: what, Todo: "Nothing to do. You can start a new change in Settings, Backups."})
}

// keyChanges moves each change going on along, one step at a time; a
// change whose step is still running from an earlier tick is left alone.
func (s *Scheduler) keyChanges(ctx context.Context, now time.Time) error {
	rows, err := s.d.Pool.Query(ctx, `select c.id from backup_key_changes c where c.`+keyOpen+` and c.state <> 'making' order by c.started_at`)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return err
	}
	for _, id := range ids {
		if _, busy := s.d.keyBusy.LoadOrStore(id, true); busy {
			continue
		}
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			defer s.d.keyBusy.Delete(id)
			if err := s.d.advanceKeyChange(context.WithoutCancel(ctx), id, now); err != nil {
				s.d.logf("backups: the key change %s: %v", id, err)
			}
		}()
	}
	return nil
}

// loadKeyChange reads one change and its workspace.
func (d *Deps) loadKeyChange(ctx context.Context, q db.Querier, id uuid.UUID) (KeyChange, error) {
	return scanKeyChange(q.QueryRow(ctx, `select `+keyChangeCols+` from backup_key_changes c where c.id = $1`, id))
}

// advanceKeyChange runs what change id's state calls for now.
func (d *Deps) advanceKeyChange(ctx context.Context, id uuid.UUID, now time.Time) error {
	c, err := d.loadKeyChange(ctx, d.Pool, id)
	if err != nil {
		return err
	}
	switch c.State {
	case KeyAdding:
		if err := d.eachStorage(ctx, c, `status = 'waiting'`, now, d.addKey); err != nil {
			return err
		}
		return d.moveOn(ctx, c, KeyAdding, KeyProving, `status = 'waiting'`, "Proving: each storage is opened with the new key alone.")
	case KeyProving:
		if err := d.eachStorage(ctx, c, `status = 'added'`, now, d.proveKey); err != nil {
			return err
		}
		return d.moveOn(ctx, c, KeyProving, KeySwitching, `status in ('waiting', 'added')`, "Switching: backups pause while every database moves to the new key.")
	case KeySwitching:
		return d.switchKey(ctx, c, now)
	case KeyPlatform:
		return d.platformStep(ctx, c, now)
	case KeyRemoving:
		if err := d.settleBases(ctx, d.Pool, c.ID); err != nil {
			return err
		}
		if err := d.eachStorage(ctx, c, `status = 'proven'`, now, d.removeOldKey); err != nil {
			return err
		}
		return d.finishKeyChange(ctx, c, now)
	case KeyCancelling:
		if err := d.eachStorage(ctx, c, `not new_removed`, now, d.takeOutKey); err != nil {
			return err
		}
		var left int
		if err := d.Pool.QueryRow(ctx, `select count(*) from backup_key_change_storages where change_id = $1 and not new_removed`, c.ID).Scan(&left); err != nil {
			return err
		}
		if left > 0 {
			return nil
		}
		tx, err := d.Pool.Begin(ctx)
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback(ctx) }()
		var state string
		if err := tx.QueryRow(ctx, `select state from backup_key_changes where id = $1 for update`, c.ID).Scan(&state); err != nil || state != KeyCancelling {
			return err
		}
		end, reason := KeyCancelled, ""
		if c.FailedReason != "" {
			end, reason = KeyFailed, c.FailedReason
		}
		if err := d.endKeyChange(ctx, tx, c, end, reason, now); err != nil {
			return err
		}
		if err := keyActivity(ctx, tx, c.wsID, c.ID, "The new backup key was taken out of every storage again; the change has ended. The current key stays."); err != nil {
			return err
		}
		return tx.Commit(ctx)
	}
	return nil
}

// moveOn moves change c from one state to the next once none of its
// storages matches left (SQL on backup_key_change_storages).
func (d *Deps) moveOn(ctx context.Context, c KeyChange, from, to, left, message string) error {
	var n int
	if err := d.Pool.QueryRow(ctx, `select count(*) from backup_key_change_storages where change_id = $1 and `+left, c.ID).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	tag, err := d.Pool.Exec(ctx, `update backup_key_changes set state = $3, message = $4 where id = $1 and state = $2`, c.ID, from, to, message)
	if err == nil && tag.RowsAffected() == 1 && d.kick != nil {
		d.kick()
	}
	return err
}

// keyStorage is a storage's row in a change, with what a job needs.
type keyStorage struct {
	id       uuid.UUID
	name     string
	newKeyID string
}

// storageStep runs one step in one storage. down says the storage (or a
// server for it) could not be reached: it is tried again later, the change
// waits. An error stops the change.
type storageStep func(ctx context.Context, c KeyChange, st keyStorage, now time.Time) (down string, err error)

// eachStorage runs step on each of c's storages matching where whose last
// try is over 10 minutes old, one at a time.
func (d *Deps) eachStorage(ctx context.Context, c KeyChange, where string, now time.Time, step storageStep) error {
	rows, err := d.Pool.Query(ctx, `select storage_id, name, coalesce(new_key_id, '') from backup_key_change_storages
		where change_id = $1 and `+where+` and (last_try_at is null or last_try_at < $2) order by name, storage_id`, c.ID, now.Add(-keyRetryGap))
	if err != nil {
		return err
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (keyStorage, error) {
		var s keyStorage
		return s, r.Scan(&s.id, &s.name, &s.newKeyID)
	})
	if err != nil {
		return err
	}
	for _, st := range list {
		down, err := step(ctx, c, st, now)
		if err != nil {
			return err
		}
		if down == "" {
			continue
		}
		if _, err := d.Pool.Exec(ctx, `update backup_key_change_storages set last_error = $3, last_try_at = $4, down_since = coalesce(down_since, $4)
			where change_id = $1 and storage_id = $2`, c.ID, st.id, down, d.now()); err != nil {
			return err
		}
	}
	return d.tellDown(ctx, c, now)
}

// tellDown tells the owners, once per change, about a storage that has
// not answered for 24 hours. Nothing goes on by itself, and nothing is
// skipped.
func (d *Deps) tellDown(ctx context.Context, c KeyChange, now time.Time) error {
	var name string
	err := d.Pool.QueryRow(ctx, `select s.name from backup_key_change_storages s join backup_key_changes c on c.id = s.change_id
		where s.change_id = $1 and s.down_since < $2 and c.told_down_at is null order by s.down_since limit 1`, c.ID, now.Add(-keyDownTell)).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	tx, err := d.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	tag, err := tx.Exec(ctx, `update backup_key_changes set told_down_at = $2 where id = $1 and told_down_at is null`, c.ID, now)
	if err != nil || tag.RowsAffected() == 0 {
		return err
	}
	kit := "your current kit"
	if c.State == KeyCancelling {
		kit = "both kits"
	}
	if err := d.tellOwners(ctx, tx, c.wsID, notify.Message{
		Subject: "Backup key change waiting for " + name,
		What:    fmt.Sprintf("The change of this workspace's backup key has waited 24 hours for %s, which does not answer. It is tried again every 10 minutes; nothing is skipped, and backups go on with the current key.", name),
		Todo:    fmt.Sprintf("Check that %s is reachable and its keys still work. Keep %s until the change ends.", name, kit),
	}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// keyJob builds a key job for storage st on a server holding every one of
// gens; open is the generation the repository is opened with, and with is
// the other, sent as NewWrapped (0 for none).
func (d *Deps) keyJob(ctx context.Context, ws uuid.UUID, st keyStorage, kind proto.JobKind, open, with int, timeout time.Duration) (proto.Job, uuid.UUID, error) {
	gens := []int{open}
	if with > 0 {
		gens = append(gens, with)
	}
	server, err := d.onlineHolderOf(ctx, d.Pool, ws, gens...)
	if err != nil {
		return proto.Job{}, uuid.Nil, err
	}
	s, err := GetStorage(ctx, d.Pool, ws, st.id)
	if err != nil {
		return proto.Job{}, uuid.Nil, err
	}
	secret, err := d.secretOf(s)
	if err != nil {
		return proto.Job{}, uuid.Nil, err
	}
	b := &proto.BackupJob{Repo: RepoFor(s, ws, secret)}
	if b.Wrapped, err = wrapAt(ctx, d.Pool, ws, server, open); err != nil {
		return proto.Job{}, uuid.Nil, err
	}
	if with > 0 {
		if b.NewWrapped, err = wrapAt(ctx, d.Pool, ws, server, with); err != nil {
			return proto.Job{}, uuid.Nil, err
		}
	}
	return proto.Job{ID: uuid.NewString(), Kind: kind, Timeout: timeout, Backup: b}, server, nil
}

// runKeyJob builds and runs a key job: a job that could not be sent, or a
// storage that did not answer, comes back as down.
func (d *Deps) runKeyJob(ctx context.Context, c KeyChange, st keyStorage, kind proto.JobKind, open, with int, timeout time.Duration) (*proto.KeyResult, string, string) {
	j, server, err := d.keyJob(ctx, c.wsID, st, kind, open, with, timeout)
	if err != nil {
		return nil, "", sentence(err)
	}
	res, err := d.Jobs.RunJob(ctx, server, j, nil)
	if err != nil {
		return nil, "", "Could not reach the server: " + sentence(err)
	}
	if !res.OK || res.Backup == nil || res.Backup.Key == nil {
		msg := res.Message
		if msg == "" {
			msg = "The server did not say how it went."
		}
		var kr *proto.KeyResult
		if res.Backup != nil {
			kr = res.Backup.Key
		}
		return kr, msg, msg
	}
	return res.Backup.Key, "", ""
}

// addKey is step 3 in one storage.
func (d *Deps) addKey(ctx context.Context, c KeyChange, st keyStorage, _ time.Time) (string, error) {
	kr, _, down := d.runKeyJob(ctx, c, st, proto.JobKeyAdd, c.FromGeneration, c.ToGeneration, keyAddTimeout)
	if down != "" {
		return down, nil
	}
	if !proto.ValidResticKeyID(kr.NewID) || !proto.ValidResticKeyID(kr.OldID) {
		return "The server did not say which keys the storage holds.", nil
	}
	_, err := d.Pool.Exec(ctx, `update backup_key_change_storages set status = 'added', new_key_id = $3, old_key_id = $4,
		last_error = '', last_try_at = null, down_since = null where change_id = $1 and storage_id = $2 and status = 'waiting'`,
		c.ID, st.id, kr.NewID, kr.OldID)
	return "", err
}

// proveKey is step 4 in one storage. A test that fails on the key or the
// data stops the change: the new key is taken out again (as a cancel), and
// the current key stays as it was.
func (d *Deps) proveKey(ctx context.Context, c KeyChange, st keyStorage, _ time.Time) (string, error) {
	kr, failed, down := d.runKeyJob(ctx, c, st, proto.JobKeyProve, c.ToGeneration, 0, backupTimeout)
	if kr != nil && kr.Refused {
		reason := fmt.Sprintf("The new key's test failed on %s: %s", st.name, strings.TrimSuffix(failed, ".")+".")
		if _, err := d.Pool.Exec(ctx, `update backup_key_changes set state = 'cancelling', failed_reason = $2,
			message = 'Stopped: taking the new key out of every storage again.' where id = $1 and state = 'proving'`, c.ID, reason); err != nil {
			return "", err
		}
		return "", keyActivity(ctx, d.Pool, c.wsID, c.ID, "The backup key change stopped: "+reason+" The new key is being taken out of every storage again.")
	}
	if down != "" {
		return down, nil
	}
	proof := "Opened with the new key alone; no restore points to read yet."
	if len(kr.Read) > 0 {
		proof = "Read back with the new key alone: " + strings.Join(kr.Read, "; ") + "."
	}
	_, err := d.Pool.Exec(ctx, `update backup_key_change_storages set status = 'proven', proof = $3,
		last_error = '', last_try_at = null, down_since = null where change_id = $1 and storage_id = $2 and status = 'added'`, c.ID, st.id, proof)
	return "", err
}

// takeOutKey removes the new key from one storage, opened with the current
// key (still the one in use): by the new key itself, so a storage whose
// add answer was lost is covered too.
func (d *Deps) takeOutKey(ctx context.Context, c KeyChange, st keyStorage, _ time.Time) (string, error) {
	_, _, down := d.runKeyJob(ctx, c, st, proto.JobKeyRemove, c.FromGeneration, c.ToGeneration, keyAddTimeout)
	if down != "" {
		return down, nil
	}
	_, err := d.Pool.Exec(ctx, `update backup_key_change_storages set new_removed = true, last_error = '', last_try_at = null, down_since = null
		where change_id = $1 and storage_id = $2`, c.ID, st.id)
	return "", err
}

// switchKey is step 5, once the backups running now have finished: the
// current generation becomes the new one, and each database that keeps
// every change ends its generation of changes and starts the next, written
// with the new key, whose base backup is taken once its server sends there
// (startBases). Backups wait meanwhile (startRuns, startBases).
func (d *Deps) switchKey(ctx context.Context, c KeyChange, now time.Time) error {
	var running int
	if err := d.Pool.QueryRow(ctx, `select (select count(*) from backup_runs where workspace_id = $1 and service_id is not null and status = 'running')
		+ (select count(*) from pitr_base_backups where workspace_id = $1 and status = 'running')`, c.wsID).Scan(&running); err != nil {
		return err
	}
	if running > 0 {
		_, err := d.Pool.Exec(ctx, `update backup_key_changes set message = $2 where id = $1`, c.ID,
			fmt.Sprintf("Switching: waiting for %d running backup%s to finish.", running, plural(running)))
		return err
	}
	tx, err := d.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var state string
	if err := tx.QueryRow(ctx, `select state from backup_key_changes where id = $1 for update`, c.ID).Scan(&state); err != nil {
		return err
	}
	if state != KeySwitching {
		return nil
	}
	if _, err := tx.Exec(ctx, `update workspaces set backup_key_generation = $2, backup_key_earlier = $3, backup_key_earlier_until = null
		where id = $1`, c.wsID, c.ToGeneration, c.FromGeneration); err != nil {
		return err
	}
	rows, err := tx.Query(ctx, `select `+genColsG+`, e.server_id from pitr_generations g
		join services s on s.id = g.service_id left join environments e on e.id = s.environment_id
		where g.workspace_id = $1 and g.ended_at is null
			and not exists (select 1 from backup_key_change_databases x where x.change_id = $2 and x.service_id = g.service_id)
		order by g.started_at, g.id for update of g`, c.wsID, c.ID)
	if err != nil {
		return err
	}
	type open struct {
		g      Generation
		server *uuid.UUID
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (open, error) {
		var o open
		err := r.Scan(&o.g.ID, &o.g.WorkspaceID, &o.g.ServiceID, &o.g.StorageID, &o.g.Timeline, &o.g.Prefix, &o.g.StartReason,
			&o.g.StartedAt, &o.g.EndedAt, &o.g.EndReason, &o.g.RemovedAt, &o.server)
		return o, err
	})
	if err != nil {
		return err
	}
	push := map[uuid.UUID]bool{}
	for _, o := range list {
		if _, err := tx.Exec(ctx, `update pitr_generations set ended_at = $2, end_reason = $3 where id = $1`, o.g.ID, now, GenEndKey); err != nil {
			return err
		}
		p := pitrDatabase{server: o.server}
		p.s.ID, p.s.WorkspaceID = o.g.ServiceID, o.g.WorkspaceID
		ng, err := startGeneration(ctx, tx, p, o.g.StorageID, o.g.Timeline, GenStartKey, now)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `insert into backup_key_change_databases (change_id, service_id, server_id, old_generation_id, new_generation_id, switched_at)
			values ($1, $2, $3, $4, $5, $6)`, c.ID, o.g.ServiceID, o.server, o.g.ID, ng.ID, now); err != nil {
			return err
		}
		if o.server != nil {
			push[*o.server] = true
		}
	}
	if _, err := tx.Exec(ctx, `update backup_key_changes set state = 'platform', switched_at = $2,
		message = 'Backing up the control server with the new key.' where id = $1`, c.ID, now); err != nil {
		return err
	}
	if err := keyActivity(ctx, tx, c.wsID, c.ID, fmt.Sprintf("Switched to the new backup key: backups use it from now on, and %d database%s moved %s changes to a place written with it.",
		len(list), plural(len(list)), theirIts(len(list)))); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	// Each server sends to the new place before its base backup there
	// starts: startBases waits for it to say so.
	for server := range push {
		if err := d.push(ctx, server); err != nil {
			d.logf("backups: the key change: %v", err)
		}
	}
	if d.kick != nil {
		d.kick()
	}
	return nil
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

func theirIts(n int) string {
	if n == 1 {
		return "its"
	}
	return "their"
}

// platformStep is step 5b: a control server backup taken after the switch
// must succeed, so a control server restored from it has the new key's
// wraps and generation. It is asked for once an hour until one does. While
// the control server's own backup is off, it waits and says why.
func (d *Deps) platformStep(ctx context.Context, c KeyChange, now time.Time) error {
	if err := d.settleBases(ctx, d.Pool, c.ID); err != nil {
		return err
	}
	if c.PlatformAt != nil || c.SwitchedAt == nil {
		return nil
	}
	on, err := platformBackupOn(ctx, d.Pool)
	if err != nil {
		return err
	}
	if !on {
		_, err := d.Pool.Exec(ctx, `update backup_key_changes set message = $2 where id = $1`, c.ID,
			"Waiting: the control server's own backup is off, and the old key is removed only after it has backed up the new one. An instance admin turns it on in Control server settings, Backup.")
		return err
	}
	var done bool
	if err := d.Pool.QueryRow(ctx, `select exists (select 1 from backup_runs where workspace_id is null and service_id is null and part = $1
		and status = 'succeeded' and queued_at >= $2)`, PartDatabase, *c.SwitchedAt).Scan(&done); err != nil {
		return err
	}
	if done {
		// Step 6 starts: told_down_at is cleared so a storage that does not
		// answer while the old key is removed is told about after 24 hours
		// again, apart from any earlier wait.
		tag, err := d.Pool.Exec(ctx, `update backup_key_changes set platform_at = $2, state = 'removing', told_down_at = null,
			message = 'Removing the old key from every storage.' where id = $1 and state = 'platform'`, c.ID, now)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		if err := keyActivity(ctx, d.Pool, c.wsID, c.ID, "The control server was backed up with the new backup key, so a restore of it has the new key. The old key is being removed from every storage."); err != nil {
			return err
		}
		if d.kick != nil {
			d.kick()
		}
		return nil
	}
	tag, err := d.Pool.Exec(ctx, `update backup_key_changes set platform_asked_at = $2, message = 'Backing up the control server with the new key.'
		where id = $1 and (platform_asked_at is null or platform_asked_at < $3)`, c.ID, now, now.Add(-platformAskGap))
	if err != nil || tag.RowsAffected() == 0 || d.PlatformBackUp == nil {
		return err
	}
	if err := d.PlatformBackUp(ctx); err != nil {
		_, uerr := d.Pool.Exec(ctx, `update backup_key_changes set message = $2 where id = $1`, c.ID,
			"Waiting for the control server's backup, which failed: "+sentence(err)+" It is tried again within the hour.")
		return errors.Join(err, uerr)
	}
	return nil
}

// settleBases notes, for each database switched in change id, when its
// first base backup written with the new key succeeded.
func (d *Deps) settleBases(ctx context.Context, q db.Querier, id uuid.UUID) error {
	_, err := q.Exec(ctx, `update backup_key_change_databases x set base_at = (select min(b.finished_at) from pitr_base_backups b
		where b.generation_id = x.new_generation_id and b.status = 'succeeded') where x.change_id = $1 and x.base_at is null`, id)
	return err
}

// removeOldKey is step 6 in one storage: the repository is opened with the
// new key alone and the old key (by the id the add read) is removed. A key
// already gone counts as removed. Only reached after the control server
// was backed up with the new key's wraps (platformStep).
func (d *Deps) removeOldKey(ctx context.Context, c KeyChange, st keyStorage, _ time.Time) (string, error) {
	var oldID string
	if err := d.Pool.QueryRow(ctx, `select coalesce(old_key_id, '') from backup_key_change_storages where change_id = $1 and storage_id = $2`,
		c.ID, st.id).Scan(&oldID); err != nil {
		return "", err
	}
	if !proto.ValidResticKeyID(oldID) {
		return "", fmt.Errorf("the old key's id for %s is not known", st.name)
	}
	j, server, err := d.keyJob(ctx, c.wsID, st, proto.JobKeyRemove, c.ToGeneration, 0, keyAddTimeout)
	if err != nil {
		return sentence(err), nil
	}
	j.Backup.KeyID = oldID
	res, err := d.Jobs.RunJob(ctx, server, j, nil)
	if err != nil {
		return "Could not reach the server: " + sentence(err), nil
	}
	if !res.OK || res.Backup == nil || res.Backup.Key == nil {
		if res.Message == "" {
			return "The server did not say how it went.", nil
		}
		return res.Message, nil
	}
	_, err = d.Pool.Exec(ctx, `update backup_key_change_storages set status = 'removed', last_error = '', last_try_at = null, down_since = null
		where change_id = $1 and storage_id = $2 and status = 'proven'`, c.ID, st.id)
	return "", err
}

// finishKeyChange is the end of the change, once the old key is out of
// every storage: the change is done, the owners are told, and the earlier
// key's wraps are kept for restores until the window passes the first base
// backup written with the new key (settleEarlier).
func (d *Deps) finishKeyChange(ctx context.Context, c KeyChange, now time.Time) error {
	var left int
	if err := d.Pool.QueryRow(ctx, `select count(*) from backup_key_change_storages where change_id = $1 and status <> 'removed'`, c.ID).Scan(&left); err != nil {
		return err
	}
	if left > 0 {
		return nil
	}
	tx, err := d.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	tag, err := tx.Exec(ctx, `update backup_key_changes set state = 'done', finished_at = $2,
		message = 'Changed. Your old kit no longer opens these backups.' where id = $1 and state = 'removing'`, c.ID, now)
	if err != nil || tag.RowsAffected() == 0 {
		return err
	}
	if err := keyActivity(ctx, tx, c.wsID, c.ID, "Changed the backup key: the old key was removed from every storage, so the old kit no longer opens these backups."); err != nil {
		return err
	}
	if err := d.tellOwners(ctx, tx, c.wsID, notify.Message{
		Subject: "Backup key changed",
		What:    "This workspace's backup key was changed. The old key was removed from every storage, so the old recovery kit no longer opens these backups.",
		Todo:    "Keep the new kit somewhere safe, and destroy the old one.",
	}); err != nil {
		return err
	}
	if err := settleEarlier(ctx, tx, c.ID, c.wsID, c.FromGeneration, now); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// settleEarlier sets until when the earlier key is kept for restores, once
// every database switched in the change has its first base backup with the
// new key: the restore window past the last of them. Until then it stays
// unset, which keeps the earlier key.
func settleEarlier(ctx context.Context, q db.Querier, change, ws uuid.UUID, from int, now time.Time) error {
	_, err := q.Exec(ctx, `update workspaces w set backup_key_earlier_until = coalesce(
			(select max(x.base_at) from backup_key_change_databases x where x.change_id = $1), $4::timestamptz) + make_interval(secs => $5)
		where w.id = $2 and w.backup_key_earlier = $3 and w.backup_key_earlier_until is null
			and not exists (select 1 from backup_key_change_databases x where x.change_id = $1 and x.base_at is null)`,
		change, ws, from, now, PITRWindow.Seconds())
	return err
}

// keyEarlier settles, for each done change whose earlier key is still kept
// with no end, its databases' first bases and the end of the earlier key.
func (s *Scheduler) keyEarlier(ctx context.Context, now time.Time) error {
	rows, err := s.d.Pool.Query(ctx, `select c.id, c.workspace_id, c.from_generation from backup_key_changes c join workspaces w on w.id = c.workspace_id
		where c.state = 'done' and w.backup_key_earlier = c.from_generation and w.backup_key_earlier_until is null`)
	if err != nil {
		return err
	}
	type done struct {
		id, ws uuid.UUID
		from   int
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (done, error) {
		var x done
		return x, r.Scan(&x.id, &x.ws, &x.from)
	})
	if err != nil {
		return err
	}
	for _, x := range list {
		if err := s.d.settleBases(ctx, s.d.Pool, x.id); err != nil {
			return err
		}
		if err := s.settleEarlierSoon(ctx, x.id, x.ws, x.from, now); err != nil {
			return err
		}
	}
	return nil
}

// settleEarlierSoon is settleEarlier with a short wait for the workspace's
// row: a kit give holds it while it checks the storages (minutes), and this
// step runs in the scheduler's serial tick, which would stall every
// workspace behind it (#1641 N1). A row held now is tried again next tick.
func (s *Scheduler) settleEarlierSoon(ctx context.Context, change, ws uuid.UUID, from int, now time.Time) error {
	tx, err := s.d.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `set local lock_timeout = '2s'`); err != nil {
		return err
	}
	if err := settleEarlier(ctx, tx, change, ws, from, now); err != nil {
		var pe *pgconn.PgError
		if errors.As(err, &pe) && pe.Code == "55P03" {
			return nil // held: next tick
		}
		return err
	}
	return tx.Commit(ctx)
}
