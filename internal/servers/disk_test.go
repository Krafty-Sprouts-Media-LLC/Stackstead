// Tests for clearing the images nothing uses on a server (#845): admins
// only, in their own workspace, while the helper is connected, with only
// image ids, and an Activity record of what was removed and what was kept.
package servers_test

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/servers"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"

	"github.com/google/uuid"
)

const (
	imgOld      = "sha256:" + "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	imgDangling = "sha256:" + "fedcba9876543210fedcba9876543210fedcba9876543210fedcba9876543210"
)

func TestClearDisk_AdminOnlyScopedAndConnected(t *testing.T) {
	f := newFixture(t)
	id := f.sized(t, f.wsA, "edge-01", 8, 16*gib, 200*gib)
	f.diskClear = func(context.Context, uuid.UUID, []string) (proto.DiskCleared, error) {
		t.Error("images were removed")
		return proto.DiskCleared{}, nil
	}
	in := map[string]any{"serverId": id, "images": []string{imgOld}}
	if _, err := f.exec(t, "server.clear_unused_images", tenancy.RoleDeveloper, f.wsA, in); !errors.Is(err, actions.ErrForbidden) {
		t.Fatalf("a developer cleared images: %v", err)
	}
	if _, err := f.exec(t, "server.clear_unused_images", tenancy.RoleOwner, f.wsB, in); !errors.Is(err, servers.ErrNotFound) {
		t.Fatalf("another workspace's owner: %v, want not found", err)
	}
	_, err := f.exec(t, "server.clear_unused_images", tenancy.RoleAdmin, f.wsA, in)
	if msg, ok := invalidMessage(err); !ok || msg != "edge-01 is not connected, so nothing can be cleared now. Try again once its helper is back." {
		t.Fatalf("a server whose helper is away: %v", err)
	}
}

func TestClearDisk_OnlyImageIDs(t *testing.T) {
	f := newFixture(t)
	id := f.sized(t, f.wsA, "edge-01", 8, 16*gib, 200*gib)
	f.connected[id] = true
	f.diskClear = func(context.Context, uuid.UUID, []string) (proto.DiskCleared, error) {
		t.Error("images were removed")
		return proto.DiskCleared{}, nil
	}
	// A volume's name, an image's name, nothing at all, or too many: the
	// helper is never asked.
	for _, images := range [][]string{{"ss-acme-db"}, {"postgres:15"}, {"sha256:abc"}, {}, slices.Repeat([]string{imgOld}, 1001)} {
		_, err := f.exec(t, "server.clear_unused_images", tenancy.RoleAdmin, f.wsA, map[string]any{"serverId": id, "images": images})
		if _, ok := invalidMessage(err); !ok {
			t.Fatalf("%.40v accepted: %v", images, err)
		}
	}
}

func TestClearDisk_RecordsWhatWasRemovedAndKept(t *testing.T) {
	f := newFixture(t)
	id := f.sized(t, f.wsA, "edge-01", 8, 16*gib, 200*gib)
	f.connected[id] = true
	asked := make(chan []string, 1)
	f.diskClear = func(_ context.Context, server uuid.UUID, images []string) (proto.DiskCleared, error) {
		if server != id {
			t.Errorf("asked %s", server)
		}
		asked <- images
		return proto.DiskCleared{
			Removed: []proto.DiskItem{{ID: imgOld, Name: "ghcr.io/acme/web:v0", Bytes: 3 * gib}},
			Kept:    []proto.DiskKept{{ID: imgDangling, Why: "A copy uses it now."}},
		}, nil
	}
	out, err := f.exec(t, "server.clear_unused_images", tenancy.RoleAdmin, f.wsA, map[string]any{"serverId": id, "images": []string{imgOld, imgDangling, imgOld}})
	if err != nil || out["clearing"] != true {
		t.Fatalf("clear: %v, %v", out, err)
	}
	if summary, _, _ := f.activityAbout(t, "Started removing"); summary != "Started removing 2 images nothing uses on edge-01." {
		t.Fatalf("activity %q", summary)
	}
	select {
	case got := <-asked:
		if !slices.Equal(got, []string{imgOld, imgDangling}) {
			t.Fatalf("asked to remove %v", got)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the helper was never asked")
	}
	summary, action, actor := f.activityAbout(t, "Removed")
	if summary != "Removed 1 image nothing used on edge-01 (3 GB): ghcr.io/acme/web:v0. Kept 1: A copy uses it now." ||
		action != "server.clear_unused_images" || actor != "k@example.com" {
		t.Fatalf("result recorded as %q by %q for %q", summary, actor, action)
	}
	// The record keeps the whole list and each kept image's reason (#845 review).
	var detail struct {
		Removed []proto.DiskItem `json:"removed"`
		Kept    []proto.DiskKept `json:"kept"`
	}
	if err := f.pool.QueryRow(context.Background(), `select detail from activity where starts_with(summary, 'Removed') order by id desc limit 1`).Scan(&detail); err != nil {
		t.Fatal(err)
	}
	if len(detail.Removed) != 1 || detail.Removed[0].Name != "ghcr.io/acme/web:v0" || detail.Removed[0].Bytes != 3*gib ||
		len(detail.Kept) != 1 || detail.Kept[0].Why != "A copy uses it now." {
		t.Fatalf("detail = %+v", detail)
	}
}

// Every removed image is in the record, past the five the summary names.
func TestClearedSummaryNamesFiveAndKeepsAll(t *testing.T) {
	var out proto.DiskCleared
	for i := range 7 {
		out.Removed = append(out.Removed, proto.DiskItem{ID: "sha256:" + strings.Repeat(strconv.Itoa(i), 64), Name: "img" + strconv.Itoa(i), Bytes: gib})
	}
	summary, detail := servers.ClearedRecord("edge-01", out, nil)
	if !strings.HasSuffix(summary, "img0, img1, img2, img3, img4 and 2 more.") {
		t.Fatalf("summary %q", summary)
	}
	if got := detail["removed"].([]proto.DiskItem); len(got) != 7 {
		t.Fatalf("detail lists %d", len(got))
	}
	out.Kept = append(out.Kept[:0], proto.DiskKept{ID: "x", Why: "web could not be removed: " + strings.Repeat("e", 1000)})
	if summary, detail := servers.ClearedRecord("edge-01", out, nil); len(summary) > 1000 || len(detail["kept"].([]proto.DiskKept)[0].Why) > 250 {
		t.Fatalf("a long reason was kept whole: %d, %d", len(summary), len(detail["kept"].([]proto.DiskKept)[0].Why))
	}
	out.Kept = out.Kept[:0]
	for i := range 5 {
		out.Kept = append(out.Kept, proto.DiskKept{ID: "x", Why: "k" + strconv.Itoa(i) + " is not Stackstead's, so it is left alone."})
	}
	summary, _ = servers.ClearedRecord("edge-01", out, nil)
	if !strings.HasSuffix(summary, "Kept 5: k0 is not Stackstead's, so it is left alone; k1 is not Stackstead's, so it is left alone; k2 is not Stackstead's, so it is left alone; and 2 more, each with its reason in this record's detail.") {
		t.Fatalf("summary %q", summary)
	}
}

func TestClearDisk_RecordsWhyItFailed(t *testing.T) {
	f := newFixture(t)
	id := f.sized(t, f.wsA, "edge-01", 8, 16*gib, 200*gib)
	f.connected[id] = true
	f.diskClear = func(context.Context, uuid.UUID, []string) (proto.DiskCleared, error) {
		return proto.DiskCleared{}, errors.New("Docker did not answer.")
	}
	if _, err := f.exec(t, "server.clear_unused_images", tenancy.RoleAdmin, f.wsA, map[string]any{"serverId": id, "images": []string{imgOld}}); err != nil {
		t.Fatal(err)
	}
	if summary, _, _ := f.activityAbout(t, "Could not remove"); !strings.HasPrefix(summary, "Could not remove unused images on edge-01: Docker did not answer.") {
		t.Fatalf("failure recorded as %q", summary)
	}
}
