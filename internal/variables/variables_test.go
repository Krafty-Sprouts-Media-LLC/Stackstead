// Tests for variables: the three layers, files, limits to services, sealing
// at rest, masking, revealing, and next versus live values.
package variables_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/notify"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

type fixture struct {
	pool        *pgxpool.Pool
	box         *secrets.Box
	reg         *actions.Registry
	ws, env     uuid.UUID
	web, worker uuid.UUID
}

func as(role tenancy.Role) actions.Actor {
	return actions.Actor{Kind: actions.ActorPerson, Label: "p@example.com", Role: role}
}

func setup(t *testing.T) *fixture {
	t.Helper()
	ctx := context.Background()
	pool := dbtest.New(t)
	box, _ := secrets.LoadOrCreateKey(filepath.Join(t.TempDir(), "k"))
	ws, _ := tenancy.NewStore(pool).CreateWorkspace(ctx, pool, "W")
	srv := uuid.Must(uuid.NewV7())
	_, _ = pool.Exec(ctx, `insert into servers (id, workspace_id, name) values ($1, $2, 'main-01')`, srv, ws.ID)
	f := &fixture{pool: pool, box: box, reg: actions.NewRegistry(pool), ws: ws.ID}
	projects.RegisterActions(f.reg)
	services.RegisterActions(f.reg)
	variables.RegisterActions(f.reg, box)
	p := f.must(t, as(tenancy.RoleOwner), "project.create", map[string]any{"name": "Booking"})
	e := f.must(t, as(tenancy.RoleOwner), "environment.create", map[string]any{"projectId": p["id"], "name": "production", "serverId": srv})
	f.env = e["id"].(uuid.UUID)
	f.web = f.must(t, as(tenancy.RoleOwner), "service.create", map[string]any{"environmentId": f.env, "name": "web", "image": "app"})["id"].(uuid.UUID)
	f.worker = f.must(t, as(tenancy.RoleOwner), "service.create", map[string]any{"environmentId": f.env, "name": "worker", "image": "app"})["id"].(uuid.UUID)
	return f
}

func (f *fixture) exec(a actions.Actor, name string, in any) (map[string]any, error) {
	raw, _ := json.Marshal(in)
	out, err := f.reg.Execute(context.Background(), name, actions.Call{Actor: a, WorkspaceID: f.ws, Input: raw})
	m, _ := out.(map[string]any)
	return m, err
}

func (f *fixture) must(t *testing.T, a actions.Actor, name string, in any) map[string]any {
	t.Helper()
	out, err := f.exec(a, name, in)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return out
}

func (f *fixture) set(t *testing.T, in map[string]any) uuid.UUID {
	t.Helper()
	in["environmentId"] = f.env
	return f.must(t, as(tenancy.RoleDeveloper), "variable.set", in)["id"].(uuid.UUID)
}

func (f *fixture) resolve(t *testing.T, svc uuid.UUID, which variables.Which, auto map[string]variables.Automatic) variables.Resolved {
	t.Helper()
	r, err := variables.Resolve(context.Background(), f.pool, f.box, f.ws, svc, auto, which)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestResolve_Precedence(t *testing.T) {
	f := setup(t)
	f.set(t, map[string]any{"name": "PORT", "value": "8080"})
	f.set(t, map[string]any{"name": "PORT", "value": "3000", "serviceId": f.web})
	f.set(t, map[string]any{"name": "DATABASE_URL", "value": "postgres://override"})
	auto := map[string]variables.Automatic{"DATABASE_URL": {Value: "postgres://auto", Secret: true}, "PUBLIC_URL": {Value: "https://web.example"}}
	r := f.resolve(t, f.web, variables.Next, auto)
	if r.Env["PORT"] != "3000" || r.Sources["PORT"] != variables.FromService {
		t.Fatalf("PORT = %q from %s, want the service's 3000", r.Env["PORT"], r.Sources["PORT"])
	}
	if r.Env["DATABASE_URL"] != "postgres://override" || r.Sources["DATABASE_URL"] != variables.FromEnvironment {
		t.Fatalf("DATABASE_URL = %q from %s, want the environment's", r.Env["DATABASE_URL"], r.Sources["DATABASE_URL"])
	}
	if r.Env["PUBLIC_URL"] != "https://web.example" || r.Sources["PUBLIC_URL"] != variables.FromAutomatic {
		t.Fatalf("PUBLIC_URL = %q from %s", r.Env["PUBLIC_URL"], r.Sources["PUBLIC_URL"])
	}
	if w := f.resolve(t, f.worker, variables.Next, nil); w.Env["PORT"] != "8080" {
		t.Fatalf("worker PORT = %q, want the shared 8080", w.Env["PORT"])
	}
}

// A variable can take another's value: ${NAME} in a variable marked to
// expand is filled in at deploy (how a Compose file's
// WORDPRESS_DB_PASSWORD: ${DB_PASSWORD} keeps working after an import).
// Unmarked values keep ${...} as written, and the result stays masked.
func TestResolve_ExpandsReferences(t *testing.T) {
	f := setup(t)
	f.set(t, map[string]any{"name": "DB_PASSWORD", "value": "s3cret-value", "secret": true})
	f.set(t, map[string]any{"name": "DB_HOST", "value": "db"})
	f.set(t, map[string]any{"name": "WORDPRESS_DB_PASSWORD", "value": "${DB_PASSWORD}", "expand": true, "serviceId": f.web})
	f.set(t, map[string]any{"name": "DSN", "value": "mysql://wp:${DB_PASSWORD}@${DB_HOST}/wp?x=${MISSING}", "expand": true, "serviceId": f.web})
	f.set(t, map[string]any{"name": "SCRIPT", "value": "echo ${HOME}", "serviceId": f.web})
	r := f.resolve(t, f.web, variables.Next, nil)
	if r.Env["WORDPRESS_DB_PASSWORD"] != "s3cret-value" {
		t.Fatalf("WORDPRESS_DB_PASSWORD = %q", r.Env["WORDPRESS_DB_PASSWORD"])
	}
	if r.Env["DSN"] != "mysql://wp:s3cret-value@db/wp?x=" {
		t.Fatalf("DSN = %q", r.Env["DSN"])
	}
	if r.Env["SCRIPT"] != "echo ${HOME}" {
		t.Fatalf("an unmarked value was expanded: %q", r.Env["SCRIPT"])
	}
	if got := variables.Mask(r, "connecting with "+r.Env["DSN"]); strings.Contains(got, "s3cret-value") {
		t.Fatalf("an expanded secret is not masked: %s", got)
	}
	// A value made from a secret is a secret itself: it is never shown.
	if !r.Secret["DSN"] || !r.Secret["WORDPRESS_DB_PASSWORD"] || r.Secret["SCRIPT"] || r.Secret["DB_HOST"] {
		t.Fatalf("secret flags = %v", r.Secret)
	}
}

// #1086: a value that refers to its own variable gets the default, not its own
// text back (Telema's BETTER_AUTH_URL: ${BETTER_AUTH_URL:-http://localhost:3000}).
func TestResolve_SelfReferenceUsesDefault(t *testing.T) {
	f := setup(t)
	f.set(t, map[string]any{"name": "BETTER_AUTH_URL", "value": "${BETTER_AUTH_URL:-http://localhost:3000}", "expand": true, "serviceId": f.web})
	r := f.resolve(t, f.web, variables.Next, nil)
	if got := r.Env["BETTER_AUTH_URL"]; got != "http://localhost:3000" {
		t.Fatalf("BETTER_AUTH_URL = %q, want the default", got)
	}
}

// #1188: a part's variable that refers to its own name, as a Compose file's
// NAME: ${NAME:?why} imports, takes the value from the layer below (the
// environment, then what Stackstead sets) instead of resolving to empty.
func TestResolve_SelfReferenceReadsTheLayerBelow(t *testing.T) {
	f := setup(t)
	f.set(t, map[string]any{"name": "BETTER_AUTH_SECRET", "value": "made-secret-value", "secret": true})
	f.set(t, map[string]any{"name": "BETTER_AUTH_SECRET", "value": "${BETTER_AUTH_SECRET:?needed to sign sessions}", "expand": true, "serviceId": f.web})
	// Add an app saves the app's own address once for the environment as a
	// reference to PUBLIC_URL; the part's self reference reads that, filled in.
	f.set(t, map[string]any{"name": "BETTER_AUTH_URL", "value": "${PUBLIC_URL}", "expand": true})
	f.set(t, map[string]any{"name": "BETTER_AUTH_URL", "value": "${BETTER_AUTH_URL:?the app's address}", "expand": true, "serviceId": f.web})
	f.set(t, map[string]any{"name": "S3_BUCKET", "value": "telema-files"})
	f.set(t, map[string]any{"name": "S3_BUCKET", "value": "${S3_BUCKET}", "expand": true, "serviceId": f.web})
	f.set(t, map[string]any{"name": "REGION", "value": "eu"})
	f.set(t, map[string]any{"name": "REGION", "value": "${REGION:-auto}", "expand": true, "serviceId": f.web})
	// The guide's own example, read the same way.
	f.set(t, map[string]any{"name": "GOOGLE_CLIENT_ID", "value": "client-123"})
	f.set(t, map[string]any{"name": "GOOGLE_CLIENT_ID", "value": "${GOOGLE_CLIENT_ID:?Create OAuth credentials in Google Cloud}", "expand": true, "serviceId": f.web})
	auto := map[string]variables.Automatic{"PUBLIC_URL": {Value: "https://web.example"}}
	r := f.resolve(t, f.web, variables.Next, auto)
	for name, want := range map[string]string{"BETTER_AUTH_SECRET": "made-secret-value", "BETTER_AUTH_URL": "https://web.example",
		"S3_BUCKET": "telema-files", "REGION": "eu", "GOOGLE_CLIENT_ID": "client-123"} {
		if r.Env[name] != want {
			t.Errorf("%s = %q, want %q", name, r.Env[name], want)
		}
	}
	if !r.Secret["BETTER_AUTH_SECRET"] {
		t.Errorf("a value filled in from a secret is not secret: %v", r.Secret)
	}
	if len(r.Unfilled) != 0 {
		t.Errorf("Unfilled = %v, want none", r.Unfilled)
	}
}

// #1188: a reference the value cannot do without (${NAME:?why}, or a value
// that is only references and comes out empty) is reported, so the deploy is
// held naming it; a reference with a default, or a bare one inside a longer
// value, is filled in as Compose does.
func TestResolve_UnfilledRequiredReferences(t *testing.T) {
	f := setup(t)
	f.set(t, map[string]any{"name": "S3_ENDPOINT", "value": "${S3_ENDPOINT:?S3_ENDPOINT is required}", "expand": true, "serviceId": f.web})
	f.set(t, map[string]any{"name": "S3_BUCKET", "value": "${S3_BUCKET}", "expand": true, "serviceId": f.web})
	f.set(t, map[string]any{"name": "APP_URL", "value": "${PUBLIC_URL}", "expand": true, "serviceId": f.web})
	f.set(t, map[string]any{"name": "EMPTY_OK", "value": "${NOT_SET:-}", "expand": true, "serviceId": f.web})
	f.set(t, map[string]any{"name": "DSN", "value": "x://${NOT_SET}@db", "expand": true, "serviceId": f.web})
	// A shared value that comes out empty on one part is not held: the part
	// may not read it (Add an app's BETTER_AUTH_URL on a worker with no
	// address of its own, review of #1203). ${NAME:?why} still is.
	f.set(t, map[string]any{"name": "BETTER_AUTH_URL", "value": "${PUBLIC_URL}", "expand": true})
	f.set(t, map[string]any{"name": "MAIL_FROM", "value": "${MAIL_SENDER:?say who sends mail}", "expand": true})
	r := f.resolve(t, f.web, variables.Next, nil)
	if got := strings.Join(r.Unfilled, ","); got != "APP_URL,MAIL_FROM,S3_BUCKET,S3_ENDPOINT" {
		t.Fatalf("Unfilled = %q, want APP_URL,MAIL_FROM,S3_BUCKET,S3_ENDPOINT", got)
	}
	if got := strings.Join(f.resolve(t, f.worker, variables.Next, nil).Unfilled, ","); got != "MAIL_FROM" {
		t.Fatalf("worker Unfilled = %q, want only MAIL_FROM", got)
	}
}

// #2016: a reference to a variable that is itself a reference is filled in
// along the chain, not as the referred variable's text (bingegy's
// APP_URL=${SITE_URL:-${PUBLIC_URL}} with SITE_URL=${PUBLIC_URL}, plantnimals'
// BETTER_AUTH_URL=${SITE_URL:?why} with SITE_URL its own ${SITE_URL:?why}
// over a shared ${PUBLIC_URL}). A loop is left unfilled, and a secret stays
// secret along the chain.
func TestResolve_ReferencesFollowChains(t *testing.T) {
	f := setup(t)
	f.set(t, map[string]any{"name": "SITE_URL", "value": "${PUBLIC_URL}", "expand": true})
	f.set(t, map[string]any{"name": "APP_URL", "value": "${SITE_URL:-${PUBLIC_URL}}", "expand": true, "serviceId": f.web})
	f.set(t, map[string]any{"name": "SITE_URL", "value": "${SITE_URL:?the public address}", "expand": true, "serviceId": f.web})
	f.set(t, map[string]any{"name": "BETTER_AUTH_URL", "value": "${SITE_URL:?the public address}", "expand": true, "serviceId": f.web})
	f.set(t, map[string]any{"name": "CALLBACK", "value": "${APP_URL}/auth/callback", "expand": true, "serviceId": f.web})
	f.set(t, map[string]any{"name": "DB_PASSWORD", "value": "s3cret-value", "secret": true})
	f.set(t, map[string]any{"name": "DB_PASS", "value": "${DB_PASSWORD}", "expand": true})
	f.set(t, map[string]any{"name": "DSN", "value": "pg://app:${DB_PASS}@db", "expand": true, "serviceId": f.web})
	f.set(t, map[string]any{"name": "LOOP_A", "value": "${LOOP_B}", "expand": true, "serviceId": f.web})
	f.set(t, map[string]any{"name": "LOOP_B", "value": "x${LOOP_A}", "expand": true, "serviceId": f.web})
	auto := map[string]variables.Automatic{"PUBLIC_URL": {Value: "https://web.example"}}
	r := f.resolve(t, f.web, variables.Next, auto)
	for name, want := range map[string]string{"SITE_URL": "https://web.example", "APP_URL": "https://web.example",
		"BETTER_AUTH_URL": "https://web.example", "CALLBACK": "https://web.example/auth/callback", "DSN": "pg://app:s3cret-value@db"} {
		if r.Env[name] != want {
			t.Errorf("%s = %q, want %q", name, r.Env[name], want)
		}
	}
	for n, v := range r.Env {
		if strings.Contains(v, "${") {
			t.Errorf("%s still holds a reference: %q", n, v)
		}
	}
	if !r.Secret["DSN"] || !r.Secret["DB_PASS"] {
		t.Errorf("a value filled in from a secret along a chain is not secret: %v", r.Secret)
	}
	if got := strings.Join(r.Unfilled, ","); got != "LOOP_A,LOOP_B" {
		t.Errorf("Unfilled = %q, want the loop, LOOP_A,LOOP_B", got)
	}
	// With no address, the chain is unfilled where it is required.
	r = f.resolve(t, f.web, variables.Next, nil)
	for _, n := range []string{"BETTER_AUTH_URL", "SITE_URL"} {
		if !slices.Contains(r.Unfilled, n) {
			t.Errorf("%s, required along a chain to an address that is not there, is not unfilled: %v", n, r.Unfilled)
		}
	}
}

// References cannot make a value bigger than any value may be.
func TestResolve_ExpandedValueIsCapped(t *testing.T) {
	f := setup(t)
	f.set(t, map[string]any{"name": "BIG", "value": strings.Repeat("x", 60<<10)})
	f.set(t, map[string]any{"name": "HUGE", "value": "${BIG}${BIG}${BIG}", "expand": true, "serviceId": f.web})
	_, err := variables.Resolve(context.Background(), f.pool, f.box, f.ws, f.web, nil, variables.Next)
	if err == nil || !strings.Contains(err.Error(), "HUGE") {
		t.Fatalf("resolve = %v, want a refusal naming HUGE", err)
	}
	// Masking does not depend on filling references in, so a value that is
	// too big never turns masking off.
	f.set(t, map[string]any{"name": "API_KEY", "value": "key-123456789", "secret": true, "serviceId": f.web})
	mask, err := variables.MaskerFor(context.Background(), f.pool, f.box, f.ws, f.web, variables.Next)
	if err != nil {
		t.Fatal(err)
	}
	if got := mask("calling with key-123456789"); strings.Contains(got, "key-123456789") {
		t.Fatalf("not masked: %s", got)
	}
	// A secret made only of other, non-secret values is hidden too.
	f.set(t, map[string]any{"name": "USER_PART", "value": "alpha-user"})
	f.set(t, map[string]any{"name": "HOST_PART", "value": "beta-host"})
	f.set(t, map[string]any{"name": "COMBO", "value": "${USER_PART}@${HOST_PART}", "expand": true, "secret": true, "serviceId": f.web})
	mask, err = variables.MaskerFor(context.Background(), f.pool, f.box, f.ws, f.web, variables.Next)
	if err != nil {
		t.Fatal(err)
	}
	if got := mask("login alpha-user@beta-host"); strings.Contains(got, "alpha-user@beta-host") {
		t.Fatalf("an expanded secret is not masked: %s", got)
	}
	// Every secret of the environment is hidden, even one limited to another service.
	f.set(t, map[string]any{"name": "WORKER_TOKEN", "value": "worker-only-secret", "secret": true, "limitedTo": []uuid.UUID{f.worker}})
	mask, err = variables.MaskerFor(context.Background(), f.pool, f.box, f.ws, f.web, variables.Next)
	if err != nil {
		t.Fatal(err)
	}
	if got := mask("saw worker-only-secret"); strings.Contains(got, "worker-only-secret") {
		t.Fatalf("a secret limited to another service is not masked: %s", got)
	}
}

func TestResolve_LimitedTo(t *testing.T) {
	f := setup(t)
	f.set(t, map[string]any{"name": "S3_KEY", "value": "abc", "limitedTo": []uuid.UUID{f.worker}})
	if _, ok := f.resolve(t, f.web, variables.Next, nil).Env["S3_KEY"]; ok {
		t.Fatal("web got a variable limited to worker")
	}
	if f.resolve(t, f.worker, variables.Next, nil).Env["S3_KEY"] != "abc" {
		t.Fatal("worker did not get its variable")
	}
	other := uuid.New()
	if _, err := f.exec(as(tenancy.RoleDeveloper), "variable.set", map[string]any{"environmentId": f.env, "name": "X", "value": "1", "limitedTo": []uuid.UUID{other}}); err == nil {
		t.Fatal("limiting to a service outside the environment was allowed")
	}
}

func TestResolve_AsFile(t *testing.T) {
	f := setup(t)
	f.set(t, map[string]any{"name": "DB_PASSWORD", "value": "hunter22", "secret": true, "asFile": "/run/secrets/db_password"})
	r := f.resolve(t, f.web, variables.Next, nil)
	if _, ok := r.Env["DB_PASSWORD"]; ok {
		t.Fatal("a variable mounted as a file is also in the environment")
	}
	if len(r.Files) != 1 || r.Files[0].Path != "/run/secrets/db_password" || string(r.Files[0].Content) != "hunter22" {
		t.Fatalf("files = %+v", r.Files)
	}
	if _, err := f.exec(as(tenancy.RoleDeveloper), "variable.set", map[string]any{"environmentId": f.env, "name": "Y", "value": "1", "asFile": "relative/path"}); err == nil {
		t.Fatal("a relative file path was allowed")
	}
}

// #529: a person can't set a STACKSTEAD_ name, which would quietly replace
// Stackstead's own; PORT and the like stay allowed.
func TestStacksteadNamesAreStackstead(t *testing.T) {
	f := setup(t)
	for _, name := range []string{"STACKSTEAD_APP", "stackstead_version", "STACKSTEAD_URL_WEB"} {
		_, err := f.exec(as(tenancy.RoleDeveloper), "variable.set", map[string]any{"environmentId": f.env, "name": name, "value": "x"})
		if err == nil || !strings.Contains(err.Error(), "set by Stackstead") {
			t.Fatalf("%s: err = %v", name, err)
		}
	}
	if _, err := f.exec(as(tenancy.RoleDeveloper), "variable.set", map[string]any{"environmentId": f.env, "name": "PORT", "value": "8080"}); err != nil {
		t.Fatalf("PORT refused: %v", err)
	}
}

func TestResolve_NextAndLive(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	f.set(t, map[string]any{"name": "MODE", "value": "one"})
	if _, ok := f.resolve(t, f.web, variables.Live, nil).Env["MODE"]; ok {
		t.Fatal("a variable never deployed is live")
	}
	if err := variables.ApplyNext(ctx, f.pool, f.ws, f.env); err != nil {
		t.Fatal(err)
	}
	f.set(t, map[string]any{"name": "MODE", "value": "two"})
	if got := f.resolve(t, f.web, variables.Live, nil).Env["MODE"]; got != "one" {
		t.Fatalf("live MODE = %q, want the deployed one", got)
	}
	if got := f.resolve(t, f.web, variables.Next, nil).Env["MODE"]; got != "two" {
		t.Fatalf("next MODE = %q", got)
	}
	pending, err := variables.Pending(ctx, f.pool, f.box, f.ws, f.env)
	if err != nil || len(pending) != 1 || pending[0].Name != "MODE" || pending[0].Change != variables.Changed || pending[0].Before != "one" || pending[0].After != "two" {
		t.Fatalf("pending = %+v, %v", pending, err)
	}
	if _, err := variables.Discard(ctx, f.pool, f.ws, f.env, nil, nil); err != nil {
		t.Fatal(err)
	}
	if got := f.resolve(t, f.web, variables.Next, nil).Env["MODE"]; got != "one" {
		t.Fatalf("after discard, next MODE = %q", got)
	}
}

func TestSecrets_SealedAtRestAndNeverReturned(t *testing.T) {
	f := setup(t)
	id := f.set(t, map[string]any{"name": "STRIPE_KEY", "value": "sk_live_verysecret", "secret": true})
	var raw []byte
	if err := f.pool.QueryRow(context.Background(), `select next_value_sealed from variables where id = $1`, id).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte("verysecret")) {
		t.Fatal("the secret is stored in plain text")
	}
	list, err := variables.List(context.Background(), f.pool, f.box, as(tenancy.RoleDeveloper), f.ws, f.env)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(list)
	if bytes.Contains(b, []byte("verysecret")) || !strings.Contains(string(b), `"secret":true`) || !strings.Contains(string(b), `"set":true`) {
		t.Fatalf("list = %s", b)
	}
	// Activity never has the value either.
	acts, _ := activity.List(context.Background(), f.pool, f.ws, activity.Filter{})
	if a, _ := json.Marshal(acts); bytes.Contains(a, []byte("verysecret")) {
		t.Fatal("the secret is in Activity")
	}
}

func TestMask_ReplacesEverySecretOccurrence(t *testing.T) {
	f := setup(t)
	f.set(t, map[string]any{"name": "TOKEN", "value": "tok-abc123", "secret": true})
	f.set(t, map[string]any{"name": "PLAIN", "value": "visible-value"})
	r := f.resolve(t, f.web, variables.Next, map[string]variables.Automatic{"DATABASE_URL": {Value: "postgresql://app:pw-xyz-789@db:5432/app", Secret: true}})
	got := variables.Mask(r, "TOKEN=tok-abc123 again tok-abc123; url postgresql://app:pw-xyz-789@db:5432/app; PLAIN=visible-value")
	if strings.Contains(got, "tok-abc123") || strings.Contains(got, "pw-xyz-789") || !strings.Contains(got, "visible-value") || strings.Count(got, "••••") != 3 {
		t.Fatalf("masked = %q", got)
	}
}

func TestReveal_LoggedAdminOnly(t *testing.T) {
	f := setup(t)
	id := f.set(t, map[string]any{"name": "STRIPE_KEY", "value": "sk_test_123", "secret": true, "serviceId": f.web})
	if _, err := f.exec(as(tenancy.RoleDeveloper), "variable.reveal", map[string]any{"id": id}); !errors.Is(err, actions.ErrForbidden) {
		t.Fatalf("developer reveal = %v, want forbidden", err)
	}
	out, err := f.exec(as(tenancy.RoleAdmin), "variable.reveal", map[string]any{"id": id})
	if err != nil || out["value"] != "sk_test_123" {
		t.Fatalf("admin reveal = %v, %v", out, err)
	}
	acts, _ := activity.List(context.Background(), f.pool, f.ws, activity.Filter{})
	found := false
	for _, a := range acts {
		if a.Summary == "Revealed secret STRIPE_KEY of web" {
			found = true
		}
	}
	if !found {
		t.Fatal("revealing was not recorded in Activity")
	}
}

// #899: a value copied from the repository's example never replaces an
// address Stackstead sets; one the person typed still does.
func TestResolve_CopiedExampleNeverReplacesAutomatic(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	if err := variables.Insert(ctx, f.pool, f.box, f.ws, f.env, nil, "DATABASE_URL", "postgresql://u:p@localhost:5432/x", variables.Meta{Version: 1, Secret: true, FromExample: true}); err != nil {
		t.Fatal(err)
	}
	f.set(t, map[string]any{"name": "REDIS_URL", "value": "redis://typed"})
	auto := map[string]variables.Automatic{
		"DATABASE_URL": {Value: "postgres://linked", Secret: true},
		"REDIS_URL":    {Value: "redis://linked", Secret: true},
	}
	r := f.resolve(t, f.web, variables.Next, auto)
	if r.Env["DATABASE_URL"] != "postgres://linked" || r.Sources["DATABASE_URL"] != variables.FromAutomatic {
		t.Fatalf("DATABASE_URL = %q from %s, want the linked address", r.Env["DATABASE_URL"], r.Sources["DATABASE_URL"])
	}
	if r.Env["REDIS_URL"] != "redis://typed" {
		t.Fatalf("REDIS_URL = %q, want the typed value", r.Env["REDIS_URL"])
	}
}

// TestList_ScopeSaysWhichPartsReachAVariable: the dashboard shows one list
// per app, each variable once, so each entry says whether every part, some
// named parts, or one part gets it (#900).
func TestList_ScopeSaysWhichPartsReachAVariable(t *testing.T) {
	f := setup(t)
	f.set(t, map[string]any{"name": "ALL_PARTS", "value": "1"})
	f.set(t, map[string]any{"name": "SOME_PARTS", "value": "2", "limitedTo": []uuid.UUID{f.worker}})
	f.set(t, map[string]any{"name": "ONE_PART", "value": "3", "serviceId": f.web})

	list, err := variables.List(context.Background(), f.pool, f.box, as(tenancy.RoleDeveloper), f.ws, f.env)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]variables.Entry{}
	for _, e := range list {
		got[e.Name] = e
	}
	want := map[string]variables.Scope{
		"ALL_PARTS":  variables.ScopeAll,
		"SOME_PARTS": variables.ScopeParts,
		"ONE_PART":   variables.ScopePart,
	}
	for name, scope := range want {
		if got[name].Scope != scope {
			t.Errorf("%s: scope %q, want %q", name, got[name].Scope, scope)
		}
	}
	if len(got["SOME_PARTS"].LimitedTo) != 1 || got["SOME_PARTS"].LimitedTo[0] != f.worker {
		t.Errorf("SOME_PARTS limitedTo = %v, want the worker", got["SOME_PARTS"].LimitedTo)
	}
	if got["ONE_PART"].ServiceID == nil || *got["ONE_PART"].ServiceID != f.web {
		t.Errorf("ONE_PART serviceId = %v, want the web part", got["ONE_PART"].ServiceID)
	}
}

// A shared variable limited only to a part that was removed since reaches no
// part, and says so rather than "some parts" (#954).
func TestList_LimitedOnlyToRemovedPartsReachesNone(t *testing.T) {
	f := setup(t)
	f.set(t, map[string]any{"name": "WORKER_ONLY", "value": "1", "limitedTo": []uuid.UUID{f.worker}})
	f.set(t, map[string]any{"name": "BOTH", "value": "2", "limitedTo": []uuid.UUID{f.worker, f.web}})
	if _, err := f.pool.Exec(context.Background(), `delete from services where id = $1`, f.worker); err != nil {
		t.Fatal(err)
	}
	list, err := variables.List(context.Background(), f.pool, f.box, as(tenancy.RoleDeveloper), f.ws, f.env)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]variables.Entry{}
	for _, e := range list {
		got[e.Name] = e
	}
	if got["WORKER_ONLY"].Scope != variables.ScopeNone || got["BOTH"].Scope != variables.ScopeParts {
		t.Fatalf("scopes %q and %q; want none and parts", got["WORKER_ONLY"].Scope, got["BOTH"].Scope)
	}
	if l := got["BOTH"].LimitedTo; len(l) != 1 || l[0] != f.web {
		t.Fatalf("BOTH limitedTo %v; want only the part still here", l)
	}
}

// #98: a database's variables are its own. A developer may not change them;
// the ones Stackstead makes (its password, user, database name and Redis
// settings) change only through the database's own actions, even for an
// admin. An app part may still use the same names for itself.
func TestDatabaseVariablesAreGuarded(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	if _, err := f.pool.Exec(ctx, `update services set kind = 'database' where id = $1`, f.worker); err != nil {
		t.Fatal(err)
	}
	db := f.worker
	set := func(role tenancy.Role, svc uuid.UUID, name string) error {
		_, err := f.exec(as(role), "variable.set", map[string]any{"environmentId": f.env, "serviceId": svc, "name": name, "value": "x"})
		return err
	}
	if err := set(tenancy.RoleDeveloper, db, "REDIS_CONFIG"); !errors.Is(err, actions.ErrForbidden) {
		t.Fatalf("a developer setting REDIS_CONFIG on a database = %v, want forbidden", err)
	}
	if err := set(tenancy.RoleDeveloper, db, "TZ"); !errors.Is(err, actions.ErrForbidden) {
		t.Fatalf("a developer setting a variable on a database = %v, want forbidden", err)
	}
	for _, n := range []string{"POSTGRES_PASSWORD", "POSTGRES_PASSWORD_FILE", "POSTGRES_USER", "POSTGRES_DB", "REDIS_CONFIG", "postgres_password"} {
		var ie *actions.InvalidError
		if err := set(tenancy.RoleAdmin, db, n); !errors.As(err, &ie) {
			t.Fatalf("an admin setting %s on a database = %v, want a plain refusal", n, err)
		}
	}
	// MariaDB and MySQL root settings (#1463 item 3), each with words that
	// say why.
	for n, why := range map[string]string{
		"MARIADB_ROOT_PASSWORD": "root's password", "MARIADB_ROOT_PASSWORD_FILE": "root's password", "MARIADB_ROOT_PASSWORD_HASH": "root's password",
		"MYSQL_ROOT_PASSWORD": "root's password", "MYSQL_ROOT_PASSWORD_FILE": "root's password", "MARIADB_RANDOM_ROOT_PASSWORD": "root's password",
		"MARIADB_ALLOW_EMPTY_ROOT_PASSWORD": "root's password", "MYSQL_ALLOW_EMPTY_PASSWORD": "root's password",
		"MARIADB_ROOT_HOST": "from the network", "mysql_root_host": "from the network",
		"MYSQL_CLIENT_CONFIG": "signs in to the database as root",
	} {
		var ie *actions.InvalidError
		if err := set(tenancy.RoleAdmin, db, n); !errors.As(err, &ie) || !strings.Contains(err.Error(), why) {
			t.Errorf("an admin setting %s on a database = %v, want a refusal saying %q", n, err, why)
		}
	}
	for _, n := range []string{"TZ", "MARIADB_AUTO_UPGRADE", "MYSQL_DATABASE_EXTRA"} {
		if err := set(tenancy.RoleAdmin, db, n); err != nil {
			t.Fatalf("an admin setting %s on a database = %v", n, err)
		}
	}
	// The database's own password row, made by Stackstead, cannot be removed
	// by a developer either.
	var pw uuid.UUID
	if err := f.pool.QueryRow(ctx, `insert into variables (id, workspace_id, environment_id, service_id, name, next)
		values ($1, $2, $3, $4, 'POSTGRES_PASSWORD', '{"value":"x"}') returning id`, uuid.New(), f.ws, f.env, db).Scan(&pw); err != nil {
		t.Fatal(err)
	}
	if _, err := f.exec(as(tenancy.RoleDeveloper), "variable.delete", map[string]any{"id": pw}); !errors.Is(err, actions.ErrForbidden) {
		t.Fatalf("a developer removing a database's password = %v, want forbidden", err)
	}
	if _, err := f.exec(as(tenancy.RoleOwner), "variable.delete", map[string]any{"id": pw}); err == nil {
		t.Fatal("an owner removed a database's generated password with variable.delete")
	}
	// App parts keep their own use of these names.
	if err := set(tenancy.RoleDeveloper, f.web, "POSTGRES_USER"); err != nil {
		t.Fatalf("an app part's own POSTGRES_USER = %v", err)
	}
}

// #98: a shared variable never reaches a database Stackstead runs, so it
// cannot be used to change the database past its admin-only settings.
func TestSharedVariablesSkipDatabases(t *testing.T) {
	f := setup(t)
	if _, err := f.pool.Exec(context.Background(), `update services set kind = 'database' where id = $1`, f.worker); err != nil {
		t.Fatal(err)
	}
	f.set(t, map[string]any{"environmentId": f.env, "name": "LD_PRELOAD", "value": "/tmp/x.so"})
	if r := f.resolve(t, f.worker, variables.Next, nil); r.Env["LD_PRELOAD"] != "" {
		t.Fatal("a shared variable reached a database")
	}
	if r := f.resolve(t, f.web, variables.Next, nil); r.Env["LD_PRELOAD"] != "/tmp/x.so" {
		t.Fatal("an app part lost a shared variable")
	}
}

// #1126: a line cut inside a secret keeps its start; a secret with spaces
// (a passphrase) keeps its first words even though the cut drops the word it
// falls in. A cut line's end that starts a secret is hidden too; a line that
// was not cut is left alone.
func TestMask_HidesTheStartOfASecretACutLineEndsWith(t *testing.T) {
	secret := "correct horse battery staple"
	cut := "connecting with correct horse" + proto.LineCutMark
	if got := variables.MaskValues([]string{secret}, cut); strings.Contains(got, "correct horse") || !strings.HasSuffix(got, variables.MaskWith+proto.LineCutMark) {
		t.Fatalf("cut line = %q", got)
	}
	whole := "I like a correct horse"
	if got := variables.MaskValues([]string{secret}, whole); got != whole {
		t.Fatalf("a line that was not cut changed: %q", got)
	}
	two := "first " + secret + "\nsecond correct hor" + proto.LineCutMark
	if got := variables.MaskValues([]string{secret}, two); strings.Contains(got, "correct") {
		t.Fatalf("lines = %q", got)
	}
}

// #1154 review: a short first word, and a shorter secret inside a longer one,
// still hide the start of the longer secret at a cut; a huge secret (a file)
// does not make masking slow.
func TestMask_CutLineEdgeCases(t *testing.T) {
	pass := "my horse battery staple"
	if got := variables.MaskValues([]string{pass}, "login my"+proto.LineCutMark); strings.Contains(got, " my") {
		t.Fatalf("a short first word stayed: %q", got)
	}
	long, short := "correct horse battery staple", "horse"
	if got := variables.MaskValues([]string{long, short}, "with correct horse"+proto.LineCutMark); strings.Contains(got, "correct") {
		t.Fatalf("the longer secret's start stayed: %q", got)
	}
	if got := variables.MaskValues([]string{pass}, "army"+proto.LineCutMark); got != "army"+proto.LineCutMark {
		t.Fatalf("a word that only ends like the secret's start was hidden: %q", got)
	}
	huge := strings.Repeat("a", 200<<10)
	var text strings.Builder
	for range 200 {
		text.WriteString(strings.Repeat("a", 16<<10) + proto.LineCutMark + "\n")
	}
	start := time.Now()
	_ = variables.MaskValues([]string{huge}, text.String())
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("masking 200 cut lines with a 200 KB secret took %v", d)
	}
}

// #1154 security review: hiding a cut line's end must never cut into a whole
// copy of the secret earlier in the line and leave part of it showing.
func TestMask_CutStartNeverBreaksAWholeSecret(t *testing.T) {
	s := "aaaa1aaaa"
	got := variables.MaskValues([]string{s}, "z"+s+proto.LineCutMark)
	if strings.Contains(got, "1") || strings.Contains(got, "aaaa") {
		t.Fatalf("part of the secret shows: %q", got)
	}
}

// A secret that is the app's own name must not blank that word in every log
// line; a real secret is still hidden, even cut across lines (#1158).
func TestMask_OwnNameSecretStaysReadable(t *testing.T) {
	f := setup(t)
	f.set(t, map[string]any{"name": "DB_NAME", "value": "booking", "secret": true})
	f.set(t, map[string]any{"name": "PROCESS", "value": "web", "secret": true, "serviceId": f.web})
	f.set(t, map[string]any{"name": "API_KEY", "value": "key-123456789", "secret": true})
	mask, err := variables.MaskerFor(context.Background(), f.pool, f.box, f.ws, f.web, variables.Next)
	if err != nil {
		t.Fatal(err)
	}
	if got := mask("[Booking] entrypoint: web path, key-123456789"); got != "[Booking] entrypoint: web path, "+variables.MaskWith {
		t.Fatalf("masked = %q", got)
	}
	res := f.resolve(t, f.web, variables.Next, nil)
	if got := variables.Mask(res, "[booking] up key-123456789"); got != "[booking] up "+variables.MaskWith {
		t.Fatalf("resolved mask = %q", got)
	}
	cut := "key-1234" + proto.LineCutMark
	if got := mask(cut); strings.Contains(got, "key-1234") {
		t.Fatalf("a long secret cut across lines is not hidden: %q", got)
	}
}

func TestList_FlagsWeakSecrets(t *testing.T) {
	f := setup(t)
	f.set(t, map[string]any{"name": "DB_NAME", "value": "Booking", "secret": true})
	f.set(t, map[string]any{"name": "PIN", "value": "1234", "secret": true})
	f.set(t, map[string]any{"name": "API_KEY", "value": "key-123456789", "secret": true})
	f.set(t, map[string]any{"name": "PLAIN", "value": "booking"})
	f.set(t, map[string]any{"name": "TINY", "value": "abc", "secret": true})
	list, err := variables.List(context.Background(), f.pool, f.box, as(tenancy.RoleOwner), f.ws, f.env)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, e := range list {
		got[e.Name] = e.Weak
	}
	if got["DB_NAME"] != "name" || got["PIN"] != "short" || got["API_KEY"] != "" || got["PLAIN"] != "" {
		t.Fatalf("weak = %v", got)
	}
	// #1173: under 4 characters a secret is never hidden in logs at all,
	// which the warning must say: it is "unmasked", not only "short".
	if got["TINY"] != "unmasked" {
		t.Fatalf("weak TINY = %q, want unmasked", got["TINY"])
	}
	if variables.MaskValues([]string{"abc"}, "key abc") != "key abc" {
		t.Fatal("a secret under 4 characters is masked; the warning would be wrong")
	}
}

// #1196: Add an app's BETTER_AUTH_URL=${PUBLIC_URL} is the web part's address
// on the web part and on the worker, which gets its app's address as
// PUBLIC_URL. Where the address is empty, the variable is named so an app
// part's deploy is held.
func TestResolve_WorkerGetsTheWebAddress(t *testing.T) {
	f := setup(t)
	f.set(t, map[string]any{"name": "BETTER_AUTH_URL", "value": "${PUBLIC_URL}", "expand": true})
	f.set(t, map[string]any{"name": "LINK", "value": "${STACKSTEAD_URL_WEB:-}/x", "expand": true})
	web := map[string]variables.Automatic{"PUBLIC_URL": {Value: "https://shop.example"}, "STACKSTEAD_URL_WEB": {Value: "https://shop.example"}}
	for _, part := range []uuid.UUID{f.web, f.worker} {
		r := f.resolve(t, part, variables.Next, web)
		if got := r.Env["BETTER_AUTH_URL"]; got != "https://shop.example" {
			t.Fatalf("BETTER_AUTH_URL = %q, want the web address", got)
		}
		if len(r.NoAddress) != 0 {
			t.Fatalf("NoAddress = %v, want none", r.NoAddress)
		}
	}
	r := f.resolve(t, f.worker, variables.Next, nil)
	if got := strings.Join(r.NoAddress, ","); got != "BETTER_AUTH_URL" {
		t.Fatalf("with no address, NoAddress = %q, want BETTER_AUTH_URL (LINK has a default)", got)
	}
}

// #1197: a reference typed or edited in the dashboard, which sends no
// "expand", is filled in at deploy when every name it refers to is one the
// environment has or Stackstead sets. Anything else, and every secret, is
// kept as typed. Editing never drops the filling in.
func TestSet_WorksOutReferencesTheDashboardTypes(t *testing.T) {
	f := setup(t)
	f.set(t, map[string]any{"name": "DB_HOST", "value": "db"})
	// web has a port, so it has an address; the worker has none.
	if _, err := f.pool.Exec(context.Background(), `update services set settings = settings || '{"port": 3000}' where id = $1`, f.web); err != nil {
		t.Fatal(err)
	}
	f.set(t, map[string]any{"name": "APP_URL", "value": "${STACKSTEAD_URL_WEB}", "serviceId": f.worker})
	f.set(t, map[string]any{"name": "CALLBACK", "value": "${PUBLIC_URL}/auth", "serviceId": f.web})
	f.set(t, map[string]any{"name": "DSN", "value": "pg://${DB_HOST}/app", "serviceId": f.web})
	f.set(t, map[string]any{"name": "SCRIPT", "value": "echo ${HOME}", "serviceId": f.web})
	f.set(t, map[string]any{"name": "MIXED", "value": "${PUBLIC_URL} ${HOME}", "serviceId": f.web})
	f.set(t, map[string]any{"name": "ESCAPED", "value": "$${PUBLIC_URL}", "serviceId": f.web})
	f.set(t, map[string]any{"name": "TOKEN", "value": "ab${DB_HOST}cd", "secret": true, "serviceId": f.web})
	auto := map[string]variables.Automatic{"PUBLIC_URL": {Value: "https://web.example"}, "STACKSTEAD_URL_WEB": {Value: "https://web.example"}}
	r := f.resolve(t, f.web, variables.Next, auto)
	for name, want := range map[string]string{"CALLBACK": "https://web.example/auth", "DSN": "pg://db/app", "SCRIPT": "echo ${HOME}",
		"MIXED": "${PUBLIC_URL} ${HOME}", "ESCAPED": "${PUBLIC_URL}", "TOKEN": "ab${DB_HOST}cd"} {
		if r.Env[name] != want {
			t.Errorf("%s = %q, want %q", name, r.Env[name], want)
		}
	}
	if got := f.resolve(t, f.worker, variables.Next, auto).Env["APP_URL"]; got != "https://web.example" {
		t.Errorf("worker APP_URL = %q, want the web part's address", got)
	}

	// A value saved to be filled in (by Add an app, say) stays filled in when
	// edited without "expand", even a secret.
	if err := variables.Insert(context.Background(), f.pool, f.box, f.ws, f.env, &f.web, "DB_URL", "pg://${DB_HOST}", variables.Meta{Version: 1, Expand: true, Secret: true}); err != nil {
		t.Fatal(err)
	}
	f.set(t, map[string]any{"name": "DB_URL", "value": "pg://${DB_HOST}/1", "secret": true, "serviceId": f.web})
	if got := f.resolve(t, f.web, variables.Next, auto).Env["DB_URL"]; got != "pg://db/1" {
		t.Errorf("edited DB_URL = %q, want it still filled in", got)
	}

	// Review of #1214: an edit to a value that no longer refers only to known
	// names drops the filling in, so a secret password is never altered.
	if err := variables.Insert(context.Background(), f.pool, f.box, f.ws, f.env, &f.web, "PG_PASSWORD", "${DB_HOST}", variables.Meta{Version: 1, Expand: true, Secret: true}); err != nil {
		t.Fatal(err)
	}
	if out := f.must(t, as(tenancy.RoleDeveloper), "variable.set", map[string]any{"environmentId": f.env, "name": "PG_PASSWORD", "value": "Xy${q}9$${z", "secret": true, "serviceId": f.web}); out["expand"] != false {
		t.Errorf("edited PG_PASSWORD answers expand %v, want false", out["expand"])
	}
	f.set(t, map[string]any{"name": "PASS", "value": "ab$${cd", "secret": true, "serviceId": f.web})
	// A part's own variable is not read by another part, and a name for a part
	// that is not there (a typo) is not one Stackstead sets.
	f.set(t, map[string]any{"name": "ONLY_W", "value": "w", "serviceId": f.worker})
	f.set(t, map[string]any{"name": "FROMW", "value": "a${ONLY_W}b", "serviceId": f.web})
	f.set(t, map[string]any{"name": "TYPO", "value": "${STACKSTEAD_URL_WBE}/x", "serviceId": f.web})
	// For a part, a Stackstead name it does not get (no database linked, no
	// port) and its own name (which reads the layer below) are not known: a
	// part's own value that came out empty would hold its deploy.
	f.set(t, map[string]any{"name": "DB", "value": "${DATABASE_URL}", "serviceId": f.web})
	f.set(t, map[string]any{"name": "SELF", "value": "${SELF}", "serviceId": f.web})
	f.set(t, map[string]any{"name": "W_URL", "value": "${PUBLIC_URL}", "serviceId": f.worker})
	f.set(t, map[string]any{"name": "W_MAIL", "value": "${MAIL_HOST}", "serviceId": f.worker})
	f.set(t, map[string]any{"name": "RELEASE", "value": "${STACKSTEAD_VERSION}", "serviceId": f.web})
	auto["STACKSTEAD_VERSION"] = variables.Automatic{Value: "abc123"}
	r = f.resolve(t, f.web, variables.Next, auto)
	if got := r.Env["RELEASE"]; got != "abc123" {
		t.Errorf("RELEASE = %q, want the version", got)
	}
	if strings.Contains(strings.Join(r.Unfilled, ","), "DB") || slices.Contains(r.Unfilled, "SELF") {
		t.Errorf("Unfilled = %v, want no hold for values kept as typed", r.Unfilled)
	}
	for name, want := range map[string]string{"PG_PASSWORD": "Xy${q}9$${z", "PASS": "ab$${cd", "FROMW": "a${ONLY_W}b", "TYPO": "${STACKSTEAD_URL_WBE}/x",
		"DB": "${DATABASE_URL}", "SELF": "${SELF}"} {
		if r.Env[name] != want {
			t.Errorf("%s = %q, want it kept as typed, %q", name, r.Env[name], want)
		}
	}
	// The worker has no port, so no address, and no mail service sends for it.
	w := f.resolve(t, f.worker, variables.Next, auto)
	if len(w.Unfilled) != 0 {
		t.Errorf("worker Unfilled = %v, want none", w.Unfilled)
	}
	for name, want := range map[string]string{"W_URL": "${PUBLIC_URL}", "W_MAIL": "${MAIL_HOST}"} {
		if w.Env[name] != want {
			t.Errorf("%s = %q, want it kept as typed, %q", name, w.Env[name], want)
		}
	}
}

// The names a typed reference may point at include every mail name a mail
// service fills, so the two lists never drift apart (#1197).
func TestStacksteadSetsEveryMailName(t *testing.T) {
	for _, n := range notify.FilledMailNames() {
		if !variables.StacksteadSets(n, nil) {
			t.Errorf("%s is filled by a mail service but not known as a name Stackstead sets", n)
		}
	}
	parts := []variables.Part{{Name: "web", Port: 3000}, {Name: "worker"}, {Name: "analytics-db", Database: true, Engine: "postgres"}}
	for _, n := range []string{"PUBLIC_URL", "STACKSTEAD_URL_WEB", "STACKSTEAD_PART", "STACKSTEAD_VERSION", "DATABASE_URL", "DATABASE_URL_ANALYTICS_DB", "REDIS_URL"} {
		if !variables.StacksteadSets(n, parts) {
			t.Errorf("%s not known", n)
		}
	}
	for _, n := range []string{"HOME", "STACKSTEAD_URL_WBE", "STACKSTEAD_URL_WORKER", "STACKSTEAD_URL_ANALYTICS_DB", "STACKSTEAD_TOKEN", "REDIS_URL_ANALYTICS_DB", "DATABASE_URL_WEB"} {
		if variables.StacksteadSets(n, parts) {
			t.Errorf("%s is not set by Stackstead here", n)
		}
	}
}

// #1216: an edit with no word on filling in keeps the value's meaning. One
// saved with a ${ and kept as typed stays as typed, even when its names are
// now known; a file variable is never filled in unless asked; only a value
// that had no ${ is worked out anew.
func TestSet_EditKeepsTheValuesMeaning(t *testing.T) {
	f := setup(t)
	set := func(in map[string]any) any {
		t.Helper()
		in["environmentId"] = f.env
		return f.must(t, as(tenancy.RoleDeveloper), "variable.set", in)["expand"]
	}
	set(map[string]any{"name": "DB_HOST", "value": "db"})
	// Kept as typed on purpose (sent so), then edited from the dashboard.
	set(map[string]any{"name": "TEMPLATE", "value": "host=${DB_HOST}", "expand": false, "serviceId": f.web})
	if got := set(map[string]any{"name": "TEMPLATE", "value": "host=${DB_HOST} port=5432", "serviceId": f.web}); got != false {
		t.Errorf("edited TEMPLATE answers expand %v, want it still kept as typed", got)
	}
	// A file variable: never filled in unless asked, new or edited.
	if got := set(map[string]any{"name": "CONF", "value": "url=${DB_HOST}", "asFile": "/etc/app.conf", "serviceId": f.web}); got != false {
		t.Errorf("new file CONF answers expand %v, want kept as typed", got)
	}
	if got := set(map[string]any{"name": "CONF", "value": "url=${DB_HOST}/x", "asFile": "/etc/app.conf", "serviceId": f.web}); got != false {
		t.Errorf("edited file CONF answers expand %v, want kept as typed", got)
	}
	// $${ kept as typed stays so.
	set(map[string]any{"name": "ESC", "value": "a$${B}", "expand": false, "serviceId": f.web})
	if got := set(map[string]any{"name": "ESC", "value": "a$${B}c", "serviceId": f.web}); got != false {
		t.Errorf("edited ESC answers expand %v, want kept as typed", got)
	}
	// Its references changed (a typo fixed): worked out anew, not kept as
	// it was (#1216 review).
	set(map[string]any{"name": "TYPO", "value": "${DB_HOTS}", "serviceId": f.web})
	if got := set(map[string]any{"name": "TYPO", "value": "${DB_HOST}", "serviceId": f.web}); got != true {
		t.Errorf("TYPO fixed answers expand %v, want it filled in", got)
	}
	// A value with no ${ before, edited into a reference, is worked out anew.
	set(map[string]any{"name": "DSN", "value": "pg://localhost", "serviceId": f.web})
	if got := set(map[string]any{"name": "DSN", "value": "pg://${DB_HOST}", "serviceId": f.web}); got != true {
		t.Errorf("DSN made a reference answers expand %v, want it filled in", got)
	}
	r := f.resolve(t, f.web, variables.Next, nil)
	for name, want := range map[string]string{"TEMPLATE": "host=${DB_HOST} port=5432", "ESC": "a$${B}c", "DSN": "pg://db", "TYPO": "db"} {
		if r.Env[name] != want {
			t.Errorf("%s = %q, want %q", name, r.Env[name], want)
		}
	}
}

// #1216 review: with the deploy's own Automatic, a part's own value is filled
// in for the names the deploy gives it, but never for a mail name: that stops
// being set once the part has a mail variable of its own.
func TestSet_AutomaticNamesButNotMail(t *testing.T) {
	f := setup(t)
	f.reg = actions.NewRegistry(f.pool)
	variables.RegisterActions(f.reg, f.box, variables.Options{Automatic: func(context.Context, pgx.Tx, uuid.UUID, uuid.UUID) (map[string]variables.Automatic, error) {
		return map[string]variables.Automatic{"PUBLIC_URL": {Value: "https://shop.example"}, "MAIL_HOST": {Value: "smtp.example"}}, nil
	}})
	expand := func(name, value string) any {
		t.Helper()
		return f.must(t, as(tenancy.RoleDeveloper), "variable.set", map[string]any{"environmentId": f.env, "serviceId": f.worker, "name": name, "value": value})["expand"]
	}
	if got := expand("LINKS", "${PUBLIC_URL}/l"); got != true {
		t.Errorf("LINKS answers expand %v, want filled in", got)
	}
	if got := expand("MAIL_FROM_ADDRESS", "noreply@${MAIL_HOST}"); got != false {
		t.Errorf("MAIL_FROM_ADDRESS answers expand %v, want kept as typed", got)
	}
}

// Review of #1224: a shared value for every part that refers to a value
// limited to some parts (as Add an app saves them) is filled in: the name is
// set for the parts that read it.
func TestSet_SharedValueReadsALimitedOne(t *testing.T) {
	f := setup(t)
	f.must(t, as(tenancy.RoleDeveloper), "variable.set", map[string]any{"environmentId": f.env, "name": "BETTER_AUTH_URL", "value": "https://shop.example", "limitedTo": []uuid.UUID{f.web}})
	out := f.must(t, as(tenancy.RoleDeveloper), "variable.set", map[string]any{"environmentId": f.env, "name": "CALLBACK", "value": "${BETTER_AUTH_URL}/cb"})
	if out["expand"] != true {
		t.Fatalf("CALLBACK answers expand %v, want filled in", out["expand"])
	}
	if got := f.resolve(t, f.web, variables.Next, nil).Env["CALLBACK"]; got != "https://shop.example/cb" {
		t.Errorf("web CALLBACK = %q", got)
	}
}

// #1244: an edit that says nothing of where a limited value goes keeps its
// limit; a form's stale list never empties it (which would mean every part);
// an empty list sent on purpose still means every part.
func TestSet_KeepsALimitUnlessSaid(t *testing.T) {
	f := setup(t)
	f.set(t, map[string]any{"name": "DB_URL", "value": "postgres://a", "secret": true, "limitedTo": []uuid.UUID{f.worker}})
	f.set(t, map[string]any{"name": "DB_URL", "value": "postgres://b", "secret": true})
	if _, ok := f.resolve(t, f.web, variables.Next, nil).Env["DB_URL"]; ok {
		t.Fatalf("an edit that sent no parts gave a limited secret to every part")
	}
	if got := f.resolve(t, f.worker, variables.Next, nil).Env["DB_URL"]; got != "postgres://b" {
		t.Fatalf("worker reads DB_URL=%q, want the new value", got)
	}
	// The form showed worker and web; worker is still listed, web is not. A
	// result of no parts at all is refused, not taken as every part.
	if _, err := f.exec(as(tenancy.RoleDeveloper), "variable.set", map[string]any{"environmentId": f.env, "name": "DB_URL", "value": "postgres://c", "secret": true,
		"limitedTo": []uuid.UUID{f.web}, "limitedToWas": []uuid.UUID{f.worker, f.web}}); err == nil {
		t.Fatalf("a stale form that would leave the value for no part was saved")
	}
	if _, ok := f.resolve(t, f.web, variables.Next, nil).Env["DB_URL"]; ok {
		t.Fatalf("web reads DB_URL after a refused edit")
	}
	// Every part, said on purpose.
	f.set(t, map[string]any{"name": "DB_URL", "value": "postgres://d", "secret": true, "limitedTo": []uuid.UUID{}, "limitedToWas": []uuid.UUID{f.worker}})
	if got := f.resolve(t, f.web, variables.Next, nil).Env["DB_URL"]; got != "postgres://d" {
		t.Fatalf("after choosing every part web reads DB_URL=%q, want postgres://d", got)
	}
}

// A Valkey part's address is REDIS_URL_<NAME>, as a Redis's (#864).
func TestStacksteadSetsValkeyAddress(t *testing.T) {
	parts := []variables.Part{{Name: "cache", Database: true, Engine: "valkey"}}
	if !variables.StacksteadSets("REDIS_URL_CACHE", parts) {
		t.Fatal("REDIS_URL_CACHE of a Valkey part is not known")
	}
	if variables.StacksteadSets("DATABASE_URL_CACHE", parts) {
		t.Fatal("DATABASE_URL_CACHE of a Valkey part is known")
	}
}

// #1301: letting a part read a secret limited to other parts needs the role
// that reveals it (admin). A developer can still widen a plain value, or set
// the secret again with its value.
func TestShareWith_SecretNeedsAdmin(t *testing.T) {
	f := setup(t)
	f.set(t, map[string]any{"name": "STRIPE_KEY", "value": "sk_live_abcdef", "secret": true, "limitedTo": []uuid.UUID{f.web}})
	f.set(t, map[string]any{"name": "APP_NAME", "value": "shop", "limitedTo": []uuid.UUID{f.web}})

	_, err := f.exec(as(tenancy.RoleDeveloper), "variable.share_with", map[string]any{"serviceId": f.worker, "names": []string{"STRIPE_KEY", "APP_NAME"}})
	if err == nil || !strings.Contains(err.Error(), "STRIPE_KEY") || !strings.Contains(err.Error(), "admin") {
		t.Fatalf("a developer widening a secret: err = %v, want a refusal naming STRIPE_KEY and admins", err)
	}
	if _, ok := f.resolve(t, f.worker, variables.Next, nil).Env["APP_NAME"]; ok {
		t.Fatal("a refused share still widened the plain value named with it")
	}

	out := f.must(t, as(tenancy.RoleDeveloper), "variable.share_with", map[string]any{"serviceId": f.worker, "names": []string{"APP_NAME"}})
	if fmt.Sprint(out["given"]) != "[APP_NAME]" {
		t.Fatalf("a developer widening a plain value: given = %v", out["given"])
	}
	if _, ok := f.resolve(t, f.worker, variables.Next, nil).Env["STRIPE_KEY"]; ok {
		t.Fatal("the worker reads the secret after a developer's refused share")
	}

	f.must(t, as(tenancy.RoleAdmin), "variable.share_with", map[string]any{"serviceId": f.worker, "names": []string{"STRIPE_KEY"}})
	if f.resolve(t, f.worker, variables.Next, nil).Env["STRIPE_KEY"] != "sk_live_abcdef" {
		t.Fatal("an admin's share did not let the worker read the secret")
	}
}

// #1650: a MariaDB or MySQL part's address is DATABASE_URL_<NAME>, as
// databases.Automatic makes it, so naming it is known.
func TestStacksteadSetsMySQLAddress(t *testing.T) {
	parts := []variables.Part{{Name: "shop-db", Database: true, Engine: "mariadb"}, {Name: "blog-db", Database: true, Engine: "mysql"}}
	for _, n := range []string{"DATABASE_URL_SHOP_DB", "DATABASE_URL_BLOG_DB"} {
		if !variables.StacksteadSets(n, parts) {
			t.Errorf("%s not known", n)
		}
	}
	if variables.StacksteadSets("REDIS_URL_SHOP_DB", parts) {
		t.Error("REDIS_URL_SHOP_DB of a MariaDB part is known")
	}
}
