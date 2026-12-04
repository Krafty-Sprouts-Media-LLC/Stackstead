package apps

// #887: the images a repository's GitHub workflows push, offered when a
// part switches to an image.

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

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

// GitHub's own docker-publish starter: the image is env values made of
// other expressions (#887 review).
const starterWorkflow = `name: Docker
on:
  push:
    branches: [ "main" ]
env:
  REGISTRY: ghcr.io
  IMAGE_NAME: ${{ github.repository }}
jobs:
  build:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - name: Extract Docker metadata
        id: meta
        uses: docker/metadata-action@v5
        with:
          images: ${{ env.REGISTRY }}/${{ env.IMAGE_NAME }}
      - name: Build and push Docker image
        uses: docker/build-push-action@v5
        with:
          context: .
          push: ${{ github.event_name != 'pull_request' }}
          tags: ${{ steps.meta.outputs.tags }}
`

func TestPushedImagesFromTheStarterWorkflow(t *testing.T) {
	got := PushedImages(map[string][]byte{".github/workflows/docker-publish.yml": []byte(starterWorkflow)}, "Harbourpine/Booking")
	if len(got) != 1 || got[0].Image != "ghcr.io/harbourpine/booking" || !got[0].OtherTags {
		t.Fatalf("got %+v", got)
	}
}

// A workflow file that cannot be read hides no other (#887 review).
type failingFile struct{ Reader }

func (f failingFile) File(ctx context.Context, inst int64, repo, ref, p string) ([]byte, error) {
	if strings.HasSuffix(p, "broken.yml") {
		return nil, errors.New("too big")
	}
	return f.Reader.File(ctx, inst, repo, ref, p)
}

func TestPartImagesSkipsAnUnreadableWorkflow(t *testing.T) {
	files := map[string]string{
		"compose.yaml":                 "services:\n  app:\n    build: ./app\n    ports: ['3000:3000']\n",
		"app/Dockerfile":               "FROM node:22\nEXPOSE 3000\n",
		".github/workflows/docker.yml": siseWorkflow,
		".github/workflows/broken.yml": "name: x\n",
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
	var id uuid.UUID
	if err := w.pool.QueryRow(context.Background(), `select id from services where name = 'app'`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	owner := actions.Actor{Kind: actions.ActorPerson, Role: tenancy.RoleOwner, UserID: uuid.New()}
	got, _, err := PartImages(context.Background(), w.pool, failingFile{r}, owner, w.ws, id)
	if err != nil || len(got) != 2 {
		t.Fatalf("got %+v, %v", got, err)
	}
}

// #887 review: a job whose env is one expression (env: ${{ fromJSON(...) }})
// cannot be read; only that job is skipped, not the whole file.
func TestPushedImagesSkipsOnlyAJobWithAnExpressionEnv(t *testing.T) {
	wf := `name: Publish
jobs:
  matrix:
    runs-on: ubuntu-latest
    env: ${{ fromJSON(needs.setup.outputs.env) }}
    steps:
      - uses: docker/build-push-action@v6
        with:
          push: true
          tags: ghcr.io/acme/other:latest
  web:
    runs-on: ubuntu-latest
    env:
      REGISTRY: ghcr.io
      RETRIES: 3
    steps:
      - uses: docker/build-push-action@v6
        with:
          push: true
          tags: ${{ env.REGISTRY }}/acme/web:latest
`
	got := PushedImages(map[string][]byte{".github/workflows/publish.yml": []byte(wf)}, "acme/shop")
	if len(got) != 1 || got[0].Image != "ghcr.io/acme/web" {
		t.Fatalf("got %+v, want only the web job's image", got)
	}
}

// hangingFile is GitHub that never answers for a file, until the read is
// given up.
type hangingFile struct{ Reader }

func (hangingFile) File(ctx context.Context, _ int64, _, _, _ string) ([]byte, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

// #887 review: reading the workflows is bounded, as reading a repository
// is, so a GitHub that hangs does not hold the page.
func TestPartImagesGivesUpOnAHangingGitHub(t *testing.T) {
	files := map[string]string{
		"compose.yaml":                 "services:\n  app:\n    build: ./app\n    ports: ['3000:3000']\n",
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
	var id uuid.UUID
	if err := w.pool.QueryRow(context.Background(), `select id from services where name = 'app'`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	was := workflowsFor
	workflowsFor = 50 * time.Millisecond
	t.Cleanup(func() { workflowsFor = was })
	owner := actions.Actor{Kind: actions.ActorPerson, Role: tenancy.RoleOwner, UserID: uuid.New()}
	done := make(chan error, 1)
	go func() {
		_, _, err := PartImages(context.Background(), w.pool, hangingFile{r}, owner, w.ws, id)
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("a hanging read gave no error")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("PartImages waited on GitHub with no bound")
	}
}

// #887 re-review: a tag written with a digest is split as a pasted image
// is, so the image is not cut at the digest's colon.
func TestPushedImagesWithADigest(t *testing.T) {
	wf := `name: Publish
jobs:
  web:
    runs-on: ubuntu-latest
    steps:
      - uses: docker/build-push-action@v6
        with:
          push: true
          tags: ghcr.io/acme/web:v2@sha256:0123abcd
`
	got := PushedImages(map[string][]byte{".github/workflows/publish.yml": []byte(wf)}, "acme/shop")
	if len(got) != 1 || got[0].Image != "ghcr.io/acme/web" || !slices.Equal(got[0].Tags, []string{"v2@sha256:0123abcd"}) {
		t.Fatalf("got %+v", got)
	}
}
