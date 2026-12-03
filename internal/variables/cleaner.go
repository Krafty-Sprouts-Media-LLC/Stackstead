package variables

// Cleaning free text before it leaves for an AI client (Phase 7): log lines,
// deploy output and errors. The service's own secret values and those of the
// databases linked to it are hidden as they are and in the forms an app may
// print them (URL-encoded, base64), and so are common secret shapes. It is
// best effort: an app can print a secret in a form nobody can guess.

import (
	"context"
	"encoding/base64"
	"errors"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
)

// Hidden replaces what the cleaner hides.
const Hidden = "[hidden]"

// shortSecret is the length under which a value is hidden only as a whole
// word, so a short secret does not blank out ordinary text.
const shortSecret = 6

var shapes = []struct {
	re   *regexp.Regexp
	with string
}{
	{regexp.MustCompile(`-----BEGIN [A-Z ]*PRIVATE KEY-----[\s\S]*?-----END [A-Z ]*PRIVATE KEY-----`), Hidden},
	{regexp.MustCompile(`(?i)(authorization"?\s*[:=]\s*"?\s*(?:bearer|basic)\s+)[A-Za-z0-9._~+/=-]+`), "${1}" + Hidden},
	{regexp.MustCompile(`(?i)\b((?:password|passwd|pwd|secret|token|api[_-]?key)"?\s*[=:]\s*"?)[^\s"&,;]+`), "${1}" + Hidden},
	// A bearer or basic credential anywhere (JSON logs, curl lines), not only
	// in an Authorization header. Case is kept so "basic setup" stays.
	{regexp.MustCompile(`\b((?:Bearer|bearer|Basic)\s+)[A-Za-z0-9+/=._~-]{8,}`), "${1}" + Hidden},
	{regexp.MustCompile(`(://[^:/@\s]*:)[^@/\s]+@`), "${1}" + Hidden + "@"},
	{regexp.MustCompile(`\bAKIA[0-9A-Z]{16}\b`), Hidden},
}

// requirePass finds a Redis password inside a Redis config value.
var requirePass = regexp.MustCompile(`(?m)^requirepass\s+(\S+)`)

// CleanerFor returns a function that hides, in free text, the secret values
// of a service and of the databases linked to it, in their encoded forms,
// and common secret shapes. If the values cannot be loaded it returns an
// error: callers must then refuse rather than send the text.
func CleanerFor(ctx context.Context, q db.Querier, box *secrets.Box, wsID, serviceID uuid.UUID) (func(string) string, error) {
	ids := []uuid.UUID{serviceID}
	rows, err := q.Query(ctx, `select l.database_id from database_links l join services d on d.id = l.database_id
		where l.service_id = $1 and d.workspace_id = $2`, serviceID, wsID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var values []string
	for _, id := range ids {
		v, err := secretValues(ctx, q, box, wsID, id)
		if err != nil {
			return nil, err
		}
		values = append(values, v...)
	}
	return CleanerOf(values), nil
}

// WorkspaceCleaner hides the secrets of every service in a workspace,
// databases included, for a helper's own log (#880): its log may quote any
// service that runs or ever ran on its server, and the workspace's admins,
// who read it, may open all of them anyway. Like CleanerFor, it errors when
// the values cannot be loaded.
func WorkspaceCleaner(ctx context.Context, q db.Querier, box *secrets.Box, wsID uuid.UUID) (func(string) string, error) {
	return cleanerOfServices(ctx, q, box, `select workspace_id, id from services where workspace_id = $1`, []any{wsID}, 0, nil)
}

// InstanceCleaner hides the secrets of every service in every workspace, and
// extra (the control server's own, such as its database password), for the
// control server's own log, which instance admins read (#880). Of the
// services' secrets and extra, which workspaces set, it ignores those shorter
// than InstanceMinSecret characters: a workspace admin could otherwise set one
// that blurs a common word in the instance's log (#1273 review). own, the
// control server's own (its database password, say), are hidden however
// short.
func InstanceCleaner(ctx context.Context, q db.Querier, box *secrets.Box, own []string, extra ...string) (func(string) string, error) {
	return cleanerOfServices(ctx, q, box, `select workspace_id, id from services`, nil, InstanceMinSecret, own, extra...)
}

// InstanceMinSecret is the shortest secret the control server's log hides.
const InstanceMinSecret = 8

// cleanerOfServices loads the secret values of the services the query finds
// (workspace_id, id), plus extra, leaving out values shorter than minLen,
// plus always, whatever their length. A service removed while they load is
// skipped: its values are gone with it.
func cleanerOfServices(ctx context.Context, q db.Querier, box *secrets.Box, query string, args []any, minLen int, always []string, extra ...string) (func(string) string, error) {
	rows, err := q.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	type ref struct{ ws, id uuid.UUID }
	var refs []ref
	for rows.Next() {
		var r ref
		if err := rows.Scan(&r.ws, &r.id); err != nil {
			rows.Close()
			return nil, err
		}
		refs = append(refs, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	values := append([]string(nil), extra...)
	for _, r := range refs {
		v, err := secretValues(ctx, q, box, r.ws, r.id)
		if errors.Is(err, projects.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		values = append(values, v...)
	}
	if minLen > 0 {
		values = longEnough(values, minLen)
	}
	return CleanerOf(append(values, always...)), nil
}

// CleanerOf hides values, in the forms an app may print them, and common
// secret shapes.
func CleanerOf(values []string) func(string) string {
	var long, short []string
	seen := map[string]bool{}
	add := func(v string) {
		if v == "" || seen[v] {
			return
		}
		seen[v] = true
		if len(v) < shortSecret {
			short = append(short, v)
			return
		}
		long = append(long, v)
	}
	for _, v := range values {
		for _, m := range requirePass.FindAllStringSubmatch(v, -1) {
			add(m[1])
		}
		// url.UserPassword is how a database URL carries it (spaces as %20).
		userinfo := strings.TrimPrefix(url.UserPassword("x", v).String(), "x:")
		for _, form := range []string{v, url.QueryEscape(v), url.PathEscape(v), userinfo,
			base64.StdEncoding.EncodeToString([]byte(v)), base64.URLEncoding.EncodeToString([]byte(v)),
			base64.RawStdEncoding.EncodeToString([]byte(v)), base64.RawURLEncoding.EncodeToString([]byte(v))} {
			add(form)
		}
	}
	// Longest first, so a value inside another is not hidden half.
	slices.SortFunc(long, func(a, b string) int { return len(b) - len(a) })
	pairs := make([]string, 0, 2*len(long))
	for _, v := range long {
		pairs = append(pairs, v, Hidden)
	}
	replacer := strings.NewReplacer(pairs...)
	var words *regexp.Regexp
	if len(short) > 0 {
		quoted := make([]string, len(short))
		for i, v := range short {
			quoted[i] = regexp.QuoteMeta(v)
		}
		words = regexp.MustCompile(`\b(?:` + strings.Join(quoted, "|") + `)\b`)
	}
	return func(text string) string {
		text = replacer.Replace(text)
		if words != nil {
			text = words.ReplaceAllString(text, Hidden)
		}
		for _, s := range shapes {
			text = s.re.ReplaceAllString(text, s.with)
		}
		return text
	}
}

// longEnough leaves out values shorter than minLen, and the Redis passwords
// shorter than minLen inside longer values (#1259 review): CleanerOf hides a
// requirepass on its own, so "requirepass the" would blur every "the".
func longEnough(values []string, minLen int) []string {
	short := func(v string) bool { return utf8.RuneCountInString(v) < minLen }
	out := make([]string, 0, len(values))
	for _, v := range values {
		v = requirePass.ReplaceAllStringFunc(v, func(line string) string {
			if m := requirePass.FindStringSubmatch(line); m != nil && short(m[1]) {
				return ""
			}
			return line
		})
		if !short(v) {
			out = append(out, v)
		}
	}
	return out
}
