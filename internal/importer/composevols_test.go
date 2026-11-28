package importer

import (
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
)

// #748: a Compose stack's named volumes are found by their key and copied.
// A bind folder is not a Docker volume, and an anonymous volume has no key,
// so neither is listed.
func TestComposeVolumes_NamedOnly(t *testing.T) {
	file := `services:
  web:
    image: shop/web:1
    volumes:
      - media:/app/media
      - ./config:/app/config
      - /srv/uploads:/app/uploads
      - /data
  worker:
    image: shop/web:1
    volumes:
      - type: volume
        source: media
        target: /app/media-copy
      - type: volume
        source: Cache_Dir
        target: /cache
`
	got := composeVolumes(file)
	var names []string
	for _, v := range got {
		names = append(names, v.FromName+"->"+v.Name+"@"+v.MountPath)
	}
	want := []string{"media->media@/app/media", "Cache_Dir->cache_dir@/cache"} // in service order
	if !slices.Equal(names, want) {
		t.Fatalf("volumes = %v, want %v (keyed by the file's key, once each, folders and anonymous left out)", names, want)
	}
}

// Each copied volume becomes one part, read from the volume its Compose
// labels name (Kind compose-volume), and written into the volume the services
// mount in this environment.
func TestComposeVolumeParts(t *testing.T) {
	env := uuid.Must(uuid.NewV7())
	parts := composeVolumeParts("item-1", "shop-x8k2", []VolumePlan{{Name: "media", MountPath: "/app/media", FromName: "media"}}, env)
	if len(parts) != 1 {
		t.Fatalf("parts = %+v, want one", parts)
	}
	p := parts[0]
	if p.Kind != "compose-volume" || p.Name != "media" || p.Project != "shop-x8k2" || p.ID != "item-1" {
		t.Fatalf("part = %+v", p)
	}
	if p.Into == "" || p.Into != deploys.VolumeName(env, "media") {
		t.Fatalf("into = %q, want the environment's media volume", p.Into)
	}
}
