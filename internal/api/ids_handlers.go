// An app's IDs (#2493): each copy of an app and each of its parts has one,
// which the server's own names carry (ss-vol-<copy>-<name>, ss-env-<copy>,
// ss-<part>-<version>-<n>). Here they are listed for a copy, and a whole one,
// a piece of one, or a name met on a server finds what it is. An ID never
// changes when the app is renamed or moved.
package api

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// copyID and partID are the IDs people see.
func copyID(env uuid.UUID) string { return proto.ShortID(env.String(), 12) }
func partID(svc uuid.UUID) string { return proto.ShortID(svc.String(), 8) }

// serverVolume is a volume a copy of an app keeps on its server.
type serverVolume struct {
	What string `json:"what"` // what the part calls it
	Part string `json:"part"` // the parts that keep it
	Name string `json:"name"` // what the server calls it
}

// volumesOf are the volumes of a copy's parts, each once.
func volumesOf(svcs []services.Service) []serverVolume {
	out := []serverVolume{}
	for _, s := range svcs {
		for _, st := range []*services.Settings{s.LiveSettings, &s.Settings} {
			if st == nil {
				continue
			}
			for _, v := range st.Volumes {
				name := deploys.PartVolume(s.EnvironmentID, v)
				if i := slices.IndexFunc(out, func(x serverVolume) bool { return x.Name == name }); i >= 0 {
					if !slices.Contains(strings.Split(out[i].Part, ", "), s.Name) {
						out[i].Part += ", " + s.Name
					}
					continue
				}
				what := v.Name
				if v.Adopted {
					what = v.Path
				}
				out = append(out, serverVolume{What: what, Part: s.Name, Name: name})
			}
		}
	}
	return out
}

// onServer lists what one copy of an app has on its server, by the names the
// server uses: its running copies, its files and data, and its network. Sizes
// are the disk page's, read apart.
func (s *server) onServer(w http.ResponseWriter, r *http.Request) {
	ctx, ws := r.Context(), workspaceFrom(r)
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		WriteError(w, errNotFound, s.Logf)
		return
	}
	env, err := projects.GetEnvironment(ctx, s.Pool, actorFrom(r), ws, id)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	svcs, err := services.InEnvironment(ctx, s.Pool, ws, id)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	type part struct {
		ID   uuid.UUID `json:"id"`
		Name string    `json:"name"`
		Code string    `json:"code"`
	}
	type running struct {
		Part  string `json:"part"`
		Name  string `json:"name"`
		State string `json:"state"`
	}
	parts, copies := []part{}, []running{}
	names := map[string]string{}
	for _, x := range svcs {
		parts = append(parts, part{x.ID, x.Name, partID(x.ID)})
		names[x.ID.String()] = x.Name
	}
	known := false
	if s.Engine != nil {
		act, ok := s.Engine.Actual(env.ServerID)
		known = ok
		for _, a := range act.Services {
			if names[a.ID] == "" {
				continue
			}
			for _, c := range a.Containers {
				copies = append(copies, running{names[a.ID], c.Name, c.State})
			}
		}
	}
	slices.SortFunc(copies, func(a, b running) int { return strings.Compare(a.Part+a.Name, b.Part+b.Name) })
	writeJSON(w, 200, map[string]any{"id": copyID(id), "parts": parts, "copies": copies, "copiesKnown": known,
		"volumes": volumesOf(svcs), "network": deploys.NetworkName(id)})
}

// idLike is what may be an ID, or a name a server uses: nothing else is
// looked up as one.
var idLike = regexp.MustCompile(`^[a-z0-9][a-z0-9_.-]{3,}$`)

// pieceOf reports whether q, in small letters, is an ID or a piece of one.
var pieceOf = regexp.MustCompile(`^[0-9a-f]{4,12}$`)

// byID finds apps, parts, volumes and deleted apps by an ID, a piece of one
// (four letters or more), or a name met on a server. Only what the person may
// see: where holds their environments. A deleted app is named to those who
// see every app.
func (s *server) byID(ctx context.Context, ws uuid.UUID, q string, where map[uuid.UUID]envPlace, all, setup bool) (searchGroup, error) {
	g := searchGroup{Kind: "ids", Items: []searchItem{}}
	q = strings.ToLower(q)
	if !idLike.MatchString(q) || !pieceOf.MatchString(q) && !strings.HasPrefix(q, "ss-") {
		return g, nil
	}
	add := func(it searchItem) {
		g.Total++
		if len(g.Items) < 2*searchEach {
			g.Items = append(g.Items, it)
		}
	}
	base := "/w/" + ws.String()
	to := func(env uuid.UUID, part, shows string) string {
		at := where[env]
		v := url.Values{"env": {at.envNm}}
		p := base + "/projects/" + at.projectID.String()
		if setup { // a viewer has no Settings: the app's Overview
			p += "/settings"
			if part != "" {
				v.Set("part", part)
			}
			if shows != "" {
				v.Set("onserver", shows)
			}
		}
		return p + "?" + v.Encode()
	}
	name := func(env uuid.UUID) string {
		if at := where[env]; !at.production {
			return at.project + " (" + at.envNm + ")"
		}
		return where[env].project
	}
	ids := make([]uuid.UUID, 0, len(where))
	for id := range where {
		ids = append(ids, id)
	}
	slices.SortFunc(ids, func(a, b uuid.UUID) int { return strings.Compare(name(a), name(b)) })
	rows, err := s.Pool.Query(ctx, `select id, environment_id, name, status, settings, live_settings from services
		where workspace_id = $1 and environment_id = any($2) and restore_of is null order by name`, ws, ids)
	if err != nil {
		return g, err
	}
	svcs := map[uuid.UUID][]services.Service{}
	for rows.Next() {
		var x services.Service
		if err := rows.Scan(&x.ID, &x.EnvironmentID, &x.Name, &x.Status, &x.Settings, &x.LiveSettings); err != nil {
			rows.Close()
			return g, err
		}
		svcs[x.EnvironmentID] = append(svcs[x.EnvironmentID], x)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return g, err
	}
	for _, env := range ids {
		code := copyID(env)
		if strings.Contains(code, q) || strings.HasPrefix(q, "ss-env-") && strings.Contains(deploys.NetworkName(env), q) {
			add(searchItem{ID: env.String(), Label: name(env), Hint: "App · " + code, To: to(env, "", "")})
		}
		for _, v := range volumesOf(svcs[env]) {
			if strings.HasPrefix(q, "ss-vol-") && strings.Contains(strings.ToLower(v.Name), q) {
				add(searchItem{ID: v.Name, Label: name(env) + ", " + v.What, Hint: v.Name, To: to(env, "", v.Name)})
			}
		}
		for _, x := range svcs[env] {
			p := partID(x.ID)
			// A running copy's name is the part's ID, its version and a number.
			if strings.Contains(p, q) || strings.HasPrefix(q, "ss-"+p) {
				add(searchItem{ID: x.ID.String(), Label: name(env) + ", " + x.Name, Hint: "Part · " + p, State: x.Status, To: to(env, x.ID.String(), "")})
			}
		}
	}
	if !all {
		return g, nil
	}
	gone, err := s.goneApps(ctx, ws)
	if err != nil {
		return g, err
	}
	for id, was := range gone {
		code := proto.ShortID(id, 12)
		if strings.Contains(code, q) || strings.HasPrefix(q, "ss-vol-"+code) || strings.HasPrefix(q, "ss-env-"+code) {
			add(searchItem{ID: id, Label: was, Hint: "Deleted app · " + code, To: base + "/servers"})
		}
	}
	return g, nil
}
