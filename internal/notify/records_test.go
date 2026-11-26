// Tests for the sending domain's records: only looked up; SPF on the return
// path when named; DKIM only under a named selector; a failed lookup is "not
// checked", never "missing" (Review Focus 4).
package notify_test

import (
	"context"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/notify"
)

// fakeDNS answers TXT lookups from a map; a name not in it does not exist,
// and a name in fail cannot be looked up.
type fakeDNS struct {
	txt   map[string][]string
	fail  map[string]bool
	asked []string
}

func (f *fakeDNS) LookupTXT(_ context.Context, name string) ([]string, error) {
	f.asked = append(f.asked, name)
	if f.fail[name] {
		return nil, &net.DNSError{Err: "server misbehaving", Name: name, IsTemporary: true}
	}
	if t, ok := f.txt[name]; ok {
		return t, nil
	}
	return nil, &net.DNSError{Err: "no such host", Name: name, IsNotFound: true}
}

func TestCheckRecords(t *testing.T) {
	ctx := context.Background()
	dns := &fakeDNS{txt: map[string][]string{
		"example.com":                    {"google-site-verification=abc", "v=spf1 include:_spf.example.net ~all"},
		"bounce.example.com":             {"V=SPF1 include:zeptomail.net ~all"},
		"zmail._domainkey.example.com":   {"k=rsa; p=MIGfMA0GCSqGSIb3DQEBAQUAA4GNADCBiQKBgQ"},
		"revoked._domainkey.example.com": {"v=DKIM1; k=rsa; p="},
		"_dmarc.example.com":             {"v=DMARC1; p=none"},
		"plain.org":                      {"just text"},
		"zmail._domainkey.elsewhere.org": {"v=DKIM1; k=rsa; p=AAAA"},
		"_dmarc.elsewhere.org":           {"v=dmarc1; p=reject"},
		"elsewhere.org":                  {"v=spf1 -all"},
	}}
	// From domain only, no selector: DKIM is not checked, never "missing".
	r := notify.CheckRecords(ctx, dns, "Shop <noreply@Example.com>", "", "")
	if r.SPF != "ok" || r.DKIM != "not-checked" || r.DMARC != "ok" {
		t.Fatalf("from only = %+v", r)
	}
	for _, a := range dns.asked {
		if strings.Contains(a, "_domainkey") {
			t.Fatalf("DKIM looked up without a selector: %v", dns.asked)
		}
	}
	// The return path named: SPF is looked up there, not on the From domain.
	dns.asked = nil
	r = notify.CheckRecords(ctx, dns, "noreply@example.com", "bounce.example.com", "zmail")
	if r.SPF != "ok" || r.DKIM != "ok" || r.DMARC != "ok" || dns.asked[0] != "bounce.example.com" {
		t.Fatalf("return path = %+v, asked %v", r, dns.asked)
	}
	// A return path with no SPF is missing, even when the From domain has one.
	r = notify.CheckRecords(ctx, dns, "noreply@example.com", "rp.example.com", "")
	if r.SPF != "missing" {
		t.Fatalf("return path without SPF = %+v", r)
	}
	// A revoked key (empty p=) is not a key; a v=DKIM1 record with a key is.
	if r := notify.CheckRecords(ctx, dns, "noreply@example.com", "", "revoked"); r.DKIM != "missing" {
		t.Fatalf("revoked = %+v", r)
	}
	if r := notify.CheckRecords(ctx, dns, "noreply@elsewhere.org", "", "zmail"); r.SPF != "ok" || r.DKIM != "ok" || r.DMARC != "ok" {
		t.Fatalf("elsewhere = %+v", r)
	}
	// TXT records that are not SPF or DMARC, or no records at all: missing.
	if r := notify.CheckRecords(ctx, dns, "a@plain.org", "", "s1"); r.SPF != "missing" || r.DKIM != "missing" || r.DMARC != "missing" {
		t.Fatalf("plain = %+v", r)
	}
	// A lookup that fails is not checked, never missing.
	dns.fail = map[string]bool{"example.com": true, "zmail._domainkey.example.com": true, "_dmarc.example.com": true}
	if r := notify.CheckRecords(ctx, dns, "noreply@example.com", "", "zmail"); r.SPF != "not-checked" || r.DKIM != "not-checked" || r.DMARC != "not-checked" {
		t.Fatalf("failing lookups = %+v", r)
	}
	// No From address: nothing is looked up.
	if r := notify.CheckRecords(ctx, dns, "", "", "zmail"); r.SPF != "not-checked" || r.DMARC != "not-checked" {
		t.Fatalf("no from = %+v", r)
	}
}

func TestRecordsAreKept(t *testing.T) {
	w := newNWorld(t)
	ctx := context.Background()
	dns := &fakeDNS{txt: map[string][]string{
		"bounce.example.com":           {"v=spf1 include:zeptomail.net ~all"},
		"zmail._domainkey.example.com": {"k=rsa; p=MIGf"},
	}}
	w.d.Resolver = dns
	// Before a mail service, nowhere to look.
	if _, err := w.exec(t, "notify.mail.records.set", map[string]any{"returnPath": "bounce.example.com"}); err == nil {
		t.Fatal("records without a mail service")
	}
	w.saveMail(t) // from alerts@example.com, checked at once
	m, _ := notify.GetMail(ctx, w.pool, &w.ws)
	rec, err := notify.GetRecords(ctx, w.pool, m.ID)
	if err != nil || rec.SPF != "missing" || rec.DKIM != "not-checked" || rec.DMARC != "missing" || rec.CheckedAt == nil {
		t.Fatalf("after saving = %+v %v", rec, err)
	}
	for _, bad := range []map[string]any{{"returnPath": "bounce example.com"}, {"returnPath": "https://x.com"}, {"selector": "z mail"}} {
		if _, err := w.exec(t, "notify.mail.records.set", bad); err == nil {
			t.Fatalf("accepted %v", bad)
		}
	}
	out, err := w.exec(t, "notify.mail.records.set", map[string]any{"returnPath": " Bounce.Example.com. ", "selector": "ZMAIL"})
	if err != nil || out["ok"] != true {
		t.Fatal(out, err)
	}
	rec, _ = notify.GetRecords(ctx, w.pool, m.ID)
	if rec.ReturnPath != "bounce.example.com" || rec.Selector != "zmail" || rec.SPF != "ok" || rec.DKIM != "ok" || rec.DMARC != "missing" {
		t.Fatalf("after naming them = %+v", rec)
	}
	// The hourly check keeps where to look, and finds a DMARC added since.
	dns.txt["_dmarc.example.com"] = []string{"v=DMARC1; p=none"}
	later := w.now.Add(time.Hour)
	if err := notify.CheckAllRecords(ctx, w.pool, dns, later); err != nil {
		t.Fatal(err)
	}
	rec, _ = notify.GetRecords(ctx, w.pool, m.ID)
	if rec.DMARC != "ok" || rec.Selector != "zmail" || !rec.CheckedAt.Equal(later) {
		t.Fatalf("hourly = %+v", rec)
	}
	// A lookup that fails says not checked.
	dns.fail = map[string]bool{"_dmarc.example.com": true}
	if err := notify.CheckAllRecords(ctx, w.pool, dns, later); err != nil {
		t.Fatal(err)
	}
	if rec, _ = notify.GetRecords(ctx, w.pool, m.ID); rec.DMARC != "not-checked" {
		t.Fatalf("failing = %+v", rec)
	}
}
