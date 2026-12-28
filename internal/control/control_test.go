// Tests for the dashboard address: seeding from config, and changing it to
// your own domain only when its DNS points here and a certificate is ready.
package control_test

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"slices"
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/control"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"

	"github.com/jackc/pgx/v5/pgxpool"
)

type fakeResolver map[string][]string

func (f fakeResolver) LookupIPAddr(_ context.Context, host string) ([]net.IPAddr, error) {
	var out []net.IPAddr
	for _, s := range f[host] {
		out = append(out, net.IPAddr{IP: net.ParseIP(s)})
	}
	if len(out) == 0 {
		return nil, &net.DNSError{Err: "no such host", Name: host, IsNotFound: true}
	}
	return out, nil
}

type env struct {
	pool     *pgxpool.Pool
	reg      *actions.Registry
	addr     *control.Address
	obtained []string
	failWith error
	onMoved  func()
}

const ourIP = "49.12.188.31"

func newEnv(t *testing.T, dns fakeResolver) *env {
	t.Helper()
	ctx := context.Background()
	e := &env{pool: dbtest.New(t), reg: nil}
	e.reg = actions.NewRegistry(e.pool)
	addr, err := control.Load(ctx, e.pool, "https://49-12-188-31.sslip.io")
	if err != nil {
		t.Fatal(err)
	}
	e.addr = addr
	control.RegisterActions(e.reg, control.Deps{
		Address:  addr,
		Resolver: dns,
		OurIPs:   func(context.Context) ([]net.IP, error) { return []net.IP{net.ParseIP(ourIP)}, nil },
		Obtain: func(_ context.Context, host string) error {
			e.obtained = append(e.obtained, host)
			return e.failWith
		},
		OnMoved: func() {
			if e.onMoved != nil {
				e.onMoved()
			}
		},
	})
	return e
}

func (e *env) setAddress(host string) (any, error) {
	raw, _ := json.Marshal(map[string]string{"host": host})
	return e.reg.Execute(context.Background(), "control.set_address", actions.Call{
		Actor: actions.Actor{Kind: actions.ActorPerson, Label: "k@example.com", InstanceAdmin: true}, Input: raw,
	})
}

func TestLoad_SeedsFromConfigOnce(t *testing.T) {
	e := newEnv(t, nil)
	if got := e.addr.Hosts(); len(got) != 1 || got[0] != "49-12-188-31.sslip.io" {
		t.Fatalf("hosts = %v", got)
	}
	// A later start with another configured address keeps what is stored.
	again, err := control.Load(context.Background(), e.pool, "https://other.example")
	if err != nil || again.Primary() != "49-12-188-31.sslip.io" {
		t.Fatalf("reload = %v, %v", again.Hosts(), err)
	}
}

func TestSetAddress_RejectsWhenDNSPointsElsewhere(t *testing.T) {
	e := newEnv(t, fakeResolver{"panel.example.com": {"203.0.113.9"}})
	_, err := e.setAddress("panel.example.com")
	var inv *actions.InvalidError
	if !errors.As(err, &inv) {
		t.Fatalf("err = %v, want a plain validation message", err)
	}
	for _, want := range []string{"panel.example.com points to 203.0.113.9", "not this server (" + ourIP + ")", "Add an A record"} {
		if !strings.Contains(inv.Message, want) {
			t.Errorf("message %q lacks %q", inv.Message, want)
		}
	}
	if len(e.obtained) != 0 || e.addr.Primary() != "49-12-188-31.sslip.io" {
		t.Fatal("address changed or certificate requested although DNS points elsewhere")
	}
}

func TestSetAddress_NoRecordYet(t *testing.T) {
	e := newEnv(t, fakeResolver{})
	_, err := e.setAddress("panel.example.com")
	var inv *actions.InvalidError
	if !errors.As(err, &inv) || !strings.Contains(inv.Message, "has no address yet") {
		t.Fatalf("err = %v", err)
	}
}

func TestSetAddress_KeepsOldHostRedirecting(t *testing.T) {
	e := newEnv(t, fakeResolver{"panel.example.com": {"2a01:4f8::1", ourIP}})
	out, err := e.setAddress("HTTPS://Panel.Example.com/")
	if err != nil {
		t.Fatal(err)
	}
	if got := e.addr.Hosts(); len(got) != 2 || got[0] != "panel.example.com" || got[1] != "49-12-188-31.sslip.io" {
		t.Fatalf("hosts = %v, want the new one first and the old one kept", got)
	}
	if e.addr.PublicURL() != "https://panel.example.com" || out.(map[string]any)["publicUrl"] != "https://panel.example.com" {
		t.Fatalf("public URL = %q, output %v", e.addr.PublicURL(), out)
	}
	if len(e.obtained) != 1 || e.obtained[0] != "panel.example.com" {
		t.Fatalf("certificate requests = %v", e.obtained)
	}
	rows, _ := activity.ListInstance(context.Background(), e.pool, activity.Filter{})
	if len(rows) == 0 || !strings.Contains(rows[0].Summary, "panel.example.com") {
		t.Fatalf("activity = %+v", rows)
	}
	// Stored: a restart keeps the new primary.
	again, _ := control.Load(context.Background(), e.pool, "https://49-12-188-31.sslip.io")
	if again.Primary() != "panel.example.com" {
		t.Fatalf("after restart primary = %q", again.Primary())
	}
}

func TestSetAddress_CertificateFailureChangesNothing(t *testing.T) {
	e := newEnv(t, fakeResolver{"panel.example.com": {ourIP}})
	e.failWith = errors.New("could not get an HTTPS certificate for panel.example.com: timeout")
	if _, err := e.setAddress("panel.example.com"); err == nil {
		t.Fatal("address changed although no certificate could be issued")
	}
	if e.addr.Primary() != "49-12-188-31.sslip.io" {
		t.Fatalf("primary = %q", e.addr.Primary())
	}
}

func TestSetAddress_RejectsNonsense(t *testing.T) {
	e := newEnv(t, fakeResolver{})
	for _, h := range []string{"", "not a host", "localhost", "49.12.188.31", "panel.example.com:8443"} {
		_, err := e.setAddress(h)
		var inv *actions.InvalidError
		if !errors.As(err, &inv) {
			t.Errorf("%q: err = %v, want a validation message", h, err)
		}
	}
}

// The helper address follows the dashboard to the owner's domain, on the same
// port, and the old address is still listed (issue 882).
func TestHelperURL_FollowsTheDashboardAddress(t *testing.T) {
	e := newEnv(t, fakeResolver{"panel.example.com": {ourIP}, "49-12-188-31.sslip.io": {ourIP}})
	e.addr.SetHelper("https://49-12-188-31.sslip.io:7443", false)
	if got := e.addr.HelperURL(); got != "https://49-12-188-31.sslip.io:7443" {
		t.Fatalf("before the move: %q", got)
	}
	if _, err := e.setAddress("panel.example.com"); err != nil {
		t.Fatal(err)
	}
	if got := e.addr.HelperURL(); got != "https://panel.example.com:7443" {
		t.Fatalf("after the move: %q", got)
	}
	if got := strings.Join(e.addr.HelperOlderURLs(), ","); got != "https://49-12-188-31.sslip.io:7443" {
		t.Fatalf("older = %v", got)
	}
	if got := strings.Join(e.addr.HelperLastResortURLs(), ","); got != "https://49-12-188-31.sslip.io:7443,https://49.12.188.31:7443" {
		t.Fatalf("last resorts = %v", got)
	}
	// The certificate keeps covering both, new first, and the IP (#965).
	if got := strings.Join(e.addr.HelperHosts(), ","); got != "panel.example.com,49-12-188-31.sslip.io,49.12.188.31" {
		t.Fatalf("certificate hosts = %s", got)
	}
	// And back again (Settings, Go back): the helper address follows.
	if _, err := e.setAddress("49-12-188-31.sslip.io"); err != nil {
		t.Fatal(err)
	}
	if got := e.addr.HelperURL(); got != "https://49-12-188-31.sslip.io:7443" {
		t.Fatalf("after moving back: %q", got)
	}
	if got := strings.Join(e.addr.HelperOlderURLs(), ","); got != "https://panel.example.com:7443" {
		t.Fatalf("older after moving back = %v", got)
	}
	if got := strings.Join(e.addr.HelperLastResortURLs(), ","); got != "https://panel.example.com:7443,https://49.12.188.31:7443" {
		t.Fatalf("last resorts after moving back = %v", got)
	}
}

func TestHelperURL_SetByHandNeverMoves(t *testing.T) {
	e := newEnv(t, fakeResolver{"panel.example.com": {ourIP}})
	e.addr.SetHelper("https://helpers.example.net:9443", true)
	if _, err := e.setAddress("panel.example.com"); err != nil {
		t.Fatal(err)
	}
	if got := e.addr.HelperURL(); got != "https://helpers.example.net:9443" {
		t.Fatalf("a helper address set by hand moved to %q", got)
	}
	if got := e.addr.HelperOlderURLs(); len(got) != 0 {
		t.Fatalf("older = %v", got)
	}
	// The certificate covers the fixed host and both dashboard addresses.
	if got := strings.Join(e.addr.HelperHosts(), ","); got != "helpers.example.net,panel.example.com,49-12-188-31.sslip.io" {
		t.Fatalf("certificate hosts = %s", got)
	}
}

func TestSetAddress_TellsHelpersAfterTheNewAddressIsInPlace(t *testing.T) {
	e := newEnv(t, fakeResolver{"panel.example.com": {ourIP}})
	e.addr.SetHelper("https://49-12-188-31.sslip.io:7443", false)
	var seen string
	e.onMoved = func() { seen = e.addr.HelperURL() }
	if _, err := e.setAddress("panel.example.com"); err != nil {
		t.Fatal(err)
	}
	if seen != "https://panel.example.com:7443" {
		t.Fatalf("helpers were told while the helper address was %q", seen)
	}
}

func TestHelperURLOn_OnlyForOwnAddresses(t *testing.T) {
	e := newEnv(t, fakeResolver{"panel.example.com": {ourIP}})
	e.addr.SetHelper("https://49-12-188-31.sslip.io:7443", false)
	if _, err := e.setAddress("panel.example.com"); err != nil {
		t.Fatal(err)
	}
	if got := e.addr.HelperURLOn("49-12-188-31.sslip.io"); got != "https://49-12-188-31.sslip.io:7443" {
		t.Fatalf("on the old address: %q", got)
	}
	if got := e.addr.HelperURLOn("Panel.Example.com"); got != "https://panel.example.com:7443" {
		t.Fatalf("on the new address: %q", got)
	}
	if got := e.addr.HelperURLOn("evil.example.org"); got != "" {
		t.Fatalf("an address that is not ours: %q", got)
	}
}

// #782: a control server rebuilt from its backup takes the address it was
// installed with, never the lost server's, and its own backup is off until
// turned on again (a rehearsal must never write into the live history).
func TestAfterRebuildUsesTheNewAddressAndPausesItsOwnBackup(t *testing.T) {
	e := newEnv(t, fakeResolver{})
	ctx := context.Background()
	if _, err := e.pool.Exec(ctx, `insert into instance_backup (id, enabled) values (1, true) on conflict (id) do update set enabled = true`); err != nil {
		t.Fatal(err)
	}
	old, err := control.AfterRebuild(ctx, e.pool, "https://5-6-7-8.sslip.io")
	if err != nil {
		t.Fatal(err)
	}
	if old != "49-12-188-31.sslip.io" {
		t.Fatalf("old address = %q", old)
	}
	addr, err := control.Load(ctx, e.pool, "https://5-6-7-8.sslip.io")
	if err != nil {
		t.Fatal(err)
	}
	if got := addr.Hosts(); len(got) != 1 || got[0] != "5-6-7-8.sslip.io" {
		t.Fatalf("hosts after a rebuild = %v; want only the new address", got)
	}
	var enabled bool
	if err := e.pool.QueryRow(ctx, `select enabled from instance_backup where id = 1`).Scan(&enabled); err != nil || enabled {
		t.Fatalf("own backup enabled = %v (%v); want off after a rebuild", enabled, err)
	}
}

// #965: the IP an sslip.io address is made of is a last resort too, so
// helpers that lose every name (the owner's domain and sslip.io both) still
// reach the control server; its certificate covers the IP.
func TestHelperURL_TheIPIsALastResort(t *testing.T) {
	e := newEnv(t, fakeResolver{})
	e.addr.SetHelper("https://49-12-188-31.sslip.io:7443", false)
	if got := e.addr.HelperOlderURLs(); len(got) != 0 {
		t.Fatalf("older on a fresh install = %v: the dashboard would call the IP an old address", got)
	}
	if got := strings.Join(e.addr.HelperLastResortURLs(), ","); got != "https://49.12.188.31:7443" {
		t.Fatalf("last resorts on a fresh install = %v", got)
	}
	if got := strings.Join(e.addr.HelperHosts(), ","); got != "49-12-188-31.sslip.io,49.12.188.31" {
		t.Fatalf("certificate hosts = %s", got)
	}
}

// A name spelling an address no other machine reaches this one at gives
// no last resort.
func TestHelperURL_NoLastResortThroughALocalAddress(t *testing.T) {
	for host, ip := range map[string]string{"127-0-0-1.sslip.io": "127.0.0.1", "0-0-0-0.nip.io": "0.0.0.0", "fe80--1.sslip.io": "[fe80::1]", "224-0-0-1.sslip.io": "224.0.0.1"} {
		addr, err := control.Load(context.Background(), dbtest.New(t), "https://"+host)
		if err != nil {
			t.Fatal(err)
		}
		addr.SetHelper("https://"+host+":7443", false)
		for _, u := range addr.HelperLastResortURLs() {
			if strings.Contains(u, "//"+ip+":") {
				t.Fatalf("%s: last resort %s", host, u)
			}
		}
		if slices.Contains(addr.HelperHosts(), strings.Trim(ip, "[]")) {
			t.Fatalf("%s: certificate names %s", host, ip)
		}
	}
}

func TestIPOfHost(t *testing.T) {
	for host, want := range map[string]string{
		"49-12-188-31.sslip.io":        "49.12.188.31",
		"49.12.188.31.sslip.io":        "49.12.188.31",
		"panel-49-12-188-31.nip.io":    "49.12.188.31",
		"49.12.188.31":                 "49.12.188.31",
		"2a01-4f8-c17-b8f--2.sslip.io": "2a01:4f8:c17:b8f::2",
		"panel.example.com":            "",
		"sslip.io":                     "",
		"999-1-1-1.sslip.io":           "",
	} {
		got := ""
		if ip := control.IPOfHost(host); ip != nil {
			got = ip.String()
		}
		if got != want {
			t.Errorf("IPOfHost(%q) = %q, want %q", host, got, want)
		}
	}
}

// #47: the hosts come from the database, under its lock, not from this
// process's memory: a change another one committed meanwhile is kept.
func TestSetAddress_KeepsAHostSavedMeanwhile(t *testing.T) {
	e := newEnv(t, fakeResolver{"panel.example.com": {ourIP}})
	// Another change committed a host this process has not seen.
	if _, err := e.pool.Exec(context.Background(), `update instance set public_hosts = array['other.example.com', '49-12-188-31.sslip.io'] where id = 1`); err != nil {
		t.Fatal(err)
	}
	if _, err := e.setAddress("panel.example.com"); err != nil {
		t.Fatal(err)
	}
	var stored []string
	_ = e.pool.QueryRow(context.Background(), `select public_hosts from instance where id = 1`).Scan(&stored)
	if len(stored) != 3 || stored[0] != "panel.example.com" || stored[1] != "other.example.com" {
		t.Fatalf("hosts = %v, want the new one first and the one saved meanwhile kept", stored)
	}
}

// The control server's name is changed like a server's (#2515): by an
// instance admin, by the same rules, and recorded with both names.
func TestRename(t *testing.T) {
	e := newEnv(t, nil)
	ctx := context.Background()
	rename := func(name string, admin bool) error {
		raw, _ := json.Marshal(map[string]string{"name": name})
		_, err := e.reg.Execute(ctx, "control.rename", actions.Call{
			Actor: actions.Actor{Kind: actions.ActorPerson, Label: "k@example.com", InstanceAdmin: admin, Role: "owner"}, Input: raw})
		return err
	}
	stored := func() (n string) {
		_ = e.pool.QueryRow(ctx, `select control_name from instance where id = 1`).Scan(&n)
		return n
	}
	for _, bad := range []string{"", "  ", "-main", "main_1", "main server", strings.Repeat("a", 32)} {
		var inv *actions.InvalidError
		if err := rename(bad, true); !errors.As(err, &inv) {
			t.Errorf("%q: %v, want a plain message", bad, err)
		}
	}
	if err := rename("hub", false); !errors.Is(err, actions.ErrForbidden) {
		t.Fatalf("a workspace owner renamed it: %v", err)
	}
	if stored() != "control-01" {
		t.Fatalf("name = %q after refusals", stored())
	}
	hosts := e.addr.Hosts()
	if err := rename(" Hub-1 ", true); err != nil {
		t.Fatal(err)
	}
	if stored() != "hub-1" || e.addr.Hosts()[0] != hosts[0] {
		t.Fatalf("name = %q, hosts %v", stored(), e.addr.Hosts())
	}
	var said string
	if err := e.pool.QueryRow(ctx, `select summary from activity where action = 'control.rename' and workspace_id is null`).Scan(&said); err != nil ||
		said != "Renamed the control server from control-01 to hub-1." {
		t.Fatalf("activity = %q, %v", said, err)
	}
}
