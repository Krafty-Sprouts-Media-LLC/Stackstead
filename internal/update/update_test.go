// Tests for versions, signed manifests and choosing what to offer: never an
// older version, never an rc on the finals channel, and a server too old for
// the newest version is offered the step it may take.
package update_test

import (
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/update"
)

func v(t *testing.T, s string) update.Version {
	t.Helper()
	x, err := update.ParseVersion(s)
	if err != nil {
		t.Fatalf("parse %q: %v", s, err)
	}
	return x
}

func TestVersionOrder(t *testing.T) {
	order := []string{"v0.2.0", "v0.3.0-rc.1", "v0.3.0-rc.2", "v0.3.0", "v0.3.1-rc.1", "v1.0.0"}
	for i := 0; i+1 < len(order); i++ {
		a, b := v(t, order[i]), v(t, order[i+1])
		if !a.Less(b) || b.Less(a) {
			t.Errorf("%s should come before %s", order[i], order[i+1])
		}
	}
	if !v(t, "v0.3.0-rc.2").IsRC() || v(t, "v0.3.0").IsRC() {
		t.Error("IsRC is wrong")
	}
	if s := v(t, "v0.3.0-rc.2").String(); s != "v0.3.0-rc.2" {
		t.Errorf("String = %q", s)
	}
	for _, bad := range []string{"dev", "", "v1", "v1.2", "1.2.3.4", "v1.2.3-beta.1", "v1.2.3-rc.x"} {
		if _, err := update.ParseVersion(bad); err == nil {
			t.Errorf("%q parsed", bad)
		}
	}
}

func TestVerifyRejectsOtherKeyAndTamper(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	other, _, _ := ed25519.GenerateKey(rand.Reader)
	body := []byte(`{"version":"v0.3.0-rc.2"}`)
	sig := ed25519.Sign(priv, body)
	if err := update.Verify(body, sig, []ed25519.PublicKey{other, pub}); err != nil {
		t.Fatalf("a good signature was refused: %v", err)
	}
	if err := update.Verify(body, sig, []ed25519.PublicKey{other}); !errors.Is(err, update.ErrUntrusted) {
		t.Fatalf("another key = %v", err)
	}
	tampered := append([]byte{}, body...)
	tampered[3] ^= 1
	if err := update.Verify(tampered, sig, []ed25519.PublicKey{pub}); !errors.Is(err, update.ErrUntrusted) {
		t.Fatalf("a changed byte = %v", err)
	}
	if err := update.Verify(body, sig, nil); !errors.Is(err, update.ErrUntrusted) {
		t.Fatalf("no keys = %v", err)
	}
}

func idx(entries ...update.Entry) update.Index { return update.Index{Versions: entries} }

func TestPickNeverOlderNorRCOnFinal(t *testing.T) {
	i := idx(update.Entry{Version: "v0.2.0"}, update.Entry{Version: "v0.3.0"}, update.Entry{Version: "v0.4.0-rc.1"})
	if c := update.Pick(v(t, "v0.3.0"), "final", i); c.OK {
		t.Fatalf("on final, offered %v", c.Offer)
	}
	c := update.Pick(v(t, "v0.3.0"), "rc", i)
	if !c.OK || c.Offer.Version != "v0.4.0-rc.1" {
		t.Fatalf("on rc = %+v", c)
	}
	if c := update.Pick(v(t, "v0.4.0-rc.1"), "rc", i); c.OK {
		t.Fatalf("offered the running version or older: %+v", c)
	}
}

func TestPickStepsThroughMinFrom(t *testing.T) {
	i := idx(update.Entry{Version: "v0.4.0"}, update.Entry{Version: "v0.5.0", MinFrom: "v0.4.0"})
	c := update.Pick(v(t, "v0.3.0"), "final", i)
	if !c.OK || c.Offer.Version != "v0.4.0" || c.Newest.Version != "v0.5.0" || c.NeedsFirst != "v0.4.0" {
		t.Fatalf("stepping = %+v", c)
	}
	// From v0.4.0 the newest is reachable straight away.
	if c := update.Pick(v(t, "v0.4.0"), "final", i); !c.OK || c.Offer.Version != "v0.5.0" || c.NeedsFirst != "" {
		t.Fatalf("from v0.4.0 = %+v", c)
	}
	// No step there: nothing offered, but the screen can say what is needed.
	only := idx(update.Entry{Version: "v0.5.0", MinFrom: "v0.4.0"})
	if c := update.Pick(v(t, "v0.3.0"), "final", only); c.OK || c.NeedsFirst != "v0.4.0" || c.Newest.Version != "v0.5.0" {
		t.Fatalf("no step = %+v", c)
	}
}

func TestPickSkipsEntriesThatDoNotParse(t *testing.T) {
	i := idx(update.Entry{Version: "junk"}, update.Entry{Version: "v0.3.1"})
	if c := update.Pick(v(t, "v0.3.0"), "final", i); !c.OK || c.Offer.Version != "v0.3.1" {
		t.Fatalf("pick = %+v", c)
	}
}

// The release signing key is built in, and is a real Ed25519 public key
// (a bad line would stop the control server at start).
func TestTrustedKeyBuiltIn(t *testing.T) {
	if len(update.TrustedKeys) == 0 {
		t.Fatal("no trusted key: no update could ever be verified")
	}
	for _, k := range update.TrustedKeys {
		if len(k) != ed25519.PublicKeySize {
			t.Fatalf("a key of %d bytes", len(k))
		}
	}
}

// The hourly check runs at a fixed minute of every hour, so it never drifts
// past the automatic window's hour (final review minor 12).
func TestNextCheckAtFixedMinute(t *testing.T) {
	at := func(h, m, s int) time.Time { return time.Date(2026, 11, 23, h, m, s, 0, time.UTC) }
	for _, c := range []struct{ now, want time.Time }{
		{at(2, 10, 0), at(2, 17, 0)},
		{at(2, 17, 0), at(3, 17, 0)},
		{at(2, 59, 59), at(3, 17, 0)},
	} {
		if got := update.NextCheck(c.now, 17); !got.Equal(c.want) {
			t.Errorf("after %v = %v, want %v", c.now, got, c.want)
		}
	}
}
