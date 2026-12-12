// An app's deploys as its Deployments tab shows them (#901): each deploy once,
// whether it was one deployment or several started together, with a result
// for each part it covered (how that part did, the version it ended on and
// the one it had before), a partly failed state, and what a rollback brought
// back. Everything here is read from what deploys already record, so deploys
// made before this was added show the same way.
package deploys

import (
	"cmp"
	"context"
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
)

// Deploy states, beside the deployment statuses: Partial is a deploy where
// some parts went live and every part that did not still runs the version it
// had before.
const (
	StatePartial = "partial"
)

// Part states: how one part did in a deploy.
const (
	PartWaiting    = "waiting"    // its turn has not come yet
	PartStarting   = "starting"   // its new copies are starting and being checked
	PartStarted    = "started"    // its new copies are healthy; it goes live with the rest
	PartLive       = "live"       // the deploy took it to its new version
	PartFailed     = "failed"     // it failed here (see Reason)
	PartKept       = "kept"       // the deploy failed elsewhere; it kept the version it had before
	PartNotStarted = "notStarted" // the deploy failed and nothing ran for it before, so nothing runs
	PartCancelled  = "cancelled"  // the deploy was cancelled; nothing changed for it
)

// PartVersion is what a part runs: a registry image and tag (with the digest it
// pointed at, when known) or an image built here from a commit.
type PartVersion struct {
	Image  string `json:"image"`
	Tag    string `json:"tag"`              // without the digest
	Digest string `json:"digest,omitempty"` // sha256:..., when the tag was pinned to one
	Commit string `json:"commit,omitempty"` // the commit an image built here came from
	// MemoryBytes, CPU and Replicas are the size it was deployed at (0 when
	// none was set), so a settings deploy can say what it changed (#1794).
	MemoryBytes int64   `json:"memoryBytes,omitempty"`
	CPU         float64 `json:"cpu,omitempty"`
	Replicas    int     `json:"replicas,omitempty"`
	raw         string  // image:tag as deployed, to compare versions
}

// Same reports whether two versions are the same image.
func (v *PartVersion) Same(o *PartVersion) bool { return v != nil && o != nil && v.raw == o.raw }

// Earlier is a part's version before a deploy, and the deploy that put it there.
type Earlier struct {
	DeployID     uuid.UUID    `json:"deployId"`
	DeploymentID uuid.UUID    `json:"deploymentId"`
	At           time.Time    `json:"at"`
	Version      *PartVersion `json:"version"`
}

// PartResult is how one part did in a deploy.
type PartResult struct {
	ServiceID    uuid.UUID `json:"serviceId"`
	Name         string    `json:"name"` // empty for a part deleted since
	Kind         string    `json:"kind"` // app or database
	DeploymentID uuid.UUID `json:"deploymentId"`
	State        string    `json:"state"`
	// Version is what this deploy took the part to (or would have); nil
	// while it is queued, or when it stopped before working that out.
	Version *PartVersion `json:"version"`
	// Before is what the part ran before this deploy; nil when nothing had
	// been deployed for it.
	Before *Earlier `json:"before"`
	// Reason says why it failed; LastLines are what its copy wrote before
	// it failed its health check (#896).
	Reason    string   `json:"reason,omitempty"`
	LastLines []string `json:"lastLines,omitempty"`
}

// StepRef is one step of a deploy still going, with the deployment it belongs
// to; a start step names its part.
type StepRef struct {
	DeploymentID uuid.UUID  `json:"deploymentId"`
	Key          string     `json:"key"`
	ServiceID    *uuid.UUID `json:"serviceId,omitempty"`
	State        StepState  `json:"state"`
	Message      string     `json:"message,omitempty"`
}

// RollbackRef is the deploy a rollback brought back.
type RollbackRef struct {
	DeployID     uuid.UUID `json:"deployId"`
	DeploymentID uuid.UUID `json:"deploymentId"`
	At           time.Time `json:"at"`
}

// Entry is one deploy of an app.
type Entry struct {
	ID            uuid.UUID   `json:"id"` // the batch, or the one deployment's id
	DeploymentIDs []uuid.UUID `json:"deploymentIds"`
	State         string      `json:"state"` // queued, running, waiting, succeeded, partial, failed, cancelled
	Trigger       Trigger     `json:"trigger"`
	StartedBy     string      `json:"startedBy"`
	StartedByUser *uuid.UUID  `json:"startedByUserId"`
	CreatedAt     time.Time   `json:"createdAt"`
	StartedAt     *time.Time  `json:"startedAt"`
	FinishedAt    *time.Time  `json:"finishedAt"`
	Tag           string      `json:"tag"`
	Source        string      `json:"source"` // registry or git
	Commit        string      `json:"commit"`
	CommitMessage string      `json:"commitMessage"`
	// Branch is the branch a push came from, as kept when it was made; empty otherwise.
	Branch string `json:"branch"`
	Label  string `json:"label"`
	// BuiltOn is "github" when the app's GitHub workflow built the images
	// (#1800: "built on GitHub"), and CIRun the link to the workflow run
	// that asked for the deploy, when its call said which; both empty
	// otherwise.
	BuiltOn    string       `json:"builtOn"`
	CIRun      string       `json:"ciRun"`
	RollbackOf *RollbackRef `json:"rollbackOf"`
	// Live is the deploy live now; VersionLive is an older deploy whose
	// app parts all run its version now ("This version is live").
	Live        bool         `json:"live"`
	VersionLive bool         `json:"versionLive"`
	FailedStep  string       `json:"failedStep"`
	Reason      string       `json:"reason"`
	Parts       []PartResult `json:"parts"`
	Steps       []StepRef    `json:"steps,omitempty"` // only while it is going
}

// LivePart is what a part runs now, and the deploy that took it there.
type LivePart struct {
	ServiceID    uuid.UUID    `json:"serviceId"`
	DeployID     uuid.UUID    `json:"deployId"`
	DeploymentID uuid.UUID    `json:"deploymentId"`
	At           time.Time    `json:"at"`
	Version      *PartVersion `json:"version"`
}

// EntryFilter narrows an app's deploys.
type EntryFilter struct {
	Part   *uuid.UUID // deploys that covered this part
	State  string     // failed (failed or partial), or one entry state
	Before *time.Time // deploys made before this
	Limit  int
}

// EntryList is a page of an app's deploys.
type EntryList struct {
	Deploys []Entry `json:"deploys"`
	// Live is what each part runs now, by service id; LiveDeployID is the
	// deploy live now, which may be on another page.
	Live         map[uuid.UUID]LivePart `json:"live"`
	LiveDeployID *uuid.UUID             `json:"liveDeployId"`
	// Next is the before= for the next page; nil on the last.
	Next *time.Time `json:"next"`
}

// entryCols are depCols without the log, and with only each part's image and
// tag from the settings snapshot.
var entryCols = strings.Replace(depCols, "snapshot, log,",
	`(select jsonb_object_agg(k, jsonb_build_object('image', v->'image', 'tag', v->'tag', 'settings', jsonb_build_object(
		'memoryBytes', v->'settings'->'memoryBytes', 'cpu', v->'settings'->'cpu', 'replicas', v->'settings'->'replicas'))) from jsonb_each(snapshot) as s(k, v)), ''::text,`, 1)

func key(d Deployment) uuid.UUID {
	if d.BatchID != nil {
		return *d.BatchID
	}
	return d.ID
}

// versionOf reads a part's version from a deployment's snapshot and the
// images it built.
func versionOf(snap json.RawMessage, images []byte, sid uuid.UUID) *PartVersion {
	var s map[string]struct {
		Image    string `json:"image"`
		Tag      string `json:"tag"`
		Settings struct {
			MemoryBytes int64   `json:"memoryBytes"`
			CPU         float64 `json:"cpu"`
			Replicas    int     `json:"replicas"`
		} `json:"settings"`
	}
	if len(snap) == 0 || json.Unmarshal(snap, &s) != nil {
		return nil
	}
	p, ok := s[sid.String()]
	if !ok {
		return nil
	}
	v := &PartVersion{Image: p.Image, raw: p.Image + ":" + p.Tag,
		MemoryBytes: p.Settings.MemoryBytes, CPU: p.Settings.CPU, Replicas: p.Settings.Replicas}
	v.Tag, v.Digest, _ = strings.Cut(p.Tag, "@")
	var built map[string]BuiltImage
	if len(images) > 0 && json.Unmarshal(images, &built) == nil {
		if b, ok := built[sid.String()]; ok {
			v.Commit = b.Commit
			if v.Digest == "" {
				v.Digest = b.Digest
			}
		}
	}
	return v
}

// Entries lists an app environment's deploys, newest first.
func Entries(ctx context.Context, q db.Querier, wsID, envID uuid.UUID, f EntryFilter) (EntryList, error) {
	if f.Limit <= 0 {
		f.Limit = 50
	}
	out := EntryList{Deploys: []Entry{}, Live: map[uuid.UUID]LivePart{}}
	kinds, names, err := partsOf(ctx, q, wsID, envID)
	if err != nil {
		return out, err
	}
	live, liveKey, err := liveNow(ctx, q, wsID, envID, kinds)
	if err != nil {
		return out, err
	}
	out.Live, out.LiveDeployID = live, liveKey
	// A state filter is applied once each deploy's state is known, so pages
	// are read until there are enough.
	before := f.Before
	var lastAt time.Time
	for range 10 {
		chunk := f.Limit + 1
		if f.State != "" {
			chunk = max(chunk, 100)
		}
		// Read from the newest deployments back, a window at a time, never
		// the environment's whole history (#977). A deploy's time is its
		// newest deployment's, read over all of its deployments.
		window := chunk * 8
		rows, err := q.Query(ctx, `with recent as (select coalesce(batch_id, id) as k, created_at from deployments
				where workspace_id = $1 and environment_id = $2 and ($3::uuid is null or $3 = any(service_ids))
				and ($4::timestamptz is null or created_at < $4) order by created_at desc limit $5)
			select r.k, at.max, (select count(*) from recent), (select min(created_at) from recent)
			from (select distinct k from recent) r
			cross join lateral (select max(created_at) from deployments d where d.workspace_id = $1 and (d.batch_id = r.k or d.id = r.k)) at
			order by at.max desc`, wsID, envID, f.Part, before, window)
		if err != nil {
			return out, err
		}
		type page struct {
			id uuid.UUID
			at time.Time
		}
		var read int
		var oldest *time.Time
		keys, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (page, error) {
			var p page
			return p, r.Scan(&p.id, &p.at, &read, &oldest)
		})
		if err != nil {
			return out, err
		}
		// A deploy whose newest deployment is on a page already read is not
		// listed again; at most chunk of the rest.
		keys = slices.DeleteFunc(keys, func(p page) bool { return before != nil && !p.at.Before(*before) })
		keys = keys[:min(len(keys), chunk)]
		ids := make([]uuid.UUID, len(keys))
		atOf := map[uuid.UUID]time.Time{}
		for i, k := range keys {
			ids[i], atOf[k.id] = k.id, k.at
		}
		entries, err := build(ctx, q, wsID, ids, kinds, names, live, liveKey)
		if err != nil {
			return out, err
		}
		for _, e := range entries {
			if !matches(e.State, f.State) {
				continue
			}
			if len(out.Deploys) == f.Limit {
				out.Next = &lastAt
				return out, nil
			}
			out.Deploys = append(out.Deploys, e)
			lastAt = atOf[e.ID]
		}
		switch {
		case len(keys) == chunk:
			at := keys[len(keys)-1].at
			before = &at
		case read < window || oldest == nil:
			return out, nil // the window reached the first deployment
		default:
			before = oldest // fewer deploys than asked in a full window: read on
		}
	}
	out.Next = before
	return out, nil
}

func matches(state, want string) bool {
	switch want {
	case "":
		return true
	case "failed":
		return state == string(StatusFailed) || state == StatePartial
	case "done":
		return state == string(StatusSucceeded)
	}
	return state == want
}

// partsOf is every part's kind and name in this environment. Parts that were
// in it once are read with the deploys that name them (nameParts), not by
// reading every deployment the environment ever had (#977).
func partsOf(ctx context.Context, q db.Querier, wsID, envID uuid.UUID) (map[uuid.UUID]string, map[uuid.UUID]string, error) {
	kinds, names := map[uuid.UUID]string{}, map[uuid.UUID]string{}
	return kinds, names, readParts(ctx, q, kinds, names, `select id, kind, name from services where workspace_id = $1 and environment_id = $2`, wsID, envID)
}

// nameParts adds the kind and name of each part of deps that is no longer
// in the environment.
func nameParts(ctx context.Context, q db.Querier, wsID uuid.UUID, deps []Deployment, kinds, names map[uuid.UUID]string) error {
	var missing []uuid.UUID
	for _, d := range deps {
		for _, sid := range d.ServiceIDs {
			if _, ok := names[sid]; !ok {
				missing = append(missing, sid)
			}
		}
	}
	if len(missing) == 0 {
		return nil
	}
	return readParts(ctx, q, kinds, names, `select id, kind, name from services where workspace_id = $1 and id = any($2)`, wsID, missing)
}

func readParts(ctx context.Context, q db.Querier, kinds, names map[uuid.UUID]string, sql string, args ...any) error {
	rows, err := q.Query(ctx, sql, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id uuid.UUID
		var k, n string
		if err := rows.Scan(&id, &k, &n); err != nil {
			return err
		}
		kinds[id], names[id] = k, n
	}
	return rows.Err()
}

// liveNow is, for each part of the environment, the newest deployment that
// went live with it; and the deploy live now: the newest that took an app
// part (not only a database) live. Each part's is read newest first and
// stops at the first, not over the whole history (#977).
func liveNow(ctx context.Context, q db.Querier, wsID, envID uuid.UUID, kinds map[uuid.UUID]string) (map[uuid.UUID]LivePart, *uuid.UUID, error) {
	parts := slices.Collect(maps.Keys(kinds))
	rows, err := q.Query(ctx, `select x.sid, d.id, coalesce(d.batch_id, d.id), d.created_at,
			jsonb_build_object(x.sid::text, d.snapshot->(x.sid::text)), d.image_digests
		from unnest($3::uuid[]) as x(sid)
		cross join lateral (select id, batch_id, created_at, snapshot, image_digests from deployments d
			where d.workspace_id = $1 and d.environment_id = $2 and d.status = 'succeeded' and x.sid = any(d.service_ids)
			order by d.created_at desc limit 1) d`, wsID, envID, parts)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	live := map[uuid.UUID]LivePart{}
	var newest *LivePart
	for rows.Next() {
		var p LivePart
		var snap, images []byte
		if err := rows.Scan(&p.ServiceID, &p.DeploymentID, &p.DeployID, &p.At, &snap, &images); err != nil {
			return nil, nil, err
		}
		p.Version = versionOf(snap, images, p.ServiceID)
		live[p.ServiceID] = p
		if kinds[p.ServiceID] != services.KindDatabase && (newest == nil || p.At.After(newest.At)) {
			c := p
			newest = &c
		}
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	if newest == nil {
		return live, nil, nil
	}
	return live, &newest.DeployID, nil
}

// EntryOf is the deploy that one deployment belongs to, read as the app's list
// reads it, so a deployment's own page can say what it ran and changed (#1794).
func EntryOf(ctx context.Context, q db.Querier, wsID, deploymentID uuid.UUID) (Entry, error) {
	var envID, k uuid.UUID
	if err := q.QueryRow(ctx, `select environment_id, coalesce(batch_id, id) from deployments where workspace_id = $1 and id = $2`,
		wsID, deploymentID).Scan(&envID, &k); err != nil {
		return Entry{}, err
	}
	kinds, names, err := partsOf(ctx, q, wsID, envID)
	if err != nil {
		return Entry{}, err
	}
	live, liveKey, err := liveNow(ctx, q, wsID, envID, kinds)
	if err != nil {
		return Entry{}, err
	}
	list, err := build(ctx, q, wsID, []uuid.UUID{k}, kinds, names, live, liveKey)
	if err != nil || len(list) == 0 {
		return Entry{}, err
	}
	return list[0], nil
}

// build makes the entries for the given deploys, in that order.
func build(ctx context.Context, q db.Querier, wsID uuid.UUID, keys []uuid.UUID, kinds, names map[uuid.UUID]string, live map[uuid.UUID]LivePart, liveKey *uuid.UUID) ([]Entry, error) {
	if len(keys) == 0 {
		return nil, nil
	}
	rows, err := q.Query(ctx, `select `+entryCols+`, image_digests from deployments where workspace_id = $1
		and (batch_id = any($2) or (batch_id is null and id = any($2))) order by created_at, id`, wsID, keys)
	if err != nil {
		return nil, err
	}
	imgs := map[uuid.UUID][]byte{} // each deployment's built images, as stored
	deps, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Deployment, error) {
		var d Deployment
		var images, raw []byte
		err := r.Scan(&d.ID, &d.WorkspaceID, &d.EnvironmentID, &d.GroupID, &d.ServiceID, &d.ServiceIDs, &d.Trigger, &d.Tag, &d.Status, &d.FailedStep, &d.Reason,
			&d.Snapshot, &d.Log, &d.StartedBy, &d.CreatedAt, &d.StartedAt, &d.FinishedAt, &d.Source, &d.CommitSHA, &images, &d.WaitChecks, &d.Delivery, &d.Label, &d.CommitMessage,
			&d.BatchID, &d.RollbackOf, &d.StartedByUser, &d.Branch, &raw)
		imgs[d.ID] = raw
		return d, err
	})
	if err != nil {
		return nil, err
	}
	if err := nameParts(ctx, q, wsID, deps, kinds, names); err != nil {
		return nil, err
	}
	var depIDs []uuid.UUID
	var pairDep, pairSvc []uuid.UUID
	for _, d := range deps {
		depIDs = append(depIDs, d.ID)
		for _, sid := range d.ServiceIDs {
			pairDep, pairSvc = append(pairDep, d.ID), append(pairSvc, sid)
		}
	}
	steps, err := stepsOf(ctx, q, depIDs)
	if err != nil {
		return nil, err
	}
	before, err := earlier(ctx, q, wsID, pairDep, pairSvc)
	if err != nil {
		return nil, err
	}
	rolled, err := rollbacksOf(ctx, q, wsID, deps)
	if err != nil {
		return nil, err
	}
	byKey := map[uuid.UUID][]Deployment{}
	for _, d := range deps {
		byKey[key(d)] = append(byKey[key(d)], d)
	}
	ran, err := ranOn(ctx, q, wsID, deps)
	if err != nil {
		return nil, err
	}
	out := make([]Entry, 0, len(keys))
	for _, k := range keys {
		group := byKey[k]
		if len(group) == 0 {
			continue
		}
		lead := group[0]
		// What the deploy ran (tag, source, commit) is told by a part built
		// from the repository when there is one: an app's first deploy from
		// GitHub starts its database first, whose tag is not the app's (#1847).
		shown := lead
		if i := slices.IndexFunc(group, func(d Deployment) bool { return ran[d.ID].builtOn != "" }); i >= 0 {
			shown = group[i]
		}
		e := Entry{ID: k, Trigger: lead.Trigger, StartedBy: lead.StartedBy, StartedByUser: lead.StartedByUser, CreatedAt: lead.CreatedAt,
			Tag: shown.Tag, Source: shown.Source, Commit: shown.CommitSHA, CommitMessage: shown.CommitMessage, Branch: shown.Branch, Label: lead.Label, Parts: []PartResult{}}
		going := false
		for _, d := range group {
			e.DeploymentIDs = append(e.DeploymentIDs, d.ID)
			if r := ran[d.ID]; e.BuiltOn == "" && r.builtOn != "" || e.CIRun == "" && r.ciRun != "" {
				e.BuiltOn, e.CIRun = cmp.Or(e.BuiltOn, r.builtOn), cmp.Or(e.CIRun, r.ciRun)
			}
			if d.StartedAt != nil && (e.StartedAt == nil || d.StartedAt.Before(*e.StartedAt)) {
				e.StartedAt = d.StartedAt
			}
			if d.FinishedAt != nil && (e.FinishedAt == nil || d.FinishedAt.After(*e.FinishedAt)) {
				e.FinishedAt = d.FinishedAt
			}
			if d.Status == StatusFailed && e.Reason == "" {
				e.FailedStep, e.Reason = d.FailedStep, d.Reason
			}
			if r, ok := rolled[d.ID]; ok && e.RollbackOf == nil {
				e.RollbackOf = &r
			}
			ended := d.Status != StatusQueued && d.Status != StatusRunning && d.Status != StatusWaiting
			going = going || !ended
			for _, sid := range d.ServiceIDs {
				e.Parts = append(e.Parts, partResult(d, imgs[d.ID], sid, kinds[sid], names[sid], steps[d.ID], before[[2]uuid.UUID{d.ID, sid}]))
			}
			if !ended {
				for _, st := range steps[d.ID] {
					ref := StepRef{DeploymentID: d.ID, Key: st.Key, State: st.State, Message: st.Message}
					if id, ok := strings.CutPrefix(st.Key, "start:"); ok {
						if sid, err := uuid.Parse(id); err == nil {
							ref.ServiceID = &sid
						}
					}
					e.Steps = append(e.Steps, ref)
				}
			}
		}
		if going {
			e.FinishedAt = nil
		}
		e.State = entryState(group, e.Parts)
		e.Live = liveKey != nil && *liveKey == k && (e.State == string(StatusSucceeded) || e.State == StatePartial || e.State == string(StatusCancelled))
		e.VersionLive = !e.Live && !going && versionLive(e.Parts, live)
		out = append(out, e)
	}
	return out, nil
}

// entryState is a deploy's state from its deployments' and parts' states.
func entryState(all []Deployment, parts []PartResult) string {
	count := map[Status]int{}
	for _, d := range all {
		count[d.Status]++
	}
	switch {
	case count[StatusWaiting] > 0:
		return string(StatusWaiting)
	case count[StatusRunning] > 0:
		return string(StatusRunning)
	case count[StatusQueued] == len(all):
		return string(StatusQueued)
	case count[StatusQueued] > 0:
		return string(StatusRunning) // the next one waits its turn
	case count[StatusSucceeded] == len(all):
		return string(StatusSucceeded)
	case count[StatusCancelled] == len(all):
		return string(StatusCancelled)
	}
	// Nothing failed: the rest was cancelled. Some parts may have gone
	// live first; the deploy still says it was cancelled, not that it
	// partly failed (#977).
	if count[StatusFailed] == 0 {
		return string(StatusCancelled)
	}
	wentLive, down := false, false
	for _, p := range parts {
		switch {
		case p.State == PartLive:
			wentLive = true
		case p.State == PartFailed && p.Before == nil, p.State == PartNotStarted:
			down = true // nothing runs for it: the app is not all there
		}
	}
	switch {
	case wentLive && !down:
		return StatePartial
	}
	return string(StatusFailed)
}

// partResult is how one part did in a deployment.
func partResult(d Deployment, images []byte, sid uuid.UUID, kind, name string, steps []Step, before *Earlier) PartResult {
	p := PartResult{ServiceID: sid, Name: name, Kind: kind, DeploymentID: d.ID, Version: versionOf(d.Snapshot, images, sid), Before: before}
	if p.Kind == "" {
		p.Kind = services.KindApp
	}
	var start *Step
	for i := range steps {
		if steps[i].Key == "start:"+sid.String() {
			start = &steps[i]
		}
	}
	switch d.Status {
	case StatusQueued:
		p.State = PartWaiting
	case StatusRunning, StatusWaiting:
		switch {
		case start == nil:
			p.State = PartWaiting
		case start.State == StepFailed:
			p.State, p.Reason = PartFailed, start.Message
		case start.State.Ended():
			p.State = PartStarted
		default:
			p.State = PartStarting
		}
	case StatusSucceeded:
		p.State = PartLive
	case StatusCancelled:
		p.State = PartCancelled
	default:
		switch {
		case start != nil && start.State == StepFailed:
			p.State, p.Reason = PartFailed, start.Message
			if _, tail, ok := strings.Cut(d.Reason, "\n\nIts last output:\n"); ok {
				p.LastLines = strings.Split(tail, "\n")
			}
		case before != nil:
			p.State = PartKept
		default:
			p.State = PartNotStarted
		}
	}
	return p
}

// versionLive says whether every app part of a deploy runs its version now.
func versionLive(parts []PartResult, live map[uuid.UUID]LivePart) bool {
	n := 0
	for _, p := range parts {
		if p.Kind == services.KindDatabase {
			continue
		}
		if p.Version == nil || !p.Version.Same(live[p.ServiceID].Version) {
			return false
		}
		n++
	}
	return n > 0
}

// stepsOf reads the steps of the given deployments.
func stepsOf(ctx context.Context, q db.Querier, ids []uuid.UUID) (map[uuid.UUID][]Step, error) {
	rows, err := q.Query(ctx, `select deployment_id, key, state, started_at, run_at, finished_at, coalesce(message, '')
		from deployment_steps where deployment_id = any($1) order by started_at, key`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[uuid.UUID][]Step{}
	for rows.Next() {
		var id uuid.UUID
		var st Step
		var state string
		if err := rows.Scan(&id, &st.Key, &state, &st.StartedAt, &st.RunAt, &st.FinishedAt, &st.Message); err != nil {
			return nil, err
		}
		st.State = StepState(state)
		out[id] = append(out[id], st)
	}
	return out, rows.Err()
}

// earlier finds, for each deployment and part, the deployment before it that
// took the part live: what the part ran when that deployment began.
func earlier(ctx context.Context, q db.Querier, wsID uuid.UUID, deps, svcs []uuid.UUID) (map[[2]uuid.UUID]*Earlier, error) {
	out := map[[2]uuid.UUID]*Earlier{}
	if len(deps) == 0 {
		return out, nil
	}
	rows, err := q.Query(ctx, `select x.dep, x.sid, b.id, coalesce(b.batch_id, b.id), b.created_at,
			jsonb_build_object(x.sid::text, b.snapshot->(x.sid::text)), b.image_digests
		from unnest($2::uuid[], $3::uuid[]) as x(dep, sid)
		join deployments d on d.id = x.dep
		cross join lateral (select id, batch_id, created_at, snapshot, image_digests from deployments b
			where b.workspace_id = $1 and b.environment_id = d.environment_id and b.status = 'succeeded'
			and x.sid = any(b.service_ids) and b.created_at < d.created_at
			order by b.created_at desc limit 1) b`, wsID, deps, svcs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var dep, sid uuid.UUID
		var e Earlier
		var snap, images []byte
		if err := rows.Scan(&dep, &sid, &e.DeploymentID, &e.DeployID, &e.At, &snap, &images); err != nil {
			return nil, err
		}
		e.Version = versionOf(snap, images, sid)
		out[[2]uuid.UUID{dep, sid}] = &e
	}
	return out, rows.Err()
}

// rollbacksOf finds what each rollback among deps brought back.
func rollbacksOf(ctx context.Context, q db.Querier, wsID uuid.UUID, deps []Deployment) (map[uuid.UUID]RollbackRef, error) {
	out := map[uuid.UUID]RollbackRef{}
	var of []uuid.UUID
	for _, d := range deps {
		if r := d.RollbackOf; r != nil && !slices.Contains(of, *r) {
			of = append(of, *r)
		}
	}
	if len(of) == 0 {
		return out, nil
	}
	rows, err := q.Query(ctx, `select id, coalesce(batch_id, id), created_at from deployments where workspace_id = $1 and id = any($2)`, wsID, of)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := map[uuid.UUID]RollbackRef{}
	for rows.Next() {
		var r RollbackRef
		if err := rows.Scan(&r.DeploymentID, &r.DeployID, &r.At); err != nil {
			return nil, err
		}
		found[r.DeploymentID] = r
	}
	for _, d := range deps {
		if r := d.RollbackOf; r != nil {
			if ref, ok := found[*r]; ok {
				out[d.ID] = ref
			}
		}
	}
	return out, rows.Err()
}

// AppTrigger is one line of an app's "What asked for a deploy" log: a trigger
// log entry with the parts it was for. Entries for the same deploy with the
// same outcome are one line.
type AppTrigger struct {
	ID       uuid.UUID     `json:"id"`
	At       time.Time     `json:"at"`
	Source   string        `json:"source"`  // dashboard, CI, registry, GitHub, rollback, promote, refresh
	Outcome  string        `json:"outcome"` // deployed, failed, ignored, queued
	Reason   string        `json:"reason"`
	DeployID *uuid.UUID    `json:"deployId"`
	Parts    []TriggerPart `json:"parts"`
	// StartedBy is who asked, for a deploy someone started.
	StartedBy string `json:"startedBy"`
}

// TriggerPart is a part named on a trigger log line.
type TriggerPart struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

// RegistryWatch is a deploy group that follows its registry, and when it was
// last checked: checks that found nothing new are this one line (#892).
type RegistryWatch struct {
	GroupID   uuid.UUID     `json:"groupId"`
	Image     string        `json:"image"`
	Pattern   string        `json:"pattern"` // a fixed tag (latest) or a version pattern (v2.*)
	Every     int           `json:"everySeconds"`
	CheckedAt *time.Time    `json:"checkedAt"`
	Parts     []TriggerPart `json:"parts"`
}

// AppTriggers is an app environment's trigger log, newest first, at most
// limit lines; and its registry watches.
func AppTriggers(ctx context.Context, q db.Querier, wsID, envID uuid.UUID, limit int) ([]AppTrigger, []RegistryWatch, error) {
	members := map[uuid.UUID][]TriggerPart{} // by group
	names := map[uuid.UUID]string{}
	rows, err := q.Query(ctx, `select id, name, group_id from services where workspace_id = $1 and environment_id = $2 order by lower(name)`, wsID, envID)
	if err != nil {
		return nil, nil, err
	}
	for rows.Next() {
		var id uuid.UUID
		var name string
		var g *uuid.UUID
		if err := rows.Scan(&id, &name, &g); err != nil {
			rows.Close()
			return nil, nil, err
		}
		names[id] = name
		if g != nil {
			members[*g] = append(members[*g], TriggerPart{ID: id, Name: name})
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}

	rows, err = q.Query(ctx, `select g.id, coalesce(g.image_repo, ''), g.watch_pattern, extract(epoch from g.watch_every)::int,
			(select max(at) from trigger_events t where t.workspace_id = g.workspace_id and t.group_id = g.id and t.source = 'registry')
		from deploy_groups g where g.workspace_id = $1 and g.environment_id = $2 and g.watch_pattern is not null order by lower(g.name)`, wsID, envID)
	if err != nil {
		return nil, nil, err
	}
	watches, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (RegistryWatch, error) {
		var w RegistryWatch
		err := r.Scan(&w.GroupID, &w.Image, &w.Pattern, &w.Every, &w.CheckedAt)
		w.Parts = members[w.GroupID]
		if w.Parts == nil {
			w.Parts = []TriggerPart{}
		}
		return w, err
	})
	if err != nil {
		return nil, nil, err
	}

	// A registry check that found nothing new is the watch's "last checked",
	// not a line of its own.
	rows, err = q.Query(ctx, `select t.id, t.group_id, t.service_id, t.at, t.source, t.outcome, t.reason, coalesce(d.batch_id, d.id), d.service_ids, d.started_by, d.trigger
		from trigger_events t left join deployments d on d.id = t.deployment_id
		where t.workspace_id = $1 and not (t.source = 'registry' and t.outcome = $3)
		and (t.group_id in (select id from deploy_groups where workspace_id = $1 and environment_id = $2)
			or t.service_id in (select id from services where workspace_id = $1 and environment_id = $2))
		order by t.at desc, t.id desc limit $4`, wsID, envID, OutcomeNothingNew, limit*2)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	var out []AppTrigger
	index := map[string]int{} // a deploy and outcome, to its line
	for rows.Next() {
		var e AppTrigger
		var group, svc *uuid.UUID
		var svcIDs []uuid.UUID
		var startedBy, trigger *string
		if err := rows.Scan(&e.ID, &group, &svc, &e.At, &e.Source, &e.Outcome, &e.Reason, &e.DeployID, &svcIDs, &startedBy, &trigger); err != nil {
			return nil, nil, err
		}
		switch {
		case len(svcIDs) > 0:
			for _, id := range svcIDs {
				e.Parts = append(e.Parts, TriggerPart{ID: id, Name: names[id]})
			}
		case group != nil:
			e.Parts = append(e.Parts, members[*group]...)
		case svc != nil:
			e.Parts = append(e.Parts, TriggerPart{ID: *svc, Name: names[*svc]})
		}
		if startedBy != nil && trigger != nil && (*trigger == string(TriggerDashboard) || *trigger == string(TriggerRollback) || *trigger == string(TriggerPromote)) {
			e.StartedBy = *startedBy
		}
		if e.DeployID != nil {
			k := e.DeployID.String() + "/" + e.Outcome + "/" + e.Source
			if i, ok := index[k]; ok {
				line := &out[i]
				for _, p := range e.Parts {
					if !slices.ContainsFunc(line.Parts, func(x TriggerPart) bool { return x.ID == p.ID }) {
						line.Parts = append(line.Parts, p)
					}
				}
				if !strings.Contains(line.Reason, e.Reason) {
					line.Reason += "; " + e.Reason
				}
				continue
			}
			index[k] = len(out)
		}
		if e.Parts == nil {
			e.Parts = []TriggerPart{}
		}
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	if len(out) > limit {
		out = out[:limit]
	}
	if out == nil {
		out = []AppTrigger{}
	}
	return out, watches, nil
}

// ranOnNote is where a deployment's images were built and which CI run
// asked for it (#1800).
type ranOnNote struct{ builtOn, ciRun string }

// ranOn reads built_on and ci_run of deps: separate from the columns every
// other read takes, which they would change for no reason.
func ranOn(ctx context.Context, q db.Querier, wsID uuid.UUID, deps []Deployment) (map[uuid.UUID]ranOnNote, error) {
	ids := make([]uuid.UUID, 0, len(deps))
	for _, d := range deps {
		ids = append(ids, d.ID)
	}
	rows, err := q.Query(ctx, `select id, coalesce(built_on, ''), coalesce(ci_run, '') from deployments where workspace_id = $1 and id = any($2)`, wsID, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[uuid.UUID]ranOnNote{}
	for rows.Next() {
		var id uuid.UUID
		var n ranOnNote
		if err := rows.Scan(&id, &n.builtOn, &n.ciRun); err != nil {
			return nil, err
		}
		out[id] = n
	}
	return out, rows.Err()
}

// RanOn is the same for one deployment: "github" or "" for where it was
// built, and the CI run's link or "".
func RanOn(ctx context.Context, q db.Querier, wsID, id uuid.UUID) (builtOn, ciRun string, err error) {
	m, err := ranOn(ctx, q, wsID, []Deployment{{ID: id}})
	return m[id].builtOn, m[id].ciRun, err
}
