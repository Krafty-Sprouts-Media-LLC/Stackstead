// Reading a source that is not a repository (#192, piece 1): an image, or a
// Compose file pasted into Add an app. Both end in the same proposal as a
// repository's, from the same reader (fromPlan), so a pasted file never
// passes a check a repository's would fail. Nothing in the source is run
// while it is read, and nothing is read from the control server's disk.
package apps

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/go-containerregistry/pkg/name"
	"go.yaml.in/yaml/v3"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/compose"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/registry"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
)

// The two kinds of source.
const (
	SourceImage   = "image"
	SourceCompose = "compose"
)

// Limits on what a source holds, as the Compose import's plan has: the
// whole request is at most 1 MiB (api decode), and each file at most 512 KiB.
const (
	maxSourceFile  = 512 << 10
	maxSourceFiles = 50
)

// Source is where an app's code comes from when it is not a repository: an
// image to run, or a Compose file with the small files it mounts (by the
// name the file gives them, beside it).
type Source struct {
	Kind  string            `json:"kind"`
	Image string            `json:"image,omitempty"`
	File  string            `json:"file,omitempty"`
	Files map[string]string `json:"files,omitempty"`
}

// ImageLook reads what an image's registry says about it, with the
// workspace's saved registry logins. It never pulls.
type ImageLook func(ctx context.Context, image string) (registry.ImageConfig, error)

// buildSentence is what a service built from source is told, for it needs
// its repository.
func buildSentence(service string) string {
	return service + " builds from source, which needs its repository: use GitHub for it."
}

// ReadSource reads an image or a pasted Compose file into the proposal Add an
// app shows for a repository. The control server reads it again when the app
// is made: the browser's parts are only ever the person's choices.
func ReadSource(ctx context.Context, src Source, look ImageLook) (Proposal, error) {
	ctx, cancel := context.WithTimeout(ctx, readFor)
	defer cancel()
	p := Proposal{}
	var err error
	switch src.Kind {
	case SourceCompose:
		err = readCompose(ctx, &p, src)
	case SourceImage:
		err = readImage(ctx, &p, src, look)
	default:
		err = actions.Invalid("Choose An image or A Compose file.")
	}
	if err != nil {
		return Proposal{}, err
	}
	// Every list in the proposal is sent as a list, never null (#897).
	if p.Found == nil {
		p.Found = []string{}
	}
	if p.Vars == nil {
		p.Vars = []Var{}
	}
	if p.ComposeFiles == nil {
		p.ComposeFiles = []string{}
	}
	if p.Notes == nil {
		p.Notes = []compose.ReportLine{}
	}
	if p.Warnings == nil {
		p.Warnings = []string{}
	}
	if p.Todo == nil {
		p.Todo = []string{}
	}
	if p.Shared, _ = sharedVars(p); p.Shared == nil {
		p.Shared = []SharedVar{}
	}
	p.setCanMake(src.Image)
	p.FillCopies()
	return p, nil
}

// cleanFiles checks the files pasted beside a Compose file and names each as
// the file writes it (clean, relative, inside its folder). A file left empty
// is not pasted.
func cleanFiles(in map[string]string) (map[string][]byte, error) {
	out := map[string][]byte{}
	for name, body := range in {
		clean := path.Clean(strings.TrimSpace(name))
		if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") || path.IsAbs(clean) || strings.ContainsAny(clean, "\x00\\") {
			return nil, actions.Invalid("Name each pasted file as the Compose file writes it, beside the file, for example clickhouse/logs.xml. " + cut(name) + " is not that.")
		}
		// A name the filesystem cannot hold would fail later as a server error.
		if len(clean) > maxPastedPath || slices.ContainsFunc(strings.Split(clean, "/"), func(seg string) bool { return len(seg) > maxPastedSegment }) {
			return nil, actions.Invalid("A pasted file's name is too long: " + cut(clean) + ". Use the name the Compose file gives it, at most 255 characters for each part and 1024 in all.")
		}
		if len(body) > maxSourceFile {
			return nil, actions.Invalid(cut(clean) + " is too long. Paste a file of at most 512 KB.")
		}
		if strings.TrimSpace(body) == "" {
			continue
		}
		if strings.Contains(body, "\x00") {
			return nil, actions.Invalid(clean + " is not a text file.")
		}
		out[clean] = []byte(body)
	}
	if len(out) > maxSourceFiles {
		return nil, actions.Invalid("Paste at most 50 files beside the Compose file.")
	}
	return out, nil
}

// Longest a pasted file's name may be: each folder or file name, and the
// whole path, in bytes.
const (
	maxPastedSegment = 255
	maxPastedPath    = 1024
)

// cut shortens text a person sent before it is shown back in a message.
func cut(s string) string {
	r := []rune(s)
	if len(r) <= 60 {
		return s
	}
	return string(r[:60]) + "..."
}

// readCompose reads a pasted Compose file and the files pasted beside it.
func readCompose(ctx context.Context, p *Proposal, src Source) error {
	file := strings.TrimSpace(src.File)
	switch {
	case file == "":
		return actions.Invalid("Paste the Compose file first, the whole file as the project publishes it.")
	case len(src.File) > maxSourceFile:
		return actions.Invalid("The Compose file is too long. Paste a file of at most 512 KB.")
	case strings.Contains(src.File, "\x00"):
		return actions.Invalid("This is not a Compose file: it is not text.")
	}
	files, err := cleanFiles(src.Files)
	if err != nil {
		return err
	}
	norm := Source{Kind: SourceCompose, File: src.File, Files: map[string]string{}}
	for n, b := range files {
		norm.Files[n] = string(b)
	}
	p.Source = &norm
	return readFromPlan(ctx, p, []byte(src.File), files, "A Compose file")
}

// serviceName is what a service may be called here: lowercase letters, digits
// and dashes, starting with a letter (services.CheckName).
var serviceName = regexp.MustCompile(`^[a-z]([a-z0-9-]{0,38}[a-z0-9])?$`)

// nameFor is the name a Compose service is made with when its own is not one
// Stackstead can use: Compose allows plausible_db, a service here does not.
func nameFor(n string) string {
	m := strings.Trim(nameClean.ReplaceAllString(strings.ToLower(n), "-"), "-")
	if m == "" || m[0] < 'a' || m[0] > 'z' {
		m = "app-" + m
	}
	if len(m) > 40 {
		m = strings.TrimRight(m[:40], "-")
	}
	return m
}

// renameServices gives each service a name Stackstead can use, and follows
// the file's own references to it (depends_on, links, volumes_from,
// network_mode, extends). A file whose names are all usable is returned as it
// is. The pairs say old and new, for the report.
func renameServices(file []byte) ([]byte, [][2]string, error) {
	var doc map[string]any
	if yaml.Unmarshal(file, &doc) != nil {
		return file, nil, nil // the planner says what is wrong with it
	}
	svcs, _ := doc["services"].(map[string]any)
	rename := map[string]string{}
	for _, n := range slices.Sorted(maps.Keys(svcs)) {
		if serviceName.MatchString(n) {
			continue
		}
		rename[n] = nameFor(n)
	}
	if len(rename) == 0 {
		return file, nil, nil
	}
	taken := map[string]string{}
	for _, n := range slices.Sorted(maps.Keys(svcs)) {
		m := n
		if r, ok := rename[n]; ok {
			m = r
		}
		if other, ok := taken[m]; ok {
			return nil, nil, actions.Invalid("The services " + cut(other) + " and " + cut(n) + " would both be called " + cut(m) + " here, which uses lowercase letters, digits and dashes. Rename one in the file.")
		}
		taken[m] = n
	}
	to := func(n string) string {
		if r, ok := rename[n]; ok {
			return r
		}
		return n
	}
	// "name:alias" and "name:ro" style references keep what follows the name.
	word := func(v any) any {
		str, ok := v.(string)
		if !ok {
			return v
		}
		head, tail, cut := strings.Cut(str, ":")
		if cut {
			return to(head) + ":" + tail
		}
		return to(head)
	}
	out := map[string]any{}
	for n, v := range svcs {
		svc, ok := v.(map[string]any)
		if !ok {
			out[to(n)] = v
			continue
		}
		switch d := svc["depends_on"].(type) {
		case []any:
			for i := range d {
				d[i] = to(fmt.Sprint(d[i]))
			}
		case map[string]any:
			renamed := map[string]any{}
			for k, c := range d {
				renamed[to(k)] = c
			}
			svc["depends_on"] = renamed
		}
		for _, key := range []string{"links", "volumes_from"} {
			if l, ok := svc[key].([]any); ok {
				for i := range l {
					if str, ok := l[i].(string); ok && strings.HasPrefix(str, "container:") {
						continue
					}
					l[i] = word(l[i])
				}
			}
		}
		if nm, ok := svc["network_mode"].(string); ok {
			if name, found := strings.CutPrefix(nm, "service:"); found {
				svc["network_mode"] = "service:" + to(name)
			}
		}
		if ext, ok := svc["extends"].(map[string]any); ok {
			if _, fromFile := ext["file"]; !fromFile {
				if sv, ok := ext["service"].(string); ok {
					ext["service"] = to(sv)
				}
			}
		}
		out[to(n)] = svc
	}
	doc["services"] = out
	b, err := yaml.Marshal(doc)
	if err != nil {
		return file, nil, nil
	}
	pairs := make([][2]string, 0, len(rename))
	for _, o := range slices.Sorted(maps.Keys(rename)) {
		pairs = append(pairs, [2]string{o, rename[o]})
	}
	return b, pairs, nil
}

// keepOldName adds a renamed service's old name to its extra network names, so
// the stack's own addresses that still say it resolve (#1919). It says whether
// it did: a name that cannot be a network name, or a service with all its
// extra names already, is left to the note.
func keepOldName(plan *compose.ImportPlan, old, now string) bool {
	alias := strings.ToLower(old)
	// A change of capitals only is the same name to the network: no alias.
	if alias == now || !services.ValidAlias(alias) {
		return false
	}
	for i := range plan.Services {
		ps := &plan.Services[i]
		if ps.Name != now {
			continue
		}
		if len(ps.Settings.Aliases) >= services.MaxAliases {
			return false
		}
		if !slices.Contains(ps.Settings.Aliases, alias) {
			ps.Settings.Aliases = append(ps.Settings.Aliases, alias)
		}
		return true
	}
	return false
}

// readFromPlan plans file with the files pasted beside it, and proposes what
// it holds, as a repository's Compose file is (fromPlan), less what only a
// repository has: nothing is built, and nothing sits beside it on a disk.
func readFromPlan(ctx context.Context, p *Proposal, file []byte, pasted map[string][]byte, what string) error {
	file, renamed, err := renameServices(file)
	if err != nil {
		return err
	}
	plan, err := compose.PlanWith(ctx, file, pasted, compose.Options{Pasted: true, StripDokploy: true, KeepProfiled: true})
	if err != nil {
		why := strings.TrimSpace(strings.TrimPrefix(err.Error(), "this Compose file could not be read: "))
		return actions.Invalid("The Compose file cannot be read: " + why)
	}
	if len(plan.Services) == 0 {
		if len(plan.Builds) > 0 {
			sentences := make([]string, 0, len(plan.Builds))
			for _, n := range plan.Builds {
				sentences = append(sentences, buildSentence(n))
			}
			return actions.Invalid(strings.Join(sentences, " "))
		}
		return actions.Invalid("This file holds no service. Paste the whole Compose file, from `services:` down.")
	}
	p.Notes = plan.Report
	var renamedTodo []string
	for _, r := range renamed {
		// The old name stays on the network as an extra name, so an address
		// inside the file that still says it works (#1919).
		if keepOldName(&plan, r[0], r[1]) {
			p.Notes = append(p.Notes, compose.ReportLine{Level: compose.Info, Text: cut(r[0]) + " is called " + cut(r[1]) + " here: a service uses lowercase letters, digits and dashes. It still answers to " + cut(r[0]) + " inside the app, so an address that says " + cut(r[0]) + " keeps working."})
			continue
		}
		p.Notes = append(p.Notes, compose.ReportLine{Level: compose.Info, Text: cut(r[0]) + " is called " + cut(r[1]) + " here: a service uses lowercase letters, digits and dashes. Anything that reaches it by its old name, including a default built into the image, must use " + cut(r[1]) + ": set the variable that holds the address."})
		renamedTodo = append(renamedTodo, "Anything that reaches "+cut(r[1])+" by its old name, "+cut(r[0])+", including a default built into its image, must use "+cut(r[1])+": set the variable that holds the address.")
	}
	p.groups = plan.Groups
	p.project = plan.Project
	p.needAll = plan.NeedFiles
	names := make([]string, 0, len(plan.Services)+len(plan.Builds))
	for _, s := range plan.Services {
		names = append(names, s.Name)
	}
	names = append(names, plan.Builds...)
	slices.Sort(names)
	if what != "" {
		p.Found = append(p.Found, what+" with "+strconv.Itoa(len(names))+" service"+plural(len(names))+": "+quoteAll(names))
	}
	fromPlan(p, files{all: map[string]bool{}}, plan, noFile)
	p.NeedFiles = needed(p.needAll, p.Parts)
	p.Todo = append(p.Todo, renamedTodo...)
	for _, n := range plan.Builds {
		// There is no repository to build it from, so it cannot be kept: no
		// planned service stands behind it.
		p.Parts = append(p.Parts, Part{Name: n, Kind: KindLeftOut, What: buildSentence(n), Copies: 1})
	}
	sort.SliceStable(p.Parts, func(i, j int) bool { return p.Parts[i].Name < p.Parts[j].Name })
	if what != "" && len(plan.Builds) == 0 {
		p.Found = append(p.Found, "Every service uses a ready image, so nothing is built")
	}
	if len(p.NeedFiles) > 0 {
		p.Found = append(p.Found, strconv.Itoa(len(p.NeedFiles))+" file"+plural(len(p.NeedFiles))+" mounted from the folder beside it: paste "+map[bool]string{true: "it", false: "them"}[len(p.NeedFiles) == 1]+" below")
	}
	p.Name = nameOf(plan, p.Parts)
	env := withComposeVars(nil, p.Parts)
	p.Vars = classify(env, p.Parts, composeOnly(file, p.Parts))
	markRequired(p.Vars, p.Parts)
	proposeRelease(p, nil, noFile)
	return nil
}

// noFile reads nothing: a source has no repository to read other files from.
func noFile(string) []byte { return nil }

// nameOf is the name an app from a pasted file is proposed under: the file's
// name:, else its first public service, as people say it (Plausible).
func nameOf(plan compose.ImportPlan, parts []Part) string {
	n := plan.Project
	for _, x := range parts {
		if n == "" && x.Public && x.Kind != KindLeftOut {
			n = x.Name
		}
	}
	if n == "" && len(parts) > 0 {
		n = parts[0].Name
	}
	return niceName(n)
}

// niceName says a service or repository name as people do: uptime-kuma is
// Uptime Kuma.
func niceName(s string) string {
	words := strings.FieldsFunc(s, func(r rune) bool { return r == '-' || r == '_' || r == '.' || r == ' ' })
	for i, w := range words {
		r, n := utf8.DecodeRuneInString(w)
		words[i] = string(unicode.ToUpper(r)) + w[n:]
	}
	return strings.Join(words, " ")
}

// Watch is registry watching, as it is turned on for an app from an image:
// the tag's line (:1 follows 1.*), shown as "1.x".
type Watch struct {
	Pattern string `json:"pattern"`
	Line    string `json:"line"`
}

var versionTag = regexp.MustCompile(`^(v?)(\d+)(?:\.(\d+))?(?:\.(\d+))?$`)

// watchFor is the line of versions a tag follows: :1 is 1.*, :1.2 and :1.2.3
// are 1.2.*. A tag that names no version (latest, stable, 1-alpine) follows
// none: a new image under it is not told apart from a new version.
func watchFor(tag string) (*Watch, bool) {
	m := versionTag.FindStringSubmatch(tag)
	if m == nil {
		return nil, false
	}
	if m[3] == "" {
		return &Watch{Pattern: m[1] + m[2] + ".*", Line: m[2] + ".x"}, true
	}
	return &Watch{Pattern: m[1] + m[2] + "." + m[3] + ".*", Line: m[2] + "." + m[3] + ".x"}, true
}

// imageRef checks an image a person typed and splits it: the reference with
// its tag (":latest" when it names none), whether it named one, its
// repository and its tag. The text is never written into a Compose file
// as it is typed: it must be an image name and nothing else.
func imageRef(typed string) (ref, repo, tag string, named bool, err error) {
	ref = strings.TrimSpace(typed)
	bad := func() error {
		return actions.Invalid("Give the image as its registry shows it, for example louislam/uptime-kuma:1 or ghcr.io/org/app:2.")
	}
	if ref == "" {
		return "", "", "", false, actions.Invalid("Give the image first, for example louislam/uptime-kuma:1.")
	}
	if len(ref) > 255 || strings.Contains(ref, "://") || strings.ContainsFunc(ref, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) {
		return "", "", "", false, bad()
	}
	if strings.Contains(ref, "@") && !strings.Contains(ref, "@sha256:") {
		return "", "", "", false, bad()
	}
	r, err := name.ParseReference(ref)
	if err != nil {
		return "", "", "", false, bad()
	}
	rest, _, pinned := strings.Cut(ref, "@")
	i := strings.LastIndex(rest, ":")
	named = pinned || i > strings.LastIndex(rest, "/")
	repo = rest
	if i > strings.LastIndex(rest, "/") {
		repo = rest[:i]
	}
	if !named {
		ref += ":latest"
	}
	tag = r.Identifier()
	if t, ok := r.(name.Tag); ok {
		tag = t.TagStr()
	}
	return ref, repo, tag, named, nil
}

// lookFor is how long an image's registry has to answer.
const lookFor = 15 * time.Second

// readImage reads an image as a Compose file of one service, so it goes
// through the reader a repository's Compose file does. Its port and the
// folders it keeps data in come from its registry; when that cannot be read,
// it says why and asks for the port, never guessing one.
func readImage(ctx context.Context, p *Proposal, src Source, look ImageLook) error {
	ref, repo, tag, named, err := imageRef(src.Image)
	if err != nil {
		return err
	}
	// The service is named for the repository's last part: uptime-kuma.
	svc := partName("x/" + path.Base(repo))
	var cfg registry.ImageConfig
	var lookErr error
	if look == nil {
		lookErr = errors.New("no registry reader")
	} else {
		lctx, cancel := context.WithTimeout(ctx, lookFor)
		cfg, lookErr = look(lctx, ref)
		cancel()
	}
	where := serverName(registry.ServerOf(ref))
	p.Found = append(p.Found, "The image `"+ref+"` on "+where)
	port := 0
	switch {
	case lookErr != nil:
		// Nothing can be made from an image that cannot be read: create
		// refuses, so no port box is offered. The port is never guessed.
		p.unread = lookErr
		p.Warnings = append(p.Warnings, whyUnread(ref, lookErr)+" Nothing can be made from it until it reads"+unreadAdvice(lookErr))
	case len(cfg.Ports) == 0:
		p.NeedPort = true
		p.Warnings = append(p.Warnings, "The image does not say which port it listens on. Say which, as its documentation does; nothing is guessed.")
	default:
		port = cfg.Ports[0]
		if slices.Contains(cfg.Ports, 80) {
			port = 80
		}
		if len(cfg.Ports) > 1 {
			p.Warnings = append(p.Warnings, "The image says it listens on "+joinInts(cfg.Ports)+"; port "+strconv.Itoa(port)+" is used. Change it if its documentation says otherwise.")
		}
		if cfg.Version != "" {
			p.Found = append(p.Found, "Version `"+cfg.Version+"` today"+followNote(tag, named))
		}
		p.Found = append(p.Found, "It answers on port `"+strconv.Itoa(port)+"` (`EXPOSE` in the image)")
	}
	// The folders listed are exactly the folders that will be kept.
	var keep []string
	if lookErr == nil {
		for _, v := range cfg.Volumes {
			if path.IsAbs(v) && path.Clean(v) != "/" {
				v = path.Clean(v)
			}
			switch {
			case !folderPath(v):
				p.cannotKeep = append(p.cannotKeep, v)
			case !slices.Contains(keep, v):
				keep = append(keep, v)
			}
		}
	}
	if len(keep) > 0 {
		p.Found = append(p.Found, "It keeps its data in "+quoteAll(keep)+" (`VOLUME` in the image)")
	}
	if len(p.cannotKeep) > 0 {
		p.Warnings = append(p.Warnings, "Stackstead cannot keep the folder "+quoteAll(cutAll(p.cannotKeep))+" the image keeps data in, so nothing can be made from it. Use another image or tag.")
	}
	if lookErr == nil && len(cfg.Platforms) > 0 {
		p.platforms = slices.Clone(cfg.Platforms)
		p.Found = append(p.Found, "Built for "+arches(cfg.Platforms))
	}
	if !named {
		p.Warnings = append(p.Warnings, "No tag given, so `:latest`, which changes under you. Name a version, such as `"+repo+":1`.")
	}
	// A one-service Compose file, written by the YAML writer so what was
	// typed can only ever be a value.
	body := map[string]any{"image": ref}
	if port > 0 {
		body["expose"] = []string{strconv.Itoa(port)}
	}
	var vols []map[string]any
	declared := map[string]any{}
	if lookErr == nil {
		used := map[string]bool{}
		for _, v := range keep {
			base := svc + "-" + strings.Trim(nameClean.ReplaceAllString(strings.ToLower(path.Base(v)), "-"), "-")
			// A volume name is at most 63 long: room is kept for a "-99"
			// that tells two folders of the same name apart (#1926).
			if len(base) > maxVolumeBase {
				base = strings.TrimRight(base[:maxVolumeBase], "-_.")
			}
			vn := base
			for i := 2; used[vn]; i++ {
				vn = base + "-" + strconv.Itoa(i)
			}
			used[vn] = true
			vols = append(vols, map[string]any{"type": "volume", "source": vn, "target": v})
			declared[vn] = nil
		}
	}
	doc := map[string]any{"services": map[string]any{svc: body}}
	if len(vols) > 0 {
		body["volumes"] = vols
		doc["volumes"] = declared
	}
	file, err := yaml.Marshal(doc)
	if err != nil {
		return err
	}
	norm := Source{Kind: SourceImage, Image: ref}
	p.Source = &norm
	if err := readFromPlan(ctx, p, file, nil, ""); err != nil {
		return err
	}
	p.Name = niceName(svc)
	if w, ok := watchFor(tag); ok && named {
		p.Watch = w
	}
	return nil
}

// folderPath says whether a VOLUME folder an image names is one to keep:
// absolute and plain, as an image's config is data from its publisher.
func folderPath(v string) bool {
	return path.IsAbs(v) && path.Clean(v) == v && v != "/" && len(v) <= 200 &&
		!strings.ContainsFunc(v, func(r rune) bool { return unicode.IsControl(r) || unicode.IsSpace(r) || r == ':' })
}

// serverName says a registry the way the page does.
func serverName(server string) string {
	if server == "docker.io" {
		return "Docker Hub"
	}
	return server
}

// cutAll shortens each text before it is shown back.
func cutAll(in []string) []string {
	out := make([]string, len(in))
	for i, s := range in {
		out[i] = cut(s)
	}
	return out
}

// transient says whether a registry that could not be read may answer later:
// a limit, a timeout or a server error. A login, a missing image or a wrong
// platform stay as they are until the person changes something.
func transient(err error) bool {
	for _, e := range []error{registry.ErrAuth, registry.ErrNotFound, registry.ErrPlatform, registry.ErrPrivate, registry.ErrRefused} {
		if errors.Is(err, e) {
			return false
		}
	}
	return true
}

// unreadAdvice ends the warning for an image that could not be read.
func unreadAdvice(err error) string {
	if transient(err) {
		return "; try again in a few minutes."
	}
	return "; fix what it says above, then read it again."
}

// whyUnread says, in plain words, why an image's registry could not be read.
func whyUnread(ref string, err error) string {
	server := serverName(registry.ServerOf(ref))
	var pr *registry.Problem
	switch {
	case errors.Is(err, registry.ErrRateLimited):
		return server + " is limiting how often Stackstead may read it right now. Wait a few minutes, or save a login for it in Settings, Integrations, which lifts the limit."
	case errors.Is(err, registry.ErrAuth):
		if server == "Docker Hub" {
			// Docker Hub asks for a login for a name it does not have too (#1927).
			return "Docker Hub asked for a login before it shows `" + ref + "`. It says that for an image that does not exist too, so check its name first; if it is private, save a login for Docker Hub in Settings, Integrations, then read it again."
		}
		return server + " asked for a login before it shows `" + ref + "`. Save one for it in Settings, Integrations, then read it again."
	case errors.Is(err, registry.ErrNotFound):
		return "The image `" + ref + "` cannot be found on " + server + ". Check its name and tag."
	case errors.Is(err, registry.ErrPlatform):
		if errors.As(err, &pr) {
			return pr.Message
		}
	case errors.Is(err, registry.ErrPrivate), errors.Is(err, registry.ErrRefused):
		if errors.As(err, &pr) {
			return pr.Message
		}
	}
	return "Stackstead could not read " + server + " just now, so what the image says about itself is not known."
}

func joinInts(n []int) string {
	s := make([]string, len(n))
	for i, v := range n {
		s[i] = strconv.Itoa(v)
	}
	return strings.Join(s, ", ")
}

// followNote says what the tag follows, for the line about the version.
func followNote(tag string, named bool) string {
	if w, ok := watchFor(tag); ok && named {
		return "; `:" + tag + "` follows new " + w.Line + " versions"
	}
	return ""
}

// arches lists "linux/amd64" platforms as "amd64 and arm64".
func arches(platforms []string) string {
	var out []string
	for _, pl := range platforms {
		_, a, _ := strings.Cut(pl, "/")
		if a != "" && !slices.Contains(out, a) {
			out = append(out, a)
		}
	}
	switch len(out) {
	case 0:
		return strings.Join(platforms, " and ")
	case 1:
		return out[0] + " only"
	}
	return strings.Join(out[:len(out)-1], ", ") + " and " + out[len(out)-1]
}

// needed are the files not pasted yet that a part run as a plain container
// uses: a database Stackstead runs and a left-out service use none (#715).
func needed(all []compose.NeedFile, parts []Part) []compose.NeedFile {
	kind := map[string]string{}
	for _, x := range parts {
		kind[x.Name] = x.Kind
	}
	var out []compose.NeedFile
	for _, f := range all {
		if k := kind[f.Service]; k != KindDatabase && k != KindLeftOut {
			out = append(out, f)
		}
	}
	return out
}
