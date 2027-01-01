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
		{"hub limit", "pull", "could not download nginx:1.27: toomanyrequests: You have reached your pull rate limit.", alerts.Known,
			"Docker Hub refused: too many image downloads. Sign in to a registry or wait an hour."},
		{"image missing", "pull", "could not download ghcr.io/acme/web:v9: manifest for ghcr.io/acme/web:v9 not found: manifest unknown", alerts.Known,
			"The image ghcr.io/acme/web:v9 was not found."},
		{"missing or private", "pull", "could not download acme/private:1: pull access denied for acme/private, repository does not exist or may require 'docker login': denied", alerts.Likely,
			"The image was not found, or its registry needs a sign-in."},
		{"sign-in refused", "pull", "could not download ghcr.io/acme/web:v9: unauthorized: authentication required", alerts.Known,
			"The registry refused the sign-in."},
		{"pull words outside pull", "build", "#5 git fetch: unauthorized\n#5 ERROR: not found", alerts.NoClear,
			"Nothing Stackstead checks explains it."},
		{"build oom", "build", "#9 [4/6] RUN npm run build\n#9 ERROR: process \"/bin/sh -c npm run build\" did not complete successfully: exit code: 137", alerts.Likely,
			"The build ran out of memory."},
		{"never answered", "start", "web did not answer on port 3000 at /health within 1m0s", alerts.Likely,
			"The new version never answered on port 3000. The old one keeps running."},
		{"never accepted", "start", "web did not accept connections on port 5432 within 1m0s", alerts.Likely,
			"The new version never answered on port 5432. The old one keeps running."},
		{"server error", "start", "web did not answer on port 3000 at /health (last answer was 503) within 1m0s", alerts.Likely,
			"The new version answered 503 on /health. The old one keeps running."},
		{"wrong path", "start", "web did not answer on port 3000 at /healthz (last answer was 404) within 1m0s", alerts.Likely,
			"The new version answered 404 on /healthz, not 200. The old one keeps running."},
		{"512 MB is no status", "start", "memory limit 512 MB; the copy stopped (exit code 1) before it was ready", alerts.Likely,
			"The new version stopped before it was ready: the app stopped with an error (exit 1). The old one keeps running."},
		{"health command", "start", `app health command "wget -q --spider http://localhost:3000/healthz" did not succeed within 10s`, alerts.Likely,
			"Its health check did not pass within 10s. The old one keeps running."},
		{"clock is no port", "start", "14:05 listen: address already in use", alerts.Known,
			"Another program already uses its port."},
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
	if f := facts(disk); !strings.Contains(f, "main-01's disk is 100% used") || disk.Action == nil || disk.Action.Link != "/w/x/servers/s/settings?sec=builds" {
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

// A rule finds its line whatever its capitals, and reads its port and code
// from it as written.
func TestDeployCause_CapitalsInTheAppsOwnLine(t *testing.T) {
	srv := alerts.DeployServer{Name: "apps-01"}
	for output, want := range map[string]string{
		"web stopped while starting: Did not answer on port 5432":             "port 5432",
		"web stopped while starting: Did not accept connections on port 5432": "port 5432",
		"DID NOT ANSWER on port 3000 at /Health (Last answer was 503)":        "503 on /Health",
		"Health command curl did not succeed within 30s":                      "within 30s",
		"The copy stopped (exit code 137) before it was ready":                "exit 137",
		"d\u0130d not answer on port 5432":                                    "",
	} {
		c := alerts.DeployCause("start", output, srv)
		if want == "" {
			continue // it only must not stop the control server
		}
		if c == nil || !strings.Contains(c.Text, want) {
			t.Errorf("%q: %+v, want %q", output, c, want)
		}
	}
}
