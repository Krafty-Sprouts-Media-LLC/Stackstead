// #577: a domain is done only when every address it gives is the new server's.
package importer_test

import (
	"context"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/importer"
)

type lookups map[string][]string

func (l lookups) LookupHost(_ context.Context, host string) ([]string, error) { return l[host], nil }

func TestDomainDoneOnlyWhenEveryAddressMoved(t *testing.T) {
	recs := importer.Records([]string{"shop.example", "blog.example"}, "198.51.100.20")
	got := importer.CheckRecords(context.Background(), lookups{
		"shop.example": {"198.51.100.20", "2001:db8::dead"}, // an AAAA still at Dokploy
		"blog.example": {"198.51.100.20"},
	}, recs)
	if got[0].Done || !got[1].Done {
		t.Fatalf("shop done %v (an old AAAA is left), blog done %v", got[0].Done, got[1].Done)
	}
}
