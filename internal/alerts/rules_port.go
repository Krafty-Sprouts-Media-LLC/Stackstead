package alerts

// Visitors sent to the wrong port (issue 454): an app from nginx:latest was
// given port 3000, nginx listens on 80, and the web proxy sent every visitor
// to a port where nothing answers. Each running copy's helper reports the
// ports its process really listens on (proto.ContainerState.ListensOn); when
// the copies of a part with a port listen, but none on that port, for a
// minute after its deploy, an alert says which port it listens on, with the
// fix as its button.

import (
	"context"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

// portAfter is how long a part must listen elsewhere before it is told: a
// copy that is still starting opens its port late.
const portAfter = time.Minute

// portRule raises or clears Visitors sent to the wrong port for one app part
// with a port, outside a deploy.
func (r *Rules) portRule(ctx context.Context, s watched, now time.Time) error {
	if r.Actual == nil {
		return nil
	}
	a, ok := r.Actual(s.server)
	if !ok {
		return nil
	}
	var heard []int
	for _, as := range a.Services {
		if as.ID != s.id.String() {
			continue
		}
		for _, c := range as.Containers {
			if c.State != "running" || len(c.ListensOn) == 0 {
				continue
			}
			if slices.Contains(c.ListensOn, s.port) {
				r.forgetPort(s.id)
				return r.E.Clear(ctx, &s.ws, KindWrongPort, s.id)
			}
			heard = append(heard, c.ListensOn...)
		}
	}
	if len(heard) == 0 {
		return nil // nothing listens yet, or the helper does not say: no news
	}
	if now.Sub(r.portBegan(s.id, now)) < portAfter {
		return nil
	}
	slices.Sort(heard)
	heard = slices.Compact(heard)
	fix := heard[0]
	if slices.Contains(heard, 80) {
		fix = 80
	}
	return r.E.Raise(ctx, WrongPortAlert(s.ws, s.id, s.name, s.port, heard, fix,
		servicePage(ctx, r.pool(), s.ws, s.id, ""),
		partURL(ctx, r.pool(), s.ws, s.id, "resources", url.Values{"port": {strconv.Itoa(fix)}})))
}

// WrongPortAlert is the alert for part name of service svc, whose visitors
// go to port while it listens on heard; fix is the port to use instead.
// page is the part's page, settings its settings with ?port=fix, which the
// dashboard's button reads.
func WrongPortAlert(ws, svc uuid.UUID, name string, port int, heard []int, fix int, page, settings string) Alert {
	listens := portList(heard)
	return Alert{WorkspaceID: &ws, Kind: KindWrongPort, SubjectKind: "service", SubjectID: svc, Name: name, Severity: Outage,
		Title:   "Visitors are sent to the wrong port: " + name,
		What:    name + " listens on " + listens + "; Stackstead sends visitors to " + strconv.Itoa(port) + ".",
		Matters: "Its address shows an error page: nothing answers where visitors are sent. " + name + " itself runs, and nothing is lost.",
		Todo:    "Send visitors to " + strconv.Itoa(fix) + ": it changes the port in " + name + "'s settings and deploys it again.",
		Link:    page,
		Cause: &Cause{Strength: Known, Short: "listens on " + listens,
			Text:   name + " listens on " + listens + ", not on " + strconv.Itoa(port) + ", the port in its settings.",
			Action: &CauseAction{Label: "Send visitors to " + strconv.Itoa(fix), Link: settings}},
	}
}

// portList says ports as people do: "80", "80 and 443", "80, 443 and 8080".
func portList(ports []int) string {
	s := make([]string, len(ports))
	for i, p := range ports {
		s[i] = strconv.Itoa(p)
	}
	if len(s) == 1 {
		return s[0]
	}
	return strings.Join(s[:len(s)-1], ", ") + " and " + s[len(s)-1]
}

// portBegan is when a part was first seen listening elsewhere, kept in
// memory like stoppedSince.
func (r *Rules) portBegan(id uuid.UUID, now time.Time) time.Time {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.portSince == nil {
		r.portSince = map[uuid.UUID]time.Time{}
	}
	if t, ok := r.portSince[id]; ok {
		return t
	}
	r.portSince[id] = now
	return now
}

func (r *Rules) forgetPort(id uuid.UUID) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.portSince, id)
}
