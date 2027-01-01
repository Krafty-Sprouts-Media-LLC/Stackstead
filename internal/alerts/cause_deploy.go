package alerts

// The cause of a failed deploy (design 2026-11-20-alert-cause, 7.3): plain-
// word rules on the failed step's output, first match wins. The output is
// deploy output as stored, already cleaned of the service's secrets. The
// rules match the helper's own phrases (internal/agent/docker), and each
// looks only at the step where its problem can happen: downloads at pull,
// the health check at start, a build at build.

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/google/uuid"
)

// DeployServer is what a failed deploy's cause needs of its server.
type DeployServer struct {
	Name      string
	Link      string // the server's page
	DiskPct   float64
	DiskKnown bool
}

// buildsSettings follows a server's page: its builds, in its Settings.
const buildsSettings = "/settings?sec=builds"

var (
	// A port after "port ", or after an address: "0.0.0.0:8080", ":::3000",
	// "tcp :80"; never a clock time such as 14:05.
	portRe    = regexp.MustCompile(`(?:port |(?:\d+\.\d+\.\d+\.\d+|\[[0-9a-fA-F:]*\]|::|tcp\d? ?):)(\d{2,5})\b`)
	imageRe   = regexp.MustCompile(`(?i)could not download (\S+?):? `)
	manifest  = regexp.MustCompile(`(?i)manifest for (\S+) not found`)
	answerRe  = regexp.MustCompile(`(?i)did not answer on port (\d+) at (\S+) \(last answer was (\d{3})\)`)
	silentRe  = regexp.MustCompile(`(?i)did not (?:answer|accept connections) on port (\d+)`)
	commandRe = regexp.MustCompile(`(?i)health command .* did not succeed within (\S+)`)
	stoppedRe = regexp.MustCompile(`(?i)the copy stopped \(exit code (\d+)\) before it was ready`)
)

// lastLines are the newest n lines of output.
func lastLines(output string, n int) []string {
	lines := strings.Split(strings.TrimRight(output, "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return lines
}

// quote is a line of output as a fact, trimmed.
func quote(line string) Fact {
	line = strings.TrimSpace(line)
	if len(line) > 160 {
		line = line[:157] + "..."
	}
	return Fact{Text: "Its output: \"" + line + "\""}
}

// DeployCause is why a deploy failed at step, from that step's output.
func DeployCause(step, output string, srv DeployServer) *Cause {
	lines := lastLines(output, 200)
	find := func(test func(string) bool) (string, bool) {
		for i := len(lines) - 1; i >= 0; i-- {
			if l := strings.ToLower(lines[i]); test(l) {
				return lines[i], true
			}
		}
		return "", false
	}
	// match is the newest line re matches, as written, with its parts.
	match := func(re *regexp.Regexp) (string, []string) {
		for i := len(lines) - 1; i >= 0; i-- {
			if m := re.FindStringSubmatch(lines[i]); m != nil {
				return lines[i], m
			}
		}
		return "", nil
	}
	has := func(subs ...string) func(string) bool {
		return func(l string) bool {
			for _, s := range subs {
				if strings.Contains(l, s) {
					return true
				}
			}
			return false
		}
	}
	port := func(line string) string {
		if m := portRe.FindAllStringSubmatch(line, -1); len(m) > 0 {
			return m[len(m)-1][1]
		}
		return ""
	}
	// No room on the disk.
	if line, ok := find(has("no space left on device")); ok {
		facts := []Fact{quote(line)}
		if srv.DiskKnown {
			facts = append(facts, Fact{Text: fmt.Sprintf("%s's disk is %.0f%% used", srv.Name, srv.DiskPct)})
		}
		return &Cause{Strength: Known, Text: srv.Name + "'s disk is full, so the build had no room.", Short: "the disk is full", Facts: facts,
			Todo: "Clear " + srv.Name + "'s build cache, then deploy again.", Action: &CauseAction{Label: "Clear the build cache", Link: srv.Link + buildsSettings}}
	}
	// A port already taken.
	if line, ok := find(has("address already in use", "eaddrinuse")); ok {
		text := "Another program already uses its port."
		if p := port(line); p != "" {
			text = "Another program already uses port " + p + "."
		}
		return &Cause{Strength: Known, Text: text, Short: "its port is taken", Facts: []Fact{quote(line)},
			Todo: "Change its port, or stop the program that uses it."}
	}
	if step == "pull" {
		image := ""
		if line, ok := find(has("could not download")); ok {
			if m := imageRe.FindStringSubmatch(line); m != nil {
				image = m[1]
			}
		}
		// Docker Hub's download limit.
		if line, ok := find(has("toomanyrequests", "pull rate limit")); ok {
			return &Cause{Strength: Known, Text: "Docker Hub refused: too many image downloads. Sign in to a registry or wait an hour.",
				Short: "Docker Hub's download limit", Facts: []Fact{quote(line)},
				Todo: "Add a Docker Hub sign-in under Settings, All connections, or wait an hour and deploy again."}
		}
		// Docker says the same for a private image and a missing one.
		if line, ok := find(has("repository does not exist or may require")); ok {
			return &Cause{Strength: Likely, Text: "The image was not found, or its registry needs a sign-in.", Short: "image not found or private",
				Facts: []Fact{quote(line)}, Todo: "Check the image name, then the registry's sign-in under Settings, All connections."}
		}
		// The image does not exist.
		if line, ok := find(has("manifest unknown", "not found")); ok {
			text := "The image was not found."
			if m := manifest.FindStringSubmatch(line); m != nil {
				text = "The image " + m[1] + " was not found."
			} else if image != "" {
				text = "The image " + image + " was not found."
			}
			return &Cause{Strength: Known, Text: text, Short: "image not found", Facts: []Fact{quote(line)},
				Todo: "Check the image name and tag in its Source & build settings."}
		}
		// A sign-in refused.
		if line, ok := find(has("unauthorized", "authentication required", "access denied", ": denied")); ok {
			return &Cause{Strength: Known, Text: "The registry refused the sign-in.", Short: "sign-in refused", Facts: []Fact{quote(line)},
				Todo: "Check the registry's sign-in under Settings, All connections."}
		}
	}
	// A build killed, usually for memory.
	if step == "build" {
		if line, ok := find(has("exit code: 137", "exit code 137", "signal: killed", "out of memory")); ok {
			return &Cause{Strength: Likely, Text: "The build ran out of memory.", Short: "the build ran out of memory", Facts: []Fact{quote(line)},
				Todo: "Give builds more memory in " + srv.Name + "'s builds settings.", Action: &CauseAction{Label: "Open its builds", Link: srv.Link + buildsSettings}}
		}
	}
	// The health check, which runs in the start step.
	if step == "start" {
		if line, m := match(answerRe); m != nil {
			if m[3][0] == '5' {
				return &Cause{Strength: Likely, Text: "The new version answered " + m[3] + " on " + m[2] + ". The old one keeps running.",
					Short: "it answered " + m[3], Facts: []Fact{quote(line)}, Todo: "Open its logs from the deploy to see the error."}
			}
			return &Cause{Strength: Likely, Text: "The new version answered " + m[3] + " on " + m[2] + ", not 200. The old one keeps running.",
				Short: "it answered " + m[3], Facts: []Fact{quote(line)}, Todo: "Check the health check's path in its settings."}
		}
		if line, m := match(silentRe); m != nil {
			return &Cause{Strength: Likely, Text: "The new version never answered on port " + m[1] + ". The old one keeps running.",
				Short: "it never answered", Facts: []Fact{quote(line)}, Todo: "Check that the app listens on the port in its settings."}
		}
		if line, m := match(commandRe); m != nil {
			within := m[1]
			return &Cause{Strength: Likely, Text: "Its health check did not pass within " + within + ". The old one keeps running.",
				Short: "its health check did not pass", Facts: []Fact{quote(line)},
				Todo: "If it needs longer to start, give it more time in its health check settings; else open its logs from the deploy."}
		}
		if line, m := match(stoppedRe); m != nil {
			code := 0
			_, _ = fmt.Sscan(m[1], &code)
			return &Cause{Strength: Likely, Text: fmt.Sprintf("The new version stopped before it was ready: %s (exit %d). The old one keeps running.", exitMeaning(code), code),
				Short: "it stopped before it was ready", Facts: []Fact{quote(line)}, Todo: "Open its logs from the deploy to see why it stopped."}
		}
	}
	// No clear cause: the step and its last line.
	facts := []Fact{{Text: "It failed at the " + step + " step"}}
	for i := len(lines) - 1; i >= 0; i-- {
		if strings.TrimSpace(lines[i]) != "" {
			facts = append(facts, quote(lines[i]))
			break
		}
	}
	return &Cause{Strength: NoClear, Text: "Nothing Stackstead checks explains it.", Short: "no clear cause", Facts: facts}
}

// deployCause reads a failed deploy's step output and its server for
// DeployCause.
func (r *Rules) deployCause(ctx context.Context, ws, svc, deployment uuid.UUID, step, reason string) *Cause {
	q := r.pool()
	var output string
	_ = q.QueryRow(ctx, `select coalesce(string_agg(coalesce(message, '') || E'\n' || log_tail, E'\n'), '') from deployment_steps
		where deployment_id = $1 and state = 'failed'`, deployment).Scan(&output)
	output += "\n" + reason
	srv := DeployServer{}
	var server uuid.UUID
	var used, total *int64
	if err := q.QueryRow(ctx, `select v.id, v.name, v.disk_total_bytes,
			(select disk_used_bytes from server_metrics m where m.server_id = v.id and m.disk_used_bytes is not null order by m.at desc limit 1)
		from services s join environments e on e.id = s.environment_id join servers v on v.id = e.server_id where s.id = $1`, svc).
		Scan(&server, &srv.Name, &total, &used); err == nil {
		srv.Link = "/w/" + ws.String() + "/servers/" + server.String()
		if used != nil && total != nil && *total > 0 {
			srv.DiskPct, srv.DiskKnown = float64(*used)*100/float64(*total), true
		}
	}
	return DeployCause(step, output, srv)
}
