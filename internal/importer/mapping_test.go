// Tests for what each Dokploy item becomes in Stackstead, and its grade
// (design section 6): builds, databases, volumes, domains, variables,
// schedules and what stays behind.
package importer

import (
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/importer/dokploy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
)

func ref(id, name, app string) dokploy.ServiceRef {
	return dokploy.ServiceRef{ID: id, Name: name, AppName: app}
}

// project builds a one-environment project from the details given.
func project(d Details) dokploy.Project {
	env := dokploy.Environment{EnvironmentID: "e1", Name: "production"}
	for id, a := range d.Apps {
		env.Applications = append(env.Applications, ref(id, a.Name, a.AppName))
	}
	for id, c := range d.Composes {
		env.Compose = append(env.Compose, ref(id, c.Name, c.AppName))
	}
	for id, db := range d.DBs {
		r := ref(id, db.Name, db.AppName)
		switch db.Engine {
		case "postgres":
			env.Postgres = append(env.Postgres, r)
		case "redis":
			env.Redis = append(env.Redis, r)
		case "mysql":
			env.Mysql = append(env.Mysql, r)
		case "mariadb":
			env.Mariadb = append(env.Mariadb, r)
		}
	}
	return dokploy.Project{ProjectID: "p1", Name: "Shop", Environments: []dokploy.Environment{env}}
}

func app(id, name string, over func(*dokploy.Application)) dokploy.Application {
	a := dokploy.Application{ApplicationID: id, Name: name, AppName: name + "-x1", SourceType: "github", BuildType: "dockerfile",
		Owner: "org", Repository: name, Branch: "main", Replicas: 1, EnvironmentID: "e1"}
	if over != nil {
		over(&a)
	}
	return a
}

func mapOne(t *testing.T, d Details) Report {
	t.Helper()
	if d.Apps == nil {
		d.Apps = map[string]dokploy.Application{}
	}
	r, err := Map(project(d), d)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func item(t *testing.T, r Report, key string) Item {
	t.Helper()
	for _, it := range r.Items {
		if it.Key == key {
			return it
		}
	}
	t.Fatalf("no item %s in %+v", key, keys(r))
	return Item{}
}

func keys(r Report) []string {
	var out []string
	for _, it := range r.Items {
		out = append(out, it.Key)
	}
	return out
}

func TestMapGitDockerfileAppComes(t *testing.T) {
	r := mapOne(t, Details{Apps: map[string]dokploy.Application{"a1": app("a1", "web", nil)}})
	it := item(t, r, "application:a1")
	if it.Grade != Comes || it.Becomes.Kind != "app" || it.Becomes.Repo != "org/web" || it.Becomes.FromLastBuild || it.Becomes.Alias != "web-x1" || it.Becomes.Image != "web-x1" || it.Becomes.Tag != "latest" {
		t.Fatalf("item = %+v", it)
	}
}

func TestMapNixpacksAppKeepsLastBuild(t *testing.T) {
	r := mapOne(t, Details{Apps: map[string]dokploy.Application{"a1": app("a1", "api", func(a *dokploy.Application) { a.BuildType = "nixpacks" })}})
	it := item(t, r, "application:a1")
	if it.Grade != Note || !it.Becomes.FromLastBuild || it.Becomes.Image != "api-x1" || !strings.Contains(it.Note, "Railpack") {
		t.Fatalf("item = %+v", it)
	}
}

func TestMapBranchMajority(t *testing.T) {
	apps := map[string]dokploy.Application{
		"a1": app("a1", "one", nil), "a2": app("a2", "two", nil), "a3": app("a3", "three", nil),
		"a4": app("a4", "four", func(a *dokploy.Application) { a.Branch = "dev" }),
	}
	r := mapOne(t, Details{Apps: apps})
	if len(r.Environments) != 1 || r.Environments[0].Branch != "main" {
		t.Fatalf("environments = %+v", r.Environments)
	}
	four := item(t, r, "application:a4")
	if four.Grade != Note || !four.Becomes.FromLastBuild || !strings.Contains(four.Note, "dev") {
		t.Fatalf("app on another branch = %+v", four)
	}
	if one := item(t, r, "application:a1"); one.Becomes.FromLastBuild {
		t.Fatalf("app on the majority branch = %+v", one)
	}
}

func db(engine, id, name, image string) DB {
	return DB{Engine: engine, Database: dokploy.Database{ID: id, Name: name, AppName: name + "-z9", DockerImage: image,
		DatabaseName: "shop", DatabaseUser: "shop", DatabasePassword: "pw"}}
}

func TestMapPostgres14UpgradedNote(t *testing.T) {
	r := mapOne(t, Details{DBs: map[string]DB{"pg1": db("postgres", "pg1", "shop-db", "postgres:14")}})
	it := item(t, r, "postgres:pg1")
	b := it.Becomes
	if it.Grade != Comes || b.Kind != "database" || b.Engine != "postgres" || b.Version != "16" || b.User != "shop" || b.DBName != "shop" || b.Password != "pw" || b.Alias != "shop-db-z9" {
		t.Fatalf("item = %+v", it)
	}
	if !strings.Contains(it.Note, "14") || !strings.Contains(it.Note, "16") {
		t.Fatalf("note = %q, want both versions", it.Note)
	}
}

func TestMapPostGISIsAppStep(t *testing.T) {
	r := mapOne(t, Details{DBs: map[string]DB{"pg1": db("postgres", "pg1", "geo", "postgis/postgis:16-3.4")}})
	if it := item(t, r, "postgres:pg1"); it.Grade != Step || it.Becomes.Kind != "app" || it.Becomes.Image != "postgis/postgis" {
		t.Fatalf("item = %+v", it)
	}
}

func TestMapMySQLIsAppStep(t *testing.T) {
	r := mapOne(t, Details{DBs: map[string]DB{"m1": db("mysql", "m1", "wp-db", "mysql:8")}})
	it := item(t, r, "mysql:m1")
	if it.Grade != Step || it.Becomes.Kind != "app" || it.Becomes.Image != "mysql" || !strings.Contains(it.Note, "files") {
		t.Fatalf("item = %+v", it)
	}
}

func TestMapUnusedVolumeStays(t *testing.T) {
	a := app("a1", "web", func(a *dokploy.Application) {
		a.Mounts = []dokploy.Mount{{Type: "volume", VolumeName: "web-uploads", MountPath: "/u"}}
	})
	r := mapOne(t, Details{Apps: map[string]dokploy.Application{"a1": a},
		HostVolumes: map[string]int64{"web-uploads": 100, "web-x1-old-cache": 640}})
	if it := item(t, r, "volume:web-uploads"); it.Grade != Comes {
		t.Fatalf("used volume = %+v", it)
	}
	if it := item(t, r, "volume:web-x1-old-cache"); it.Grade != Stays || it.SizeBytes != 640 {
		t.Fatalf("unused volume = %+v", it)
	}
}

func TestMapDomainExtrasStay(t *testing.T) {
	inner, mw := "/api", "auth@file"
	a := app("a1", "web", func(a *dokploy.Application) {
		a.Domains = []dokploy.Domain{{Host: "shop.example", Port: 3000, HTTPS: true, InternalPath: &inner, CertificateType: "custom", Middlewares: &mw}}
	})
	r := mapOne(t, Details{Apps: map[string]dokploy.Application{"a1": a}})
	web := item(t, r, "application:a1")
	if len(web.Becomes.Domains) != 1 || web.Becomes.Domains[0].Host != "shop.example" || web.Becomes.Port != 3000 {
		t.Fatalf("domains = %+v", web.Becomes)
	}
	extras := item(t, r, "domain-extras:a1")
	for _, want := range []string{"internal path", "custom certificate", "middlewares"} {
		if extras.Grade != Stays || !strings.Contains(extras.Note, want) {
			t.Fatalf("extras = %+v, want %q named", extras, want)
		}
	}
}

func TestMapBackupsStay(t *testing.T) {
	r := mapOne(t, Details{DBs: map[string]DB{"pg1": db("postgres", "pg1", "shop-db", "postgres:16")}})
	if it := item(t, r, "dokploy-backups"); it.Grade != Stays || !strings.Contains(it.Note, "backup policy") {
		t.Fatalf("item = %+v", it)
	}
}

func TestResolveProjectAndEnvReferences(t *testing.T) {
	vars, stays := ResolveVariables("STRIPE=sk_live_1\nSHARED=s", "STAGE=prod", "KEY=${{project.STRIPE}}\nMODE=${{environment.STAGE}}-x\nPLAIN=1")
	got := map[string]string{}
	for _, v := range vars {
		got[v.Name] = v.Value
	}
	if got["KEY"] != "sk_live_1" || got["MODE"] != "prod-x" || got["PLAIN"] != "1" || len(stays) != 0 {
		t.Fatalf("vars = %v, stays %v", got, stays)
	}
	if _, ok := got["SHARED"]; ok {
		t.Fatal("a project variable no service refers to was copied into the service")
	}
}

func TestVaultReferenceStays(t *testing.T) {
	vars, stays := ResolveVariables("", "", "TOKEN=${{vault.github}}\nA=1")
	if len(vars) != 1 || vars[0].Name != "A" || len(stays) != 1 || stays[0] != "TOKEN" {
		t.Fatalf("vars %+v stays %v", vars, stays)
	}
}

func TestSecretByName(t *testing.T) {
	for name, want := range map[string]bool{"DB_PASSWORD": true, "API_KEY": true, "GITHUB_TOKEN": true, "PORT": false, "NODE_ENV": false} {
		if variables.LooksSecret(name) != want {
			t.Errorf("LooksSecret(%s) = %v", name, !want)
		}
	}
	vars, _ := ResolveVariables("", "", "DB_PASSWORD=x\nPORT=3000")
	for _, v := range vars {
		if v.Secret != (v.Name == "DB_PASSWORD") {
			t.Fatalf("var %+v", v)
		}
	}
}

func TestConvertScheduleLagos(t *testing.T) {
	got, note, err := ConvertSchedule("0 2 * * *", "Africa/Lagos")
	if err != nil || got != "0 1 * * *" || note != "" {
		t.Fatalf("got %q %q %v", got, note, err)
	}
}

func TestConvertScheduleLondonNotesDST(t *testing.T) {
	_, note, err := ConvertSchedule("0 2 * * *", "Europe/London")
	if err != nil || !strings.Contains(note, "daylight saving") {
		t.Fatalf("note %q %v", note, err)
	}
}

func TestConvertScheduleCrossesMidnight(t *testing.T) {
	got, _, err := ConvertSchedule("30 0 * * 1", "Asia/Tokyo")
	if err != nil || got != "30 15 * * 0" {
		t.Fatalf("got %q %v", got, err)
	}
}

func TestServerSchedulesStay(t *testing.T) {
	a := app("a1", "web", nil)
	on, off := true, false
	r := mapOne(t, Details{Apps: map[string]dokploy.Application{"a1": a}, Schedules: map[string][]dokploy.Schedule{
		"a1": {{ScheduleID: "s1", Name: "nightly", CronExpression: "0 3 * * *", Command: "php artisan x", ScheduleType: "application", Enabled: &on},
			{ScheduleID: "s2", Name: "prune", CronExpression: "0 4 * * *", Command: "docker system prune", ScheduleType: "server", Enabled: &on},
			{ScheduleID: "s3", Name: "purge", CronExpression: "0 5 * * *", Command: "php artisan purge", ScheduleType: "application", Enabled: &off},
			{ScheduleID: "s4", Name: "old", CronExpression: "0 6 * * *", Command: "php artisan old", ScheduleType: "application"}},
	}})
	// #2297: one turned off on Dokploy is not started here. A Dokploy that
	// does not say runs it.
	if it := item(t, r, "schedule:s3"); it.Grade != Stays || it.Becomes.Kind != "" || !strings.Contains(it.Note, "turned off") {
		t.Fatalf("a schedule that is off = %+v", it)
	}
	if it := item(t, r, "schedule:s4"); it.Becomes.Kind != "scheduled" {
		t.Fatalf("a schedule that does not say = %+v", it)
	}
	if it := item(t, r, "schedule:s1"); it.Becomes.Kind != "scheduled" || it.Becomes.Schedule != "0 3 * * *" || it.Becomes.Command != "php artisan x" {
		t.Fatalf("app schedule = %+v", it)
	}
	if it := item(t, r, "schedule:s2"); it.Grade != Stays || !strings.Contains(it.Note, "docker system prune") {
		t.Fatalf("server schedule = %+v", it)
	}
}

func TestMapComposeRunsDokploysBuiltImages(t *testing.T) {
	file := "services:\n  web:\n    build: .\n    volumes: [\"../files/up:/up\"]\n    networks: [dokploy-network]\nnetworks:\n  dokploy-network:\n    external: true\n"
	d := Details{Composes: map[string]dokploy.Compose{"c1": {ComposeID: "c1", Name: "shop", AppName: "shop-ab12"}}, ComposeFiles: map[string]string{"c1": file}}
	it := item(t, mapOne(t, d), "compose:c1")
	if it.Grade == Stays || !strings.Contains(it.Note, "shop-ab12-web") || strings.Contains(it.Note, "dokploy-network") {
		t.Fatalf("item = %+v", it)
	}
}

func TestMapDatabaseAsAppKeepsItsDataVolume(t *testing.T) {
	r := mapOne(t, Details{DBs: map[string]DB{"m1": db("mysql", "m1", "wp-db", "mysql:8")}})
	vols := item(t, r, "mysql:m1").Becomes.Volumes
	if len(vols) != 1 || vols[0].FromName != "wp-db-z9-data" || vols[0].MountPath != "/var/lib/mysql" {
		t.Fatalf("volumes = %+v", vols)
	}
}

// #330: on Dokploy every service shares one network, so an app can reach a
// database of another environment by name. Here each environment has its own
// network, so the report says so (With a note) and what to do.
func TestMapAppUsingDatabaseOfAnotherEnvironmentGetsANote(t *testing.T) {
	pg := db("postgres", "pg1", "shop-db", "postgres:16") // appName shop-db-z9
	web := app("a1", "web", func(a *dokploy.Application) {
		a.Env = "DATABASE_URL=postgres://shop:pw@shop-db-z9:5432/shop\nLONGER=shop-db-z9-replica"
	})
	other := app("a2", "api", func(a *dokploy.Application) {
		a.EnvironmentID = "e2"
		a.Env = "SOMETHING=shop-db-z99"
	})
	d := Details{Apps: map[string]dokploy.Application{"a1": web, "a2": other}, DBs: map[string]DB{"pg1": pg}}
	p := dokploy.Project{ProjectID: "p1", Name: "Shop", Environments: []dokploy.Environment{
		{EnvironmentID: "e1", Name: "production", Postgres: []dokploy.ServiceRef{ref("pg1", "shop-db", "shop-db-z9")}},
		{EnvironmentID: "e2", Name: "staging", Applications: []dokploy.ServiceRef{ref("a1", "web", web.AppName)}},
		{EnvironmentID: "e3", Name: "tools", Applications: []dokploy.ServiceRef{ref("a2", "api", other.AppName)}},
	}}
	r, err := Map(p, d)
	if err != nil {
		t.Fatal(err)
	}
	it := item(t, r, "application:a1")
	if it.Grade != Note || !strings.Contains(it.Note, "shop-db") || !strings.Contains(it.Note, "another Dokploy environment") || !strings.Contains(it.Note, "Move the database") {
		t.Fatalf("web = %+v", it)
	}
	if strings.Contains(it.Note, "pw") {
		t.Fatalf("the note shows a value: %s", it.Note)
	}
	// A name that only starts like the database's does not count.
	if it := item(t, r, "application:a2"); it.Grade != Comes || strings.Contains(it.Note, "another Dokploy environment") {
		t.Fatalf("api = %+v", it)
	}
	// In the database's own environment there is nothing to say.
	p.Environments[0].Applications = []dokploy.ServiceRef{ref("a1", "web", web.AppName)}
	p.Environments[1].Applications = nil
	r, _ = Map(p, d)
	if it := item(t, r, "application:a1"); it.Grade != Comes {
		t.Fatalf("same environment = %+v", it)
	}
}
