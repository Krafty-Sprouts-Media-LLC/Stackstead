// The release step Add an app proposes (#1195). An app whose database
// changes are never run starts against empty tables, so Add an app proposes
// the step the repository declares (x-stackstead: release-step) or, without
// one, a step it suggests from the migrations it finds. A declared step is
// the repository's own word and is saved as it is; a suggested one is saved
// only when the person accepts it on the page.
package apps

import (
	"encoding/json"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/mattn/go-shellwords"
)

// migrates is a command known to apply a framework's migrations. Anything
// else, even with "migrat" in it (a migration-worker.js), is not taken for one.
var migrates = regexp.MustCompile(`(?i)\bprisma\s+migrate\s+deploy\b|\b(rails|rake)\s+db:migrate(\s|$|&&|;)|\bmanage\.py\s+migrate\b|\bartisan\s+migrate\b|` +
	`\b(npm|pnpm|yarn|bun)\s+(run\s+)?(db:)?migrate(:(deploy|latest|prod|production))?(\s|$|&&|;)|\bknex\s+migrate:latest\b|\bsequelize(-cli)?\s+db:migrate\b|` +
	`\btypeorm\s+migration:run\b|\bdrizzle-kit\s+migrate\b|\bgoose\b.*\bup\b|\bmigrate\b.*\bup\b`)

// devOnly is a migration command that undoes or resets: meant for a
// developer's machine, never proposed to run on every deploy.
var devOnly = regexp.MustCompile(`(?i)\bmigrate\s+(dev|reset)\b|\b(rollback|undo|revert|reset|fresh|refresh|drop|down)\b|` +
	`:(rollback|undo|undo:all|revert|reset|fresh|refresh|down|dev)\b|\bdb\s+push\b|\bdrizzle-kit\s+push\b|accept-data-loss|force-reset`)

// shell is a shell running a script: sh -c, bash -lc, /bin/sh -ec and the like.
var shell = regexp.MustCompile(`^-[a-z]*c$`)

// assignment is a leading NAME=value of a command: not its program.
var assignment = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=`)

// unquoted removes what is inside quotes from a command, to look at its
// words alone.
var unquoted = regexp.MustCompile(`'[^']*'|"(?:[^"\\]|\\.)*"`)

// cdStep is a shell step that changes folder, kept before the migration it
// leads to (#1267).
var cdStep = regexp.MustCompile(`^cd(\s|$)`)

// proposeRelease sets p.ReleaseStep: the Compose file's own, else a Compose
// service or command that migrates, else what the repository's framework
// uses.
func proposeRelease(p *Proposal, all map[string]bool, readFile func(string) []byte) {
	if fromGroups(p) {
		if len(p.ReleaseStep) > 0 {
			p.ReleaseIn = firstBuilt(p.Parts)
		}
		return
	}
	if fromCommands(p) {
		return
	}
	// Every folder an app part is built from, the first that has
	// migrations; with none built here, the top. The step runs in the
	// image of the first part built from that folder (#1267).
	dirs := []string{}
	partIn := map[string]string{}
	for _, x := range p.Parts {
		if x.Kind == KindBuild && !slices.Contains(dirs, x.Context) {
			dirs = append(dirs, x.Context)
			partIn[x.Context] = x.Name
		}
	}
	if len(dirs) == 0 {
		dirs = []string{"."}
	}
	for i, d := range dirs {
		if !fromFiles(p, d, all, readFile) {
			continue
		}
		p.ReleaseIn = mainBuilt(p.Parts, func(x Part) bool { return x.Context == d })
		if p.ReleaseIn == "" {
			p.ReleaseIn = partIn[d]
		}
		// Another folder with migrations of its own: only one step runs.
		var also []string
		for _, o := range dirs[i+1:] {
			probe := Proposal{}
			if fromFiles(&probe, o, all, readFile) {
				also = append(also, probe.migrationsAt+" (`"+partIn[o]+"`)")
			}
		}
		if len(also) > 0 {
			p.Warnings = append(p.Warnings, "Migrations were found in more than one folder: `"+p.migrationsAt+"` (`"+p.ReleaseIn+"`), and "+strings.Join(also, ", ")+
				". Only one release step runs, in `"+p.ReleaseIn+"`'s image: write one that runs them all, or run the others as each part starts.")
		}
		return
	}
	// Built from the top with its Dockerfile in a folder (context ".",
	// web/Dockerfile): that folder's own migrations (#1276 review).
	for _, x := range p.Parts {
		if x.Kind != KindBuild {
			continue
		}
		b := builtFrom(x)
		dir := path.Dir(b[0])
		rel, ok := dir, b[1] == "" || b[1] == "."
		if !ok {
			rel, ok = strings.CutPrefix(dir, b[1]+"/")
		}
		if !ok || rel == "." || dir == b[1] || !fromFiles(p, dir, all, readFile) {
			continue
		}
		p.ReleaseIn = x.Name
		if !runsIn(string(readFile(b[0])), b[2], rel) {
			p.ReleaseStep = []string{"sh", "-c", "cd " + rel + " && " + strings.Join(p.ReleaseStep, " ")}
		}
		return
	}
}

// stageOf is the lines of the stage named target (#1296), or of the last
// stage when target is "" or not found, after those of the stage it is
// built FROM: Docker carries that stage's WORKDIR and files down.
func stageOf(lines []string, target string) []string {
	own, start := ownStage(lines, target)
	if start < 0 {
		return own
	}
	f := strings.Fields(lines[start])[1:]
	for len(f) > 0 && strings.HasPrefix(f[0], "--") {
		f = f[1:]
	}
	if len(f) == 0 {
		return own
	}
	for _, l := range lines[:start] {
		if isStage(l, f[0]) {
			return slices.Concat(stageOf(lines[:start], f[0]), own)
		}
	}
	return own
}

// ownStage is the lines of a stage alone, and where its FROM line is (-1
// when the Dockerfile has none).
func ownStage(lines []string, target string) ([]string, int) {
	start, end := -1, len(lines)
	for i, l := range lines {
		f := strings.Fields(l)
		if len(f) == 0 || !strings.EqualFold(f[0], "FROM") {
			continue
		}
		if start >= 0 && target != "" {
			end = i
			break
		}
		if target == "" || isStage(l, target) {
			start = i
		}
	}
	switch {
	case start < 0 && target != "":
		return ownStage(lines, "")
	case start < 0:
		return lines, -1
	}
	return lines[start+1 : end], start
}

// isStage says a FROM line starts the stage named target.
func isStage(from, target string) bool {
	f := strings.Fields(from)
	return len(f) >= 3 && strings.EqualFold(f[len(f)-2], "AS") && strings.EqualFold(f[len(f)-1], target)
}

// runsIn says a Dockerfile's stage target (the final one when ""), where the release step runs, puts
// folder rel of its build context where its commands run: it works in it
// (WORKDIR …/rel) or copies only it there (COPY rel/ ., or another stage's
// …/rel). Copied into a folder of its own (COPY rel ./rel), it is not.
func runsIn(dockerfile, target, rel string) bool {
	rel = strings.Trim(strings.TrimPrefix(rel, "./"), "/")
	lines := stageOf(strings.Split(dockerfile, "\n"), target)
	// whole: the whole context is where it works, so a file of rel
	// copied there does not bring the rest of rel with it.
	workdir, here, whole := "", false, false
	for _, l := range lines {
		f := strings.Fields(l)
		if len(f) < 2 {
			continue
		}
		switch strings.ToUpper(f[0]) {
		case "WORKDIR":
			workdir = strings.TrimSuffix(f[1], "/")
			here = workdir == rel || strings.HasSuffix(workdir, "/"+rel)
			whole = false
		case "COPY", "ADD":
			from, args := false, f[1:]
			for len(args) > 0 && strings.HasPrefix(args[0], "--") {
				from = from || strings.HasPrefix(args[0], "--from")
				args = args[1:]
			}
			if len(args) < 2 {
				continue
			}
			dest := strings.TrimSuffix(args[len(args)-1], "/")
			into := dest == "." || dest == "" || (workdir != "" && dest == workdir)
			for _, src := range args[:len(args)-1] {
				src = strings.Trim(strings.TrimPrefix(src, "./"), "/")
				switch {
				case !from && (src == "" || src == "."):
					// The whole context: rel stays a folder of it.
					here = false
					whole = whole || into
				case into && (src == rel || from && strings.HasSuffix(src, "/"+rel)):
					here = true
				case !from && src == rel:
					// Into a folder of its own (COPY web ./web).
					here = false
				case !from && !whole && strings.HasPrefix(src, rel+"/") && (into || inWorkdir(dest, workdir) && path.Base(dest) == path.Base(src)):
					// Its files one by one, where it works or into
					// folders of it named as in it (COPY web/src ./src):
					// its contents are here, not a folder of it (#1195 low).
					here = true
				}
			}
		}
	}
	return here
}

// inWorkdir says dest is a direct child of the folder the stage works in:
// ./src, or /app/src under WORKDIR /app.
func inWorkdir(dest, workdir string) bool {
	if !strings.HasPrefix(dest, "/") {
		dest = strings.TrimPrefix(path.Clean(dest), "./")
		return dest != "." && !strings.Contains(dest, "/")
	}
	return workdir != "" && path.Dir(path.Clean(dest)) == path.Clean(workdir)
}

// firstBuilt is the first part built from the repository, where the engine
// runs a release step whose group names none.
func firstBuilt(parts []Part) string {
	return mainBuilt(parts, func(Part) bool { return true })
}

// mainBuilt is the part built from the repository a release step runs in,
// of those in says: the app's main one (on the web, not on a schedule, with
// no entrypoint or command of its own), then one with no entrypoint or
// command of its own, then the first by name (#1710).
func mainBuilt(parts []Part, in func(Part) bool) string {
	own := func(x Part) bool {
		return len(x.Command) > 0 || x.Planned != nil && len(x.Planned.Settings.Entrypoint) > 0
	}
	tiers := []func(Part) bool{
		func(x Part) bool {
			return x.Public && x.Port > 0 && !own(x) && (x.Planned == nil || x.Planned.Settings.Schedule == "")
		},
		func(x Part) bool { return !own(x) },
		func(Part) bool { return true },
	}
	for _, ok := range tiers {
		for _, x := range parts {
			if x.Kind == KindBuild && in(x) && ok(x) {
				return x.Name
			}
		}
	}
	return ""
}

// builtFrom is the Dockerfile, folder and stage a part is built from.
func builtFrom(x Part) [3]string {
	from := [3]string{x.Dockerfile, x.Context, x.Target}
	if x.Planned != nil && x.Planned.Build != nil {
		from = [3]string{x.Planned.Build.Dockerfile, x.Planned.Build.Context, x.Planned.Build.Target}
	}
	if x.last {
		from[2] = "" // the same image as a build that names no stage (#1296)
	}
	return from
}

// builtWhat says what a part is built from: "`Dockerfile`", or "the
// `worker` stage of `Dockerfile`" when it builds a stage (#1296).
func builtWhat(x Part) string {
	if x.Target != "" {
		return "the `" + x.Target + "` stage of `" + x.Dockerfile + "`"
	}
	return "`" + x.Dockerfile + "`"
}

// fromGroups takes the release step the Compose file declares. Add an app
// makes one deploy group, so groups the file keeps apart, and steps that
// differ, are said rather than dropped.
func fromGroups(p *Proposal) bool {
	// The file names two steps for one group: the planner says so and sets
	// none, and no guess takes the place of what the file asked for.
	for _, n := range p.Notes {
		if strings.Contains(n.Text, "name two release steps") {
			return true
		}
	}
	if len(p.groups) == 0 {
		return false
	}
	var names, steps []string
	for _, g := range p.groups {
		names = append(names, g.Name)
		if s := strings.Join(g.ReleaseCommand, " "); s != "" && !contains(steps, s) {
			steps = append(steps, s)
		}
	}
	if len(names) > 1 {
		w := "The Compose file names " + quoteAll(names) + " as deploy groups. " + p.Name + " gets one group, so all its parts deploy together."
		if len(steps) > 1 {
			w += " Their release steps differ (" + quoteAll(steps) + "), so none is set: choose one below, or set one later in Settings, New versions."
		}
		p.Warnings = append(p.Warnings, w)
	}
	if len(steps) != 1 {
		return len(steps) > 1
	}
	for _, g := range p.groups {
		if len(g.ReleaseCommand) > 0 {
			p.ReleaseStep = g.ReleaseCommand
			break
		}
	}
	p.ReleaseWhy = "Named in `" + p.composeName() + "` (x-stackstead: release-step)."
	p.declared = true
	return true
}

// fromCommands takes a migration from a Compose service's command: a
// service that only migrates is left out, its command now the release step;
// one that migrates before it starts keeps its command, and the migration
// runs once more, before any copy starts.
func fromCommands(p *Proposal) bool {
	for i := range p.Parts {
		x := &p.Parts[i]
		// Only a part built from the repository: the release step runs in
		// the app's own image, which another image's tools are not in.
		if x.Kind != KindBuild || len(x.Command) == 0 {
			continue
		}
		steps := commandSteps(x.Command)
		at := -1
		n := 0
		for j, s := range steps {
			// Words inside quotes (an echo's message) are not commands.
			if u := unquoted.ReplaceAllString(s, "''"); migrates.MatchString(u) && !devOnly.MatchString(u) {
				at, n = j, n+1
			}
		}
		if n != 1 {
			continue
		}
		p.ReleaseStep = releaseCommand(steps, at)
		p.ReleaseIn = x.Name
		if len(steps) == 1 && x.Port == 0 && !x.Public {
			// Only while the step is saved: create keeps the part when the
			// person clears or changes it (leftForRelease).
			x.Kind, x.Health = KindLeftOut, nil
			x.What = "Left out: it only changes the database, so its command is the release step below, run once per deploy before the other parts start. Clear or change the step, and it is made as a part instead."
			p.ReleaseWhy = "`" + x.Name + "` in the Compose file only runs this."
			p.releasePart = x.Name
			// It runs in a kept part built the same way; with none, the
			// first part built here, and the page says so (#1267).
			p.ReleaseIn = ""
			for _, y := range p.Parts {
				if y.Kind == KindBuild && builtFrom(y) == builtFrom(*x) {
					p.ReleaseIn = y.Name
					break
				}
			}
			if p.ReleaseIn == "" {
				p.ReleaseIn = firstBuilt(p.Parts)
				if p.ReleaseIn != "" {
					p.Warnings = append(p.Warnings, "`"+x.Name+"` is built from "+builtWhat(*x)+", which no part that runs is, so its release step runs in `"+p.ReleaseIn+
						"`'s image. If that image cannot run it, clear the step: `"+x.Name+"` is then made as a part.")
				}
			}
		} else {
			p.ReleaseWhy = "`" + x.Name + "` runs this as it starts, in the Compose file; as the release step it runs once per deploy, before any copy starts."
		}
		return true
	}
	return false
}

// commandSteps are the commands a service's command runs, one by one: a
// shell's script (sh -c "a && b") is split at &&, || and ;.
func commandSteps(cmd []string) []string {
	if len(cmd) == 1 {
		cmd = split(cmd[0])
	}
	if len(cmd) >= 3 && (path.Base(cmd[0]) == "sh" || path.Base(cmd[0]) == "bash" || path.Base(cmd[0]) == "ash") && shell.MatchString(cmd[1]) {
		return scriptSteps(cmd[2])
	}
	return []string{joinWords(cmd)}
}

// shellWord is what a shell reads before a command and is not one.
var shellWord = regexp.MustCompile(`^(?:(?:if|then|elif|else|while|until|do|exec|time|!)(?:\s+|$))+`)

// scriptSteps splits a shell script at &&, ||, ; and new lines that are not
// inside quotes.
func scriptSteps(script string) []string {
	var out []string
	var b strings.Builder
	end := func() {
		// "then npx prisma migrate deploy" runs npx: a word of the shell is no
		// program (#2287).
		if s := strings.TrimSpace(shellWord.ReplaceAllString(strings.TrimSpace(b.String()), "")); s != "" {
			out = append(out, s)
		}
		b.Reset()
	}
	var quote byte
	for i := 0; i < len(script); i++ {
		c := script[i]
		// A backslash before a new line joins the two lines, outside
		// single quotes.
		if c == '\\' && quote != '\'' && i+1 < len(script) && script[i+1] == '\n' {
			i++
			continue
		}
		switch {
		case quote != 0:
			if c == '\\' && quote == '"' && i+1 < len(script) {
				b.WriteByte(c)
				i++
				c = script[i]
			} else if c == quote {
				quote = 0
			}
		case c == '\\' && i+1 < len(script):
			b.WriteByte(c)
			i++
			c = script[i]
		case c == '\'' || c == '"':
			quote = c
		case c == ';' || c == '\n':
			end()
			continue
		case (c == '&' || c == '|') && i+1 < len(script) && script[i+1] == c:
			end()
			i++
			continue
		}
		b.WriteByte(c)
	}
	end()
	return out
}

// joinWords writes words back as one command, quoting a word a shell would
// split.
func joinWords(words []string) string {
	q := make([]string, len(words))
	for i, w := range words {
		if w == "" || strings.ContainsAny(w, " \t\n'\"\\;&|$`<>(){}*?#~") {
			w = "'" + strings.ReplaceAll(w, "'", `'\''`) + "'"
		}
		q[i] = w
	}
	return strings.Join(q, " ")
}

// releaseCommand is the release step for steps[at]: a cd just before it is
// kept, through sh -c, and a leading NAME=value is set with env, never taken
// for the program (#1267).
func releaseCommand(steps []string, at int) []string {
	mig := steps[at]
	// Every cd before it, in order: one may be relative to another (#1276
	// review).
	var cds []string
	for _, st := range steps[:at] {
		if cdStep.MatchString(st) {
			cds = append(cds, st)
		}
	}
	if len(cds) > 0 {
		return []string{"sh", "-c", strings.Join(append(cds, mig), " && ")}
	}
	words := split(mig)
	if len(words) > 0 && assignment.MatchString(words[0]) {
		return append([]string{"env"}, words...)
	}
	return words
}

// fromFiles suggests the step the framework the repository uses runs its
// migrations with, when it has migrations. Paths are inside the folder the
// image is built from, where the command runs. It says whether it found one.
func fromFiles(p *Proposal, ctxDir string, all map[string]bool, readFile func(string) []byte) bool {
	in := func(rel string) string {
		if ctxDir == "" || ctxDir == "." {
			return rel
		}
		return ctxDir + "/" + rel
	}
	under := func(dir string) bool {
		for f := range all {
			if strings.HasPrefix(f, in(dir)+"/") {
				return true
			}
		}
		return false
	}
	set := func(cmd, at, why string) bool {
		p.ReleaseStep, p.ReleaseWhy, p.migrationsAt = split(cmd), why, at
		return true
	}
	// A workspace keeps its lockfile at the repository's top.
	lock := func(name string) bool { return all[in(name)] || all[name] }
	switch {
	case under("prisma/migrations"):
		return set("npx prisma migrate deploy", in("prisma/migrations"), "Found `"+in("prisma/migrations")+"`: Prisma's migrations.")
	case all[in("bin/rails")] && under("db/migrate"):
		return set("bin/rails db:migrate", in("db/migrate"), "Found `"+in("db/migrate")+"`: Rails' migrations.")
	case all[in("artisan")] && under("database/migrations"):
		return set("php artisan migrate --force", in("database/migrations"), "Found `"+in("database/migrations")+"`: Laravel's migrations.")
	case all[in("manage.py")] && djangoMigrations(all, in("")):
		return set("python manage.py migrate --noinput", in("manage.py"), "Found Django's `manage.py` and `migrations` folders.")
	default:
		var pkg struct {
			Scripts map[string]string `json:"scripts"`
		}
		if json.Unmarshal(readFile(in("package.json")), &pkg) != nil {
			return false
		}
		for _, name := range []string{"migrate", "db:migrate", "migrate:deploy"} {
			if s, ok := pkg.Scripts[name]; ok && !devOnly.MatchString(s) {
				run := "npm run"
				switch {
				case lock("pnpm-lock.yaml"):
					run = "pnpm run"
				case lock("yarn.lock"):
					run = "yarn run"
				case lock("bun.lockb") || lock("bun.lock"):
					run = "bun run"
				}
				return set(run+" "+name, in("package.json"), "Found a `"+name+"` script in `"+in("package.json")+"`.")
			}
		}
	}
	return false
}

// djangoMigrations is a Django app's migrations folder under prefix.
func djangoMigrations(all map[string]bool, prefix string) bool {
	for f := range all {
		if strings.HasPrefix(f, prefix) && strings.HasSuffix(f, "/migrations/__init__.py") {
			return true
		}
	}
	return false
}

// split reads a command as a shell would: words, with quotes.
func split(s string) []string {
	words, err := shellwords.Parse(s)
	if err != nil {
		return strings.Fields(s)
	}
	return words
}

func quoteAll(xs []string) string {
	q := make([]string, len(xs))
	for i, x := range xs {
		q[i] = "`" + x + "`"
	}
	return strings.Join(q, ", ")
}

// composeName is the Compose file read, or "the Compose file".
func (p Proposal) composeName() string {
	if p.ComposeFile == "" {
		return "the Compose file"
	}
	return p.ComposeFile
}

// releaseToSave is the step saved on the app's group: what the person sent,
// or, when the page sent nothing, only a step the repository declares.
func releaseToSave(p Proposal, sent *[]string) []string {
	cmd := p.ReleaseStep
	if sent != nil {
		cmd = *sent
	} else if !p.declared {
		return nil
	}
	var out []string
	for _, w := range cmd {
		if strings.TrimSpace(w) != "" {
			out = append(out, w)
		}
	}
	return out
}

// keepReleasePart builds again the Compose service that was left out because
// its command is the release step, when the step saved is not that command
// (cleared or changed on the page, or not sent): its migrations still run.
func keepReleasePart(p *Proposal, saved []string) bool {
	if p.releasePart == "" || slices.Equal(saved, p.ReleaseStep) {
		return false
	}
	for i := range p.Parts {
		x := &p.Parts[i]
		if x.Name == p.releasePart && x.Kind == KindLeftOut && x.Planned != nil && x.Planned.Build != nil {
			x.Kind, x.Dockerfile, x.Context, x.Target = KindBuild, x.Planned.Build.Dockerfile, x.Planned.Build.Context, x.Planned.Build.Target
			x.What = "Built from " + builtWhat(*x) + ", started as `" + strings.Join(x.Command, " ") + "`, with no address"
			return true
		}
	}
	return false
}
