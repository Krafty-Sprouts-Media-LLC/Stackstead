// Each linked app's own PostgreSQL user (Phase 9 database tools, design
// 5.4): a helper job that makes, puts back or removes one user in a
// database (as the database's owner user, inside its container), or proves
// that an app can sign in with it from the app's own private network. The
// password travels only in this job, to the helper, and is never logged.
package proto

// JobDBUser makes, removes or proves an app's database user.
const JobDBUser JobKind = "dbUser"

// What a JobDBUser does.
const (
	DBUserMake   = "make"   // a new user; Taken when the name is already used
	DBUserEnsure = "ensure" // the user as it should be: made again, or its password set
	DBUserDrop   = "drop"   // its sessions ended, anything it owns given to the owner, then removed
	DBUserProve  = "prove"  // signs in with it from the app's private network
	// DBUserProveCopy signs in with it to a restore's copy, from a
	// short-lived container on the copy's network, and writes as the data
	// role in a transaction it rolls back (a move's step 6, #546). No app
	// needs to run there. Only a helper with HelperCaps.MoveRestore does it.
	DBUserProveCopy = "proveCopy"
)

// DBUserJob is a JobDBUser's work.
type DBUserJob struct {
	Database DBRef  `json:"database"`
	Op       string `json:"op"`
	User     string `json:"user"`
	Password string `json:"password,omitempty"` // make, ensure, prove
	// AppID is the app that signs in (prove): the helper uses its network.
	AppID string `json:"appId,omitempty"`
	// Host is the database's name on the app's network (prove).
	Host string `json:"host,omitempty"`
	// Databases are the databases a MariaDB or MySQL user is granted on
	// (make, ensure), each made when missing; the first is the one it signs
	// in to (prove). PostgreSQL ignores them (#96).
	Databases []string `json:"databases,omitempty"`
	// KeptDatabases says the databases already hold the app's data on
	// purpose (a deleted app's revive, an import): a make grants on them as
	// they are, and takes back a user Stackstead locked there. Otherwise a
	// make's databases must be new: one already there is a taken name,
	// never granted (#96 review).
	KeptDatabases bool `json:"keptDatabases,omitempty"`
}

// DBUserResult is a JobDBUser's answer: Taken when make found the name
// used; Error the database's or psql's own words when it failed.
type DBUserResult struct {
	Taken bool   `json:"taken,omitempty"`
	Error string `json:"error,omitempty"`
	// Starting means PostgreSQL was not taking connections yet (a first start
	// or a restart), so nothing was tried: not a failure of the user (#909).
	Starting bool `json:"starting,omitempty"`
}

// JobDBMake makes another database in a running PostgreSQL part (#733),
// owned by its data role like the main one, so each part's own user works
// in it. Making one that is there already does nothing.
const JobDBMake JobKind = "dbMake"

// DBMakeJob is a JobDBMake's work: Name, beside Database's own.
type DBMakeJob struct {
	Database DBRef  `json:"database"`
	Name     string `json:"name"`
}

// DBUserAppNotOnServer is what a proof says when the app is not in the
// helper's desired list yet, so it has no private network to sign in from.
// It says the user could not be tested, not that it is broken: the control
// server trusts such a user for a deploy (#1867).
const DBUserAppNotOnServer = "The app is not on this server yet, so it could not sign in. It is tried again after its deploy."
