// Moving an app's environment to another server (#546,
// docs/superpowers/specs/2026-12-03-move-an-app-design.md). This file is
// the check before a move starts: a helper job that looks inside the
// environment's running databases on the server the app runs on, for what
// the quiet time could not stop.
package proto

// JobMoveCheck looks inside the databases a move would copy. It only
// reads: every statement it runs is a select.
const JobMoveCheck JobKind = "moveCheck"

// DBUserGive is a JobDBUser that gives everything the user owns, in every
// database of the part, to the data role (the design's "Give them to the
// data role"), one database at a time, in a transaction each.
const DBUserGive = "give"

// MoveCheckJob is a JobMoveCheck's work.
type MoveCheckJob struct {
	Postgres []MoveCheckPG `json:"postgres,omitempty"`
	Redis    []DBRef       `json:"redis,omitempty"`
}

// MoveCheckPG is one PostgreSQL part, with its parts' own users.
type MoveCheckPG struct {
	Database DBRef    `json:"database"`
	Users    []string `json:"users,omitempty"`
}

// MoveCheckResult is what a JobMoveCheck found, one entry per part asked.
type MoveCheckResult struct {
	Postgres []MoveCheckPGResult    `json:"postgres,omitempty"`
	Redis    []MoveCheckRedisResult `json:"redis,omitempty"`
}

// MoveCheckPGResult is one PostgreSQL part.
type MoveCheckPGResult struct {
	ServiceID string `json:"serviceId"`
	// Owned is what a part's own user owns, in any database of the part or
	// among the shared objects: its writes could not be stopped.
	Owned []MoveOwned `json:"owned,omitempty"`
	// Definers are the functions that run as their owner (SECURITY
	// DEFINER) owned by the data role or the main user, as
	// "database: signature".
	Definers []string `json:"definers,omitempty"`
	// Outside are the addresses of sessions that log in as the main user
	// from outside the database's container.
	Outside []string `json:"outside,omitempty"`
	// Error is why the part could not be looked at.
	Error string `json:"error,omitempty"`
}

// MoveOwned is one object a part's own user owns.
type MoveOwned struct {
	User     string `json:"user"`
	Database string `json:"database"`
	Object   string `json:"object"` // as PostgreSQL describes it: "table shop.orders"
}

// MoveCheckRedisResult is one Redis-like part.
type MoveCheckRedisResult struct {
	ServiceID string `json:"serviceId"`
	Version   string `json:"version,omitempty"`
	// CanPause is true when it holds writes with CLIENT PAUSE … WRITE:
	// Redis 6.2 or newer, and every Valkey.
	CanPause bool   `json:"canPause"`
	Error    string `json:"error,omitempty"`
}

// ChecksMoves reports whether the helper answers JobMoveCheck and
// DBUserGive (HelperCaps.MoveCheck).
func (h Hello) ChecksMoves() bool { return h.Caps != nil && h.Caps.MoveCheck }
