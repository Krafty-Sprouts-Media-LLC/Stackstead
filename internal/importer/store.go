package importer

// The stored state of a move (migration 00030): the move itself and the
// Dokploy servers it reads from.

import (
	"context"
	"errors"
	"net"
	"net/http"
	"syscall"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	dbq "github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/importer/dokploy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/notify"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
)

// Move states.
const (
	StateConnected = "connected"
	StatePlanned   = "planned"
	StateCopying   = "copying"
	StateDone      = "done"
	StateFinished  = "finished"
	StateCancelled = "cancelled"
)

// Move is one move from Dokploy.
type Move struct {
	ID               uuid.UUID
	WorkspaceID      uuid.UUID
	DokployURL       string
	APIKeySealed     []byte
	SSHPrivateSealed []byte
	SSHPublic        string
	DokployVersion   string
	DokployProjectID *string
	ProjectName      *string
	ProjectID        *uuid.UUID
	TargetServerID   *uuid.UUID
	State            string
	CreatedAt        time.Time
	// IntoProjectID is the app (made by Add an app) the move fills, when
	// it fills one instead of making a project of its own.
	IntoProjectID *uuid.UUID
	// Error is why the last copy could not start (#2299).
	Error string
}

// Host is a Dokploy server a move reads from; DokployServerID is "" for
// Dokploy's main server.
type Host struct {
	DokployServerID string
	Name            string
	Address         string
	Port            int
	Fingerprint     *string
	ConfirmedAt     *time.Time
}

const moveCols = `id, workspace_id, dokploy_url, api_key_sealed, ssh_private_sealed, ssh_public, dokploy_version,
	dokploy_project_id, project_name, project_id, target_server_id, state, created_at, into_project_id, error`

// GetMove reads a move of the workspace; another workspace's is not found.
func GetMove(ctx context.Context, q dbq.Querier, wsID, id uuid.UUID) (Move, error) {
	var m Move
	err := q.QueryRow(ctx, `select `+moveCols+` from import_moves where id = $1 and workspace_id = $2`, id, wsID).Scan(
		&m.ID, &m.WorkspaceID, &m.DokployURL, &m.APIKeySealed, &m.SSHPrivateSealed, &m.SSHPublic, &m.DokployVersion,
		&m.DokployProjectID, &m.ProjectName, &m.ProjectID, &m.TargetServerID, &m.State, &m.CreatedAt, &m.IntoProjectID, &m.Error)
	if errors.Is(err, pgx.ErrNoRows) {
		return m, projects.ErrNotFound
	}
	return m, err
}

// Hosts lists a move's Dokploy servers, the main one first.
func Hosts(ctx context.Context, q dbq.Querier, moveID uuid.UUID) ([]Host, error) {
	rows, err := q.Query(ctx, `select dokploy_server_id, name, address, port, fingerprint, confirmed_at
		from import_hosts where move_id = $1 order by dokploy_server_id`, moveID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Host, error) {
		var h Host
		return h, r.Scan(&h.DokployServerID, &h.Name, &h.Address, &h.Port, &h.Fingerprint, &h.ConfirmedAt)
	})
}

// Deps are what the import actions need.
type Deps struct {
	Box *secrets.Box
	// HTTP reaches Dokploy; nil is a client that reaches public addresses
	// only, so an owner cannot point the control server at its own network.
	HTTP *http.Client
	// Runner copies moves (import.copy); nil refuses copying.
	Runner *Runner
	// Automatic gives a part what Stackstead fills in at its deploy, so a
	// move into an app does not name those as missing (#440); nil counts
	// only the variables set on the app.
	Automatic Automatic
	// MayDeployServer refuses a target the apps may not go on: the control
	// server's own machine unless an instance admin allowed it (#1462). It is
	// asked before anything is copied there; nil asks nothing.
	MayDeployServer func(ctx context.Context, q dbq.Querier, server uuid.UUID) error
}

func (d Deps) client() *http.Client {
	if d.HTTP != nil {
		return d.HTTP
	}
	dial := &net.Dialer{Timeout: 10 * time.Second, Control: func(_, address string, _ syscall.RawConn) error {
		host, _, err := net.SplitHostPort(address)
		if err != nil {
			return err
		}
		if ip := net.ParseIP(host); ip == nil || !notify.PublicIP(ip) {
			return errors.New("that address is on a private or local network")
		}
		return nil
	}}
	return &http.Client{Timeout: 30 * time.Second, Transport: &http.Transport{DialContext: dial.DialContext, TLSHandshakeTimeout: 10 * time.Second},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

// apiAAD and keyAAD are the sealing contexts of a move's secrets.
func apiAAD(id uuid.UUID) string { return "import-api:" + id.String() }
func keyAAD(id uuid.UUID) string { return "import-move:" + id.String() }

// Dokploy opens the move's API key and returns a client for its Dokploy.
func (d Deps) Dokploy(m Move) (*dokploy.Client, error) {
	if m.APIKeySealed == nil {
		return nil, errors.New("this move no longer has its Dokploy API key")
	}
	key, err := d.Box.Open(m.APIKeySealed, apiAAD(m.ID))
	if err != nil {
		return nil, err
	}
	return &dokploy.Client{BaseURL: m.DokployURL, APIKey: string(key), HTTP: d.client()}, nil
}
