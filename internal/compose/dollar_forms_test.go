// Tests that an imported value deploys with what Compose gives for a bare
// $NAME and for $$ (#1691): the import rewrites them into the form the
// deploy reads, and leaves the deploy's reading of typed values alone.
package compose_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
)

const dollarFile = `services:
  web:
    image: nginx:1.29
    ports: ["8080:80"]
    environment:
      BARE: $SITE_URL
      DOLLAR: "${SITE_URL:-x}$$y"
      PASS: "pa$$word"
      ESC: "$${KEEP}"
      PLAIN: "cost$"
`

func TestPlan_DollarFormsAreRequiredAsComposeReadsThem(t *testing.T) {
	p := plan(t, []byte(dollarFile), nil)
	web := svc(p, "web")
	if web == nil {
		t.Fatal("web not imported")
	}
	if !slices.Contains(web.Settings.RequiredVars, "SITE_URL") {
		t.Errorf("required = %v, want SITE_URL", web.Settings.RequiredVars)
	}
	if slices.Contains(web.Settings.RequiredVars, "y") || slices.Contains(web.Settings.RequiredVars, "word") {
		t.Errorf("required = %v, want no name found inside $$", web.Settings.RequiredVars)
	}
}

func TestImport_DollarFormsDeployAsCompose(t *testing.T) {
	f := setupDB(t)
	ctx := context.Background()
	f.must(t, dev, "compose.import", map[string]any{"environmentId": f.env, "file": dollarFile})
	var web uuid.UUID
	if err := f.pool.QueryRow(ctx, `select id from services where environment_id = $1 and name = 'web'`, f.env).Scan(&web); err != nil {
		t.Fatal(err)
	}
	if err := variables.Insert(ctx, f.pool, f.box, f.ws, f.env, &web, "SITE_URL", "https://blog.example.com", variables.Meta{Version: 1}); err != nil {
		t.Fatal(err)
	}
	r, err := variables.Resolve(ctx, f.pool, f.box, f.ws, web, nil, variables.Next)
	if err != nil {
		t.Fatal(err)
	}
	for k, want := range map[string]string{
		"BARE":   "https://blog.example.com",
		"DOLLAR": "https://blog.example.com$y",
		"PASS":   "pa$word",
		"ESC":    "${KEEP}",
		"PLAIN":  "cost$",
	} {
		if r.Env[k] != want {
			t.Errorf("%s = %q, want %q", k, r.Env[k], want)
		}
	}
}

// A value typed in the dashboard is not rewritten.
func TestImport_TypedDollarsStayAsTyped(t *testing.T) {
	f := setupDB(t)
	ctx := context.Background()
	f.must(t, dev, "compose.import", map[string]any{"environmentId": f.env, "file": dollarFile})
	var web uuid.UUID
	if err := f.pool.QueryRow(ctx, `select id from services where environment_id = $1 and name = 'web'`, f.env).Scan(&web); err != nil {
		t.Fatal(err)
	}
	if err := variables.Insert(ctx, f.pool, f.box, f.ws, f.env, &web, "SECRET_PW", "pa$$word$X", variables.Meta{Version: 1}); err != nil {
		t.Fatal(err)
	}
	if err := variables.Insert(ctx, f.pool, f.box, f.ws, f.env, &web, "SITE_URL", "u", variables.Meta{Version: 1}); err != nil {
		t.Fatal(err)
	}
	r, err := variables.Resolve(ctx, f.pool, f.box, f.ws, web, nil, variables.Next)
	if err != nil {
		t.Fatal(err)
	}
	if r.Env["SECRET_PW"] != "pa$$word$X" {
		t.Errorf("SECRET_PW = %q, want as typed", r.Env["SECRET_PW"])
	}
}

// A value Compose reads in a way the deploy form cannot say (a $ right
// before a reference) is kept and the report says so.
func TestPlan_DollarBeforeReferenceIsReported(t *testing.T) {
	p := plan(t, []byte("services:\n  web:\n    image: nginx:1.29\n    environment:\n      TRICKY: \"$$$SITE_URL\"\n"), nil)
	var lines []string
	for _, l := range p.Report {
		lines = append(lines, l.Text)
	}
	if !reportSays(lines, "TRICKY") || !strings.Contains(strings.Join(lines, "\n"), "Compose") {
		t.Errorf("report = %v, want a line on TRICKY naming Compose", lines)
	}
}
