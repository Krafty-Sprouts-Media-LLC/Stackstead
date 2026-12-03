// Tests for clearing the images nothing uses on a server (#845): admins
// only, in their own workspace, while the helper is connected, with only
// image ids, and an Activity record of what was removed and what was kept.
package servers_test

import (
	"context"
	"errors"
	"slices"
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
	if summary != "Removed 1 image nothing used on edge-01 (3 GB): ghcr.io/acme/web:v0. Kept 1 that something uses again." ||
		action != "server.clear_unused_images" || actor != "k@example.com" {
		t.Fatalf("result recorded as %q by %q for %q", summary, actor, action)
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
