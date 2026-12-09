// Tests for reading a bucket's expiry rules against a fake S3: a rule on the
// prefix Stackstead writes to, a rule elsewhere, no rules, and a provider
// that cannot say (#777).
package bucketrules_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/bucketrules"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// fakeS3 answers GET /<bucket>?lifecycle with the given status and body.
func fakeS3(t *testing.T, status int, body string) proto.Repo {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || !r.URL.Query().Has("lifecycle") || strings.Trim(r.URL.Path, "/") != "bkt" {
			http.Error(w, "unexpected "+r.Method+" "+r.URL.String(), 400)
			return
		}
		w.Header().Set("Content-Type", "application/xml")
		w.WriteHeader(status)
		_, _ = fmt.Fprint(w, body)
	}))
	t.Cleanup(srv.Close)
	return proto.Repo{URL: "s3:" + srv.URL + "/bkt/stackstead/ws1", AccessKeyID: "k", SecretKey: "s"}
}

func rule(id, status, filter, expiration string) string {
	return fmt.Sprintf(`<Rule><ID>%s</ID><Status>%s</Status>%s%s</Rule>`, id, status, filter, expiration)
}

func config(rules ...string) string {
	return `<?xml version="1.0" encoding="UTF-8"?><LifecycleConfiguration>` + strings.Join(rules, "") + `</LifecycleConfiguration>`
}

const days = `<Expiration><Days>30</Days></Expiration>`

func errorXML(code string) string {
	return `<?xml version="1.0" encoding="UTF-8"?><Error><Code>` + code + `</Code><Message>x</Message><RequestId>1</RequestId></Error>`
}

func TestCheck(t *testing.T) {
	cases := []struct {
		name   string
		status int
		body   string
		want   string
		rules  []string
	}{
		{"a rule on the prefix Stackstead writes to", 200,
			config(rule("old-backups", "Enabled", `<Filter><Prefix>stackstead/</Prefix></Filter>`, days)), proto.ExpiryRules, []string{"old-backups"}},
		{"a rule for the whole bucket", 200,
			config(rule("everything", "Enabled", `<Filter><Prefix></Prefix></Filter>`, days)), proto.ExpiryRules, []string{"everything"}},
		{"a rule in the old form, with a prefix outside the Filter", 200,
			config(rule("legacy", "Enabled", `<Prefix>stack</Prefix>`, days)), proto.ExpiryRules, []string{"legacy"}},
		{"a rule on a folder inside stackstead/", 200,
			config(rule("wal", "Enabled", `<Filter><Prefix>stackstead/wal/</Prefix></Filter>`, days)), proto.ExpiryRules, []string{"wal"}},
		{"a rule on this workspace's own folder", 200,
			config(rule("mine", "Enabled", `<Filter><Prefix>stackstead/ws1/</Prefix></Filter>`, days)), proto.ExpiryRules, []string{"mine"}},
		{"a rule on another workspace's folder (#1014)", 200,
			config(rule("theirs", "Enabled", `<Filter><Prefix>stackstead/ws2/</Prefix></Filter>`, days)), proto.ExpiryNone, nil},
		{"a rule elsewhere", 200,
			config(rule("logs", "Enabled", `<Filter><Prefix>logs/</Prefix></Filter>`, days)), proto.ExpiryNone, nil},
		{"a rule that is switched off", 200,
			config(rule("off", "Disabled", `<Filter><Prefix>stackstead/</Prefix></Filter>`, days)), proto.ExpiryNone, nil},
		{"a rule that only cleans up unfinished uploads", 200,
			config(rule("mpu", "Enabled", `<Filter><Prefix></Prefix></Filter>`, `<AbortIncompleteMultipartUpload><DaysAfterInitiation>7</DaysAfterInitiation></AbortIncompleteMultipartUpload>`)), proto.ExpiryNone, nil},
		{"a rule only for tagged objects", 200,
			config(rule("tmp", "Enabled", `<Filter><Tag><Key>tmp</Key><Value>1</Value></Tag></Filter>`, days)), proto.ExpiryNone, nil},
		{"a rule that moves backups to Glacier (restic can't read them)", 200,
			config(rule("cold", "Enabled", `<Filter><Prefix>stackstead/</Prefix></Filter>`, `<Transition><Days>30</Days><StorageClass>GLACIER</StorageClass></Transition>`)), proto.ExpiryRules, []string{"cold"}},
		{"a rule that moves backups to Deep Archive", 200,
			config(rule("deep", "Enabled", `<Filter><Prefix></Prefix></Filter>`, `<Transition><Days>90</Days><StorageClass>DEEP_ARCHIVE</StorageClass></Transition>`)), proto.ExpiryRules, []string{"deep"}},
		{"a rule that moves them to a class read at once", 200,
			config(rule("ia", "Enabled", `<Filter><Prefix>stackstead/</Prefix></Filter>`, `<Transition><Days>30</Days><StorageClass>STANDARD_IA</StorageClass></Transition>`)), proto.ExpiryNone, nil},
		{"no rules at all", 404, errorXML("NoSuchLifecycleConfiguration"), proto.ExpiryNone, nil},
		{"a provider that does not support it", 501, errorXML("NotImplemented"), proto.ExpiryUnchecked, nil},
		{"a key that may not read the rules", 403, errorXML("AccessDenied"), proto.ExpiryUnchecked, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := bucketrules.Check(context.Background(), fakeS3(t, c.status, c.body))
			if got == nil || got.State != c.want {
				t.Fatalf("Check = %+v, want state %s", got, c.want)
			}
			if strings.Join(got.Rules, ",") != strings.Join(c.rules, ",") {
				t.Fatalf("rules = %v, want %v", got.Rules, c.rules)
			}
			if c.want == proto.ExpiryUnchecked && got.Reason == "" {
				t.Fatal("an unchecked answer says no reason")
			}
		})
	}
}

// A storage with a folder prefix keeps its files under <prefix>/stackstead/,
// so a rule on that folder counts and a rule on stackstead/ at the top does not.
func TestCheck_StorageWithAPrefix(t *testing.T) {
	repo := fakeS3(t, 200, config(rule("mine", "Enabled", `<Filter><Prefix>team/stackstead/</Prefix></Filter>`, days)))
	repo.URL = strings.Replace(repo.URL, "/bkt/stackstead/", "/bkt/team/stackstead/", 1)
	if got := bucketrules.Check(context.Background(), repo); got.State != proto.ExpiryRules || got.Prefix != "team/stackstead/" {
		t.Fatalf("Check = %+v", got)
	}
	repo = fakeS3(t, 200, config(rule("other", "Enabled", `<Filter><Prefix>stackstead/</Prefix></Filter>`, days)))
	repo.URL = strings.Replace(repo.URL, "/bkt/stackstead/", "/bkt/team/stackstead/", 1)
	if got := bucketrules.Check(context.Background(), repo); got.State != proto.ExpiryNone {
		t.Fatalf("a rule on another folder = %+v", got)
	}
}

func TestCheck_AnAddressThatCannotBeRead(t *testing.T) {
	if got := bucketrules.Check(context.Background(), proto.Repo{URL: "nonsense"}); got.State != proto.ExpiryUnchecked {
		t.Fatalf("Check = %+v", got)
	}
}

// Providers answer in their own way (#1036): whatever the code, a question
// that was not answered stays "unchecked" and says what the provider said.
func TestCheck_UnknownAnswersStayUnchecked(t *testing.T) {
	cases := []struct {
		name   string
		status int
		body   string
		say    string
	}{
		{"an unknown code", 400, errorXML("InvalidRequest"), "InvalidRequest"},
		{"a token that is not accepted", 401, errorXML("Unauthorized"), "Unauthorized"},
		{"R2 refusing a key that may only read and write objects", 403, `<?xml version="1.0" encoding="UTF-8"?><Error><Code>AccessDenied</Code><Message>Access Denied</Message></Error>`, "not allowed to read"},
		{"a server error with no body", 500, "", "HTTP 500"},
		{"an answer that is not XML", 200, "<html>hello</html>", "answered"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := bucketrules.Check(context.Background(), fakeS3(t, c.status, c.body))
			if got.State != proto.ExpiryUnchecked {
				t.Fatalf("Check = %+v, want unchecked", got)
			}
			if !strings.Contains(got.Reason, c.say) {
				t.Fatalf("reason %q does not say %q", got.Reason, c.say)
			}
			if got.Detail == "" {
				t.Fatal("the provider's own answer was dropped; the control server has nothing to log")
			}
		})
	}
}

// #1677: Cloudflare R2 refuses the MinIO-only withUpdatedAt parameter
// minio-go adds to the lifecycle question. The check asks the plain S3
// question, signed, so R2's rules are read instead of always "unchecked".
func TestCheck_AsksThePlainQuestionR2Answers(t *testing.T) {
	var auth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if r.Method != http.MethodGet || !q.Has("lifecycle") || len(q) != 1 || strings.Trim(r.URL.Path, "/") != "bkt" {
			w.WriteHeader(400)
			_, _ = fmt.Fprint(w, `<?xml version="1.0" encoding="UTF-8"?><Error><Code>InvalidArgument</Code><Message>Search param withUpdatedAt is unsupported for bucket lifecycle</Message></Error>`)
			return
		}
		auth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/xml")
		_, _ = fmt.Fprint(w, config(rule("tidy", "Enabled", `<Filter><Prefix>uploads/</Prefix></Filter>`, days)))
	}))
	t.Cleanup(srv.Close)
	got := bucketrules.Check(context.Background(), proto.Repo{URL: "s3:" + srv.URL + "/bkt/stackstead/ws1", AccessKeyID: "k", SecretKey: "s"})
	if got.State != proto.ExpiryNone {
		t.Fatalf("state = %s (%s), want none: a rule elsewhere in the bucket is fine", got.State, got.Reason)
	}
	if !strings.HasPrefix(auth, "AWS4-HMAC-SHA256 Credential=k/") {
		t.Fatalf("the question was not signed: %q", auth)
	}
}
