package apps

import (
	"encoding/json"
	"path"
	"regexp"
	"strings"

	"github.com/mattn/go-shellwords"
)

// The release step Add an app proposes (#1195). An app whose database
// changes are never run starts against empty tables, so Add an app proposes
// the step the repository declares (x-stackstead: release-step) or, without
// one, a step it suggests from the migrations it finds. A declared step is
// the repository's own word and is saved as it is; a suggested one is saved
// only when the person accepts it on the page.

// migrates is a command that changes a database's tables.
var migrates = regexp.MustCompile(`(?i)migrat`)

// devOnly is a migration command meant for a developer's machine: it can
// reset the database, so it is never proposed.
var devOnly = regexp.MustCompile(`(?i)\bmigrate\s+(dev|reset)\b|\bdb:(reset|drop)\b|\bmigrate:(fresh|refresh|reset)\b`)

// shellSeps end one command of a shell's script and start the next.
var shellSeps = regexp.MustCompile(`&&|\|\||;|\n`)

// proposeRelease sets p.ReleaseStep: the Compose file's own, else a Compose
// service or command that migrates, else what the repository's framework
// uses.
func proposeRelease(p *Proposal, all map[string]bool, readFile func(string) []byte) {
	if fromGroups(p) {
		return
	}
	if fromCommands(p) {
		return
	}
	ctxDir := "."
	for _, x := range p.Parts {
		if x.Kind == KindBuild {
			ctxDir = x.Context
			break
		}
	}
	fromFiles(p, ctxDir, all, readFile)
}

// fromGroups takes the release step the Compose file declares. Add an app
// makes one deploy group, so groups the file keeps apart, and steps that
// differ, are said rather than dropped.
func fromGroups(p *Proposal) bool {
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
			w += " Their release steps differ (" + quoteAll(steps) + "), so none is set: choose one below, or set one later in Settings, Deploy behaviour."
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
		var mig []string
		for _, s := range steps {
			if migrates.MatchString(s) && !devOnly.MatchString(s) {
				mig = append(mig, s)
			}
		}
		if len(mig) != 1 {
			continue
		}
		p.ReleaseStep = split(mig[0])
		if len(steps) == 1 && x.Port == 0 && !x.Public {
			x.Kind, x.Health = KindLeftOut, nil
			x.What = "Left out: it only changes the database, so its command runs as the release step, once per deploy, before the other parts start."
			p.ReleaseWhy = "`" + x.Name + "` in the Compose file only runs this."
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
	if len(cmd) >= 3 && (path.Base(cmd[0]) == "sh" || path.Base(cmd[0]) == "bash" || path.Base(cmd[0]) == "ash") && cmd[1] == "-c" {
		var out []string
		for _, s := range shellSeps.Split(cmd[2], -1) {
			if s = strings.TrimSpace(s); s != "" {
				out = append(out, s)
			}
		}
		return out
	}
	return []string{strings.Join(cmd, " ")}
}

// fromFiles suggests the step the framework the repository uses runs its
// migrations with, when it has migrations. Paths are inside the folder the
// image is built from, where the command runs.
func fromFiles(p *Proposal, ctxDir string, all map[string]bool, readFile func(string) []byte) {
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
	set := func(cmd, why string) {
		p.ReleaseStep, p.ReleaseWhy = split(cmd), why
	}
	switch {
	case under("prisma/migrations"):
		set("npx prisma migrate deploy", "Found `"+in("prisma/migrations")+"`: Prisma's migrations.")
	case all[in("bin/rails")] && under("db/migrate"):
		set("bin/rails db:migrate", "Found `"+in("db/migrate")+"`: Rails' migrations.")
	case all[in("artisan")] && under("database/migrations"):
		set("php artisan migrate --force", "Found `"+in("database/migrations")+"`: Laravel's migrations.")
	case all[in("manage.py")] && djangoMigrations(all, in("")):
		set("python manage.py migrate --noinput", "Found Django's `manage.py` and `migrations` folders.")
	default:
		var pkg struct {
			Scripts map[string]string `json:"scripts"`
		}
		if json.Unmarshal(readFile(in("package.json")), &pkg) != nil {
			return
		}
		for _, name := range []string{"migrate", "db:migrate", "migrate:deploy"} {
			if s, ok := pkg.Scripts[name]; ok && !devOnly.MatchString(s) {
				run := "npm run"
				switch {
				case all[in("pnpm-lock.yaml")]:
					run = "pnpm run"
				case all[in("yarn.lock")]:
					run = "yarn run"
				case all[in("bun.lockb")] || all[in("bun.lock")]:
					run = "bun run"
				}
				set(run+" "+name, "Found a `"+name+"` script in `"+in("package.json")+"`.")
				return
			}
		}
	}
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
