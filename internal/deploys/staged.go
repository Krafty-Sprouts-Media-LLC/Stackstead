// Package deploys stages changes, records deployments and their logs, keeps
// the trigger log and scheduled job runs, and (engine.go) carries out
// deploys. This file: staged changes, which are wherever a service's or
// variable's next value differs from its live one.
package deploys

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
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
}

// text shows a JSON value plainly: strings without quotes.
func text(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	return string(raw)
}

func fields(s services.Settings) map[string]json.RawMessage {
	b, _ := json.Marshal(s)
	m := map[string]json.RawMessage{}
	_ = json.Unmarshal(b, &m)
	return m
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
	var out []StagedChange
	for _, s := range svcs {
		id := s.ID
		names[id] = s.Name
		if s.LiveSettings == nil {
			fresh[id] = true
			out = append(out, StagedChange{ID: "service:" + id.String(), Kind: KindService, ServiceID: &id, ServiceName: s.Name, Target: s.Name, Change: "added", After: s.Image + ":" + s.Tag, Tried: tried[id]})
			continue
		}
		if s.LiveTag != "" && (s.Tag != s.LiveTag || s.Image != s.LiveImage) {
			c := StagedChange{ID: "image:" + id.String(), Kind: KindImage, ServiceID: &id, ServiceName: s.Name, Target: "tag", Change: "changed", Before: s.LiveTag, After: s.Tag}
			if s.Image != s.LiveImage {
				c.Target, c.Before, c.After = "image", s.LiveImage+":"+s.LiveTag, s.Image+":"+s.Tag
			}
			out = append(out, c)
		}
		next, live := fields(s.Settings), fields(*s.LiveSettings)
		keys := make([]string, 0, len(next)+len(live))
		for k := range next {
			keys = append(keys, k)
		}
		for k := range live {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		for _, k := range slices.Compact(keys) {
			n, l := next[k], live[k]
			if string(n) == string(l) {
				continue
			}
			c := StagedChange{ID: "settings:" + id.String() + ":" + k, Kind: KindSettings, ServiceID: &id, ServiceName: s.Name, Target: k, Change: "changed", Before: text(l), After: text(n)}
			switch {
			case l == nil:
				c.Change = "added"
			case n == nil:
				c.Change = "deleted"
			}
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
	fresh := map[uuid.UUID]bool{}
	for _, s := range svcs {
		if s.LiveSettings == nil {
			fresh[s.ID] = true
			continue
		}
		if s.LiveTag != "" && want("image:"+s.ID.String()) && (s.Tag != s.LiveTag || s.Image != s.LiveImage) {
			if _, err := q.Exec(ctx, `update services set image = live_image, tag = live_tag where workspace_id = $1 and id = $2`, wsID, s.ID); err != nil {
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
}

// Snapshot captures a service's next image, settings and variable versions.
func Snapshot(ctx context.Context, q db.Querier, wsID, serviceID uuid.UUID) (ServiceSnapshot, error) {
	var image, tag string
	var raw []byte
	if err := q.QueryRow(ctx, `select image, tag, settings from services where workspace_id = $1 and id = $2`, wsID, serviceID).Scan(&image, &tag, &raw); err != nil {
		return ServiceSnapshot{}, err
	}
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
// while the deploy ran stays staged.
func ApplyStaged(ctx context.Context, q db.Querier, wsID, envID uuid.UUID, snaps map[uuid.UUID]ServiceSnapshot) error {
	for id, snap := range snaps {
		b, err := json.Marshal(snap.Settings)
		if err != nil {
			return err
		}
		if _, err := q.Exec(ctx, `update services set live_settings = $4, live_image = $5, live_tag = $6
			where workspace_id = $1 and environment_id = $2 and id = $3`, wsID, envID, id, b, snap.Image, snap.Tag); err != nil {
			return err
		}
		if err := variables.ApplyVersions(ctx, q, wsID, snap.Variables, snap.Deleted); err != nil {
			return err
		}
	}
	return nil
}
