package variables

// Cleaning free text before it leaves for an AI client (Phase 7): log lines,
// deploy output and errors. The service's own secret values and those of the
// databases linked to it are hidden as they are and in the forms an app may
// print them (URL-encoded, base64), and so are common secret shapes. It is
// best effort: an app can print a secret in a form nobody can guess.

import (
	"context"
	"encoding/base64"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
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
	}, nil
}
