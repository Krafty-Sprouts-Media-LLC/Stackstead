// The backups API (Phase 4): storages and the backup key's state. Every
// change goes through an action (internal/backups); reads are for any member.
// A storage's secret key is never returned.
package api

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/backups"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/fleet"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

func (s *server) mountBackups(h func(string, http.HandlerFunc)) {
	ws := func(fn http.HandlerFunc) http.HandlerFunc { return s.requireAuth(s.requireWorkspace(fn)) }
	act := func(name string, status int, path map[string]string) http.HandlerFunc {
		return ws(func(w http.ResponseWriter, r *http.Request) { s.runWithPath(w, r, name, status, path) })
	}
	// Stop a move before its switch (#546): it is put back.
	h("POST /api/v1/workspaces/{ws}/environments/{id}/move", act("move.start", 202, map[string]string{"id": "environmentId"}))
	h("POST /api/v1/workspaces/{ws}/moves/{id}/stop", act("move.stop", 200, map[string]string{"id": "moveId"}))
	// After "move end" on A past the switch: keep A's or B's copy.
	h("POST /api/v1/workspaces/{ws}/moves/{id}/keep", act("move.keep", 200, map[string]string{"id": "moveId"}))
	h("GET /api/v1/workspaces/{ws}/backups/storages", ws(s.listBackupStorages))
	h("POST /api/v1/workspaces/{ws}/backups/storages", act("backup.storage.save", 200, nil))
	h("PUT /api/v1/workspaces/{ws}/backups/storages/{id}", act("backup.storage.save", 200, map[string]string{"id": "id"}))
	h("POST /api/v1/workspaces/{ws}/backups/storages/{id}/test", act("backup.storage.test", 200, map[string]string{"id": "id"}))
	h("DELETE /api/v1/workspaces/{ws}/backups/storages/{id}", act("backup.storage.delete", 200, map[string]string{"id": "id"}))
	h("GET /api/v1/workspaces/{ws}/backups/key", ws(s.backupKeyState))
	h("GET /api/v1/workspaces/{ws}/backups/policies", ws(s.listBackupPolicies))
	h("POST /api/v1/workspaces/{ws}/backups/policies", act("backup.policy.save", 200, nil))
	h("PUT /api/v1/workspaces/{ws}/backups/policies/{id}", act("backup.policy.save", 200, map[string]string{"id": "id"}))
	h("DELETE /api/v1/workspaces/{ws}/backups/policies/{id}", act("backup.policy.delete", 200, map[string]string{"id": "id"}))
	h("POST /api/v1/workspaces/{ws}/backups/policies/{id}/lowering", ws(s.backupPolicyLowering))
	h("PUT /api/v1/workspaces/{ws}/services/{id}/backup", act("backup.attach", 200, map[string]string{"id": "serviceId"}))
	h("POST /api/v1/workspaces/{ws}/services/{id}/backup/run", act("backup.run", 200, map[string]string{"id": "serviceId"}))
	h("GET /api/v1/workspaces/{ws}/backups/coverage", ws(s.backupCoverage))
	h("GET /api/v1/workspaces/{ws}/backups/runs", ws(s.backupRuns))
	h("GET /api/v1/workspaces/{ws}/backups/nights", ws(s.backupNights))
	h("POST /api/v1/workspaces/{ws}/backups/runs/{id}/keep", act("backup.keep", 200, map[string]string{"id": "runId"}))
	h("POST /api/v1/workspaces/{ws}/backups/key/show", act("backup.key.show", 200, nil))
	s.mountBackupKeyChange(h)
	h("GET /api/v1/workspaces/{ws}/backups/tests", ws(s.backupTests))
	h("PUT /api/v1/workspaces/{ws}/backups/tests", act("backups.tests.set", 200, nil))
	h("POST /api/v1/workspaces/{ws}/backups/restores", act("backup.restore.start", 200, nil))
	h("GET /api/v1/workspaces/{ws}/backups/restores/{id}", ws(s.getRestore))
	h("POST /api/v1/workspaces/{ws}/backups/restores/{id}/discard", act("backup.restore.discard", 200, map[string]string{"id": "id"}))
	h("POST /api/v1/workspaces/{ws}/backups/restores/{id}/apply", act("backup.restore.apply", 200, map[string]string{"id": "id"}))
	h("POST /api/v1/workspaces/{ws}/backups/restores/{id}/undo", act("backup.undo", 200, map[string]string{"id": "id"}))
	h("POST /api/v1/workspaces/{ws}/backups/replace", act("backup.restore.replace", 200, nil))
	// A deleted app's backups (#1031): what a delete would keep, the deleted
	// apps whose backups are kept, and Restore into a new app.
	h("GET /api/v1/workspaces/{ws}/projects/{id}/backups-on-delete", ws(s.backupsOnDelete))
	h("GET /api/v1/workspaces/{ws}/backups/deleted", ws(s.deletedApps))
	h("POST /api/v1/workspaces/{ws}/backups/deleted/{id}/restore", act("backup.deleted.restore", 200, map[string]string{"id": "id"}))
}

// backupsOnDelete is what deleting an app would do with its backups.
func (s *server) backupsOnDelete(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		WriteError(w, errNotFound, s.Logf)
		return
	}
	out, err := backups.KeptOnDelete(r.Context(), s.Pool, workspaceFrom(r), actorFrom(r), id, s.Now())
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	writeJSON(w, 200, out)
}

// deletedApps lists the deleted apps whose backups are still kept.
func (s *server) deletedApps(w http.ResponseWriter, r *http.Request) {
	list, err := backups.DeletedApps(r.Context(), s.Pool, workspaceFrom(r), actorFrom(r))
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	writeJSON(w, 200, map[string]any{"apps": list})
}

// backupTests is the workspace's restore-test setting, next run, and last result.
func (s *server) backupTests(w http.ResponseWriter, r *http.Request) {
	out, err := backups.TestsOf(r.Context(), s.Pool, workspaceFrom(r), actorFrom(r))
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	writeJSON(w, 200, out)
}

func (s *server) backupCoverage(w http.ResponseWriter, r *http.Request) {
	list, err := backups.Coverage(r.Context(), s.Pool, workspaceFrom(r), actorFrom(r), s.Now())
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	writeJSON(w, 200, map[string]any{"services": list})
}

func (s *server) backupRuns(w http.ResponseWriter, r *http.Request) {
	f := backups.RunFilter{Status: r.URL.Query().Get("status")}
	if v := r.URL.Query().Get("service"); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			WriteError(w, errNotFound, s.Logf)
			return
		}
		f.ServiceID = &id
	}
	if n, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil {
		f.Limit = n
	}
	list, err := backups.RunsFor(r.Context(), s.Pool, workspaceFrom(r), actorFrom(r), f)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	writeJSON(w, 200, map[string]any{"runs": list})
}

// backupNights is how the last nights' backups ended (#2244). today, when the
// reader's day began, sets where one night ends and the next begins; without
// it, midnight UTC.
func (s *server) backupNights(w http.ResponseWriter, r *http.Request) {
	now := s.Now()
	today := now.UTC().Truncate(24 * time.Hour)
	if t, err := time.Parse(time.RFC3339, r.URL.Query().Get("today")); err == nil && !t.After(now) && now.Sub(t) < 26*time.Hour {
		today = t
	}
	nights, last, err := backups.Nights(r.Context(), s.Pool, workspaceFrom(r), actorFrom(r), today, now)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	writeJSON(w, 200, map[string]any{"nights": nights, "last": last})
}

// backupPolicyLowering says whether saving a policy with the keeps given
// keeps fewer restore points than now, and about how many existing points
// the next backups would then remove (#1271): what the screen asks about
// before a save that lowers a keep.
func (s *server) backupPolicyLowering(w http.ResponseWriter, r *http.Request) {
	// Only those who may save a policy are asked (#1290).
	if err := requireRole(r, tenancy.RoleAdmin); err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		WriteError(w, errNotFound, s.Logf)
		return
	}
	var in struct {
		KeepHourly, KeepDaily, KeepWeekly, KeepMonthly int
		// The storages the save keeps (forget runs only there); the
		// policy's own when not sent.
		StorageIDs []uuid.UUID `json:"storageIds"`
	}
	if err := decode(r, &in); err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	p, err := backups.GetPolicy(r.Context(), s.Pool, workspaceFrom(r), id)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	from := backups.Keeps{Hourly: p.KeepHourly, Daily: p.KeepDaily, Weekly: p.KeepWeekly, Monthly: p.KeepMonthly}
	to := backups.Keeps{Hourly: in.KeepHourly, Daily: in.KeepDaily, Weekly: in.KeepWeekly, Monthly: in.KeepMonthly}
	storages := p.StorageIDs
	if in.StorageIDs != nil {
		storages = in.StorageIDs
	}
	n, _, err := backups.PointsLost(r.Context(), s.Pool, workspaceFrom(r), id, nil, backups.RegimeOf(p), &backups.Regime{Keeps: to, Storages: storages})
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	if !from.Lowers(to) && n == 0 {
		writeJSON(w, 200, map[string]any{"lowers": false, "removes": 0})
		return
	}
	writeJSON(w, 200, map[string]any{"lowers": true, "removes": n, "words": backups.LoweringWords(n)})
}

func (s *server) listBackupPolicies(w http.ResponseWriter, r *http.Request) {
	list, err := backups.Policies(r.Context(), s.Pool, workspaceFrom(r))
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	// How many services follow each policy.
	counts := map[uuid.UUID]int{}
	rows, err := s.Pool.Query(r.Context(), `select b.policy_id, count(*) from service_backup b join services s on s.id = b.service_id
		where s.workspace_id = $1 group by b.policy_id`, workspaceFrom(r))
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	for rows.Next() {
		var id uuid.UUID
		var n int
		if rows.Scan(&id, &n) == nil {
			counts[id] = n
		}
	}
	rows.Close()
	type view struct {
		backups.Policy
		Services int       `json:"services"`
		Next     time.Time `json:"next"` // when it runs next (#987)
	}
	out := make([]view, len(list))
	now := time.Now()
	for i, p := range list {
		out[i] = view{p, counts[p.ID], p.NextRun(now)}
	}
	writeJSON(w, 200, map[string]any{"policies": out})
}

// storageView is a storage as the dashboard sees it: ready once a test passed.
type storageView struct {
	backups.Storage
	Ready bool `json:"ready"`
}

func (s *server) listBackupStorages(w http.ResponseWriter, r *http.Request) {
	list, err := backups.Storages(r.Context(), s.Pool, workspaceFrom(r))
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	out := make([]storageView, len(list))
	for i, st := range list {
		out[i] = storageView{st, st.CheckedAt != nil && st.CheckError == ""}
	}
	writeJSON(w, 200, map[string]any{"storages": out})
}

type keyServer struct {
	ID     uuid.UUID `json:"id"`
	Name   string    `json:"name"`
	Online bool      `json:"online"`
	// PublicKey is a waiting server's own public key, so the owner's browser
	// can wrap the key from the recovery kit to it (#1629). Never a key.
	PublicKey []byte `json:"publicKey,omitempty"`
}

// backupKeyState says whether the workspace's backup key exists, which
// servers hold it, and which wait for it.
func (s *server) backupKeyState(w http.ResponseWriter, r *http.Request) {
	ctx, ws := r.Context(), workspaceFrom(r)
	made, err := backups.HasKey(ctx, s.Pool, ws)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	holding, err := keyServers(ctx, s, ws, true)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	waiting, err := keyServers(ctx, s, ws, false)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	if !made {
		waiting = []keyServer{}
	}
	writeJSON(w, 200, map[string]any{"made": made, "holding": holding, "waiting": waiting})
}

func keyServers(ctx context.Context, s *server, ws uuid.UUID, holding bool) ([]keyServer, error) {
	rows, err := s.Pool.Query(ctx, `select s.id, s.name, s.last_seen_at, case when $2 then null else (select k.public_key from helper_backup_keys k where k.server_id = s.id) end
		from servers s where s.workspace_id = $1 and s.removed_at is null
		and exists (select 1 from backup_key_wraps w join workspaces kx on kx.id = w.workspace_id
			where w.workspace_id = s.workspace_id and w.server_id = s.id and w.generation = kx.backup_key_generation) = $2
		order by lower(s.name)`, ws, holding)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (keyServer, error) {
		var k keyServer
		var seen *time.Time
		err := r.Scan(&k.ID, &k.Name, &seen, &k.PublicKey)
		k.Online = seen != nil && time.Since(*seen) <= fleet.OfflineAfter
		return k, err
	})
	if out == nil {
		out = []keyServer{}
	}
	return out, err
}

func (s *server) getRestore(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		WriteError(w, errNotFound, s.Logf)
		return
	}
	x, err := backups.GetRestore(r.Context(), s.Pool, workspaceFrom(r), id)
	if err == nil {
		_, err = backups.CanSeeService(r.Context(), s.Pool, actorFrom(r), workspaceFrom(r), x.ServiceID)
	}
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	writeJSON(w, 200, x)
}

// The platform's own backup, for instance admins.
func (s *server) mountPlatformBackup(h func(string, http.HandlerFunc)) {
	inst := func(fn http.HandlerFunc) http.HandlerFunc { return s.requireSession(false, s.requireInstanceAdmin(fn)) }
	act := func(name string, path map[string]string) http.HandlerFunc {
		return inst(func(w http.ResponseWriter, r *http.Request) { s.runWithPath(w, r, name, 200, path) })
	}
	h("GET /api/v1/instance/backup", inst(s.platformBackup))
	h("POST /api/v1/instance/backup/storage", act("platform.backup.storage.save", nil))
	h("PUT /api/v1/instance/backup/storage/{id}", act("platform.backup.storage.save", map[string]string{"id": "id"}))
	h("POST /api/v1/instance/backup/storage/{id}/test", act("platform.backup.storage.test", map[string]string{"id": "id"}))
	h("POST /api/v1/instance/backup/kit", act("platform.backup.kit", nil))
}

func (s *server) platformBackup(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	cov, err := backups.PlatformCoverage(ctx, s.Pool, s.Now())
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	var storage *backups.Storage
	var id *uuid.UUID
	_ = s.Pool.QueryRow(ctx, `select storage_id from instance_backup where id = 1`).Scan(&id)
	if id == nil {
		_ = s.Pool.QueryRow(ctx, `select id from backup_storages where workspace_id is null order by created_at desc limit 1`).Scan(&id)
	}
	if id != nil {
		if st, err := backups.GetStorage(ctx, s.Pool, uuid.Nil, *id); err == nil {
			storage = &st
		}
	}
	writeJSON(w, 200, map[string]any{"coverage": cov, "storage": storage})
}
