// Tests for measuring what Docker keeps (#845), on the real Docker.
package docker_test

import (
	"context"
	"slices"
	"testing"
)

func TestDiskUseSeesImagesAndVolumes(t *testing.T) {
	d, _, run := setup(t)
	ctx := context.Background()
	vol := "ss-test-vol-" + run
	if err := d.EnsureVolume(ctx, vol, map[string]string{"stackstead.test": run}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.RemoveVolume(context.Background(), vol) })
	du, err := d.DiskUse(ctx, true)
	if err != nil {
		t.Fatal(err)
	}
	var sawImage, sawVolume bool
	for _, i := range du.Images {
		if slices.Contains(i.Refs, busybox) || slices.Contains(i.Refs, "docker.io/library/"+busybox) {
			sawImage = i.Size > 0 && i.Unique <= i.Size
		}
	}
	for _, v := range du.Volumes {
		if v.Name == vol {
			sawVolume = true
		}
	}
	if !sawImage || !sawVolume || du.ImagesTotal <= 0 {
		t.Fatalf("disk use = %+v", du)
	}
	// Without sizing, the volume is still named, with no size (#845 review).
	quick, err := d.DiskUse(ctx, false)
	if err != nil {
		t.Fatal(err)
	}
	named := false
	for _, v := range quick.Volumes {
		if v.Name == vol {
			named = v.Size == -1
		}
	}
	if !named || len(quick.Images) == 0 {
		t.Fatalf("quick disk use = %+v", quick)
	}
}
