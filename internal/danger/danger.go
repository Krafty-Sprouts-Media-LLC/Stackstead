// Package danger is the terminal's list of commands that nothing undoes
// (Phase 9, design 5.5): deleting a whole volume, the app's folder or every
// file; formatting or writing over a disk; shutting the machine down;
// removing Docker's copies and volumes; SQL that drops or empties tables;
// Redis commands that delete every key. Each entry carries the words the
// person sees in the box.
//
// The helper (the bash hook) and the control server (every other shell)
// both check lines here, so the list lives in one small package with no
// dependencies. It reads a line the way a shell would, closely enough for
// the common mistake: it is a guard, not a wall, and a script or an edited
// line can get past it. The recording still shows what was typed.
package danger

import (
	"fmt"
	"path"
	"regexp"
	"strings"
)

// Clients a terminal can run.
const (
	ClientShell = "shell"
	ClientPsql  = "psql"
	ClientRedis = "redis"
	ClientMySQL = "mysql" // MariaDB's or MySQL's client (#96)
	// ClientClickHouse is ClickHouse's client (#715): SQL, with its own
	// statements that delete data.
	ClientClickHouse = "clickhouse"
)

// Path is a folder that must not be deleted whole: an app's volume, or on
// a server, Docker's and Stackstead's own data.
type Path struct {
	Name string `json:"name"`
	Path string `json:"path"`
	// Size in bytes, when known; 0 leaves it out of the words.
	Size int64 `json:"size,omitempty"`
}

// Context is what a line is checked against.
type Context struct {
	Client  string // ClientShell (or empty), ClientPsql, ClientRedis, ClientMySQL
	Volumes []Path
	AppDir  string // the image's working folder; empty when unknown or "/"
	Server  bool   // a terminal on the server itself
}

// Check reports whether line would do something nothing undoes, and what,
// as the start of a sentence ("This deletes the table users").
func Check(line string, c Context) (what string, ok bool) {
	switch c.Client {
	case ClientPsql, ClientMySQL, ClientClickHouse:
		return checkSQL(line, c)
	case ClientRedis:
		return checkRedis(words(line))
	}
	for _, cmd := range commands(line) {
		if w, ok := checkCommand(cmd, c); ok {
			return w, true
		}
	}
	return "", false
}

// checkCommand checks one simple command, its words unquoted.
func checkCommand(args []string, c Context) (string, bool) {
	args = strip(args)
	if len(args) == 0 {
		return "", false
	}
	name, rest := path.Base(args[0]), args[1:]
	switch {
	case name == "rm":
		return checkRm(rest, c)
	case name == "find":
		return checkFind(rest, c)
	case name == "mkfs" || strings.HasPrefix(name, "mkfs."):
		return "This formats a disk, erasing what is on it", true
	case name == "dd":
		for _, a := range rest {
			if dev, ok := strings.CutPrefix(a, "of=/dev/"); ok && dev != "null" && dev != "zero" && dev != "stdout" {
				return "This writes straight over the disk /dev/" + dev, true
			}
		}
	case name == "shutdown" || name == "reboot" || name == "halt" || name == "poweroff":
		return stopsMachine(c), true
	case name == "systemctl":
		for _, a := range rest {
			switch a {
			case "reboot", "poweroff", "halt", "kexec":
				return stopsMachine(c), true
			}
		}
	case name == "init" || name == "telinit":
		if len(rest) > 0 && (rest[0] == "0" || rest[0] == "6") {
			return stopsMachine(c), true
		}
	case name == "docker":
		return checkDocker(rest)
	case name == "docker-compose":
		return checkCompose(rest)
	case name == "psql":
		for i, a := range rest {
			v, ok := flagValue(rest, i, a, "-c", "--command")
			if ok {
				if w, bad := checkSQL(v, c); bad {
					return w, true
				}
			}
		}
	case name == "mysql" || name == "mariadb":
		for i, a := range rest {
			v, ok := flagValue(rest, i, a, "-e", "--execute")
			if ok {
				if w, bad := checkSQL(v, Context{Client: ClientMySQL}); bad {
					return w, true
				}
			}
		}
	case name == "redis-cli" || name == "valkey-cli": // Valkey's client takes the same options (#864)
		return checkRedis(redisArgs(rest))
	}
	return "", false
}

func stopsMachine(c Context) string {
	if c.Server {
		return "This shuts down or restarts the server, and every app on it"
	}
	return "This shuts down or restarts the machine it runs on"
}

// flagValue reads the value of a flag given as "-c value", "-cvalue",
// "--command value" or "--command=value".
func flagValue(args []string, i int, a, short, long string) (string, bool) {
	switch {
	case a == short || a == long:
		if i+1 < len(args) {
			return args[i+1], true
		}
	case strings.HasPrefix(a, long+"="):
		return a[len(long)+1:], true
	case len(short) == 2 && strings.HasPrefix(a, short) && len(a) > 2 && !strings.HasPrefix(a, "--"):
		return a[2:], true
	}
	return "", false
}

// strip drops what comes before the command itself: variable assignments
// and wrappers such as sudo, env and nohup, with their options.
func strip(args []string) []string {
	takesValue := map[string]map[string]bool{
		"sudo": {"-u": true, "-g": true, "-p": true, "-C": true, "-h": true, "-U": true, "-r": true, "-t": true, "-D": true},
		"doas": {"-u": true, "-C": true},
		"env":  {"-u": true, "-C": true, "-S": true},
		"nice": {"-n": true},
	}
	for len(args) > 0 {
		a := args[0]
		if i := strings.IndexByte(a, '='); i > 0 && isName(a[:i]) {
			args = args[1:]
			continue
		}
		w := path.Base(a)
		switch w {
		case "sudo", "doas", "env", "command", "exec", "nohup", "time", "nice", "builtin", "stdbuf", "ionice":
		default:
			return args
		}
		args = args[1:]
		for len(args) > 0 && strings.HasPrefix(args[0], "-") {
			f := args[0]
			args = args[1:]
			if takesValue[w][f] && len(args) > 0 {
				args = args[1:]
			}
		}
	}
	return args
}

func isName(s string) bool {
	for i, r := range s {
		if r != '_' && (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (i == 0 || r < '0' || r > '9') {
			return false
		}
	}
	return s != ""
}

// checkRm stops a recursive rm of a protected folder.
func checkRm(args []string, c Context) (string, bool) {
	recursive, paths, opts := false, []string(nil), true
	for _, a := range args {
		switch {
		case opts && a == "--":
			opts = false
		case opts && a == "--recursive":
			recursive = true
		case opts && strings.HasPrefix(a, "--"):
		case opts && strings.HasPrefix(a, "-") && len(a) > 1:
			if strings.ContainsAny(a[1:], "rR") {
				recursive = true
			}
		default:
			paths = append(paths, a)
		}
	}
	if !recursive {
		return "", false
	}
	for _, p := range paths {
		if w, ok := protected(p, c); ok {
			return "This deletes " + w, true
		}
	}
	return "", false
}

// checkFind stops find ... -delete (or -exec rm) at a protected folder.
func checkFind(args []string, c Context) (string, bool) {
	var paths []string
	i := 0
	for ; i < len(args); i++ {
		a := args[i]
		if strings.HasPrefix(a, "-") || a == "(" || a == "!" {
			break
		}
		paths = append(paths, a)
	}
	deletes := false
	for j := i; j < len(args); j++ {
		switch args[j] {
		case "-delete":
			deletes = true
		case "-exec", "-execdir", "-ok", "-okdir":
			if j+1 < len(args) && path.Base(args[j+1]) == "rm" {
				deletes = true
			}
		}
	}
	if !deletes {
		return "", false
	}
	for _, p := range paths {
		if w, ok := protected(p, c); ok {
			return "This deletes " + w, true
		}
	}
	return "", false
}

// protected names what deleting p whole would take: every file, the app's
// folder, or a volume. Only absolute paths are checked: the shell's folder
// is not known here.
func protected(p string, c Context) (string, bool) {
	p = strings.TrimSuffix(strings.TrimSuffix(p, "*"), "/.")
	if !strings.HasPrefix(p, "/") {
		return "", false
	}
	p = path.Clean(p)
	if p == "/" {
		if c.Server {
			return "every file on the server it can reach", true
		}
		return "every file in this copy, with its volumes", true
	}
	var parts []string
	if dir := path.Clean("/" + c.AppDir); c.AppDir != "" && dir != "/" && within(p, dir) {
		parts = append(parts, "the app's folder ("+dir+")")
	}
	for _, v := range c.Volumes {
		if v.Path == "" {
			continue
		}
		if within(p, path.Clean(v.Path)) {
			parts = append(parts, volumeWords(v, c))
		}
	}
	if len(parts) == 0 {
		return "", false
	}
	if len(parts) > 1 {
		return parts[0] + ", with " + strings.Join(parts[1:], " and "), true
	}
	return parts[0], true
}

// within reports whether deleting p takes q: p is q or a folder above it.
func within(p, q string) bool {
	return p == q || strings.HasPrefix(q, p+"/")
}

func volumeWords(v Path, c Context) string {
	where := v.Path
	if v.Size > 0 {
		where += ", " + size(v.Size)
	}
	if c.Server {
		return v.Name + " (" + where + ")"
	}
	return "the files in the volume " + v.Name + " (" + where + ")"
}

// size writes bytes for people: 2.3 GB.
func size(b int64) string {
	const k = 1000
	switch {
	case b >= k*k*k*k:
		return fmt.Sprintf("%.1f TB", float64(b)/(k*k*k*k))
	case b >= k*k*k:
		return fmt.Sprintf("%.1f GB", float64(b)/(k*k*k))
	case b >= k*k:
		return fmt.Sprintf("%.1f MB", float64(b)/(k*k))
	case b >= k:
		return fmt.Sprintf("%.1f kB", float64(b)/k)
	}
	return fmt.Sprintf("%d bytes", b)
}

// checkDocker stops removing copies and volumes, and pruning.
func checkDocker(args []string) (string, bool) {
	for len(args) > 0 && strings.HasPrefix(args[0], "-") {
		f := args[0]
		args = args[1:]
		switch f {
		case "-H", "--host", "-c", "--context", "--config", "-l", "--log-level":
			if len(args) > 0 {
				args = args[1:]
			}
		}
	}
	if len(args) == 0 {
		return "", false
	}
	sub := ""
	if len(args) > 1 {
		sub = args[1]
	}
	switch args[0] {
	case "rm":
		return "This removes app copies from Docker, with anything they kept outside a volume", true
	case "container":
		if sub == "rm" || sub == "remove" || sub == "prune" {
			return "This removes app copies from Docker, with anything they kept outside a volume", true
		}
	case "volume":
		if sub == "rm" || sub == "remove" || sub == "prune" {
			return "This deletes Docker volumes and the data in them", true
		}
	case "system":
		if sub == "prune" {
			return "This deletes everything Docker is not using right now", true
		}
	case "compose":
		return checkCompose(args[1:])
	}
	return "", false
}

// checkCompose stops compose down with its volumes.
func checkCompose(args []string) (string, bool) {
	down := false
	for _, a := range args {
		switch {
		case a == "down":
			down = true
		case down && (a == "-v" || a == "--volumes" || a == "--volumes=true"):
			return "This stops the app's copies and deletes their volumes", true
		}
	}
	return "", false
}

var (
	sqlLineComment  = regexp.MustCompile(`--[^\n]*`)
	sqlBlockComment = regexp.MustCompile(`(?s)/\*.*?\*/`)
	sqlString       = regexp.MustCompile(`'(?:[^']|'')*'`)
	sqlDrop         = regexp.MustCompile(`(?is)^DROP\s+(DATABASE|TABLE|SCHEMA)\s+(?:IF\s+EXISTS\s+)?([^\s;,(]+)`)
	sqlTruncate     = regexp.MustCompile(`(?is)^TRUNCATE\s+(?:TABLE\s+)?(?:ONLY\s+)?([^\s;,(]+)`)
	sqlDelete       = regexp.MustCompile(`(?is)^DELETE\s+FROM\s+(?:ONLY\s+)?([^\s;(]+)`)
	sqlUpdate       = regexp.MustCompile(`(?is)^UPDATE\s+(?:ONLY\s+)?([^\s;(]+)\s.*\bSET\b`)
	sqlWhere        = regexp.MustCompile(`(?i)\bWHERE\b`)
	// sqlUser is MariaDB's and MySQL's DROP, ALTER or RENAME USER: each
	// app signs in as its own user, which these remove or change.
	sqlUser = regexp.MustCompile(`(?is)^(DROP|ALTER|RENAME)\s+USER\b`)
)

// checkSQL stops dropping a database, table or schema, emptying a table,
// and DELETE or UPDATE with no WHERE; in MariaDB and MySQL also removing or
// changing a user. In psql and in MariaDB's and MySQL's clients, a line
// starting \! runs a shell command, which is checked as one.
func checkSQL(text string, c Context) (string, bool) {
	for _, line := range strings.Split(text, "\n") {
		if sh, ok := strings.CutPrefix(strings.TrimSpace(line), `\!`); ok {
			sc := c
			sc.Client = ClientShell
			if w, bad := Check(sh, sc); bad {
				return w, true
			}
		}
	}
	text = sqlBlockComment.ReplaceAllString(text, " ")
	text = sqlLineComment.ReplaceAllString(text, " ")
	text = sqlString.ReplaceAllString(text, "''")
	for _, stmt := range strings.Split(text, ";") {
		stmt = strings.TrimSpace(stmt)
		if strings.HasPrefix(stmt, `\`) {
			continue
		}
		if m := sqlDrop.FindStringSubmatch(stmt); m != nil {
			name := unquoteIdent(m[2])
			switch strings.ToUpper(m[1]) {
			case "DATABASE":
				return "This deletes the database " + name, true
			case "TABLE":
				return "This deletes the table " + name + " and every row in it", true
			default:
				return "This deletes the schema " + name, true
			}
		}
		if c.Client == ClientClickHouse {
			if w, bad := checkClickHouse(stmt); bad {
				return w, true
			}
		}
		if m := sqlUser.FindStringSubmatch(stmt); m != nil && (c.Client == ClientMySQL || c.Client == ClientClickHouse) {
			if strings.EqualFold(m[1], "DROP") {
				return "This removes a database user; an app that signs in with it can no longer reach its data", true
			}
			return "This changes a database user; an app that signs in with it may no longer reach its data", true
		}
		if m := sqlTruncate.FindStringSubmatch(stmt); m != nil {
			return "This empties the table " + unquoteIdent(m[1]), true
		}
		if m := sqlDelete.FindStringSubmatch(stmt); m != nil && !sqlWhere.MatchString(stmt) {
			return "This deletes every row in " + unquoteIdent(m[1]), true
		}
		if m := sqlUpdate.FindStringSubmatch(stmt); m != nil && !sqlWhere.MatchString(stmt) {
			return "This changes every row in " + unquoteIdent(m[1]), true
		}
	}
	return "", false
}

// ClickHouse's own statements that delete data (#715, decision 0015 section 5).
var (
	chAlterDelete   = regexp.MustCompile(`(?is)^ALTER\s+TABLE\s+(\S+)(?:\s+ON\s+CLUSTER\s+\S+)?\s+DELETE\b`)
	chDropPartition = regexp.MustCompile(`(?is)^ALTER\s+TABLE\s+(\S+)(?:\s+ON\s+CLUSTER\s+\S+)?\s+DROP\s+(?:DETACHED\s+)?PART(?:ITION)?\b`)
	chDetach        = regexp.MustCompile(`(?is)^DETACH\s+(?:TABLE\s+|DATABASE\s+|VIEW\s+|DICTIONARY\s+)?(?:IF\s+EXISTS\s+)?(\S+)`)
	chSystemDrop    = regexp.MustCompile(`(?is)^SYSTEM\s+DROP\s+(\S+)`)
)

// checkClickHouse catches ClickHouse's own statements that delete data.
func checkClickHouse(stmt string) (string, bool) {
	switch {
	case chDropPartition.MatchString(stmt):
		return "This deletes a partition of the table " + unquoteIdent(chDropPartition.FindStringSubmatch(stmt)[1]) + " and every row in it", true
	case chAlterDelete.MatchString(stmt):
		return "This deletes rows from the table " + unquoteIdent(chAlterDelete.FindStringSubmatch(stmt)[1]) + ", and ClickHouse cannot take it back", true
	case chDetach.MatchString(stmt):
		return "This takes " + unquoteIdent(chDetach.FindStringSubmatch(stmt)[1]) + " away from the apps until it is attached again", true
	case chSystemDrop.MatchString(stmt):
		return "This drops ClickHouse's " + strings.ToLower(chSystemDrop.FindStringSubmatch(stmt)[1]), true
	}
	return "", false
}

// unquoteIdent drops PostgreSQL's double quotes and MySQL's backquotes.
func unquoteIdent(s string) string { return strings.NewReplacer(`"`, "", "`", "").Replace(s) }

// checkRedis stops FLUSHALL, FLUSHDB and CONFIG SET dir.
func checkRedis(args []string) (string, bool) {
	if len(args) == 0 {
		return "", false
	}
	switch strings.ToUpper(args[0]) {
	case "FLUSHALL":
		return "This deletes every key in Redis", true
	case "FLUSHDB":
		return "This deletes every key in this Redis database", true
	case "CONFIG":
		if len(args) > 2 && strings.EqualFold(args[1], "SET") && strings.EqualFold(args[2], "dir") {
			return "This changes the folder Redis saves its data to", true
		}
	}
	return "", false
}

// redisArgs drops redis-cli's own options, leaving the command it runs.
func redisArgs(args []string) []string {
	for len(args) > 0 && strings.HasPrefix(args[0], "-") {
		f := args[0]
		args = args[1:]
		switch f {
		case "-h", "-p", "-s", "-a", "-u", "-n", "-r", "-i", "-d", "--user", "--pass", "--cacert", "--cert", "--key", "--sni":
			if len(args) > 0 {
				args = args[1:]
			}
		}
	}
	return args
}
