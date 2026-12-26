// One row for each name (#2478) and the parts' empty values that stand in the
// way of the one set for every part (#2479).
package variables_test

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
)

// entries are the environment's variables of one name, as listed.
func (f *fixture) entries(t *testing.T, name string) []variables.Entry {
	t.Helper()
	list, err := variables.List(context.Background(), f.pool, f.box, as(tenancy.RoleOwner), f.ws, f.env)
	if err != nil {
		t.Fatal(err)
	}
	var out []variables.Entry
	for _, e := range list {
		if e.Name == name && e.Pending != variables.Deleted {
			out = append(out, e)
		}
	}
	return out
}

// deployed makes everything staged live, as a deploy does.
func (f *fixture) deployed(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	if _, err := f.pool.Exec(ctx, `delete from variables where environment_id = $1 and next is null`, f.env); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `update variables set live = next, live_value_sealed = next_value_sealed where environment_id = $1`, f.env); err != nil {
		t.Fatal(err)
	}
}

func (f *fixture) gets(t *testing.T, svc uuid.UUID, name string) string {
	t.Helper()
	return f.resolve(t, svc, variables.Next, nil).Env[name]
}

// setFor sets a name for the parts given, of the app's two.
func (f *fixture) setFor(t *testing.T, name, value string, parts ...uuid.UUID) {
	t.Helper()
	f.must(t, as(tenancy.RoleDeveloper), "variable.set_for", map[string]any{"environmentId": f.env, "name": name, "value": value, "parts": parts, "shown": []uuid.UUID{f.web, f.worker}})
}

func TestList_AnEmptySecretIsEmptyNotWeak(t *testing.T) {
	f := setup(t)
	f.set(t, map[string]any{"name": "S3_KEY", "value": "", "secret": true, "serviceId": f.web})
	f.set(t, map[string]any{"name": "PIN", "value": "abc", "secret": true})
	if e := f.entries(t, "S3_KEY")[0]; !e.Empty || e.Weak != "" || e.Value != nil {
		t.Fatalf("empty secret listed as %+v", e)
	}
	if e := f.entries(t, "PIN")[0]; e.Empty || e.Weak != "unmasked" {
		t.Fatalf("short secret listed as %+v", e)
	}
}

func TestList_SaysWhichSecretsAreTheSameWithoutTheirValues(t *testing.T) {
	f := setup(t)
	a := f.set(t, map[string]any{"name": "API_KEY", "value": "one-long-secret", "secret": true, "serviceId": f.web})
	f.set(t, map[string]any{"name": "API_KEY", "value": "one-long-secret", "secret": true, "serviceId": f.worker})
	f.set(t, map[string]any{"name": "API_KEY", "value": "another-secret", "secret": true})
	other := f.set(t, map[string]any{"name": "OTHER_KEY", "value": "one-long-secret", "secret": true})
	same := 0
	for _, e := range f.entries(t, "API_KEY") {
		if e.Value != nil {
			t.Fatal("a secret's value is in the list")
		}
		if e.ServiceID != nil {
			same++
			if e.SameAs == nil || *e.SameAs != *f.entries(t, "API_KEY")[1].SameAs {
				t.Fatalf("equal secrets are not said to be: %+v", e)
			}
		} else if *e.SameAs != e.ID {
			t.Fatal("a different secret is said to be the same")
		}
	}
	if same != 2 {
		t.Fatalf("%d own values, want 2", same)
	}
	// Two names with one value is not something the list tells anyone.
	if e := f.entries(t, "OTHER_KEY")[0]; *e.SameAs != other || *e.SameAs == a {
		t.Fatal("the list says two names have one value")
	}
}

func TestList_AReferenceToItselfFollowsTheSharedValue(t *testing.T) {
	f := setup(t)
	f.set(t, map[string]any{"name": "SITE", "value": "${SITE:-}", "expand": true, "serviceId": f.web})
	f.set(t, map[string]any{"name": "SITE", "value": "${SITE:-x}", "expand": true, "serviceId": f.worker})
	follows := map[uuid.UUID]bool{}
	for _, e := range f.entries(t, "SITE") {
		follows[*e.ServiceID] = e.Follows
	}
	if !follows[f.web] {
		t.Fatal("${SITE:-} is not said to follow the shared value")
	}
	for v, want := range map[string]bool{"${A:-}": true, "${A}": true, "${A:?set it}": true, "x${A:-}": false, "${B:-}": false, "": false, "${A:-}${B}": false} {
		if variables.Follows("A", v) != want {
			t.Errorf("Follows(A, %q) = %v", v, !want)
		}
	}
}

func TestSetFor_SomePartsGetTheirOwnAndTheRestKeepTheirs(t *testing.T) {
	f := setup(t)
	f.set(t, map[string]any{"name": "LEVEL", "value": "info"})
	f.setFor(t, "LEVEL", "debug", f.worker)
	if w, k := f.gets(t, f.web, "LEVEL"), f.gets(t, f.worker, "LEVEL"); w != "info" || k != "debug" {
		t.Fatalf("web %q, worker %q; want info and debug", w, k)
	}
	// A secret stays one, whatever the form says.
	f.set(t, map[string]any{"name": "KEY", "value": "first-secret", "secret": true})
	f.setFor(t, "KEY", "second-secret", f.web)
	for _, e := range f.entries(t, "KEY") {
		if !e.Secret || e.Value != nil {
			t.Fatalf("a secret became plain: %+v", e)
		}
	}
}

func TestSetFor_EveryPartIsOneSharedValue(t *testing.T) {
	f := setup(t)
	f.set(t, map[string]any{"name": "LEVEL", "value": "info", "limitedTo": []uuid.UUID{f.web}})
	f.set(t, map[string]any{"name": "LEVEL", "value": "debug", "serviceId": f.worker})
	f.deployed(t)
	f.setFor(t, "LEVEL", "warn", f.web, f.worker)
	left := f.entries(t, "LEVEL")
	if len(left) != 1 || left[0].Scope != variables.ScopeAll {
		t.Fatalf("left with %+v, want one for every part", left)
	}
	if w, k := f.gets(t, f.web, "LEVEL"), f.gets(t, f.worker, "LEVEL"); w != "warn" || k != "warn" {
		t.Fatalf("web %q, worker %q; want warn on both", w, k)
	}
	// What runs is untouched until a deploy.
	if got := f.resolve(t, f.worker, variables.Live, nil).Env["LEVEL"]; got != "debug" {
		t.Fatalf("live worker = %q, want debug", got)
	}
}

func TestSetFor_KeepsALimitedValueOneValue(t *testing.T) {
	f := setup(t)
	id := f.set(t, map[string]any{"name": "ROLE", "value": "a", "limitedTo": []uuid.UUID{f.web}})
	f.setFor(t, "ROLE", "b", f.web)
	if left := f.entries(t, "ROLE"); len(left) != 1 || left[0].ID != id || *left[0].Value != "b" {
		t.Fatalf("left with %+v", left)
	}
}

// The value for every part, read by web alone since worker has its own, is
// changed where it is: no second value stays behind that nothing reads.
func TestSetFor_ChangesTheSharedValueWhenAllWhoReadItAreChosen(t *testing.T) {
	f := setup(t)
	id := f.set(t, map[string]any{"name": "LEVEL", "value": "info"})
	f.set(t, map[string]any{"name": "LEVEL", "value": "debug", "serviceId": f.worker})
	f.setFor(t, "LEVEL", "warn", f.web)
	left := f.entries(t, "LEVEL")
	if len(left) != 2 || left[0].ID != id || *left[0].Value != "warn" {
		t.Fatalf("left with %+v", left)
	}
	if got := f.gets(t, f.worker, "LEVEL"); got != "debug" {
		t.Fatalf("worker, left out, reads %q", got)
	}
}

// A part whose own value only refers to its own name reads the shared one, so
// it counts among those who would change.
func TestSetFor_AFollowingPartIsNotChangedByAnothers(t *testing.T) {
	f := setup(t)
	f.set(t, map[string]any{"name": "SITE", "value": "one"})
	f.set(t, map[string]any{"name": "SITE", "value": "${SITE:-}", "expand": true, "serviceId": f.worker})
	f.setFor(t, "SITE", "two", f.web)
	if w, k := f.gets(t, f.web, "SITE"), f.gets(t, f.worker, "SITE"); w != "two" || k != "one" {
		t.Fatalf("web %q, worker %q; want two and one", w, k)
	}
	f.setFor(t, "SITE", "three", f.web, f.worker)
	if w, k := f.gets(t, f.web, "SITE"), f.gets(t, f.worker, "SITE"); w != "three" || k != "three" {
		t.Fatalf("web %q, worker %q; want three on both", w, k)
	}
}

func TestSetFor_RefusesWhatItCannotDo(t *testing.T) {
	f := setup(t)
	for name, in := range map[string]map[string]any{
		"no part":      {"environmentId": f.env, "name": "A", "value": "x", "parts": []uuid.UUID{}},
		"another's":    {"environmentId": f.env, "name": "A", "value": "x", "parts": []uuid.UUID{f.web, uuid.New()}},
		"a bad name":   {"environmentId": f.env, "name": "a b", "value": "x", "parts": []uuid.UUID{f.web}},
		"Stackstead's": {"environmentId": f.env, "name": "STACKSTEAD_APP", "value": "x", "parts": []uuid.UUID{f.web}},
	} {
		in["shown"] = in["parts"]
		if _, err := f.exec(as(tenancy.RoleDeveloper), "variable.set_for", in); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	if _, err := f.exec(as(tenancy.RoleViewer), "variable.set_for", map[string]any{"environmentId": f.env, "name": "A", "value": "x", "parts": []uuid.UUID{f.web}, "shown": []uuid.UUID{f.web}}); err == nil {
		t.Error("a viewer set a value")
	}
	if len(f.entries(t, "A")) != 0 {
		t.Error("a refused change left something behind")
	}
}

func TestUseShared_TakesAwayOnlyEmptyValuesInTheWay(t *testing.T) {
	f := setup(t)
	f.set(t, map[string]any{"name": "S3_KEY", "value": "the-real-key", "secret": true})
	web := f.set(t, map[string]any{"name": "S3_KEY", "value": "", "secret": true, "serviceId": f.web})
	worker := f.set(t, map[string]any{"name": "S3_KEY", "value": "its-own-key", "secret": true, "serviceId": f.worker})
	alone := f.set(t, map[string]any{"name": "ALONE", "value": "", "serviceId": f.web})
	f.deployed(t)
	if got := f.gets(t, f.web, "S3_KEY"); got != "" {
		t.Fatalf("web reads %q before", got)
	}
	out := f.must(t, as(tenancy.RoleDeveloper), "variable.use_shared", map[string]any{"environmentId": f.env, "ids": []uuid.UUID{web, worker, alone}})
	if out["removed"] != 1 {
		t.Fatalf("removed %v, want only web's empty one", out["removed"])
	}
	if w, k := f.gets(t, f.web, "S3_KEY"), f.gets(t, f.worker, "S3_KEY"); w != "the-real-key" || k != "its-own-key" {
		t.Fatalf("web %q, worker %q", w, k)
	}
	if len(f.entries(t, "ALONE")) != 1 {
		t.Fatal("an empty value with none set for every part went")
	}
	var said string
	_ = f.pool.QueryRow(context.Background(), `select summary from activity where action = 'variable.use_shared' order by at desc limit 1`).Scan(&said)
	if !strings.Contains(said, "S3_KEY") || strings.Contains(said, "real-key") {
		t.Fatalf("activity = %q", said)
	}
	if _, err := f.exec(as(tenancy.RoleDeveloper), "variable.use_shared", map[string]any{"environmentId": f.env, "ids": []uuid.UUID{web}}); err == nil {
		t.Fatal("asked twice, it said it changed something")
	}
}

// A shared value limited to other parts is not in the way: this part would
// not read it.
func TestUseShared_LeavesAPartTheSharedValueDoesNotReach(t *testing.T) {
	f := setup(t)
	f.set(t, map[string]any{"name": "K", "value": "v", "limitedTo": []uuid.UUID{f.worker}})
	web := f.set(t, map[string]any{"name": "K", "value": "", "serviceId": f.web})
	if _, err := f.exec(as(tenancy.RoleDeveloper), "variable.use_shared", map[string]any{"environmentId": f.env, "ids": []uuid.UUID{web}}); err == nil {
		t.Fatal("an empty value went though nothing takes its place")
	}
}
