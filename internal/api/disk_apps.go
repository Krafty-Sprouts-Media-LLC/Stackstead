package api

import (
	"cmp"
	"context"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/diskuse"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// diskThing is one thing that takes room: a volume, or what a part's
// containers wrote outside their volumes.
type diskThing struct {
	Part string `json:"part"`
	What string `json:"what"`
	// Name is what the server calls a volume (#2493); none for files outside them.
	Name  string `json:"name,omitempty"`
	Bytes int64  `json:"bytes"`
	// Grew is since a day, a week and a month before (#2524).
	Grew diskuse.Grew `json:"grew"`
	// Outside is what the part wrote in its container, outside its volumes:
	// it is lost at the next deploy.
	Outside bool `json:"outside,omitempty"`
}

// diskApp is what one copy of an app keeps on a server's disk (#2193). An
// empty Slug is no app of today: what a deleted or moved app left.
type diskApp struct {
	// ID is the copy's own, as its volumes' names carry it (#2493).
	ID   string `json:"id,omitempty"`
	Name string `json:"name"`
	Slug string `json:"slug,omitempty"`
	Env  string `json:"env,omitempty"`
	// Gone: no app here has it any more, so Review offers it (#2491).
	Gone  bool         `json:"gone,omitempty"`
	Bytes int64        `json:"bytes"`
	Grew  diskuse.Grew `json:"grew"`
	Items []diskThing  `json:"items"`
}

// diskApps sorts what the helper measured by app, largest first. Apps a
// person may not see are one line without a name.
func (s *server) diskApps(r *http.Request, serverID uuid.UUID, data []proto.DiskData) ([]diskApp, error) {
	ctx := r.Context()
	all, ids, err := s.visible(r)
	if err != nil {
		return nil, err
	}
	svcs, err := services.OnServer(ctx, s.Pool, serverID)
	if err != nil {
		return nil, err
	}
	byID := map[string]services.Service{}
	parts := map[string][]string{} // volume -> the parts that keep it
	label := map[string]string{}   // volume -> what the parts call it
	for _, x := range svcs {
		byID[x.ID.String()] = x
		for _, st := range []*services.Settings{&x.Settings, x.LiveSettings} {
			if st == nil {
				continue
			}
			for _, v := range st.Volumes {
				name := deploys.PartVolume(x.EnvironmentID, v)
				if !slices.Contains(parts[name], x.Name) {
					parts[name] = append(parts[name], x.Name)
				}
				label[name] = v.Name
				if v.Adopted {
					label[name] = v.Path
				}
			}
		}
	}
	envs, err := s.diskEnvs(ctx, serverID)
	if err != nil {
		return nil, err
	}
	left, err := s.goneApps(ctx, workspaceFrom(r))
	if err != nil {
		return nil, err
	}
	before, err := diskuse.ReadBefore(ctx, s.Pool, serverID, s.Now())
	if err != nil {
		return nil, err
	}
	const gone, hidden, itself = "gone", "hidden", "itself"
	found := map[string]*diskApp{}
	for _, d := range data {
		env, known := envs[d.Environment]
		if x, ok := byID[d.Service]; ok && !known {
			env, known = envs[x.EnvironmentID.String()]
		}
		key := d.Environment
		app := diskApp{ID: proto.ShortID(d.Environment, 12), Name: env.app, Slug: env.slug, Env: env.name}
		thing := diskThing{Name: d.Volume, Bytes: d.Bytes, Grew: before.Of(diskuse.Thing(d), d.Bytes), Outside: d.Service != ""}
		was, named := left[d.Environment]
		switch {
		case deploys.OwnVolume(d.Volume):
			key, app = itself, diskApp{Name: "Stackstead itself"}
		case !known && named && all:
			app = diskApp{ID: app.ID, Name: was, Gone: true}
		case !known:
			key, app = gone, diskApp{Name: "Deleted or moved apps", Gone: true}
		case !all && !slices.Contains(ids, env.project):
			key, app = hidden, diskApp{Name: "Apps you cannot open"}
		}
		switch {
		case key == hidden:
		case d.Service != "":
			thing.Part, thing.What = byID[d.Service].Name, "Files outside its volumes"
		case d.Restore != "":
			thing.Part, thing.What = "A restore’s copy", d.Volume
		case len(parts[d.Volume]) > 0:
			thing.Part, thing.What = strings.Join(parts[d.Volume], ", "), label[d.Volume]
		default:
			thing.What = d.Volume // kept, and no part names it any more
		}
		a := found[key]
		if a == nil {
			app.Items, app.Grew = []diskThing{}, thing.Grew
			a = &app
			found[key] = a
		} else {
			a.Grew = a.Grew.Add(thing.Grew)
		}
		a.Bytes += d.Bytes
		if key != hidden {
			a.Items = append(a.Items, thing)
		}
	}
	out := make([]diskApp, 0, len(found))
	for _, a := range found {
		out = append(out, *a)
	}
	slices.SortFunc(out, func(a, b diskApp) int {
		return cmp.Or(cmp.Compare(b.Bytes, a.Bytes), strings.Compare(a.Name, b.Name))
	})
	return out, nil
}

// goneApps are the names of a workspace's deleted apps' copies, by id, as a
// line says them: "Blog, deleted 20 Dec" (#2491).
func (s *server) goneApps(ctx context.Context, ws uuid.UUID) (map[string]string, error) {
	rows, err := s.Pool.Query(ctx, `select environment_id, app, environment, deleted_at from gone_apps where workspace_id = $1`, ws)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var id uuid.UUID
		var app, env string
		var at time.Time
		if err := rows.Scan(&id, &app, &env, &at); err != nil {
			return nil, err
		}
		if env != "" {
			app += " (" + env + ")"
		}
		out[id.String()] = app + ", deleted " + at.Format("2 Jan")
	}
	return out, rows.Err()
}

type diskEnv struct {
	project         uuid.UUID
	app, slug, name string
}

// diskEnvs are the copies of apps that run on a server, by id.
func (s *server) diskEnvs(ctx context.Context, serverID uuid.UUID) (map[string]diskEnv, error) {
	rows, err := s.Pool.Query(ctx, `select e.id, p.id, p.name, p.slug, case when e.id = p.production_env_id then '' else e.name end
		from environments e join projects p on p.id = e.project_id where e.server_id = $1`, serverID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]diskEnv{}
	for rows.Next() {
		var id uuid.UUID
		var e diskEnv
		if err := rows.Scan(&id, &e.project, &e.app, &e.slug, &e.name); err != nil {
			return nil, err
		}
		out[id.String()] = e
	}
	return out, rows.Err()
}
