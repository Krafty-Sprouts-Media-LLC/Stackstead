package apps

// #887: the images a repository's GitHub workflows push, offered when a
// part switches to an image.

import (
	"context"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// SISE's shape: one workflow builds two images from two folders, named from
// an env value, tagged latest and a version a step works out.
const siseWorkflow = `name: Build and Push Docker Images
on:
  push:
    branches: [main]
env:
  REGISTRY: ghcr.io
  IMAGE_PREFIX: ghcr.io/krafty-sprouts-media-llc/sise
jobs:
  build:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - id: version
        run: echo "version=$(jq -r .version meta.json)" >> "$GITHUB_OUTPUT"
      - uses: docker/login-action@v3
        with:
          registry: ${{ env.REGISTRY }}
      - name: App
        uses: docker/build-push-action@v6
        with:
          context: ./app
          push: true
          tags: |
            ${{ env.IMAGE_PREFIX }}-app:latest
            ${{ env.IMAGE_PREFIX }}-app:${{ steps.version.outputs.version }}
      - name: Nginx
        uses: docker/build-push-action@v6
        with:
          context: ./nginx
          push: true
          tags: ${{ env.IMAGE_PREFIX }}-nginx:latest,${{ env.IMAGE_PREFIX }}-nginx:${{ steps.version.outputs.version }}
      - name: Test image, not pushed
        uses: docker/build-push-action@v6
        with:
          context: .
          push: false
          tags: sise-test:ci
`

// The metadata action's shape: images named once, tags from rules.
const metaWorkflow = `name: Release
jobs:
  image:
    steps:
      - id: meta
        uses: docker/metadata-action@v5
        with:
          images: ghcr.io/${{ github.repository }}
          tags: |
            type=raw,value=latest
            type=semver,pattern={{version}}
            type=sha
      - uses: docker/build-push-action@v6
        with:
          push: ${{ github.event_name != 'pull_request' }}
          tags: ${{ steps.meta.outputs.tags }}
`

func TestPushedImages(t *testing.T) {
	got := PushedImages(map[string][]byte{
		".github/workflows/docker.yml":   []byte(siseWorkflow),
		".github/workflows/release.yaml": []byte(metaWorkflow),
		".github/workflows/broken.yml":   []byte("jobs: [not, a, map"),
	}, "Krafty-Sprouts-Media-LLC/sise")
	want := []PushedImage{
		{Image: "ghcr.io/krafty-sprouts-media-llc/sise-app", Tags: []string{"latest"}, OtherTags: true, Workflow: "Build and Push Docker Images", Context: "app"},
		{Image: "ghcr.io/krafty-sprouts-media-llc/sise-nginx", Tags: []string{"latest"}, OtherTags: true, Workflow: "Build and Push Docker Images", Context: "nginx"},
		{Image: "ghcr.io/krafty-sprouts-media-llc/sise", Tags: []string{"latest"}, OtherTags: true, Workflow: "Release", Context: "."},
	}
	if !slices.EqualFunc(got, want, func(a, b PushedImage) bool {
		return a.Image == b.Image && slices.Equal(a.Tags, b.Tags) && a.OtherTags == b.OtherTags && a.Workflow == b.Workflow && a.Context == b.Context
	}) {
		t.Fatalf("got %+v", got)
	}
}

// The image a part's folder builds comes first.
func TestPushedImagesForAPart(t *testing.T) {
	all := PushedImages(map[string][]byte{".github/workflows/docker.yml": []byte(siseWorkflow)}, "krafty-sprouts-media-llc/sise")
	for part, ctx := range map[string]string{"nginx": "", "web": "nginx", "proxy": "./nginx/"} {
		if got := ForPart(all, part, ctx); got[0].Image != "ghcr.io/krafty-sprouts-media-llc/sise-nginx" || !got[0].Likely || got[1].Likely {
			t.Fatalf("%s (%q): %+v", part, ctx, got)
		}
	}
	if got := ForPart(all, "worker", ""); got[0].Likely || got[1].Likely {
		t.Fatalf("worker: %+v", got)
	}
}

// A part reads its repository's workflows (its own Git source, or the
// app's when it never had one), the image built from its folder first.
func TestPartImagesFromTheAppsRepository(t *testing.T) {
	files := map[string]string{
		"compose.yaml":                 "services:\n  app:\n    build: ./app\n    ports: ['3000:3000']\n  nginx:\n    image: nginx:1.27\n",
		"app/Dockerfile":               "FROM node:22\nEXPOSE 3000\n",
		".github/workflows/docker.yml": siseWorkflow,
	}
	r := repoOf(t, files)
	w := newCWorld(t, r)
	p, err := Read(context.Background(), r, Repo{InstallationID: 1, ID: 2, FullName: "iamkingsleyf/happy", DefaultBranch: "main"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.create(CreateInput{Repo: Repo{InstallationID: 1, ID: 2}, ServerID: w.server, Parts: p.Parts}); err != nil {
		t.Fatal(err)
	}
	owner := actions.Actor{Kind: actions.ActorPerson, Role: tenancy.RoleOwner, UserID: uuid.New()}
	for part, first := range map[string]string{"app": "ghcr.io/krafty-sprouts-media-llc/sise-app", "nginx": "ghcr.io/krafty-sprouts-media-llc/sise-nginx"} {
		var id uuid.UUID
		if err := w.pool.QueryRow(context.Background(), `select id from services where name = $1`, part).Scan(&id); err != nil {
			t.Fatal(err)
		}
		got, repo, err := PartImages(context.Background(), w.pool, r, owner, w.ws, id)
		if err != nil {
			t.Fatal(err)
		}
		if repo != "iamkingsleyf/happy" || len(got) != 2 || got[0].Image != first || !got[0].Likely {
			t.Fatalf("%s: %s %+v", part, repo, got)
		}
	}
}
