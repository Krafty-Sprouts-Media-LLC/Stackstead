package importer

// The actions that start a move (design section 5), owners only: connect to
// Dokploy with an API key, choose the project and the Stackstead server it
// moves to (which gives the SSH line for each Dokploy server it uses),
// confirm each server's host key, and cancel before anything is copied.

import (
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	neturl "net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/importer/dokploy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// MainServerName is how Dokploy's main server is named on screen.
const MainServerName = "Dokploy's main server"

// ServerView is a Dokploy server as the connect step shows it.
type ServerView struct {
	ID      string `json:"id"` // "" for the main server
	Name    string `json:"name"`
	Address string `json:"address"`
}

// ProjectView is a Dokploy project with the servers its services use.
type ProjectView struct {
	ID      string       `json:"id"`
	Name    string       `json:"name"`
	Servers []ServerView `json:"servers"`
}

// HostLines is a Dokploy server with the lines to add and remove the move's key.
type HostLines struct {
	DokployServerID string `json:"dokployServerId"`
	Name            string `json:"name"`
	Address         string `json:"address"`
	AddLine         string `json:"addLine"`
	RemoveLine      string `json:"removeLine"`
}

// checkURL keeps the scheme and host of a Dokploy address.
func checkURL(raw string) (string, error) {
	u, err := neturl.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return "", actions.Invalid("Give Dokploy's address as you open it in a browser, for example https://dokploy.example.com.")
	}
	if u.User != nil {
		return "", actions.Invalid("Leave the login out of the address; the API key is enough.")
	}
	return u.Scheme + "://" + u.Host, nil
}

// reachError says in plain words why Dokploy could not be read; it never
// carries the key.
func reachError(host string, err error) error {
	if errors.Is(err, dokploy.ErrKey) {
		return actions.Invalid("Dokploy refused this API key. Make one in Dokploy under Settings, Profile, API, and paste it whole.")
	}
	var blocked *dokploy.BlockedError
	if errors.As(err, &blocked) {
		who := "A firewall or proxy in front of Dokploy"
		if strings.EqualFold(blocked.Server, "cloudflare") {
			who = "Cloudflare, in front of Dokploy,"
		}
		return actions.Invalid(fmt.Sprintf("%s refused the control server's request (%d) before it reached Dokploy at %s. Allow the control server's address there (a country or bot rule often blocks it), then try again.", who, blocked.Status, host))
	}
	var invalid x509.CertificateInvalidError
	if errors.As(err, &invalid) && invalid.Reason == x509.Expired {
		return actions.Invalid(fmt.Sprintf("Dokploy's certificate for %s expired on %s. Renew it in Dokploy (or put the address behind Cloudflare's proxy), then try again.", host, invalid.Cert.NotAfter.UTC().Format("2 January 2006")))
	}
	var unknown x509.UnknownAuthorityError
	var hostErr x509.HostnameError
	if errors.As(err, &unknown) || errors.As(err, &hostErr) || errors.As(err, &invalid) {
		return actions.Invalid(fmt.Sprintf("Dokploy's certificate for %s is not one the control server can trust. Give Dokploy a valid certificate for that address, then try again.", host))
	}
	return actions.Invalid(fmt.Sprintf("Could not read Dokploy at %s: %v", host, err))
}

// usedServers lists the Dokploy server ids a project's services run on,
// "" (the main server) first.
func usedServers(p dokploy.Project) []string {
	seen := map[string]bool{}
	for _, e := range p.Environments {
		for _, refs := range [][]dokploy.ServiceRef{e.Applications, e.Compose, e.Postgres, e.Mysql, e.Mariadb, e.Mongo, e.Redis, e.Libsql} {
			for _, r := range refs {
				seen[serverOf(r.ServerID)] = true
			}
		}
	}
	out := make([]string, 0, len(seen))
	for id := range seen {
		out = append(out, id)
	}
	slices.Sort(out)
	return out
}

// views names and addresses the servers each project uses.
func views(ctx context.Context, c *dokploy.Client, base string, ps []dokploy.Project) ([]ProjectView, error) {
	remote, err := c.Servers(ctx)
	if err != nil {
		return nil, err
	}
	byID := map[string]dokploy.Server{}
	for _, s := range remote {
		byID[s.ServerID] = s
	}
	mainIP, _ := c.PublicIP(ctx)
	if mainIP == "" {
		u, _ := neturl.Parse(base)
		mainIP = u.Hostname()
	}
	out := make([]ProjectView, 0, len(ps))
	for _, p := range ps {
		v := ProjectView{ID: p.ProjectID, Name: p.Name, Servers: []ServerView{}}
		for _, id := range usedServers(p) {
			if id == "" {
				v.Servers = append(v.Servers, ServerView{ID: "", Name: MainServerName, Address: mainIP})
				continue
			}
			s := byID[id]
			v.Servers = append(v.Servers, ServerView{ID: id, Name: s.Name, Address: s.IPAddress})
		}
		out = append(out, v)
	}
	return out, nil
}

// hostAddress is an address an SSH line may name: an IP or a host name.
var hostAddress = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9.-]{0,251}[A-Za-z0-9])?$`)

func entry(id uuid.UUID, summary string) activity.Entry {
	return activity.Entry{TargetKind: "import_move", TargetID: id.String(), Summary: summary}
}

// RegisterActions adds the import actions to reg.
func RegisterActions(reg *actions.Registry, d Deps) {
	reg.Register(actions.Definition{
		Name: "import.connect", Risk: actions.RiskHigh, MinRole: tenancy.RoleOwner,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct{ URL, APIKey string }
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			base, err := checkURL(in.URL)
			if err != nil {
				return actions.Result{}, err
			}
			key := strings.TrimSpace(in.APIKey)
			if key == "" {
				return actions.Result{}, actions.Invalid("Paste a Dokploy API key.")
			}
			cl := &dokploy.Client{BaseURL: base, APIKey: key, HTTP: d.client()}
			host := strings.TrimPrefix(strings.TrimPrefix(base, "https://"), "http://")
			version, err := cl.Version(ctx)
			if err != nil {
				return actions.Result{}, reachError(host, err)
			}
			ps, err := cl.Projects(ctx)
			if err != nil {
				return actions.Result{}, reachError(host, err)
			}
			// A Dokploy from before environments lists its projects without
			// them: nothing could be moved, so say so (#606).
			if len(ps) > 0 && !slices.ContainsFunc(ps, func(p dokploy.Project) bool { return len(p.Environments) > 0 }) {
				return actions.Result{}, actions.Invalid("This Dokploy (" + version + ") lists its projects without environments, which Stackstead needs to read them. Update Dokploy, then connect again.")
			}
			pv, err := views(ctx, cl, base, ps)
			if err != nil {
				return actions.Result{}, reachError(host, err)
			}
			id := uuid.Must(uuid.NewV7())
			private, public, err := NewKeyPair(id)
			if err != nil {
				return actions.Result{}, err
			}
			apiSealed, err := d.Box.Seal([]byte(key), apiAAD(id))
			if err != nil {
				return actions.Result{}, err
			}
			privSealed, err := d.Box.Seal(private, keyAAD(id))
			if err != nil {
				return actions.Result{}, err
			}
			var by *uuid.UUID
			if c.Actor.UserID != uuid.Nil {
				by = &c.Actor.UserID
			}
			if _, err := tx.Exec(ctx, `insert into import_moves (id, workspace_id, created_by, dokploy_url, api_key_sealed, ssh_private_sealed, ssh_public, dokploy_version)
				values ($1, $2, $3, $4, $5, $6, $7, $8)`, id, c.WorkspaceID, by, base, apiSealed, privSealed, public, version); err != nil {
				return actions.Result{}, err
			}
			return actions.Result{
				Output:   map[string]any{"id": id, "version": version, "projects": pv},
				Activity: entry(id, "Connected to Dokploy "+version+" at "+host),
			}, nil
		},
	})

	reg.Register(actions.Definition{
		Name: "import.choose", Risk: actions.RiskMedium, MinRole: tenancy.RoleOwner,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				ID               uuid.UUID
				DokployProjectID string
				TargetServerID   uuid.UUID
				ProjectName      string
				// Addresses corrects a Dokploy server's address, by its id
				// ("" for the main server).
				Addresses map[string]string
				// IntoProjectID fills an app Add an app made instead of
				// making a project: the target is that app's server.
				IntoProjectID *uuid.UUID
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			m, err := GetMove(ctx, tx, c.WorkspaceID, in.ID)
			if err != nil {
				return actions.Result{}, err
			}
			if m.State != StateConnected && m.State != StatePlanned || m.ProjectID != nil {
				return actions.Result{}, actions.Invalid("This move has its project already; its project and server cannot change now.")
			}
			if in.IntoProjectID != nil {
				if in.TargetServerID, err = intoTarget(ctx, tx, c.WorkspaceID, *in.IntoProjectID, in.TargetServerID); err != nil {
					return actions.Result{}, err
				}
			}
			var target *string
			err = tx.QueryRow(ctx, `select public_ip from servers where id = $1 and workspace_id = $2`, in.TargetServerID, c.WorkspaceID).Scan(&target)
			if errors.Is(err, pgx.ErrNoRows) {
				return actions.Result{}, projects.ErrNotFound
			} else if err != nil {
				return actions.Result{}, err
			}
			if d.MayDeployServer != nil {
				if err := d.MayDeployServer(ctx, tx, in.TargetServerID); err != nil {
					return actions.Result{}, err
				}
			}
			if target == nil || net.ParseIP(*target) == nil {
				return actions.Result{}, actions.Invalid("That server's public address is not known yet. Wait until its helper has connected, then try again.")
			}
			cl, err := d.Dokploy(m)
			if err != nil {
				return actions.Result{}, err
			}
			ps, err := cl.Projects(ctx)
			if err != nil {
				return actions.Result{}, reachError(m.DokployURL, err)
			}
			i := slices.IndexFunc(ps, func(p dokploy.Project) bool { return p.ProjectID == in.DokployProjectID })
			if i < 0 {
				return actions.Result{}, actions.Invalid("That Dokploy project is not there any more. Connect again to see the current list.")
			}
			pv, err := views(ctx, cl, m.DokployURL, ps[i:i+1])
			if err != nil {
				return actions.Result{}, reachError(m.DokployURL, err)
			}
			name := strings.TrimSpace(in.ProjectName)
			if name == "" {
				name = ps[i].Name
			}
			if _, err := tx.Exec(ctx, `delete from import_hosts where move_id = $1`, m.ID); err != nil {
				return actions.Result{}, err
			}
			var lines []HostLines
			for _, s := range pv[0].Servers {
				addr := s.Address
				if a, ok := in.Addresses[s.ID]; ok {
					addr = strings.TrimSpace(a)
				}
				if !hostAddress.MatchString(addr) {
					return actions.Result{}, actions.Invalid("Give the address of " + s.Name + " as an IP address or a host name.")
				}
				if addr == *target {
					return actions.Result{}, actions.Invalid("The server you move to cannot be a Dokploy server. Choose a fresh Stackstead server.")
				}
				port := 22
				if s.ID != "" {
					if rs, err := cl.Servers(ctx); err == nil {
						for _, r := range rs {
							if r.ServerID == s.ID && r.Port > 0 {
								port = r.Port
							}
						}
					}
				}
				if _, err := tx.Exec(ctx, `insert into import_hosts (move_id, dokploy_server_id, name, address, port) values ($1, $2, $3, $4, $5)`,
					m.ID, s.ID, s.Name, addr, port); err != nil {
					return actions.Result{}, err
				}
				lines = append(lines, HostLines{DokployServerID: s.ID, Name: s.Name, Address: addr,
					AddLine: AddLine(m.ID, *target, m.SSHPublic), RemoveLine: RemoveLine(m.ID)})
			}
			if _, err := tx.Exec(ctx, `update import_moves set dokploy_project_id = $2, project_name = $3, target_server_id = $4, into_project_id = $5, state = 'planned' where id = $1`,
				m.ID, ps[i].ProjectID, name, in.TargetServerID, in.IntoProjectID); err != nil {
				return actions.Result{}, err
			}
			return actions.Result{
				Output:   map[string]any{"hosts": lines},
				Activity: entry(m.ID, "Chose the Dokploy project "+ps[i].Name+" to move"),
			}, nil
		},
	})

	reg.Register(actions.Definition{
		Name: "import.confirm_host", Risk: actions.RiskHigh, MinRole: tenancy.RoleOwner,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				ID              uuid.UUID
				DokployServerID string
				Fingerprint     string
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			m, err := GetMove(ctx, tx, c.WorkspaceID, in.ID)
			if err != nil {
				return actions.Result{}, err
			}
			var name string
			var read *string
			err = tx.QueryRow(ctx, `select name, fingerprint from import_hosts where move_id = $1 and dokploy_server_id = $2`, m.ID, in.DokployServerID).Scan(&name, &read)
			if errors.Is(err, pgx.ErrNoRows) {
				return actions.Result{}, projects.ErrNotFound
			} else if err != nil {
				return actions.Result{}, err
			}
			if read == nil {
				return actions.Result{}, actions.Invalid("Stackstead has not read " + name + "'s host key yet. Add the line on that server, then check again.")
			}
			if strings.TrimSpace(in.Fingerprint) != *read {
				return actions.Result{}, actions.Invalid("That is not the host key Stackstead read from " + name + ". Do not confirm it: check you added the line on the right server.")
			}
			if _, err := tx.Exec(ctx, `update import_hosts set confirmed_at = now() where move_id = $1 and dokploy_server_id = $2`, m.ID, in.DokployServerID); err != nil {
				return actions.Result{}, err
			}
			return actions.Result{Output: map[string]any{"confirmed": true}, Activity: entry(m.ID, "Confirmed the host key of "+name+" ("+*read+")")}, nil
		},
	})

	reg.Register(actions.Definition{
		Name: "import.cancel", Risk: actions.RiskMedium, MinRole: tenancy.RoleOwner,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct{ ID uuid.UUID }
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			m, err := GetMove(ctx, tx, c.WorkspaceID, in.ID)
			if err != nil {
				return actions.Result{}, err
			}
			var copied bool
			if err := tx.QueryRow(ctx, `select exists (select 1 from import_items where move_id = $1 and state not in ('planned', 'stays'))`, m.ID).Scan(&copied); err != nil {
				return actions.Result{}, err
			}
			if copied || (m.State != StateConnected && m.State != StatePlanned) {
				return actions.Result{}, actions.Invalid("Copying has started, so this move cannot be cancelled. Finish it instead.")
			}
			if _, err := tx.Exec(ctx, `update import_moves set api_key_sealed = null, ssh_private_sealed = null, state = 'cancelled', finished_at = now() where id = $1`, m.ID); err != nil {
				return actions.Result{}, err
			}
			if _, err := tx.Exec(ctx, `update import_items set secrets_sealed = null where move_id = $1`, m.ID); err != nil {
				return actions.Result{}, err
			}
			hosts, err := Hosts(ctx, tx, m.ID)
			if err != nil {
				return actions.Result{}, err
			}
			var lines []HostLines
			for _, h := range hosts {
				lines = append(lines, HostLines{DokployServerID: h.DokployServerID, Name: h.Name, Address: h.Address, RemoveLine: RemoveLine(m.ID)})
			}
			return actions.Result{
				Output:   map[string]any{"cancelled": true, "hosts": lines},
				Activity: entry(m.ID, "Cancelled the move from Dokploy; its keys are forgotten"),
			}, nil
		},
	})

	reg.Register(actions.Definition{
		Name: "import.plan", Risk: actions.RiskLow, MinRole: tenancy.RoleOwner,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct{ ID uuid.UUID }
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			m, rep, err := d.mapMove(ctx, tx, c, in.ID)
			if err != nil {
				return actions.Result{}, err
			}
			// A move already paired with its app keeps its pairings: reading
			// the report again would wipe them.
			if m.IntoProjectID != nil && m.ProjectID != nil {
				return actions.Result{}, actions.Invalid("This move is paired with its app already. Copy it, or pair again from the start.")
			}
			if err := storeReport(ctx, tx, d.Box, m.ID, rep); err != nil {
				return actions.Result{}, err
			}
			view := make([]map[string]any, 0, len(rep.Items))
			for _, it := range rep.Items {
				view = append(view, map[string]any{"key": it.Key, "kind": it.Kind, "name": it.Name, "grade": it.Grade, "note": it.Note,
					"sizeBytes": it.SizeBytes, "becomes": it.Becomes.Kind})
			}
			out := map[string]any{"items": view, "environments": rep.Environments}
			if m.IntoProjectID != nil {
				parts, err := AppParts(ctx, tx, c.WorkspaceID, *m.IntoProjectID)
				if err != nil {
					return actions.Result{}, err
				}
				out["parts"], out["pairings"] = parts, Match(rep, parts)
				// Names only, never values (#440).
				if out["missingVariables"], err = MissingVariables(ctx, tx, d.Automatic, c.WorkspaceID, *m.IntoProjectID, rep); err != nil {
					return actions.Result{}, err
				}
			}
			return actions.Result{Output: out,
				Activity: entry(m.ID, fmt.Sprintf("Read the Dokploy project: %d items", len(rep.Items)))}, nil
		},
	})

	reg.Register(actions.Definition{
		Name: "import.attach", Risk: actions.RiskMedium, MinRole: tenancy.RoleOwner,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				ID       uuid.UUID
				Pairings map[string]string
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			m, rep, err := d.mapMove(ctx, tx, c, in.ID)
			if err != nil {
				return actions.Result{}, err
			}
			// Pairing again is allowed until something is copied.
			var copied bool
			if err := tx.QueryRow(ctx, `select exists (select 1 from import_items where move_id = $1 and state not in ('planned', 'stays'))`, m.ID).Scan(&copied); err != nil {
				return actions.Result{}, err
			}
			if copied {
				return actions.Result{}, actions.Invalid("This move has started copying into its app; its pairings cannot change now.")
			}
			var missing []string
			if m.IntoProjectID != nil {
				if missing, err = MissingVariables(ctx, tx, d.Automatic, c.WorkspaceID, *m.IntoProjectID, rep); err != nil {
					return actions.Result{}, err
				}
			}
			if err := attachTo(ctx, tx, d.Box, m, rep, in.Pairings, missing); err != nil {
				return actions.Result{}, err
			}
			return actions.Result{Output: map[string]any{"projectId": m.IntoProjectID},
				Activity: entry(m.ID, fmt.Sprintf("Paired %d Dokploy items with the app's parts", len(in.Pairings)))}, nil
		},
	})

	reg.Register(actions.Definition{
		Name: "import.build", Risk: actions.RiskMedium, MinRole: tenancy.RoleOwner,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				ID      uuid.UUID
				Targets map[string]uuid.UUID
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			m, rep, err := d.mapMove(ctx, tx, c, in.ID)
			if err != nil {
				return actions.Result{}, err
			}
			if m.ProjectID != nil {
				return actions.Result{}, actions.Invalid("This move's project is already made.")
			}
			if m.IntoProjectID != nil {
				return actions.Result{}, actions.Invalid("This move fills an app; pair its items with the app's parts instead.")
			}
			if err := d.mayTarget(ctx, tx, m); err != nil {
				return actions.Result{}, err
			}
			if err := storeReport(ctx, tx, d.Box, m.ID, rep); err != nil {
				return actions.Result{}, err
			}
			project, err := build(ctx, tx, d, c, m, rep, in.Targets)
			if err != nil {
				return actions.Result{}, err
			}
			return actions.Result{Output: map[string]any{"projectId": project},
				Activity: entry(m.ID, "Made the project "+*m.ProjectName+" from Dokploy, staged and not deployed")}, nil
		},
	})

	reg.Register(actions.Definition{
		Name: "import.copy", Risk: actions.RiskMedium, MinRole: tenancy.RoleOwner,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				ID      uuid.UUID
				ItemIDs []uuid.UUID
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			m, err := GetMove(ctx, tx, c.WorkspaceID, in.ID)
			if err != nil {
				return actions.Result{}, err
			}
			if m.ProjectID == nil || (m.State != StatePlanned && m.State != StateCopying) {
				return actions.Result{}, actions.Invalid("Make the project first, then copy.")
			}
			if err := d.mayTarget(ctx, tx, m); err != nil {
				return actions.Result{}, err
			}
			if d.Runner == nil {
				return actions.Result{}, actions.Invalid("This control server cannot copy moves.")
			}
			if d.Runner.Busy(c.WorkspaceID) {
				return actions.Result{}, errBusy
			}
			if _, err := tx.Exec(ctx, `update import_moves set state = 'copying', error = '' where id = $1`, m.ID); err != nil {
				return actions.Result{}, err
			}
			ws := c.WorkspaceID
			return actions.Result{
				Output:   map[string]any{"copying": true},
				Activity: entry(m.ID, "Started copying from Dokploy"),
				AfterCommit: func() {
					go func() {
						if err := d.Runner.Copy(context.Background(), ws, m.ID, in.ItemIDs); err != nil {
							d.Runner.logf("import: copying move %s: %v", m.ID, err)
						}
					}()
				},
			}, nil
		},
	})

	reg.Register(actions.Definition{
		Name: "import.switch", Risk: actions.RiskHigh, MinRole: tenancy.RoleOwner,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				ID      uuid.UUID
				ItemIDs []uuid.UUID
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			m, err := GetMove(ctx, tx, c.WorkspaceID, in.ID)
			if err != nil {
				return actions.Result{}, err
			}
			if m.State != StateCopying || d.Runner == nil || len(in.ItemIDs) == 0 {
				return actions.Result{}, actions.Invalid("Copy the move first, then choose what to switch.")
			}
			// Asked again here too (#1649 review): the switch stops the apps on
			// Dokploy and copies the last changes onto the server.
			if err := d.mayTarget(ctx, tx, m); err != nil {
				return actions.Result{}, err
			}
			if d.Runner.Busy(c.WorkspaceID) {
				return actions.Result{}, errBusy
			}
			ws := c.WorkspaceID
			return actions.Result{
				Output:   map[string]any{"switching": len(in.ItemIDs)},
				Activity: entry(m.ID, fmt.Sprintf("Started switching %d services from Dokploy", len(in.ItemIDs))),
				AfterCommit: func() {
					go func() {
						if err := d.Runner.Switch(context.Background(), ws, m.ID, in.ItemIDs); err != nil {
							d.Runner.logf("import: switching move %s: %v", m.ID, err)
						}
					}()
				},
			}, nil
		},
	})

	reg.Register(actions.Definition{
		Name: "import.start_on_dokploy", Risk: actions.RiskHigh, MinRole: tenancy.RoleOwner,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct{ ID, ItemID uuid.UUID }
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			m, err := GetMove(ctx, tx, c.WorkspaceID, in.ID)
			if err != nil {
				return actions.Result{}, err
			}
			items, err := loadItems(ctx, tx, nil, m.ID)
			if err != nil {
				return actions.Result{}, err
			}
			i := slices.IndexFunc(items, func(it storedItem) bool { return it.ID == in.ItemID })
			if i < 0 {
				return actions.Result{}, projects.ErrNotFound
			}
			if items[i].State != "failed" {
				return actions.Result{}, actions.Invalid("Only a service whose switch failed is started on Dokploy again; " + items[i].Name + " is " + items[i].State + ".")
			}
			cl, err := d.Dokploy(m)
			if err != nil {
				return actions.Result{}, err
			}
			if err := StartOnDokploy(ctx, cl, items[i]); err != nil {
				return actions.Result{}, reachError(m.DokployURL, err)
			}
			if _, err := tx.Exec(ctx, `update import_items set state = 'stays', detail = 'Started on Dokploy again; it stays there.' where id = $1`, items[i].ID); err != nil {
				return actions.Result{}, err
			}
			// Its schedules run inside it on Dokploy, so they stay with it: the
			// move waited for them for ever (#2302).
			for _, sch := range items {
				if sch.Becomes.Kind != "scheduled" || sch.Becomes.Of != items[i].DokployID || sch.State == "switched" {
					continue
				}
				if _, err := tx.Exec(ctx, `update import_items set state = 'stays', detail = $2 where id = $1`, sch.ID,
					"It runs in "+items[i].Name+", which stays on Dokploy."); err != nil {
					return actions.Result{}, err
				}
			}
			return actions.Result{Output: map[string]any{"started": true}, Activity: entry(m.ID, "Started "+items[i].Name+" on Dokploy again")}, nil
		},
	})

	reg.Register(actions.Definition{
		Name: "import.finish", Risk: actions.RiskHigh, MinRole: tenancy.RoleOwner,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct{ ID uuid.UUID }
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			m, err := GetMove(ctx, tx, c.WorkspaceID, in.ID)
			if err != nil {
				return actions.Result{}, err
			}
			return finish(ctx, tx, d, m)
		},
	})
}

// mapMove reads the chosen Dokploy project and maps it.
func (d Deps) mapMove(ctx context.Context, tx pgx.Tx, c actions.Call, id uuid.UUID) (Move, Report, error) {
	m, err := GetMove(ctx, tx, c.WorkspaceID, id)
	if err != nil {
		return m, Report{}, err
	}
	if m.State != StatePlanned || m.DokployProjectID == nil {
		return m, Report{}, actions.Invalid("Choose the Dokploy project and the server first.")
	}
	cl, err := d.Dokploy(m)
	if err != nil {
		return m, Report{}, err
	}
	ps, err := cl.Projects(ctx)
	if err != nil {
		return m, Report{}, reachError(m.DokployURL, err)
	}
	i := slices.IndexFunc(ps, func(p dokploy.Project) bool { return p.ProjectID == *m.DokployProjectID })
	if i < 0 {
		return m, Report{}, actions.Invalid("That Dokploy project is not there any more.")
	}
	det, err := FetchDetails(ctx, cl, ps[i])
	if err != nil {
		return m, Report{}, reachError(m.DokployURL, err)
	}
	rep, err := Map(ps[i], det)
	return m, rep, err
}

// mayTarget asks again, as the build, each copy and the switch start, whether the
// move's server takes apps (#1462 review): it was asked when the server was
// chosen, but an instance admin may have taken apps off that machine since,
// and nothing is copied or built there then.
func (d Deps) mayTarget(ctx context.Context, tx pgx.Tx, m Move) error {
	if d.MayDeployServer == nil || m.TargetServerID == nil {
		return nil
	}
	return d.MayDeployServer(ctx, tx, *m.TargetServerID)
}
