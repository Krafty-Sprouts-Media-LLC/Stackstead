// The x-stackstead block (#747): a Compose service can say the settings that
// have a Stackstead equivalent, so an installer's steps are not left for the
// person to set by hand. Keys the block does not know are reported, never
// silently dropped.
package compose

import (
	"fmt"
	"sort"
	"strings"

	"github.com/mattn/go-shellwords"
	"go.yaml.in/yaml/v3"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
)

// PlannedGroup is a deploy group the import makes: its services deploy
// together, and ReleaseCommand runs once per deploy (before the services start).
type PlannedGroup struct {
	Name           string   `json:"name"`
	ReleaseCommand []string `json:"releaseCommand,omitempty"`
}

// stacksteadBlock is one service's x-stackstead block, read as written.
type stacksteadBlock struct {
	OneCopy     bool
	Group       string
	ReleaseStep string
	Schedule    string // five-field cron, read in UTC, as the Schedule setting (#1426)
	SelfUpdate  string // the variable a part that updates its app reads its deploy token from (#2473)
}

// readBlocks reads every service's x-stackstead block from the file. A key
// or value it cannot read is reported in the plan and left out.
func readBlocks(p *ImportPlan, file []byte) map[string]stacksteadBlock {
	var doc struct {
		Services map[string]struct {
			Block any `yaml:"x-stackstead"`
		} `yaml:"services"`
	}
	out := map[string]stacksteadBlock{}
	if yaml.Unmarshal(file, &doc) != nil {
		return out
	}
	for name, svc := range doc.Services {
		if svc.Block == nil {
			continue
		}
		// One written as something else is said, and the other services' blocks
		// still apply (#1465).
		block, ok := svc.Block.(map[string]any)
		if !ok {
			p.note(Warn, "%s: its x-stackstead block must be a list of settings, such as schedule: \"*/5 * * * *\"; it was not applied.", name)
			continue
		}
		var b stacksteadBlock
		for _, k := range sortedKeys(block) {
			v := block[k]
			switch k {
			case "one-copy-at-a-time":
				on, ok := v.(bool)
				if !ok {
					p.note(Warn, "%s: x-stackstead: one-copy-at-a-time must be true or false; it was not applied.", name)
					continue
				}
				b.OneCopy = on
			case "deploy-group":
				s, ok := v.(string)
				if !ok || strings.TrimSpace(s) == "" {
					p.note(Warn, "%s: x-stackstead: deploy-group must be a name; it was not applied.", name)
					continue
				}
				b.Group = strings.TrimSpace(s)
			case "release-step":
				s, ok := v.(string)
				if !ok {
					p.note(Warn, "%s: x-stackstead: release-step must be a command, as a string; it was not applied.", name)
					continue
				}
				b.ReleaseStep = s
			case "schedule":
				// Read as the Schedule setting is: five-field cron in UTC, or
				// "every day at 03:00". A bad one is said, never dropped quietly.
				s, ok := v.(string)
				if !ok {
					p.note(Warn, "%s: x-stackstead: schedule must be a cron expression, as a string, such as \"*/5 * * * *\"; it was not applied, so %s is kept running.", name, name)
					continue
				}
				c, err := services.ParseSchedule(s)
				if err != nil {
					p.note(Warn, "%s: x-stackstead: schedule %q is not a schedule. %s It was not applied, so %s is kept running.", name, cutShort(s), err.Error(), name)
					continue
				}
				b.Schedule = c
			case "self-update":
				s, ok := v.(string)
				if !ok || !services.ValidVariable(strings.TrimSpace(s)) {
					p.note(Warn, "%s: x-stackstead: self-update must be the name of the variable it reads its deploy token from, such as %s; it was not applied.", name, services.SelfUpdateVariable)
					continue
				}
				b.SelfUpdate = strings.TrimSpace(s)
			default:
				p.note(Warn, "%s: x-stackstead: %s is not known; it was not applied.", name, k)
			}
		}
		out[name] = b
	}
	return out
}

// cutShort is a value from the file as a message shows it: its first 80
// characters, never a page of it.
func cutShort(s string) string {
	if r := []rune(s); len(r) > 80 {
		return string(r[:80]) + "…"
	}
	return s
}

// applyBlocks sets each planned service's copy and group from its block, and
// makes the deploy groups the file names. A release step belongs to its group,
// so it needs one, and every service in a group must name the same step.
func applyBlocks(p *ImportPlan, file []byte) {
	blocks := readBlocks(p, file)
	steps := map[string][]string{} // group -> distinct release steps
	for i := range p.Services {
		ps := &p.Services[i]
		b, ok := blocks[ps.Name]
		if !ok {
			continue
		}
		ps.Settings.OneCopyAtATime = b.OneCopy
		if b.Schedule != "" {
			ps.Settings.Schedule = b.Schedule
			p.note(Info, "%s: runs on a schedule (%s, UTC), from its x-stackstead block: it starts for each run, and is not kept running.", ps.Name, b.Schedule)
		}
		if b.SelfUpdate != "" {
			ps.Settings.SelfUpdate = &services.SelfUpdate{Variable: b.SelfUpdate}
			p.note(Info, "%s: updates this app by itself, from its x-stackstead block: it gets a deploy token for this app only, in %s.", ps.Name, b.SelfUpdate)
		}
		if b.Group == "" {
			if b.ReleaseStep != "" {
				p.note(Unsupported, "%s: release-step needs a deploy-group; it is not applied. Add a deploy-group, or set the release step in the group's settings.", ps.Name)
			}
			continue
		}
		name, err := services.CheckName(b.Group)
		if err != nil {
			p.note(Warn, "%s: deploy-group %q is not a name Stackstead can use; the service was not put in a group.", ps.Name, cutShort(b.Group))
			continue
		}
		ps.Group = name
		if b.ReleaseStep != "" && !contains(steps[name], b.ReleaseStep) {
			steps[name] = append(steps[name], b.ReleaseStep)
		}
	}
	groups := map[string]bool{}
	for _, s := range p.Services {
		if s.Group != "" {
			groups[s.Group] = true
		}
	}
	names := make([]string, 0, len(groups))
	for g := range groups {
		names = append(names, g)
	}
	sort.Strings(names)
	for _, g := range names {
		pg := PlannedGroup{Name: g}
		switch steps := steps[g]; {
		case len(steps) == 1:
			pg.ReleaseCommand = shellSplit(steps[0])
		case len(steps) > 1:
			p.note(Unsupported, "%s: its services name two release steps (%s); none is applied. Keep one in x-stackstead.", g, strings.Join(quoteEach(steps), ", "))
		}
		p.Groups = append(p.Groups, pg)
	}
}

// shellSplit reads a release step as a shell would: words, with quotes.
func shellSplit(s string) []string {
	words, err := shellwords.Parse(s)
	if err != nil {
		return strings.Fields(s)
	}
	return words
}

func quoteEach(xs []string) []string {
	out := make([]string, len(xs))
	for i, x := range xs {
		out[i] = fmt.Sprintf("%q", x)
	}
	return out
}

func contains(xs []string, x string) bool {
	for _, y := range xs {
		if y == x {
			return true
		}
	}
	return false
}
