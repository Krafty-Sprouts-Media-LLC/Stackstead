// Tests for services: creating them with checked settings, names, roles,
// deploy groups and schedules.
package services_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

type fixture struct {
	pool *pgxpool.Pool
	reg  *actions.Registry
	ws   uuid.UUID
	env  uuid.UUID
}

func as(role tenancy.Role) actions.Actor {
	return actions.Actor{Kind: actions.ActorPerson, Label: "p@example.com", Role: role}
}

func setup(t *testing.T) *fixture {
	t.Helper()
	ctx := context.Background()
	pool := dbtest.New(t)
	ws, _ := tenancy.NewStore(pool).CreateWorkspace(ctx, pool, "W")
	srv := uuid.Must(uuid.NewV7())
	if _, err := pool.Exec(ctx, `insert into servers (id, workspace_id, name) values ($1, $2, 'main-01')`, srv, ws.ID); err != nil {
		t.Fatal(err)
	}
	f := &fixture{pool: pool, reg: actions.NewRegistry(pool), ws: ws.ID}
	projects.RegisterActions(f.reg)
	services.RegisterActions(f.reg)
	p, err := f.exec(as(tenancy.RoleOwner), "project.create", map[string]any{"name": "Booking"})
	if err != nil {
		t.Fatal(err)
	}
	e, err := f.exec(as(tenancy.RoleOwner), "environment.create", map[string]any{"projectId": p["id"], "name": "production", "serverId": srv})
	if err != nil {
		t.Fatal(err)
	}
	f.env = e["id"].(uuid.UUID)
	return f
}

func (f *fixture) exec(a actions.Actor, name string, in any) (map[string]any, error) {
	raw, _ := json.Marshal(in)
	out, err := f.reg.Execute(context.Background(), name, actions.Call{Actor: a, WorkspaceID: f.ws, Input: raw})
	if err != nil {
		return nil, err
	}
	m, _ := out.(map[string]any)
	return m, nil
}

func (f *fixture) create(a actions.Actor, name string, settings map[string]any) (map[string]any, error) {
	return f.exec(a, "service.create", map[string]any{"environmentId": f.env, "kind": "app", "name": name, "image": "ghcr.io/org/booking-api", "tag": "v1.4.2", "settings": settings})
}

func TestServiceCreate_DeveloperAllowedViewerForbidden(t *testing.T) {
	f := setup(t)
	out, err := f.create(as(tenancy.RoleDeveloper), "booking-api", map[string]any{"port": 3000})
	if err != nil {
		t.Fatal(err)
	}
	s, err := services.Get(context.Background(), f.pool, as(tenancy.RoleDeveloper), f.ws, out["id"].(uuid.UUID))
	if err != nil {
		t.Fatal(err)
	}
	// Defaults the design pins: one copy, a 30 s graceful stop, a weak "stays up" check until a real one is set.
	if s.Name != "booking-api" || s.Tag != "v1.4.2" || s.Settings.Replicas != 1 || s.Settings.StopGrace.Seconds() != 30 || s.Settings.Health.Kind != "stays-up" || s.Settings.Port != 3000 {
		t.Fatalf("service = %+v", s)
	}
	if _, err := f.create(as(tenancy.RoleViewer), "other", nil); !errors.Is(err, actions.ErrForbidden) {
		t.Fatalf("viewer = %v, want forbidden", err)
	}
}

func TestServiceCreate_NameUniquePerEnvironment(t *testing.T) {
	f := setup(t)
	if _, err := f.create(as(tenancy.RoleDeveloper), "booking-api", nil); err != nil {
		t.Fatal(err)
	}
	_, err := f.create(as(tenancy.RoleDeveloper), "Booking-API", nil)
	if err == nil || !strings.Contains(err.Error(), "already has a service called booking-api") {
		t.Fatalf("duplicate = %v", err)
	}
}

// Names become network names, and settings reach the helper: both are checked
// here so nothing unsafe gets that far (issues #84 and #85).
func TestServiceCreate_RefusesUnsafeNamesAndSettings(t *testing.T) {
	f := setup(t)
	dev := as(tenancy.RoleDeveloper)
	for name, want := range map[string]string{
		"ss-0f9c2b7e-12345678": "cannot start with ss-",
		"Booking API":          "lowercase letters, digits and dashes",
		"":                     "Give the service a name",
	} {
		if _, err := f.create(dev, name, nil); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("name %q = %v, want %q", name, err, want)
		}
	}
	for _, tc := range []struct {
		settings map[string]any
		want     string
	}{
		{map[string]any{"health": map[string]any{"kind": "http", "path": "@evil.example/", "port": 80}}, "must start with /"},
		{map[string]any{"health": map[string]any{"kind": "http", "path": "/ok\r\nHost: x", "port": 80}}, "must start with /"},
		{map[string]any{"health": map[string]any{"kind": "http", "path": "/health"}}, "Set the port the health check uses"},
		{map[string]any{"stopGrace": "2h"}, "at most 60 minutes"},
		{map[string]any{"replicas": 50}, "between 0 and 20"},
		{map[string]any{"schedule": "whenever"}, "Use cron (for example 0 3 * * *)"},
		{map[string]any{"ports": []any{map[string]any{"host": 70000, "container": 22}}}, "between 1 and 65535"},
	} {
		if _, err := f.create(dev, "svc", tc.settings); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("settings %v = %v, want %q", tc.settings, err, tc.want)
		}
	}
}

func TestParseSchedule(t *testing.T) {
	for in, want := range map[string]string{
		"0 3 * * *":             "0 3 * * *",
		"every 15 minutes":      "*/15 * * * *",
		"every hour":            "0 * * * *",
		"every day at 03:00":    "0 3 * * *",
		"Every day at 3:30":     "30 3 * * *",
		"every monday at 09:15": "15 9 * * 1",
	} {
		got, err := services.ParseSchedule(in)
		if err != nil || got != want {
			t.Errorf("ParseSchedule(%q) = %q, %v, want %q", in, got, err, want)
		}
	}
	// The last two name dates that never come: a helper would take such a
	// schedule as always due.
	for _, bad := range []string{"every day at 25:00", "sometimes", "every 0 minutes", "0 0 30 2 *", "0 0 31 4,6,9,11 *"} {
		if _, err := services.ParseSchedule(bad); err == nil {
			t.Errorf("ParseSchedule(%q) succeeded", bad)
		}
	}
}

func TestGroups_ServicesJoinInTheirEnvironment(t *testing.T) {
	f := setup(t)
	dev := as(tenancy.RoleDeveloper)
	web, _ := f.create(dev, "web", nil)
	g, err := f.exec(dev, "group.create", map[string]any{"environmentId": f.env, "name": "booking", "imageRepo": "ghcr.io/org/booking"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.exec(dev, "service.set_group", map[string]any{"serviceId": web["id"], "groupId": g["id"]}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.exec(dev, "group.set_release", map[string]any{"groupId": g["id"], "command": []string{"php", "artisan", "migrate", "--force"}}); err != nil {
		t.Fatal(err)
	}
	s, _ := services.Get(context.Background(), f.pool, dev, f.ws, web["id"].(uuid.UUID))
	if s.GroupID == nil || *s.GroupID != g["id"].(uuid.UUID) {
		t.Fatalf("group = %v", s.GroupID)
	}
	grp, err := services.GetGroup(context.Background(), f.pool, dev, f.ws, g["id"].(uuid.UUID))
	if err != nil || strings.Join(grp.ReleaseCommand, " ") != "php artisan migrate --force" {
		t.Fatalf("group = %+v, %v", grp, err)
	}
	// #732: before and after; a later save of the release step alone keeps them.
	if _, err := f.exec(dev, "group.set_release", map[string]any{"groupId": g["id"], "command": []string{"php", "artisan", "migrate", "--force"},
		"before": []string{"php", "artisan", "down"}, "after": []string{"php", "artisan", "up"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.exec(dev, "group.set_release", map[string]any{"groupId": g["id"], "command": []string{"php", "artisan", "migrate"}}); err != nil {
		t.Fatal(err)
	}
	grp, _ = services.GetGroup(context.Background(), f.pool, dev, f.ws, g["id"].(uuid.UUID))
	if strings.Join(grp.BeforeRelease, " ") != "php artisan down" || strings.Join(grp.AfterDeploy, " ") != "php artisan up" {
		t.Fatalf("before %v after %v", grp.BeforeRelease, grp.AfterDeploy)
	}
}

func TestRequiredVars_FromEnvExample(t *testing.T) {
	f := setup(t)
	dev := as(tenancy.RoleDeveloper)
	web, _ := f.create(dev, "web", nil)
	example := "# Mail\nSMTP_HOST=smtp.example.com\nSMTP_PASSWORD=\nexport APP_KEY=base64:abc\n\n  # comment\nDATABASE_URL\n"
	if _, err := f.exec(dev, "service.set_required_vars", map[string]any{"serviceId": web["id"], "envExample": example}); err != nil {
		t.Fatal(err)
	}
	s, _ := services.Get(context.Background(), f.pool, dev, f.ws, web["id"].(uuid.UUID))
	if got := strings.Join(s.Settings.RequiredVars, ","); got != "APP_KEY,DATABASE_URL,SMTP_HOST,SMTP_PASSWORD" {
		t.Fatalf("required = %s", got)
	}
}
