// The GitHub Actions workflow that builds an app's images (#1800, Build on
// GitHub): one parallel job for each built part, which pushes
// ghcr.io/<owner>/<app>/<part>:<commit>, and a last job that asks Stackstead
// once to deploy the whole app at that commit. It is a pure function of the
// app's parts, so the dashboard can show the file before it is added to the
// repository and the tests can hold it against golden files.
package apps

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"regexp"
	"sort"
	"strings"
)

// WorkflowFile is where an app's workflow lives in the repository. Each app
// has its own, so two apps in one repository never write over each other.
func WorkflowFile(app string) string {
	return ".github/workflows/stackstead-" + slug(app) + ".yml"
}

// Registry is the one registry the workflow pushes to: GitHub's own, which
// the workflow signs in to with the run's token and the GitHub App can read
// back with its packages permission.
const Registry = "ghcr.io"

// BuildPart is one built part of the app, as the workflow builds it.
type BuildPart struct {
	// Name is the part's name; it names the job's matrix entry and the cache.
	Name string
	// Image is its image without a tag, from ImageName.
	Image string
	// Dockerfile is a path inside the repository (the same one the server's
	// own build reads), Context the folder it builds in (Compose's context).
	Dockerfile string
	Context    string
	// Target is the Dockerfile stage to build; empty builds the last.
	Target string
	// Args are the build arguments that are not secret.
	Args map[string]string
}

// WorkflowInput is what the workflow is made from.
type WorkflowInput struct {
	// App is the app's short name (its slug). It names the workflow's file
	// and concurrency groups.
	App string
	// Branch is the branch a push to deploys: the production environment's.
	Branch string
	// Tags, when set, is the pattern of the tags that start it (v*), instead of
	// a push to Branch (#1843).
	Tags string
	// Public is true for a public repository. Its arm64 images build on
	// GitHub's own ARM machines; a private one's are emulated, as GitHub may
	// not offer it ARM machines (#1975).
	Public bool
	// ControlURL is the control server's public address, no path.
	ControlURL string
	// Platform is the processor the app's server has (linux/arm64): when it
	// is not linux/amd64, the images are built for it, on an ARM machine for
	// a public repository and with QEMU otherwise. Empty builds for the
	// runner's own.
	Platform string
	Parts    []BuildPart
}

var (
	// imageSegment is one lowercase segment of an image name as a registry
	// takes it: letters, digits, and single separators between them.
	imageSegment = regexp.MustCompile(`^[a-z0-9]+(?:(?:[._]|__|-+)[a-z0-9]+)*$`)
	notAlnum     = regexp.MustCompile(`[^a-z0-9]+`)
	branchName   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]*$`)
	tagPattern   = regexp.MustCompile(`^[A-Za-z0-9*][A-Za-z0-9._/*+-]*$`)
	platformName = regexp.MustCompile(`^linux/[a-z0-9]+(/v[0-9]+)?$`)
)

// slug lowercases s and turns whatever a registry would refuse into single
// dashes ("Booking App" is booking-app).
func slug(s string) string {
	return strings.Trim(notAlnum.ReplaceAllString(strings.ToLower(s), "-"), "-")
}

// ImageName is ghcr.io/<owner>/<app>/<part>, lowercase and valid, without a
// tag. The app and the part are separate path segments, so foo with
// bar-baz and foo-bar with baz never name one image. GitHub owners are
// already letters, digits and dashes; the app and part names are cleaned the
// same way.
func ImageName(owner, app, part string) (string, error) {
	o, a, p := strings.ToLower(strings.TrimSpace(owner)), slug(app), slug(part)
	if !imageSegment.MatchString(o) {
		return "", fmt.Errorf("the repository owner %q cannot be part of an image name", owner)
	}
	if a == "" || p == "" {
		return "", errors.New("an image name needs the app's and the part's names")
	}
	name := a + "/" + p
	if !imageSegment.MatchString(a) || !imageSegment.MatchString(p) || len(name) > 120 {
		return "", fmt.Errorf("%q cannot be made into an image name", name)
	}
	return Registry + "/" + o + "/" + name, nil
}

// loopback reports whether host is this machine: the one place the run's
// sign-in token may be sent without TLS.
func loopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// quote writes s as a YAML double-quoted scalar: JSON strings are exactly
// that, and nothing in s can then break out of its line.
func quote(s string) string {
	b, _ := json.Marshal(s)
	return strings.ReplaceAll(string(b), "\\u0026", "&")
}

// BuildWorkflow is the text of .github/workflows/stackstead.yml.
func BuildWorkflow(in WorkflowInput) (string, error) {
	if len(in.Parts) == 0 {
		return "", errors.New("there is no part to build")
	}
	if !branchName.MatchString(in.Branch) || strings.Contains(in.Branch, "..") {
		return "", fmt.Errorf("the branch %q cannot be written into a workflow", in.Branch)
	}
	if in.Tags != "" && !tagPattern.MatchString(in.Tags) {
		return "", fmt.Errorf("the tags %q cannot be written into a workflow", in.Tags)
	}
	app := slug(in.App)
	if app == "" {
		return "", errors.New("the workflow needs the app's name")
	}
	u, err := url.Parse(in.ControlURL)
	// The run's sign-in token travels to this address: https, except for a
	// control server on the same machine.
	plainOK := u != nil && u.Scheme == "http" && loopback(u.Hostname())
	if err != nil || (u.Scheme != "https" && !plainOK) || u.Host == "" || u.RawQuery != "" || u.Fragment != "" ||
		strings.ContainsAny(in.ControlURL, " \t\r\n\"'`$\\;&|<>(){}") {
		return "", fmt.Errorf("the control server's address %q cannot be written into a workflow", in.ControlURL)
	}
	control := strings.TrimRight(in.ControlURL, "/")
	if in.Platform != "" && !platformName.MatchString(in.Platform) {
		return "", fmt.Errorf("the platform %q is not one a workflow can build for", in.Platform)
	}
	nativeArm := in.Platform == "linux/arm64" && in.Public
	qemu := in.Platform != "" && in.Platform != "linux/amd64" && !nativeArm
	runner := "ubuntu-latest"
	if nativeArm {
		runner = "ubuntu-24.04-arm"
	}
	seen := map[string]bool{}
	for _, p := range in.Parts {
		if p.Name == "" || seen[p.Name] {
			return "", fmt.Errorf("the part %q is named twice or not at all", p.Name)
		}
		seen[p.Name] = true
		if p.Image == "" || p.Dockerfile == "" {
			return "", fmt.Errorf("%s needs an image name and a Dockerfile", p.Name)
		}
		if strings.Contains(p.Name+p.Image+p.Dockerfile+p.Context+p.Target, "${{") {
			return "", fmt.Errorf("%s has a value that would be read as a GitHub expression", p.Name)
		}
		for k, v := range p.Args {
			if strings.ContainsAny(k+v, "\n\r") || strings.Contains(k+v, "${{") || strings.Contains(k, "=") {
				return "", fmt.Errorf("the build argument %s of %s cannot be written into a workflow", k, p.Name)
			}
		}
	}

	var b strings.Builder
	w := func(format string, a ...any) { fmt.Fprintf(&b, format+"\n", a...) }
	w("# Written and kept by Stackstead (Build on GitHub). It builds each part of the app")
	w("# here, in parallel, pushes the images to GitHub's registry, then asks Stackstead")
	w("# once to deploy them. Change where the app builds in Stackstead, not here: the")
	w("# next time Stackstead writes this file, edits made here are replaced.")
	w("name: Stackstead")
	w("")
	w("on:")
	w("  push:")
	if in.Tags != "" {
		w("    tags:")
		w("      - %s", quote(in.Tags))
	} else {
		w("    branches:")
		w("      - %s", quote(in.Branch))
	}
	// Run by hand from GitHub's Actions tab, on the branch picked there: the
	// first build of an app whose workflow is already on the branch needs no
	// push (#1907).
	w("  workflow_dispatch:")
	w("")
	w("permissions:")
	w("  contents: read")
	w("  packages: write")
	w("")
	// A newer push to the branch replaces a run that is still going.
	w("concurrency:")
	w("  group: stackstead-%s-${{ github.ref }}", app)
	w("  cancel-in-progress: true")
	w("")
	w("jobs:")
	w("  build:")
	w("    name: Build ${{ matrix.part }}")
	w("    runs-on: %s", runner)
	w("    strategy:")
	w("      fail-fast: true")
	w("      matrix:")
	w("        include:")
	// Parts built the same way (Dockerfile, folder, stage and arguments) share
	// one cache, named for the first of them (#1975).
	caches := map[string]string{}
	for _, p := range in.Parts {
		ctx := p.Context
		if ctx == "" {
			ctx = "."
		}
		w("          - part: %s", quote(p.Name))
		w("            image: %s", quote(p.Image))
		w("            context: %s", quote(ctx))
		w("            file: %s", quote(p.Dockerfile))
		w("            target: %s", quote(p.Target))
		keys := make([]string, 0, len(p.Args))
		for k := range p.Args {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		lines := make([]string, 0, len(keys))
		for _, k := range keys {
			lines = append(lines, k+"="+p.Args[k])
		}
		w("            args: %s", quote(strings.Join(lines, "\n")))
		same := strings.Join([]string{ctx, p.Dockerfile, p.Target, strings.Join(lines, "\n")}, "\x00")
		if caches[same] == "" {
			caches[same] = p.Name
		}
		w("            cache: %s", quote(caches[same]))
	}
	w("    steps:")
	w("      - uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7")
	if qemu {
		w("      - uses: docker/setup-qemu-action@99012661954931238ded8c8b007157a8430204e1 # v4")
	}
	w("      - uses: docker/setup-buildx-action@f87e5991a6d7451dcb8d9637bfbc97413f497069 # v4")
	w("      - uses: docker/login-action@8aa5831fb8d48d8f76594c7ddde61ae58019f550 # v4")
	w("        with:")
	w("          registry: %s", Registry)
	w("          username: ${{ github.actor }}")
	w("          password: ${{ secrets.GITHUB_TOKEN }}")
	// A part nothing of which changed since the last push reuses that push's
	// image under this commit's tag, instead of building it again (#1975):
	// only for a push that follows another, when its folder, its Dockerfile
	// and the workflow are untouched and the last image is there. A part
	// built from the whole repository (context .) is always built.
	w("      - name: Reuse ${{ matrix.part }} if nothing it is built from changed")
	w("        id: reuse")
	w("        env:")
	w("          BEFORE: ${{ github.event.before }}")
	w("          EVENT: ${{ github.event_name }}")
	w("          CONTEXT: ${{ matrix.context }}")
	w("          FILE: ${{ matrix.file }}")
	w("          IMAGE: ${{ matrix.image }}")
	w("        run: |")
	w(`          [ "$EVENT" = "push" ] || exit 0`)
	w(`          case "$BEFORE" in ""|0000000000000000000000000000000000000000) exit 0 ;; esac`)
	w(`          ctx=${CONTEXT#./}; ctx=${ctx%%/}; file=${FILE#./}`)
	w(`          [ -z "$ctx" ] || [ "$ctx" = "." ] && exit 0`)
	w(`          git fetch --no-tags --depth=1 origin "$BEFORE" 2>/dev/null || exit 0`)
	// A name with an accent is written as it is, and a moved file under its old
	// name too: both are changes of the part (#2285). A name git still writes
	// in quotes counts as one.
	w(`          changed=$(git -c core.quotePath=false diff --no-renames --name-only "$BEFORE" "$GITHUB_SHA") || exit 0`)
	w(`          IFS=$'\n'; set -f`)
	w(`          for f in $changed; do`)
	w(`            case "$f" in`)
	w(`              .github/workflows/*|\"*) exit 0 ;;`)
	w(`              "$ctx"/*|"$file") exit 0 ;;`)
	w(`            esac`)
	w(`          done`)
	w(`          docker buildx imagetools create -t "$IMAGE:$GITHUB_SHA" "$IMAGE:$BEFORE" 2>/dev/null || exit 0`)
	w(`          digest=$(docker buildx imagetools inspect "$IMAGE:$GITHUB_SHA" --format '{{json .Manifest.Digest}}' | tr -d '"')`)
	w(`          echo "Nothing in $CONTEXT changed since $BEFORE: its image is reused."`)
	w(`          echo "digest=$digest" >> "$GITHUB_OUTPUT"`)
	w("      - name: Build and push ${{ matrix.part }}")
	w("        id: build")
	w("        if: steps.reuse.outputs.digest == ''")
	w("        uses: docker/build-push-action@c3c9e263c25d99ce0380d002d59b67737d91b0dc # v7")
	w("        with:")
	w("          context: ${{ matrix.context }}")
	w("          file: ${{ matrix.file }}")
	w("          target: ${{ matrix.target }}")
	w("          build-args: |")
	w("            ${{ matrix.args }}")
	w("            STACKSTEAD_COMMIT=${{ github.sha }}")
	if in.Platform != "" {
		w("          platforms: %s", quote(in.Platform))
	}
	w("          push: true")
	w("          provenance: false")
	w("          tags: ${{ matrix.image }}:${{ github.sha }}")
	w("          labels: org.opencontainers.image.source=${{ github.server_url }}/${{ github.repository }}")
	// Every run builds from its cache, whichever branch it deploys: GitHub
	// lets a run read only its own branch's cache and the default branch's,
	// so a pull request's never reaches a deploy (#1975).
	if in.Tags != "" {
		// A run for a tag reads no other tag's cache on GitHub, so every version
		// would build from nothing: the cache is kept beside the images.
		w("          cache-from: type=registry,ref=${{ matrix.image }}:build-cache")
		w("          cache-to: type=registry,mode=max,ref=${{ matrix.image }}:build-cache")
	} else {
		w("          cache-from: type=gha,scope=${{ matrix.cache }}")
		w("          cache-to: type=gha,mode=max,scope=${{ matrix.cache }}")
	}
	// The digest of what this run pushed travels to the deploy job in an
	// artifact of this run, which no other workflow can change.
	w("      - name: Keep the digest")
	w("        env:")
	w("          PART: ${{ matrix.part }}")
	w("          DIGEST: ${{ steps.reuse.outputs.digest || steps.build.outputs.digest }}")
	w("        run: |")
	w("          jq -n --arg part \"$PART\" --arg digest \"$DIGEST\" '{($part): $digest}' > digest.json")
	w("      - uses: actions/upload-artifact@ea165f8d65b6e75b540449e92b4886f43607fa02 # v4")
	w("        with:")
	w("          name: digest-${{ strategy.job-index }}")
	w("          path: digest.json")
	w("")
	w("  deploy:")
	w("    name: Deploy to Stackstead")
	w("    needs: build")
	w("    runs-on: ubuntu-latest")
	w("    timeout-minutes: 45")
	w("    # The run proves itself to Stackstead with GitHub's own sign-in for it:")
	w("    # no secret is kept in the repository.")
	w("    permissions:")
	w("      id-token: write")
	w("    concurrency:")
	w("      group: stackstead-%s", app)
	w("      cancel-in-progress: false")
	w("    steps:")
	w("      - uses: actions/download-artifact@d3f86a106a0bac45b974a628896c90dbdf5c8093 # v4")
	w("        with:")
	w("          pattern: digest-*")
	w("          path: digests")
	w("      - name: Deploy every part")
	w("        env:")
	w("          STACKSTEAD_TAG: ${{ github.sha }}")
	w("          STACKSTEAD_RUN: ${{ github.server_url }}/${{ github.repository }}/actions/runs/${{ github.run_id }}")
	w("        run: |")
	w("          audience=%s", quote(u.Scheme+"://"+u.Host))
	w("          digests=$(jq -s 'add' digests/*/digest.json)")
	w("          body=$(jq -n --arg tag \"$STACKSTEAD_TAG\" --arg run \"$STACKSTEAD_RUN\" --argjson digests \"$digests\" '{tag: $tag, run: $run, digests: $digests}')")
	w("          echo \"digests: $digests\"")
	w("          # Another deploy of the app may be running: wait for it, up to 20 minutes.")
	w("          for attempt in $(seq 1 20); do")
	w("            # A fresh sign-in each time: one lasts only a few minutes.")
	w("            oidc=$(curl --silent --show-error --fail-with-body -H \"Authorization: Bearer $ACTIONS_ID_TOKEN_REQUEST_TOKEN\" \\")
	w("              \"$ACTIONS_ID_TOKEN_REQUEST_URL&audience=$(jq -rn --arg a \"$audience\" '$a|@uri')\" | jq -r '.value // empty')")
	w("            if [ -z \"$oidc\" ]; then")
	w("              echo \"::error::GitHub gave no sign-in token for this run. The workflow needs the permission id-token: write.\"")
	w("              exit 1")
	w("            fi")
	w("            code=$(curl --silent --show-error --max-time 1900 --output response.json --write-out '%%{http_code}' \\")
	w("              -X POST %q \\", control+"/api/v1/deploy")
	w("              -H \"Authorization: Bearer $oidc\" \\")
	w("              -H \"Content-Type: application/json\" \\")
	w("              -d \"$body\")")
	w("            if [ \"$code\" = 409 ] && [ \"$(jq -r '.error.code // empty' response.json 2>/dev/null || true)\" = deploy_running ]; then")
	w("              echo \"Another deploy is running (attempt $attempt of 20). Waiting a minute.\"")
	w("              sleep 60")
	w("              continue")
	w("            fi")
	w("            break")
	w("          done")
	w("          cat response.json; echo")
	w("          status=$(jq -r '.status // empty' response.json 2>/dev/null || true)")
	w("          if [ \"$status\" != \"succeeded\" ]; then")
	w("            echo \"::error::The deploy did not finish as succeeded (HTTP $code, status: ${status:-none}). A deploy that is still running or was refused is not a success. Open the deployment in Stackstead.\"")
	w("            exit 1")
	w("          fi")
	return b.String(), nil
}
