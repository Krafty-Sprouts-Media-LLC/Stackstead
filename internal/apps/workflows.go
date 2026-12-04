package apps

// The images a repository's GitHub workflows push (#887): when a part
// switches to an image, Stackstead offers them instead of an empty field.
// Only docker/build-push-action steps that push are read, with their tags
// as written or as docker/metadata-action makes them; ${{ env.X }} and the
// repository's own names are filled in, and a tag that a step works out
// (a version) is said, not guessed.

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"path"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"go.yaml.in/yaml/v3"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
)

// workflowsFor bounds reading a repository's workflows, as readFor bounds
// reading the repository.
var workflowsFor = readFor

// PushedImage is one image a workflow pushes.
type PushedImage struct {
	// Image is its name without a tag: ghcr.io/org/app.
	Image string `json:"image"`
	// Tags are the tags it always gets, as written (latest).
	Tags []string `json:"tags"`
	// OtherTags: the workflow also gives it tags it works out when it runs
	// (a version, a commit), which cannot be read from the file.
	OtherTags bool `json:"otherTags"`
	// Workflow is the workflow's name, or its file's.
	Workflow string `json:"workflow"`
	// Context is the folder it is built from, "." for the top.
	Context string `json:"context"`
	// Likely: built from the part's folder, or named like it.
	Likely bool `json:"likely"`
}

// WorkflowFiles are the paths of a repository's workflows in its tree.
func WorkflowFiles(paths []string) []string {
	var out []string
	for _, p := range paths {
		if path.Dir(p) == ".github/workflows" && (strings.HasSuffix(p, ".yml") || strings.HasSuffix(p, ".yaml")) {
			out = append(out, p)
		}
	}
	sort.Strings(out)
	return out
}

type workflowStep struct {
	ID   string            `yaml:"id"`
	Uses string            `yaml:"uses"`
	With map[string]string `yaml:"with"`
}

// workflowEnv is an env: block. One written as a single expression
// (env: ${{ fromJSON(...) }}) cannot be read: unread, so only what it is
// on is skipped, not the whole file (#887 review).
type workflowEnv struct {
	vars   map[string]string
	unread bool
}

// UnmarshalYAML reads a mapping of names to values, and anything else as
// unread.
func (e *workflowEnv) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind != yaml.MappingNode || n.Decode(&e.vars) != nil {
		e.vars, e.unread = nil, true
	}
	return nil
}

type workflowFile struct {
	Name string      `yaml:"name"`
	Env  workflowEnv `yaml:"env"`
	Jobs map[string]struct {
		Env   workflowEnv    `yaml:"env"`
		Steps []workflowStep `yaml:"steps"`
	} `yaml:"jobs"`
}

var expr = regexp.MustCompile(`\$\{\{\s*([^}]*?)\s*\}\}`)

// PushedImages are the images the workflows in files push, in the order of
// their files and steps. repo is owner/name, for ${{ github.repository }}.
// A file that cannot be read is skipped.
func PushedImages(files map[string][]byte, repo string) []PushedImage {
	owner, name, _ := strings.Cut(repo, "/")
	var out []PushedImage
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, file := range names {
		var wf workflowFile
		if yaml.Unmarshal(files[file], &wf) != nil {
			continue
		}
		label := cmpOr(wf.Name, path.Base(file))
		jobs := make([]string, 0, len(wf.Jobs))
		for j := range wf.Jobs {
			jobs = append(jobs, j)
		}
		sort.Strings(jobs)
		for _, j := range jobs {
			job := wf.Jobs[j]
			if wf.Env.unread || job.Env.unread {
				continue
			}
			env := map[string]string{}
			maps.Copy(env, wf.Env.vars)
			maps.Copy(env, job.Env.vars)
			// An env value made of others (IMAGE_NAME: ${{ github.repository }},
			// as GitHub's own starter has it) is filled once, so it cannot loop.
			filled := map[string]string{}
			// fill puts in what is known; false when something is left.
			fill := func(s string) (string, bool) {
				ok := true
				s = expr.ReplaceAllStringFunc(s, func(m string) string {
					e := expr.FindStringSubmatch(m)[1]
					switch {
					case strings.HasPrefix(e, "env."):
						if v, found := env[strings.TrimPrefix(e, "env.")]; found && !strings.Contains(v, "${{") {
							return v
						}
					case e == "github.repository":
						return repo
					case e == "github.repository_owner":
						return owner
					case e == "github.event.repository.name":
						return name
					}
					ok = false
					return m
				})
				return s, ok
			}
			for k, v := range env {
				if strings.Contains(v, "${{") {
					if f, ok := fill(v); ok {
						filled[k] = f
					}
				}
			}
			maps.Copy(env, filled)
			meta := map[string]workflowStep{}
			for _, st := range job.Steps {
				if st.ID != "" && strings.HasPrefix(st.Uses, "docker/metadata-action") {
					meta[st.ID] = st
				}
			}
			for _, st := range job.Steps {
				if !strings.HasPrefix(st.Uses, "docker/build-push-action") || strings.TrimSpace(st.With["push"]) == "false" || strings.TrimSpace(st.With["push"]) == "" {
					continue
				}
				ctx := path.Clean(strings.TrimPrefix(cmpOr(strings.TrimSpace(st.With["context"]), "."), "./"))
				add := func(image, tag string, known bool) {
					image = strings.ToLower(image)
					i := slices.IndexFunc(out, func(x PushedImage) bool { return x.Image == image })
					if i < 0 {
						out = append(out, PushedImage{Image: image, Tags: []string{}, Workflow: label, Context: ctx})
						i = len(out) - 1
					}
					switch {
					case !known:
						out[i].OtherTags = true
					case !slices.Contains(out[i].Tags, tag):
						out[i].Tags = append(out[i].Tags, tag)
					}
				}
				for _, t := range splitList(st.With["tags"]) {
					// Tags from the metadata action: its images, its rules.
					if m := metaTags.FindStringSubmatch(t); m != nil {
						md, found := meta[m[1]]
						if !found {
							continue
						}
						for _, img := range splitList(md.With["images"]) {
							img, ok := fill(img)
							if !ok || strings.Contains(img, "=") {
								continue
							}
							rules := splitList(md.With["tags"])
							if len(rules) == 0 {
								add(img, "", false)
							}
							for _, r := range rules {
								if v, ok := rawTag(r); ok {
									add(img, v, true)
								} else {
									add(img, "", false)
								}
							}
						}
						continue
					}
					full, _ := fill(t)
					image, tag := splitTag(full)
					if image == "" || strings.Contains(image, "${{") {
						continue
					}
					add(image, tag, tag != "" && !strings.Contains(tag, "${{"))
				}
			}
		}
	}
	return out
}

// ForPart puts first the images built from the part's folder (ctx, its Git
// context) or named like it, and marks them likely.
func ForPart(images []PushedImage, part, ctx string) []PushedImage {
	ctx = path.Clean(strings.TrimPrefix(strings.TrimSpace(ctx), "./"))
	out := slices.Clone(images)
	for i := range out {
		base := path.Base(out[i].Image)
		folder := path.Base(out[i].Context)
		out[i].Likely = (ctx != "." && ctx != "" && out[i].Context == ctx) ||
			base == part || strings.HasSuffix(base, "-"+part) || (folder != "." && folder == part)
	}
	sort.SliceStable(out, func(a, b int) bool { return out[a].Likely && !out[b].Likely })
	return out
}

// splitList splits a list input as the actions read it: one per line, or
// separated by commas.
func splitList(s string) []string {
	var out []string
	for line := range strings.SplitSeq(s, "\n") {
		// A metadata rule (type=raw,value=x) keeps its commas.
		if strings.Contains(line, "type=") {
			if l := strings.TrimSpace(line); l != "" {
				out = append(out, l)
			}
			continue
		}
		for part := range strings.SplitSeq(line, ",") {
			if p := strings.TrimSpace(part); p != "" {
				out = append(out, p)
			}
		}
	}
	return out
}

// splitTag splits image:tag; the tag is "" when none is written.
func splitTag(s string) (string, string) {
	s = strings.TrimSpace(s)
	slash := strings.LastIndex(s, "/")
	if i := strings.LastIndex(s, ":"); i > slash && i > 0 {
		return s[:i], s[i+1:]
	}
	return s, ""
}

// rawTag is the fixed tag of a metadata rule (type=raw,value=latest).
func rawTag(rule string) (string, bool) {
	fields := map[string]string{}
	for f := range strings.SplitSeq(rule, ",") {
		k, v, _ := strings.Cut(strings.TrimSpace(f), "=")
		fields[k] = v
	}
	if fields["type"] == "raw" && fields["value"] != "" && !strings.Contains(fields["value"], "{{") && fields["enable"] != "false" {
		return fields["value"], true
	}
	return "", false
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// metaTags is a tags value taken from a metadata-action step's output.
var metaTags = regexp.MustCompile(`^\$\{\{\s*steps\.([\w-]+)\.outputs\.tags\s*\}\}$`)

// maxWorkflows is how many workflow files a part's offer reads at most.
const maxWorkflows = 20

// PartImages are the images the workflows of a part's repository push, for
// the part, and the repository read (owner/name): its own Git source, or,
// when it never had one, that of another part of its app. None when no
// repository is known.
func PartImages(ctx context.Context, q db.Querier, r Reader, a actions.Actor, ws, svc uuid.UUID) ([]PushedImage, string, error) {
	s, err := services.Get(ctx, q, a, ws, svc)
	if err != nil {
		return nil, "", err
	}
	git := s.Source.Git
	if git.RepoID == 0 {
		// Another part of the same app that builds from a repository.
		var raw []byte
		err := q.QueryRow(ctx, `select s.source -> 'git' from services s join environments e on e.id = s.environment_id
			where s.workspace_id = $1 and e.project_id = $2 and coalesce((s.source -> 'git' ->> 'repoId')::bigint, 0) <> 0
			order by s.environment_id = $3 desc, s.created_at limit 1`, ws, s.ProjectID, s.EnvironmentID).Scan(&raw)
		if errors.Is(err, pgx.ErrNoRows) {
			return []PushedImage{}, "", nil
		}
		if err != nil {
			return nil, "", err
		}
		if err := json.Unmarshal(raw, &git); err != nil {
			return nil, "", err
		}
	}
	repo, err := SharedRepo(ctx, q, ws, git.InstallationID, git.RepoID)
	if err != nil {
		return nil, "", err
	}
	env, err := projects.GetEnvironment(ctx, q, a, ws, s.EnvironmentID)
	if err != nil {
		return nil, "", err
	}
	ref := cmpOr(env.GitBranch, repo.DefaultBranch)
	// Bounded as reading a repository is (#887 review).
	ctx, cancel := context.WithTimeout(ctx, workflowsFor)
	defer cancel()
	paths, _, err := r.Tree(ctx, repo.InstallationID, repo.FullName, ref)
	if err != nil {
		return nil, repo.FullName, err
	}
	files := map[string][]byte{}
	for i, p := range WorkflowFiles(paths) {
		if i == maxWorkflows {
			break
		}
		b, err := r.File(ctx, repo.InstallationID, repo.FullName, ref, p)
		if err != nil {
			// One file that cannot be read (too big, a link) hides no other.
			if ctx.Err() != nil {
				return nil, repo.FullName, err
			}
			continue
		}
		files[p] = b
	}
	ctxDir := git.Context
	if s.Source.Git.RepoID == 0 {
		ctxDir = ""
	}
	return ForPart(PushedImages(files, repo.FullName), s.Name, ctxDir), repo.FullName, nil
}
