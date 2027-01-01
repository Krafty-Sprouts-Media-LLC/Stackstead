// Starting a part again with its current variables (Phase 9 database tools,
// task 8): a deploy of exactly what runs now (the same image, the same live
// settings) whose variables are read again, so a new database password
// reaches the app. Nothing staged goes with it and nothing staged is
// dropped; there is no build and no release step. Like any deploy it starts
// the new copies one at a time and checks them before the old ones stop, so
// when it fails, the copies that ran keep running as they were.
package deploys

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// liveBuild is the image built from Git that s runs, as the last deploy that
// put it live names it with its commit; false for a registry image.
func liveBuild(ctx context.Context, q db.Querier, s services.Service) (BuiltImage, bool) {
	var raw []byte
	if err := q.QueryRow(ctx, `select image_digests from deployments where workspace_id = $1 and $2 = any(service_ids)
		and status = 'succeeded' and image_digests ? $2::text order by created_at desc limit 1`, s.WorkspaceID, s.ID).Scan(&raw); err != nil {
		return BuiltImage{}, false
	}
	var imgs map[uuid.UUID]BuiltImage
	if json.Unmarshal(raw, &imgs) != nil {
		return BuiltImage{}, false
	}
	b, ok := imgs[s.ID]
	b.CheckRunID = 0
	return b, ok && b.Image == s.LiveImage+":"+s.LiveTag
}

// RestartWithVariables deploys a part again as it runs now, with its
// variables read again, and waits for the deploy. A part never deployed has
// nothing running, so nothing is done. The error is the deploy's own reason.
func (e *Engine) RestartWithVariables(ctx context.Context, wsID, serviceID uuid.UUID, label string) error {
	system := actions.Actor{Kind: actions.ActorSystem, Label: "Stackstead", Role: tenancy.RoleOwner}
	s, err := services.Get(ctx, e.d.Pool, system, wsID, serviceID)
	if err != nil {
		return err
	}
	if s.LiveSettings == nil || s.LiveImage == "" {
		return nil // never deployed: its first deploy reads the variables anyway
	}
	live := ServiceSnapshot{Image: s.LiveImage, Tag: s.LiveTag, Settings: *s.LiveSettings}
	req := Request{WorkspaceID: wsID, ServiceID: &s.ID, Trigger: TriggerRefresh, Actor: system,
		rollback: map[uuid.UUID]ServiceSnapshot{s.ID: live}, refresh: true, label: label}
	if b, ok := liveBuild(ctx, e.d.Pool, s); ok {
		req.images = map[uuid.UUID]BuiltImage{s.ID: b}
		req.Commit = b.Commit
	}
	id, err := e.Deploy(ctx, req)
	if err != nil {
		return err
	}
	d, err := e.Wait(ctx, id)
	if err != nil {
		return err
	}
	if d.Status != StatusSucceeded {
		why := strings.TrimSpace(d.Reason)
		if why == "" {
			why = "the deploy did not finish"
		}
		return errors.New(strings.TrimSuffix(why, "."))
	}
	return nil
}
