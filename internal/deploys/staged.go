// Package deploys stages changes, records deployments and their logs, keeps
// the trigger log and scheduled job runs, and (engine.go) carries out
// deploys. This file: staged changes, which are wherever a service's or
// variable's next value differs from its live one.
package deploys

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
)

// Kinds of staged change.
const (
	KindService  = "service"  // a service that was never deployed
	KindImage    = "image"    // a new image or tag
	KindSettings = "settings" // one setting
	KindVariable = "variable"
)

// StagedChange is one change the next dashboard deploy applies. Before and
// After are never secret values.
type StagedChange struct {
	ID          string     `json:"id"`
	Kind        string     `json:"kind"`
	ServiceID   *uuid.UUID `json:"serviceId"`
	ServiceName string     `json:"serviceName,omitempty"`
	Target      string     `json:"target"` // the setting or variable name
	Change      string     `json:"change"` // added, changed or deleted
	Secret      bool       `json:"secret,omitempty"`
	// Tried: a service never deployed successfully, but a deploy of it ran and failed.
	Tried  bool   `json:"tried,omitempty"`
	Before string `json:"before,omitempty"`
	After  string `json:"after,omitempty"`
	// Locked, when set, says why this change cannot be undone: Undo and Undo
	// all leave it (#1956).
	Locked string `json:"locked,omitempty"`
}

// text shows a JSON value plainly: strings without quotes.
func text(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	return string(raw)
}

func selfUpdateText(u *services.SelfUpdate) string {
	if u == nil {
		return ""
	}
	return u.Variable
}

func fields(s services.Settings) map[string]json.RawMessage {
	b, _ := json.Marshal(s)
	m := map[string]json.RawMessage{}
	_ = json.Unmarshal(b, &m)
	return m
}

// SettingChanges lists, one per setting in key order, where after differs
// from before: a restore shows the backup's settings against today's with it.
func SettingChanges(before, after services.Settings) []StagedChange {
	next, live := fields(after), fields(before)
	keys := slices.AppendSeq(slices.Collect(maps.Keys(next)), maps.Keys(live))
	slices.Sort(keys)
	var out []StagedChange
	for _, k := range slices.Compact(keys) {
		n, l := next[k], live[k]
		if string(n) == string(l) {
			continue
		}
		c := StagedChange{Kind: KindSettings, Target: k, Change: "changed", Before: text(l), After: text(n)}
		if k == "selfUpdate" {
			// The variable it reads says it; its key means nothing to a person.
			c.Before, c.After = selfUpdateText(before.SelfUpdate), selfUpdateText(after.SelfUpdate)
		}
		switch {
		case l == nil:
			c.Change = "added"
		case n == nil:
			c.Change = "deleted"
		}
		out = append(out, c)
	}
	return out
}

// Pending lists an environment's staged changes: new services, image
// changes, changed settings (one per setting) and variable changes.
func Pending(ctx context.Context, q db.Querier, box *secrets.Box, wsID, envID uuid.UUID) ([]StagedChange, error) {
	svcs, err := services.InEnvironment(ctx, q, wsID, envID)
	if err != nil {
		return nil, err
	}
	names := map[uuid.UUID]string{}
	fresh := map[uuid.UUID]bool{} // never deployed: one "added" change, variables included
	// A part that ran and failed is not "added, nothing runs until its first
	// deploy" (#902): its changes say a deploy was tried.
	tried := map[uuid.UUID]bool{}
	if rows, err := q.Query(ctx, `select distinct unnest(service_ids) from deployments where workspace_id = $1 and environment_id = $2 and status = 'failed'`, wsID, envID); err == nil {
		for rows.Next() {
			var id uuid.UUID
			if rows.Scan(&id) == nil {
				tried[id] = true
			}
		}
		rows.Close()
	}
	onGH, err := buildsOnGitHub(ctx, q, wsID, envID)
	if err != nil {
		return nil, err
	}
	var out []StagedChange
	for _, s := range svcs {
		id := s.ID
		names[id] = s.Name
		if s.LiveSettings == nil {
			fresh[id] = true
			out = append(out, StagedChange{ID: "service:" + id.String(), Kind: KindService, ServiceID: &id, ServiceName: s.Name, Target: s.Name, Change: "added", After: s.Image + ":" + s.Tag, Tried: tried[id]})
			continue
		}
		// A part built from code takes its image from the build, not the
		// registry fields, so they never make an image change.
		if s.Source.Active != services.SourceGit && s.LiveTag != "" && (nextTag(s.Kind, s.Image, s.Tag, s.LiveImage, s.LiveTag) != s.LiveTag || s.Image != s.LiveImage) {
			c := StagedChange{ID: "image:" + id.String(), Kind: KindImage, ServiceID: &id, ServiceName: s.Name, Target: "tag", Change: "changed", Before: s.LiveTag, After: s.Tag}
			if s.Image != s.LiveImage {
				c.Target, c.Before, c.After = "image", s.LiveImage+":"+s.LiveTag, s.Image+":"+s.Tag
			}
			if switchingToGitHub(s, onGH) {
				c.Locked = "Switching to GitHub's image; it is replaced on the next GitHub build."
			}
			out = append(out, c)
		}
		for _, c := range SettingChanges(*s.LiveSettings, s.Settings) {
			c.ID, c.ServiceID, c.ServiceName = "settings:"+id.String()+":"+c.Target, &id, s.Name
			out = append(out, c)
		}
	}
	vars, err := variables.Pending(ctx, q, box, wsID, envID)
	if err != nil {
		return nil, err
	}
	for _, v := range vars {
		if v.ServiceID != nil && fresh[*v.ServiceID] {
			continue
		}
		c := StagedChange{ID: v.ID.String(), Kind: KindVariable, ServiceID: v.ServiceID, Target: v.Name, Change: string(v.Change), Secret: v.Secret, Before: v.Before, After: v.After}
		if v.ServiceID != nil {
			c.ServiceName = names[*v.ServiceID]
		}
		out = append(out, c)
	}
	return out, nil
}

// Discard drops staged changes (ids from Pending, or a variable's id; nil
// drops all) and says how many. Settings and images go back to what runs
// now. A new service cannot be discarded this way: delete it instead. A
// variable of a new service can, by its id (#1060).
func Discard(ctx context.Context, q db.Querier, wsID, envID uuid.UUID, ids []string) (int, error) {
	svcs, err := services.InEnvironment(ctx, q, wsID, envID)
	if err != nil {
		return 0, err
	}
	n := 0
	want := func(id string) bool { return ids == nil || slices.Contains(ids, id) }
	onGH, err := buildsOnGitHub(ctx, q, wsID, envID)
	if err != nil {
		return 0, err
	}
	fresh := map[uuid.UUID]bool{}
	for _, s := range svcs {
		if s.LiveSettings == nil {
			fresh[s.ID] = true
			continue
		}
		// As in Pending: a part built from code has no image change to undo.
		// The switch to GitHub's image is left as it is (#1956).
		if s.Source.Active != services.SourceGit && s.LiveTag != "" && want("image:"+s.ID.String()) && (s.Tag != s.LiveTag || s.Image != s.LiveImage) && !switchingToGitHub(s, onGH) {
			q1 := `update services set image = live_image, tag = live_tag where workspace_id = $1 and id = $2`
			if strings.HasPrefix(s.LiveImage, builtPrefix) && s.Source.Git.RepoID != 0 {
				// It runs an image built from Git and was switched to a
				// registry: undoing that builds from Git again, and the
				// built image is never taken for a registry's (#1752).
				q1 = `update services set source = jsonb_set(source, '{active}', '"git"') where workspace_id = $1 and id = $2`
			}
			if _, err := q.Exec(ctx, q1, wsID, s.ID); err != nil {
				return n, err
			}
			n++
		}
		next, live := fields(s.Settings), fields(*s.LiveSettings)
		changed := false
		for k := range mergeKeys(next, live) {
			if string(next[k]) == string(live[k]) || !want("settings:"+s.ID.String()+":"+k) {
				continue
			}
			if l, ok := live[k]; ok {
				next[k] = l
			} else {
				delete(next, k)
			}
			changed = true
			n++
		}
		if changed {
			b, _ := json.Marshal(next)
			if _, err := q.Exec(ctx, `update services set settings = $3 where workspace_id = $1 and id = $2`, wsID, s.ID, b); err != nil {
				return n, err
			}
		}
	}
	var varIDs []uuid.UUID
	if ids != nil {
		varIDs = []uuid.UUID{}
		for _, id := range ids {
			if u, err := uuid.Parse(id); err == nil && !strings.Contains(id, ":") {
				varIDs = append(varIDs, u)
			}
		}
	}
	v, err := variables.Discard(ctx, q, wsID, envID, varIDs, fresh)
	return n + v, err
}

// buildsOnGitHub says whether the app of environment envID builds on GitHub
// and envID is its production environment. An environment that is not in the
// workspace says no.
func buildsOnGitHub(ctx context.Context, q db.Querier, wsID, envID uuid.UUID) (bool, error) {
	var on bool
	err := q.QueryRow(ctx, `select p.build_where = 'github' and `+projects.ProductionEnvSQL+` is not distinct from e.id
		from environments e join projects p on p.id = e.project_id
		where e.id = $1 and e.workspace_id = $2`, envID, wsID).Scan(&on)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return on, err
}

// switchingToGitHub says whether s's image change is the app's move to GitHub
// that has not deployed yet: it still runs the image built on the server
// while it takes the one GitHub's workflow pushes. Undoing it would put the
// part back on the server's builds, and a push would build it twice (#1956).
// Once it has deployed from GitHub, a tag changed by hand is an ordinary
// change and is undone as one.
func switchingToGitHub(s services.Service, appBuildsOnGitHub bool) bool {
	// Switching until GitHub's image runs: from a server build, or from an
	// image picked from a registry before the move (#1968).
	return appBuildsOnGitHub && s.Source.BeforeGitHub != nil && s.Source.Git.RepoID != 0 &&
		s.LiveImage != "" && s.LiveImage != s.Image
}

func mergeKeys(a, b map[string]json.RawMessage) map[string]bool {
	out := map[string]bool{}
	for k := range a {
		out[k] = true
	}
	for k := range b {
		out[k] = true
	}
	return out
}

// ServiceSnapshot is what one service was deployed with. It names variable
// versions; it never holds a value.
type ServiceSnapshot struct {
	Image     string            `json:"image"`
	Tag       string            `json:"tag"`
	Settings  services.Settings `json:"settings"`
	Variables []variables.Ref   `json:"variables"`
	Deleted   []uuid.UUID       `json:"deletedVariables,omitempty"`
	// Automatic names the variables Stackstead filled at the deploy (never
	// their values), so the next deploy can say when a part stops getting
	// the workspace's mail (#1286 review). Absent on deploys before 1.6.1.
	Automatic []string `json:"automatic"`
}

// nextTag is the tag a service's next deploy runs. A database runs its
// moving tag pinned to one image ("8@sha256:…", #734); a next tag that is
// only the moving part of the pinned live one ("8") is the same version,
// not a change, so it keeps the pin. Older versions left databases in that
// state after every dashboard deploy, and the next deploy then followed
// the moving tag to whatever image it points at now (#1102). Only an update
// or an upgrade moves a database to another image.
func nextTag(kind, image, tag, liveImage, liveTag string) string {
	moving, _, pinned := strings.Cut(liveTag, "@")
	if kind == services.KindDatabase && pinned && image == liveImage && tag == moving {
		return liveTag
	}
	return tag
}

// Snapshot captures a service's next image, settings and variable versions.
func Snapshot(ctx context.Context, q db.Querier, wsID, serviceID uuid.UUID) (ServiceSnapshot, error) {
	var kind, image, tag, liveImage, liveTag string
	var raw []byte
	if err := q.QueryRow(ctx, `select kind, image, tag, settings, coalesce(live_image, ''), coalesce(live_tag, '') from services where workspace_id = $1 and id = $2`,
		wsID, serviceID).Scan(&kind, &image, &tag, &raw, &liveImage, &liveTag); err != nil {
		return ServiceSnapshot{}, err
	}
	tag = nextTag(kind, image, tag, liveImage, liveTag)
	snap := ServiceSnapshot{Image: image, Tag: tag, Settings: services.Defaults()}
	if err := json.Unmarshal(raw, &snap.Settings); err != nil {
		return ServiceSnapshot{}, err
	}
	refs, deleted, err := variables.Refs(ctx, q, wsID, serviceID)
	if err != nil {
		return ServiceSnapshot{}, err
	}
	snap.Variables, snap.Deleted = refs, deleted
	return snap, nil
}

// ApplyStaged makes what was deployed live: each service's snapshot settings,
// image and tag, and exactly the variable versions it used. Anything staged
// while the deploy ran stays staged. A database's next tag takes the pin the
// deploy gave its moving tag ("8" becomes "8@sha256:…"), so no change is
// left waiting that nobody made (#1102).
func ApplyStaged(ctx context.Context, q db.Querier, wsID, envID uuid.UUID, snaps map[uuid.UUID]ServiceSnapshot) error {
	return applyStaged(ctx, q, wsID, envID, snaps, variables.ApplyVersions)
}

// ApplyFirstDeploy is ApplyStaged for a part's first deploy from CI, the
// registry or Git: the part's own staged settings and variables go live, but
// not the environment's shared variable changes, which every other part
// shares (#1653).
func ApplyFirstDeploy(ctx context.Context, q db.Querier, wsID, envID uuid.UUID, snaps map[uuid.UUID]ServiceSnapshot) error {
	return applyStaged(ctx, q, wsID, envID, snaps, variables.ApplyFirstDeploy)
}

func applyStaged(ctx context.Context, q db.Querier, wsID, envID uuid.UUID, snaps map[uuid.UUID]ServiceSnapshot,
	apply func(context.Context, db.Querier, uuid.UUID, []variables.Ref, []uuid.UUID) error) error {
	for id, snap := range snaps {
		b, err := json.Marshal(snap.Settings)
		if err != nil {
			return err
		}
		if _, err := q.Exec(ctx, `update services set live_settings = $4, live_image = $5, live_tag = $6,
			tag = case when kind = 'database' and image = $5 and tag = split_part($6, '@', 1) then $6 else tag end
			where workspace_id = $1 and environment_id = $2 and id = $3`, wsID, envID, id, b, snap.Image, snap.Tag); err != nil {
			return err
		}
		if err := apply(ctx, q, wsID, snap.Variables, snap.Deleted); err != nil {
			return err
		}
	}
	return nil
}
