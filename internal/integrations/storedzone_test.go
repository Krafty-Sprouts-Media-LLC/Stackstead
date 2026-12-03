// #1249 review of #1258: with several Cloudflare tokens, the zone kept for a
// name is the longest match across all of them, not the first token's.
package integrations

import (
	"path/filepath"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/google/uuid"
)

func TestStoredZoneTakesTheLongestMatchAcrossTokens(t *testing.T) {
	box, err := secrets.LoadOrCreateKey(filepath.Join(t.TempDir(), "k"))
	if err != nil {
		t.Fatal(err)
	}
	row := func(token, zones string) cfRow {
		id := uuid.New()
		sealed, err := box.Seal([]byte(token), AAD(id))
		if err != nil {
			t.Fatal(err)
		}
		return cfRow{id: id, zones: zones, sealed: sealed}
	}
	list := []cfRow{
		row("parent", `[{"id":"z1","name":"example.com"}]`),
		row("child", `[{"id":"z2","name":"shop.example.com"}]`),
	}
	for host, want := range map[string]string{
		"a.shop.example.com": "child",
		"shop.example.com":   "child",
		"www.example.com":    "parent",
	} {
		cf, _, ok, err := storedZone(box, list, host, "")
		if err != nil || !ok || cf.Token != want {
			t.Fatalf("%s: token %q, ok %v, err %v; want %q", host, cf.Token, ok, err, want)
		}
	}
	if _, _, ok, _ := storedZone(box, list, "other.org", ""); ok {
		t.Fatal("a name in no zone found one")
	}
}
