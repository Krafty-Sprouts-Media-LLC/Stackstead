// Moving an app's environment to another server (#546,
// docs/superpowers/specs/2026-12-03-move-an-app-design.md). This file is
// the check before a move starts: a helper job that looks inside the
// environment's running databases on the server the app runs on, for what
// the quiet time could not stop.
package proto

import "time"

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

// JobMoveQuiet is a move's quiet time on the server the app leaves (A),
// held by A's helper as a lease (the design's "Quiet time"). Op says which
// step of it.
const JobMoveQuiet JobKind = "moveQuiet"

// The steps of a JobMoveQuiet.
const (
	// MoveQuietArm writes the lease to the helper's disk with its undo
	// steps, then makes the environment quiet: its databases' part users
	// lose their writes, PostgreSQL goes read-only, Redis-like parts pause
	// writes, and parts with a volume stop.
	MoveQuietArm = "arm"
	// MoveQuietRenew keeps the lease: the control server sends it every
	// 30 seconds. A lease not renewed for MoveLeaseLate, or past its hard
	// limit, ends by itself until it is disarmed.
	MoveQuietRenew = "renew"
	// MoveQuietStill asks whether A is still quiet, with each Redis-like
	// part's run_id read now and the age of its last pause renewal by the
	// helper's own clock (7b's last check before its transaction).
	MoveQuietStill = "still"
	// MoveQuietDisarm confirms A is still quiet and disarms the lease in
	// one step: from then A stays quiet until the control server ends it.
	MoveQuietDisarm = "disarm"
	// MoveQuietCommit tells the helper 7b's switch is written. The helper
	// writes it to disk before it answers and never undoes after it.
	MoveQuietCommit = "commit"
	// MoveQuietUndo ends the quiet time: every undo step is run and A is
	// writable again. Refused once a commit was acknowledged.
	MoveQuietUndo = "undo"
	// MoveQuietChoose tells the helper the move waits for an owner to keep
	// the copy on the new server, in the dashboard: its own alert then
	// says so, and never asks for "move end" (#1433 review 3).
	MoveQuietChoose = "choose"
)

// The lease's times (the design's "Hard time limit, held as a lease").
const (
	// MoveLeaseLate is how late a renewal may be before an armed lease
	// ends by itself.
	MoveLeaseLate = 2 * time.Minute
	// MoveLeaseMax is the longest hard limit a lease takes.
	MoveLeaseMax = 30 * time.Minute
	// MovePauseGap is the longest a Redis pause renewal may come after the
	// one before (sent to acknowledged) before it counts as a lapse: 5
	// seconds short of the 30-second pause.
	MovePauseGap = 25 * time.Second
)

// MoveQuietJob is a JobMoveQuiet's work. Every step names the move; the
// parts are sent with arm only.
type MoveQuietJob struct {
	MoveID string `json:"moveId"`
	Op     string `json:"op"`
	// App and To name the app and the server it moves to, for the words
	// the helper says by itself.
	App  string `json:"app,omitempty"`
	To   string `json:"to,omitempty"`
	From string `json:"from,omitempty"` // this server's name
	// Telegram are the owners' Telegram channels, sent with arm: the helper
	// tells them itself when Stackstead has not been heard for 10 minutes
	// after the disarm. Kept with the lease, readable by root only, and
	// removed with it.
	Telegram []MoveTelegram `json:"telegram,omitempty"`
	// ForMs is arm's hard limit: the estimate times two, at most
	// MoveLeaseMax.
	ForMs int64 `json:"forMs,omitempty"`
	// Postgres are the PostgreSQL parts with their parts' own users.
	Postgres []MoveCheckPG `json:"postgres,omitempty"`
	// Redis are the Redis-like parts.
	Redis []DBRef `json:"redis,omitempty"`
	// Stop are the parts with a volume, kept stopped for the quiet time.
	Stop []string `json:"stop,omitempty"`
	// Services are every part of the environment on this server: under the
	// lease, user jobs and database changes for them are refused, and after
	// a commit the lease ends once none of them is left.
	Services []string `json:"services,omitempty"`
	// Why is undo's reason, kept with the lease.
	Why string `json:"why,omitempty"`
}

// MoveQuietResult is a JobMoveQuiet's answer.
type MoveQuietResult struct {
	// Quiet is whether A is quiet now, under a lease that has not run out
	// and with no Redis pause lapsed since arm. NotQuiet says why not.
	Quiet    bool   `json:"quiet"`
	NotQuiet string `json:"notQuiet,omitempty"`
	// Disarmed and Committed are the lease's state.
	Disarmed  bool `json:"disarmed,omitempty"`
	Committed bool `json:"committed,omitempty"`
	// Owned is what a part's own user owns, found by arm after the writes
	// were taken away: the arm was undone.
	Owned []MoveOwned `json:"owned,omitempty"`
	// Redis is each Redis-like part's run_id and the age of its last pause
	// renewal (still and disarm).
	Redis []MoveQuietRedis `json:"redis,omitempty"`
	// Undone is undo's answer: every undo step is done. When false the
	// helper goes on with the steps left by itself.
	Undone bool `json:"undone,omitempty"`
	// EndedByHand is when someone ran "move end" on this server for the
	// move, once its lease is over: after the switch, the owner then
	// keeps the copy on the new server (the only choice offered, #1470).
	EndedByHand *time.Time `json:"endedByHand,omitempty"`
}

// MoveQuietRedis is one Redis-like part under the lease.
type MoveQuietRedis struct {
	ServiceID string `json:"serviceId"`
	// RunID is Redis's run_id now; it changes on every restart.
	RunID string `json:"runId"`
	// ArmRunID is the run_id recorded when the pause began.
	ArmRunID string `json:"armRunId"`
	// AgeMs is how long ago Redis acknowledged the last pause, by the
	// helper's own clock.
	AgeMs int64 `json:"ageMs"`
}

// MoveTelegram is one Telegram channel: its bot token and chat.
type MoveTelegram struct {
	Token  string `json:"token"`
	ChatID string `json:"chatId"`
}

// MoveAloneAfter is how long a disarmed lease waits without a word from
// the control server before the helper tells the owners itself, and
// MoveAloneEvery how often it tells them again.
const (
	MoveAloneAfter = 10 * time.Minute
	MoveAloneEvery = time.Hour
)

// MoveLeaseState is the lease a helper holds (Hello.MoveLease), or the one
// it held last, once ended.
type MoveLeaseState struct {
	MoveID string `json:"moveId"`
	// Ended: the lease is over (Why says how: "committed", or why the
	// writes were given back).
	Ended bool `json:"ended,omitempty"`
	// ByHand is when someone ran "move end" on the server (the design's
	// "ended on A by hand").
	ByHand    *time.Time `json:"byHand,omitempty"`
	Disarmed  bool       `json:"disarmed,omitempty"`
	Committed bool       `json:"committed,omitempty"`
	// Ending: the quiet time is being undone (Why says why).
	Ending bool   `json:"ending,omitempty"`
	Why    string `json:"why,omitempty"`
	// Lapse is why A stopped being quiet, when it did.
	Lapse string `json:"lapse,omitempty"`
	// Damaged: the helper found its move record damaged as it started and
	// holds what a move stops until someone runs "move end" on the server
	// (#1397 item 2); the words say why. Shown on the server's page (#1527
	// item 3).
	Damaged string `json:"damaged,omitempty"`
}

// RestoresOver reports whether the helper restores files over a copy's
// volumes (HelperCaps.MoveRestore).
func (h Hello) RestoresOver() bool { return h.Caps != nil && h.Caps.MoveRestore }

// ForwardsMoves reports whether the helper's proxy forwards a route to
// another server (HelperCaps.MoveForward).
func (h Hello) ForwardsMoves() bool { return h.Caps != nil && h.Caps.MoveForward }

// HoldsMoveLeases reports whether the helper answers JobMoveQuiet
// (HelperCaps.MoveLease).
func (h Hello) HoldsMoveLeases() bool { return h.Caps != nil && h.Caps.MoveLease }
