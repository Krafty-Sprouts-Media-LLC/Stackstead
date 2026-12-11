// The sample history: past deployments and the alerts a person would find
// waiting. Only the engine writes these in a real installation, so the seed
// writes them the engine's way (deploys.Create and SetStatus, alerts.Engine),
// with the times the drawing shows.
package devseed

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/alerts"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/backups"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
)

// goLive makes everything in every app live, as a first deploy does when it
// succeeds (deploys.ApplyStaged), so no app is "not deployed yet" (services.status) and nothing
// waits as a staged change.
func (s *seeder) goLive(ctx context.Context) error {
	for _, a := range sampleApps {
		snaps := map[uuid.UUID]deploys.ServiceSnapshot{}
		for _, p := range a.parts {
			id := s.svc[a.name+"/"+p.name]
			snap, err := deploys.Snapshot(ctx, s.Pool, s.ws, id)
			if err != nil {
				return err
			}
			snaps[id] = snap
		}
		if err := deploys.ApplyStaged(ctx, s.Pool, s.ws, s.env[a.name], snaps); err != nil {
			return err
		}
		// The engine marks a deployed service running when its deploy ends.
		if _, err := s.Pool.Exec(ctx, `update services set status = 'running' where workspace_id = $1 and environment_id = $2`, s.ws, s.env[a.name]); err != nil {
			return err
		}
	}
	return nil
}

// addDeployments records the sample releases, newest first as in the drawing.
func (s *seeder) addDeployments(ctx context.Context) error {
	if err := s.goLive(ctx); err != nil {
		return err
	}
	now := s.now()
	for _, x := range sampleDeploys {
		app, err := s.appNamed(x.app)
		if err != nil {
			return err
		}
		svc := s.svc[app.name+"/"+s.public[app.name]]
		trigger, by := deploys.TriggerGit, "GitHub"
		if x.by == "you" {
			trigger, by = deploys.TriggerDashboard, s.actor.Label
		}
		id, err := deploys.Create(ctx, s.Pool, deploys.Deployment{
			WorkspaceID: s.ws, EnvironmentID: s.env[app.name], ServiceID: &svc, ServiceIDs: []uuid.UUID{svc},
			Trigger: trigger, Tag: x.commit, StartedBy: by, Source: services.SourceGit, CommitSHA: x.commit, CommitMessage: x.msg,
		})
		if err != nil {
			return err
		}
		status, step, reason := deploys.StatusSucceeded, "", ""
		switch x.status {
		case "running":
			status = deploys.StatusRunning
		case "failed":
			status, step, reason = deploys.StatusFailed, x.failedStep, "The build stopped before the app could start. The previous version is still live."
		}
		if err := deploys.SetStatus(ctx, s.Pool, s.ws, id, status, step, reason); err != nil {
			return err
		}
		// The times the drawing shows, not the moment the seed ran.
		start := now.Add(-x.ago)
		var end *time.Time
		if x.status != "running" {
			e := start.Add(x.took)
			end = &e
		}
		if _, err := s.Pool.Exec(ctx, `update deployments set created_at = $2, started_at = $2, finished_at = $3 where id = $1`, id, start, end); err != nil {
			return err
		}
	}
	return nil
}

func (s *seeder) appNamed(name string) (sampleApp, error) {
	for _, a := range sampleApps {
		if a.name == name {
			return a, nil
		}
	}
	return sampleApp{}, fmt.Errorf("the sample deployments name an app that is not in the sample: %s", name)
}

// engineAt is the alert engine with its clock set to at.
func (s *seeder) engineAt(at time.Time) *alerts.Engine {
	e := *s.Alerts
	e.Now = func() time.Time { return at }
	return &e
}

// addAlerts opens the problems that need a person, and opens then resolves
// the ones in the drawing's "Solved" list.
func (s *seeder) addAlerts(ctx context.Context) error {
	now := s.now()
	ws := s.ws
	link := func(app string) string { return fmt.Sprintf("/w/%s/apps/%s", s.ws, s.proj[app]) }
	open := []alerts.Alert{
		{WorkspaceID: &ws, Kind: alerts.KindCrashing, SubjectKind: "service", SubjectID: s.svc["Telema/worker"], Name: "Telema's worker", Severity: alerts.Outage,
			Title: "Telema's worker runs out of memory", What: "Telema's worker stopped 3 times, each time at its 512 MB limit while clustering keywords.",
			Matters: "Jobs wait in Redis until it is back, so keyword clusters are late.", Todo: "Give the worker more memory, or look at what the clustering job holds on to.",
			Link: link("Telema"), Cause: &alerts.Cause{Strength: alerts.Known, Text: "It reached its 512 MB memory limit while clustering keywords.", Short: "Out of memory"}},
		{WorkspaceID: &ws, Kind: alerts.KindDeployFailed, SubjectKind: "service", SubjectID: s.svc["Beleteye/web"], Name: "Beleteye", Severity: alerts.Action,
			Title: "Beleteye's deploy stopped at Build", What: "The deploy of 4c1e7b2 stopped at Build with \"JavaScript heap out of memory\".",
			Matters: "The previous version is still live, so the site is fine, but the new digest emails are not out.", Todo: "Give builds on apps-01 more memory, then deploy again.",
			Link: link("Beleteye"), Cause: &alerts.Cause{Strength: alerts.Likely, Text: "Builds on apps-01 get 1 GB, and next build needs more.", Short: "Build ran out of memory"}},
		{WorkspaceID: &ws, Kind: alerts.KindDiskFilling, SubjectKind: "server", SubjectID: s.server["apps-01"], Name: "apps-01", Severity: alerts.Action,
			Title: "Disk filling: apps-01", What: "apps-01's disk will be full in about 21 days at its pace (81% now). 9.4 GB of it is build cache, safe to clear.",
			Matters: "When it is full, apps on it cannot write and may stop.", Todo: "Clear the build cache in the server's Settings, Builds, or give it a bigger disk.",
			Link: fmt.Sprintf("/w/%s/servers/%s", s.ws, s.server["apps-01"]), Cause: &alerts.Cause{Strength: alerts.Known, Text: "9.4 GB of it is build cache, safe to clear.", Short: "Build cache",
				Action: &alerts.CauseAction{Label: "Clear the build cache", Link: fmt.Sprintf("/w/%s/servers/%s/settings?sec=builds", s.ws, s.server["apps-01"])}}},
	}
	times := []time.Duration{41 * time.Minute, 26 * time.Minute, 7 * time.Hour}
	for i, a := range open {
		if err := s.engineAt(now.Add(-times[i])).Raise(ctx, a); err != nil {
			return err
		}
	}
	// Solved: opened, then cleared after the time the drawing gives.
	type solved struct {
		app, part, title, what string
		kind                   string
		ago, took              time.Duration
	}
	for _, r := range []solved{
		{"almanica", "web", "almanica stopped answering", "almanica stopped answering. It restarted by itself after 3 failed health checks.", alerts.KindSiteDown, 2 * day, 2 * minute},
		{"Bingegy", "web", "Bingegy answered slowly", "Bingegy answered slowly while Meilisearch was re-indexing. It ended by itself.", alerts.KindSlow, 3 * day, 18 * minute},
		{"Teme", "web", "Certificate for temecms.com renewed late", "The certificate for temecms.com renewed late: Let's Encrypt was rate-limiting, and the second try worked.", alerts.KindStopped, 9 * day, time.Hour},
	} {
		subject := s.svc[r.app+"/"+r.part]
		a := alerts.Alert{WorkspaceID: &ws, Kind: r.kind, SubjectKind: "service", SubjectID: subject, Name: r.app, Severity: alerts.Action,
			Title: r.title, What: r.what, Matters: "It is over, and nothing was lost.", Todo: "Nothing to do.", Link: link(r.app)}
		at := now.Add(-r.ago)
		if err := s.engineAt(at).Raise(ctx, a); err != nil {
			return err
		}
		if err := s.engineAt(at.Add(r.took)).Clear(ctx, &ws, r.kind, subject); err != nil {
			return err
		}
	}
	return nil
}

// addBackups gives the workspace what its nightly backups leave behind: one
// ready storage, the default policy, every managed database attached to it,
// and 14 nights of finished runs, as the scheduler and the helpers would record
// them (the drawing's Backups page shows 14 nights, none missed).
func (s *seeder) addBackups(ctx context.Context) error {
	store := backups.Storage{WorkspaceID: s.ws, Name: "Cloudflare R2", Endpoint: "https://account.r2.cloudflarestorage.com",
		Bucket: "stackstead-backups", Region: "auto", AccessKeyID: "sample", SecretSealed: []byte("sample")}
	now := s.now()
	store.CheckedAt = &now
	if err := backups.SaveStorage(ctx, s.Pool, &store); err != nil {
		return err
	}
	pol := backups.Policy{WorkspaceID: s.ws, Name: "Every night", Every: "day", At: "02:00", KeepDaily: 14,
		StorageIDs: []uuid.UUID{store.ID}, IsDefault: true}
	if err := backups.SavePolicy(ctx, s.Pool, &pol); err != nil {
		return err
	}
	// The latest 02:00 UTC that has already passed, then 13 nights before it.
	last := now.UTC().Truncate(24 * time.Hour).Add(2 * time.Hour)
	if last.After(now) {
		last = last.Add(-day)
	}
	var used int64
	for _, a := range sampleApps {
		for _, p := range a.parts {
			if p.kind != kindManaged {
				continue
			}
			svc := s.svc[a.name+"/"+p.name]
			if err := backups.Attach(ctx, s.Pool, backups.Attachment{ServiceID: svc, PolicyID: pol.ID, Parts: []string{backups.PartDatabase}}); err != nil {
				return err
			}
			size := int64(40+len(a.name)*13+len(p.name)*7) << 20
			for n := 0; n < 14; n++ {
				at := last.Add(-time.Duration(n) * day).Add(time.Duration(len(a.name)%9) * minute)
				run := backups.Run{WorkspaceID: s.ws, ServiceID: svc, StorageID: store.ID, Part: backups.PartDatabase,
					Trigger: "schedule", QueuedAt: at}
				if _, err := backups.QueueRun(ctx, s.Pool, &run); err != nil {
					return err
				}
				if err := backups.FinishRunAt(ctx, s.Pool, run.ID, backups.RunSucceeded, "", fmt.Sprintf("%08x", run.ID[:4]), size, at.Add(time.Minute)); err != nil {
					return err
				}
			}
			used += size * 14
		}
	}
	store.UsedBytes = used
	return backups.SaveStorage(ctx, s.Pool, &store)
}
