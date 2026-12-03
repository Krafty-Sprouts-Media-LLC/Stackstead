// #1249 item 3: one failed Cloudflare call does not show "failed" on an
// address; a second one in a row does, and a call that works clears it.
package domains_test

import (
	"context"
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/domains"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
)

func TestOneFailedCallIsNotShownAsFailed(t *testing.T) {
	f, certs, z := setupZone(t)
	ctx := context.Background()
	f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "shop.example.com"})
	z.mu.Lock()
	z.failGets = 1
	z.mu.Unlock()
	certs.SyncRecords(ctx)
	if note := domains.RecordNote(ctx, f.pool, f.ws, "shop.example.com"); note != "" {
		t.Fatalf("one failed call shows %q", note)
	}
	// It worked the next time: a later single failure is again not shown.
	certs.SyncRecords(ctx)
	z.mu.Lock()
	z.failGets = 1
	z.mu.Unlock()
	certs.SyncRecords(ctx)
	if note := domains.RecordNote(ctx, f.pool, f.ws, "shop.example.com"); note != "" {
		t.Fatalf("a single failure after a call that worked shows %q", note)
	}
}

func TestTwoFailedCallsInARowAreShown(t *testing.T) {
	f, certs, z := setupZone(t)
	ctx := context.Background()
	f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "shop.example.com"})
	z.mu.Lock()
	z.failGets = 2
	z.mu.Unlock()
	certs.SyncRecords(ctx)
	certs.SyncRecords(ctx)
	if note := domains.RecordNote(ctx, f.pool, f.ws, "shop.example.com"); !strings.Contains(note, "Cloudflare refused") {
		t.Fatalf("two failed calls in a row show %q", note)
	}
	certs.SyncRecords(ctx)
	if note := domains.RecordNote(ctx, f.pool, f.ws, "shop.example.com"); note != "" {
		t.Fatalf("after a call that worked: %q", note)
	}
}

func TestAppRecordOneFailedCallIsNotShown(t *testing.T) {
	f, certs, z := setupZone(t)
	ctx := context.Background()
	f.must(t, admin, "workspace.set_app_domain", map[string]any{"domain": "apps.example.com"})
	certs.SyncAppRecords(ctx)
	z.mu.Lock()
	z.failGets = 1
	z.mu.Unlock()
	certs.SyncAppRecords(ctx)
	s, _ := services.Get(ctx, f.pool, admin, f.ws, f.web)
	if host, note := domains.TemporaryWithNote(ctx, f.pool, s); host != "web.apps.example.com" || note != "" {
		t.Fatalf("after one failed call: %q %q", host, note)
	}
}
