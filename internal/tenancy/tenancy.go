// Package tenancy holds people, workspaces, memberships and invites: who belongs
// where, and with which role.
package tenancy

import (
	"errors"

	"github.com/google/uuid"
)

// Role is a person's role inside one workspace.
type Role string

// Workspace roles, from least to most powerful.
const (
	RoleViewer    Role = "viewer"
	RoleDeveloper Role = "developer"
	RoleAdmin     Role = "admin"
	RoleOwner     Role = "owner"
)

var rank = map[Role]int{RoleViewer: 1, RoleDeveloper: 2, RoleAdmin: 3, RoleOwner: 4}

// AtLeast reports whether r is min or more powerful. Unknown roles satisfy nothing.
func (r Role) AtLeast(min Role) bool {
	have, ok := rank[r]
	return ok && have >= rank[min]
}

// Valid reports whether r is one of the four known roles.
func (r Role) Valid() bool { _, ok := rank[r]; return ok }

// User is a person who can sign in.
type User struct {
	ID            uuid.UUID
	Email         string
	TOTPEnabled   bool
	InstanceAdmin bool
	// EmailConfirmed: the person proved the address is theirs (#11). Loaded
	// by UserByID only, so a session's user carries it; other lookups leave it
	// false.
	EmailConfirmed bool
}

// Workspace is a private space for one team or client.
type Workspace struct {
	ID   uuid.UUID
	Name string
	// Slug is its short name in the dashboard's addresses: unique on the
	// installation, kept so by the database (migration 00038).
	Slug string
}

// Membership is a person's place in a workspace.
type Membership struct {
	Workspace Workspace
	Role      Role
}

// WorkspaceSummary is what an instance admin sees about a workspace: its name,
// owners and server count, never what is inside it.
type WorkspaceSummary struct {
	Workspace
	Owners  []string
	Servers int
}

// Errors returned by the store.
var (
	ErrNotFound      = errors.New("not found")
	ErrNotMember     = errors.New("not a member of this workspace")
	ErrEmailTaken    = errors.New("An account with this email already exists. Sign in with it instead.")                      //nolint:staticcheck // user-facing sentence
	ErrInviteInvalid = errors.New("This invite link was already used or has expired. Ask whoever invited you for a new one.") //nolint:staticcheck // user-facing sentence
	// ErrAlreadyMember: invites never change an existing member's role.
	ErrAlreadyMember = errors.New("already a member of this workspace")
	// ErrPasswordRequired: a new account needs a password.
	ErrPasswordRequired = errors.New("a new account needs a password")
)
