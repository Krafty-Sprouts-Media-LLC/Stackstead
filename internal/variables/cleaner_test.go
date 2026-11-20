// Tests for cleaning free text before it leaves for an AI client (Phase 7):
// the service's secrets and its linked databases' secrets are hidden, in
// their encoded forms too, as are common secret shapes; short values only as
// whole words; and the cleaner refuses when the values cannot be loaded.
package variables_test

import (
	"context"
	"encoding/base64"
	"net/url"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
)

func (f *fixture) cleaner(t *testing.T, svc uuid.UUID) func(string) string {
	t.Helper()
	clean, err := variables.CleanerFor(context.Background(), f.pool, f.box, f.ws, svc)
	if err != nil {
		t.Fatal(err)
	}
	return clean
}

func TestCleanerHidesLinkedDatabasePassword(t *testing.T) {
	f := setup(t)
	f.set(t, map[string]any{"name": "POSTGRES_PASSWORD", "value": "db-S3cret-pw-981", "secret": true, "serviceId": f.worker})
	if _, err := f.pool.Exec(context.Background(), `insert into database_links (database_id, service_id) values ($1, $2)`, f.worker, f.web); err != nil {
		t.Fatal(err)
	}
	got := f.cleaner(t, f.web)("connect failed for postgresql://shop:db-S3cret-pw-981@shop-db:5432/shop")
	if strings.Contains(got, "db-S3cret-pw-981") || !strings.Contains(got, "[hidden]") {
		t.Fatalf("cleaned = %q", got)
	}
}

func TestCleanerHidesEncodedForms(t *testing.T) {
	f := setup(t)
	const pw = "p@ss:w/rd-123"
	f.set(t, map[string]any{"name": "DB_PASS", "value": pw, "secret": true, "serviceId": f.web})
	clean := f.cleaner(t, f.web)
	for _, text := range []string{
		"url=postgres://u:" + url.QueryEscape(pw) + "@h/db",
		"path=" + url.PathEscape(pw),
		"b64=" + base64.StdEncoding.EncodeToString([]byte(pw)),
		"b64url=" + base64.URLEncoding.EncodeToString([]byte(pw)),
		"Authorization: Basic " + base64.StdEncoding.EncodeToString([]byte("admin:hunter2")),
	} {
		got := clean(text)
		if !strings.Contains(got, "[hidden]") || strings.Contains(got, url.QueryEscape(pw)) || strings.Contains(got, "aHVudGVy") || strings.Contains(got, base64.StdEncoding.EncodeToString([]byte(pw))) {
			t.Errorf("%q cleaned to %q", text, got)
		}
	}
}

func TestCleanerHidesShapes(t *testing.T) {
	f := setup(t)
	clean := f.cleaner(t, f.web)
	for _, text := range []string{
		"-----BEGIN RSA PRIVATE KEY-----\nMIIEpAIBAAKCAQEA\n-----END RSA PRIVATE KEY-----",
		"password=hunter2xyz host=db",
		"Authorization: Bearer eyJhbGciOiJIUzI1NiJ9.abc.def",
		"using key AKIAIOSFODNN7EXAMPLE",
		"redis://:s3cretRedis@cache:6379/0",
	} {
		got := clean(text)
		for _, leak := range []string{"MIIEpAIBAAKCAQEA", "hunter2xyz", "eyJhbGciOiJIUzI1NiJ9", "AKIAIOSFODNN7EXAMPLE", "s3cretRedis"} {
			if strings.Contains(got, leak) {
				t.Errorf("%q cleaned to %q", text, got)
			}
		}
	}
	if got := clean("host=db port=5432"); got != "host=db port=5432" {
		t.Fatalf("plain text changed: %q", got)
	}
}

func TestCleanerShortValueWholeWordOnly(t *testing.T) {
	f := setup(t)
	f.set(t, map[string]any{"name": "PIN", "value": "abc", "secret": true, "serviceId": f.web})
	clean := f.cleaner(t, f.web)
	if got := clean("the pin is abc."); strings.Contains(got, "abc") {
		t.Fatalf("whole word not hidden: %q", got)
	}
	if got := clean("tabcd and abcdef"); got != "tabcd and abcdef" {
		t.Fatalf("a short value was hidden inside words: %q", got)
	}
}

func TestCleanerRefusesWhenValuesCannotLoad(t *testing.T) {
	f := setup(t)
	if _, err := variables.CleanerFor(context.Background(), f.pool, f.box, f.ws, uuid.New()); err == nil {
		t.Fatal("a cleaner was made for a service that does not exist")
	}
	f.set(t, map[string]any{"name": "API_KEY", "value": "key-123456789", "secret": true, "serviceId": f.web})
	if _, err := f.pool.Exec(context.Background(), `update variables set next_value_sealed = 'garbage', live_value_sealed = 'garbage' where service_id = $1`, f.web); err != nil {
		t.Fatal(err)
	}
	if _, err := variables.CleanerFor(context.Background(), f.pool, f.box, f.ws, f.web); err == nil {
		t.Fatal("a cleaner was made though a secret could not be opened")
	}
}

// Secrets an app logs as JSON, and a bearer or basic credential outside an
// Authorization header, are hidden too (mid-review I5).
func TestCleanerHidesJSONShapes(t *testing.T) {
	f := setup(t)
	clean := f.cleaner(t, f.web)
	cases := map[string]string{
		`{"password":"hunter2xyz","user":"a"}`:                "hunter2xyz",
		`{"api_key": "kq81LmZ0pp"}`:                           "kq81LmZ0pp",
		`{"headers":{"authorization":"Bearer eyJhbGciOi.x"}}`: "eyJhbGciOi",
		`curl -H "Basic dXNlcjpwYXNzd29yZA==" http://x`:       "dXNlcjpwYXNzd29yZA",
		`sent token Bearer abcDEF123456789 upstream`:          "abcDEF123456789",
	}
	for text, leak := range cases {
		if got := clean(text); strings.Contains(got, leak) {
			t.Errorf("%q cleaned to %q", text, got)
		}
	}
	if got := clean(`{"user":"a","basic":true}`); got != `{"user":"a","basic":true}` {
		t.Fatalf("plain JSON changed: %q", got)
	}
}

// A lowercase basic credential in a JSON log, and a password in the form
// url.UserPassword writes it (spaces as %20), are hidden (final review 4, 5).
func TestCleanerHidesLowercaseBasicAndUserinfoForm(t *testing.T) {
	f := setup(t)
	f.set(t, map[string]any{"name": "DB_PASS", "value": "p@ss word-7781", "secret": true, "serviceId": f.web})
	clean := f.cleaner(t, f.web)
	for text, leak := range map[string]string{
		`{"authorization":"basic dXNlcjpzM2NyZXQ="}`: "dXNlcjpzM2NyZXQ",
		`using p%40ss%20word-7781 as the password`:   "p%40ss%20word-7781",
	} {
		if got := clean(text); strings.Contains(got, leak) {
			t.Errorf("%q cleaned to %q", text, got)
		}
	}
	if got := clean("a basic setup guide"); got != "a basic setup guide" {
		t.Fatalf("plain text changed: %q", got)
	}
}
