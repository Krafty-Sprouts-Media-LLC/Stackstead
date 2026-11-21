// Tests for the cause of a failed deploy (design 2026-11-20-alert-cause,
// 7.3): plain-word rules on the failed step's output, first match wins.
package alerts_test

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/alerts"
)

func TestDeployCause(t *testing.T) {
	srv := alerts.DeployServer{Name: "main-01", Link: "/w/x/servers/s", DiskPct: 100, DiskKnown: true}
	for _, c := range []struct {
		name, step, output string
		strength, text     string
	}{
		{"disk full", "build", "#7 ERROR: failed to copy: write /var/lib/docker/x: no space left on device", alerts.Known,
			"main-01's disk is full, so the build had no room."},
		{"port in use", "start", "Error starting userland proxy: listen tcp4 0.0.0.0:8080: bind: address already in use", alerts.Known,
			"Another program already uses port 8080."},
		{"node port in use", "start", "Error: listen EADDRINUSE: address already in use :::3000", alerts.Known,
			"Another program already uses port 3000."},
		{"hub limit", "pull", "toomanyrequests: You have reached your pull rate limit.", alerts.Known,
			"Docker Hub refused: too many image downloads. Sign in to a registry or wait an hour."},
		{"image missing", "pull", "Error response from daemon: manifest for ghcr.io/acme/web:v9 not found: manifest unknown", alerts.Known,
			"The image ghcr.io/acme/web:v9 was not found."},
		{"sign-in refused", "pull", "Error response from daemon: pull access denied for acme/private, repository does not exist or may require 'docker login': denied", alerts.Known,
			"The registry or Git refused the sign-in."},
		{"build oom", "build", "#9 [4/6] RUN npm run build\n#9 ERROR: process \"/bin/sh -c npm run build\" did not complete successfully: exit code: 137", alerts.Likely,
			"The build ran out of memory."},
		{"never listened", "health", "GET http://10.0.3.4:3000/health: dial tcp 10.0.3.4:3000: connect: connection refused", alerts.Likely,
			"The new version never listened on port 3000. The old one keeps running."},
		{"server error", "health", "GET /health answered 502 Bad Gateway", alerts.Likely,
			"The new version answered 502 on /health. The old one keeps running."},
		{"nothing fits", "build", "step 3\nnpm ERR! Missing script: \"build\"", alerts.NoClear,
			"Nothing Stackstead checks explains it."},
	} {
		got := alerts.DeployCause(c.step, c.output, srv)
		if got == nil || got.Strength != c.strength || got.Text != c.text {
			t.Errorf("%s: cause %+v", c.name, got)
		}
	}
	none := alerts.DeployCause("build", "step 3\nnpm ERR! Missing script: \"build\"", srv)
	if f := facts(none); !strings.Contains(f, "It failed at the build step") || !strings.Contains(f, `npm ERR! Missing script: "build"`) {
		t.Fatalf("no clear cause facts %q", f)
	}
	disk := alerts.DeployCause("build", "no space left on device", srv)
	if f := facts(disk); !strings.Contains(f, "main-01's disk is 100% used") || disk.Action == nil || disk.Action.Link != "/w/x/servers/s/builds" {
		t.Fatalf("disk facts %q action %+v", f, disk.Action)
	}
}

func TestDeployFailedAlertCarriesCause(t *testing.T) {
	w := newRWorld(t)
	ctx := context.Background()
	dep := uuid.New()
	var env uuid.UUID
	_ = w.pool.QueryRow(ctx, `select environment_id from services where id = $1`, w.svc).Scan(&env)
	if _, err := w.pool.Exec(ctx, `insert into deployments (id, workspace_id, environment_id, service_id, service_ids, trigger) values ($1, $2, $3, $4, array[$4]::uuid[], 'dashboard')`,
		dep, w.ws, env, w.svc); err != nil {
		t.Fatal(err)
	}
	if _, err := w.pool.Exec(ctx, `insert into deployment_steps (deployment_id, key, state, log_tail) values ($1, 'build:web', 'failed', 'write x: no space left on device')`, dep); err != nil {
		t.Fatal(err)
	}
	w.r.DeployFailed(ctx, w.ws, w.svc, dep, "build", "The build failed.")
	var strength, short string
	_ = w.pool.QueryRow(ctx, `select cause_strength, cause_short from alerts where kind = 'deploy-failed'`).Scan(&strength, &short)
	if strength != "known" || short != "the disk is full" {
		t.Fatalf("deploy failed cause %q %q", strength, short)
	}
}
