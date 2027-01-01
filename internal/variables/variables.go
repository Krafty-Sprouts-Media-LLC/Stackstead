// Package variables stores an environment's variables and secrets in three
// layers (automatic, shared by the environment, set on a service), seals every
// value at rest, works out what a service gets, and masks secret values in
// any text before it is stored or shown. A change is staged: it takes effect
// with the next deploy that includes it.
package variables

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/selfupdate"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// Which picks the value set a deploy uses.
type Which int

// Next is what the next deploy uses (a dashboard deploy, with staged
// changes); Live is what runs now (a CI or registry deploy, which changes
// only the image).
const (
	Next Which = iota
	Live
	// FirstDeploy is what a part's first deploy from CI, the registry or Git
	// reads (#1653): its own variables as staged, and the environment's
	// shared ones as they run now, so the part does not run on a shared
	// change the owner has not deployed. A shared variable with no live
	// value yet is read as staged.
	FirstDeploy
)

type whichKey struct{}

// ForDeploy marks ctx as planning a deploy that reads which, so a hook that
// gives automatic values can look at the same set (#1286 review: the
// workspace's mail is filled at the deploy that removes what blocked it).
func ForDeploy(ctx context.Context, which Which) context.Context {
	return context.WithValue(ctx, whichKey{}, which)
}

// DeployReads is the set a deploy planned with ctx reads; false when ctx
// is not a deploy's.
func DeployReads(ctx context.Context) (Which, bool) {
	w, ok := ctx.Value(whichKey{}).(Which)
	return w, ok
}

// Source says which layer a value came from.
type Source string

// The three layers, lowest precedence first.
const (
	FromAutomatic   Source = "automatic"
	FromEnvironment Source = "environment"
	FromService     Source = "service"
)

// Automatic is a value Stackstead fills in (a linked database's address, the
// service's public address). A database address carries a password, so it is
// secret.
type Automatic struct {
	Value  string
	Secret bool
	// OwnUser says the value is a PostgreSQL address that names the app's own
	// user or the owner's, which a deploy reads again once that user is made
	// (#1873). Nothing else about the value changes in that step.
	OwnUser bool
	// Unproved is the name of the app's own user the address carries when a
	// deploy trusts it before it has signed in from the app's network, else
	// empty. A failing step says so (#1869). Never a password.
	Unproved string
}

// Meta is a variable's attributes; it never holds the value.
type Meta struct {
	Secret    bool        `json:"secret"`
	AsFile    string      `json:"asFile,omitempty"`
	LimitedTo []uuid.UUID `json:"limitedTo,omitempty"`
	Version   int         `json:"version"`
	// Expand fills in ${NAME} with that variable's value at deploy (from any
	// layer). Only marked values expand, so a value that merely contains ${
	// (a script, say) is kept as written.
	Expand bool `json:"expand,omitempty"`
	// FromExample marks a value Add an app copied from the repository's
	// example file. It never replaces an address Stackstead sets for a linked
	// database; one a person typed does (#899).
	FromExample bool `json:"fromExample,omitempty"`
	// ForApp marks a shared value Add an app saved for its parts: a part
	// that joins the app's deploy group reads it, and one that leaves stops.
	// Any other value limited to some parts is widened only when a person
	// says so (#1244).
	ForApp bool `json:"forApp,omitempty"`
}

// Resolved is what one service gets.
type Resolved struct {
	Env     map[string]string
	Files   []proto.File
	Sources map[string]Source
	// Secret marks each secret variable by name, including a value filled in
	// from a secret through a reference. Secret values are never shown.
	Secret map[string]bool
	// Unfilled names each variable a required reference left empty: one
	// with ${NAME:?why} (or ${NAME?why}) whose NAME is empty (or unset), or
	// a part's own value whose references have no default and leave it empty
	// as a whole (an import's NAME: ${NAME}). A deploy is held on them,
	// naming them, as Compose refuses to start (#1188). A shared value that
	// comes out empty on one part is not held: that part may not read it.
	Unfilled []string
	// NoAddress names each variable that refers to an address Stackstead
	// sets (PUBLIC_URL, STACKSTEAD_URL_<PART>) with no default, where that
	// address is empty here: BETTER_AUTH_URL=${PUBLIC_URL} on a worker whose
	// app has no one address. An app part's deploy is held on them rather
	// than start with an empty address (#1196).
	NoAddress []string
	// NoAppAddress are those of NoAddress that refer to PUBLIC_URL: a part
	// with no address of its own and no app to take one from. A deploy is
	// held on a part's own one, and warned of a shared one (#1216, review of
	// #1221).
	NoAppAddress []string
	// LimitedAway names each shared value that asks for a reference
	// (${NAME:?why}) whose NAME is limited to other parts, so it is empty
	// here. The part may not read it: a deploy only warns (#1242).
	LimitedAway []string
	// SoftUnfilled are those of Unfilled that are shared values empty only
	// for want of an address or of values limited to other parts: none asks
	// for a value that is missing outright. The part may not read them, so a
	// deploy only warns (#1242).
	SoftUnfilled []string
	secrets      []string // secret values, for Mask
}

// IsAddress says whether name is an address Stackstead sets for a part:
// PUBLIC_URL or STACKSTEAD_URL_<PART>.
func IsAddress(name string) bool {
	return name == "PUBLIC_URL" || strings.HasPrefix(name, "STACKSTEAD_URL_")
}

// SecretValues returns the secret values (for masking elsewhere).
func (r Resolved) SecretValues() []string { return slices.Clone(r.secrets) }

// Swapped returns r with the text from replaced by to in every value and
// file, and what holds to masked as a secret wherever it was masked with from. A deploy uses it to put
// a changed address into what it planned without reading any variable
// again, so nothing staged since the plan enters it (#1873). Values derived
// from the address through a reference hold it verbatim, so they follow.
func (r Resolved) Swapped(from, to string) Resolved {
	if from == "" || from == to {
		return r
	}
	out := r
	out.Env = make(map[string]string, len(r.Env))
	for k, v := range r.Env {
		out.Env[k] = strings.ReplaceAll(v, from, to)
	}
	out.Files = make([]proto.File, len(r.Files))
	for i, f := range r.Files {
		f.Content = bytes.ReplaceAll(f.Content, []byte(from), []byte(to))
		out.Files[i] = f
	}
	out.secrets = slices.Clone(r.secrets)
	for _, v := range r.secrets {
		if strings.Contains(v, from) {
			out.secrets = append(out.secrets, strings.ReplaceAll(v, from, to))
		}
	}
	return out
}

func aad(id uuid.UUID) string { return "variables:" + id.String() }

type row struct {
	ID         uuid.UUID
	ServiceID  *uuid.UUID
	Name       string
	Next, Live *Meta
	NextSealed []byte
	LiveSealed []byte
	// InPreviews: an admin let this secret into previews (#1306).
	InPreviews bool
}

func load(ctx context.Context, q db.Querier, wsID, envID uuid.UUID) ([]row, error) {
	rows, err := q.Query(ctx, `select id, service_id, name, next, next_value_sealed, live, live_value_sealed, in_previews
		from variables where workspace_id = $1 and environment_id = $2 order by name, service_id nulls first`, wsID, envID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (row, error) {
		var x row
		var next, live []byte
		if err := r.Scan(&x.ID, &x.ServiceID, &x.Name, &next, &x.NextSealed, &live, &x.LiveSealed, &x.InPreviews); err != nil {
			return x, err
		}
		for _, p := range []struct {
			b []byte
			m **Meta
		}{{next, &x.Next}, {live, &x.Live}} {
			if p.b != nil {
				var m Meta
				if err := json.Unmarshal(p.b, &m); err != nil {
					return x, err
				}
				*p.m = &m
			}
		}
		return x, nil
	})
}

func (x row) pick(w Which) (*Meta, []byte) {
	if w == Live || w == FirstDeploy && x.ServiceID == nil && x.Live != nil {
		return x.Live, x.LiveSealed
	}
	return x.Next, x.NextSealed
}

// Resolve works out a service's variables and files: automatic values, then
// the environment's shared ones (unless limited to other services), then the
// service's own, each overriding the one before by name.
func Resolve(ctx context.Context, q db.Querier, box *secrets.Box, wsID, serviceID uuid.UUID, automatic map[string]Automatic, which Which) (Resolved, error) {
	var envID uuid.UUID
	var kind string
	err := q.QueryRow(ctx, `select environment_id, kind from services where workspace_id = $1 and id = $2`, wsID, serviceID).Scan(&envID, &kind)
	if errors.Is(err, pgx.ErrNoRows) {
		return Resolved{}, projects.ErrNotFound
	}
	if err != nil {
		return Resolved{}, err
	}
	rows, err := load(ctx, q, wsID, envID)
	if err != nil {
		return Resolved{}, err
	}
	type val struct {
		value  string
		meta   Meta
		source Source
	}
	final := map[string]val{}
	away := map[string]bool{} // shared values limited to other parts
	// below keeps, for each name, the values the layers under the winning
	// one gave it, lowest first: a value that refers to its own name reads
	// the one under it (#1188).
	below := map[string][]val{}
	for n, a := range automatic {
		final[n] = val{a.Value, Meta{Secret: a.Secret}, FromAutomatic}
	}
	// A database Stackstead runs gets only its own variables: a shared one
	// (LD_PRELOAD, a file over its password file) would reach into it past
	// the admin-only database settings (#98).
	layers := []Source{FromEnvironment, FromService}
	if kind == "database" {
		layers = []Source{FromService}
	}
	for _, layer := range layers {
		for _, x := range rows {
			if (layer == FromEnvironment) != (x.ServiceID == nil) {
				continue
			}
			if layer == FromService && *x.ServiceID != serviceID {
				continue
			}
			m, sealed := x.pick(which)
			if m == nil {
				continue
			}
			if layer == FromEnvironment && len(m.LimitedTo) > 0 && !slices.Contains(m.LimitedTo, serviceID) {
				away[x.Name] = true
				continue
			}
			v, err := box.Open(sealed, aad(x.ID))
			if err != nil {
				return Resolved{}, err
			}
			if cur, ok := final[x.Name]; ok && m.FromExample && cur.source == FromAutomatic {
				continue // what Stackstead sets wins over a copied example value (#899)
			}
			if cur, ok := final[x.Name]; ok {
				below[x.Name] = append(below[x.Name], cur)
			}
			final[x.Name] = val{string(v), *m, layer}
		}
	}
	// base is each variable's value as stored, for the checks on what a
	// value refers to; a deploy's own filling-in reads filledOf instead.
	base := make(map[string]string, len(final))
	for n, v := range final {
		base[n] = v.value
	}
	// A reference reads the referred variable's value filled in itself, so a
	// chain (APP_URL=${SITE_URL}, SITE_URL=${PUBLIC_URL}) arrives as an
	// address, not as the text "${PUBLIC_URL}" (#2016). Each is filled once;
	// a loop (A=${B}, B=${A}) leaves the names in it unfilled.
	type filledVal struct {
		value                  string
		secret, unfilled, bare bool
	}
	memo := map[string]filledVal{}
	visiting := map[string]bool{}
	looped := map[string]bool{}
	var filledOf func(n string) (filledVal, bool)
	// fill fills in a value's references. A reference to its own name reads
	// the layer under it, itself filled in: an imported part's
	// BETTER_AUTH_URL: ${BETTER_AUTH_URL:?why} gets the environment's
	// ${PUBLIC_URL} as an address, not "" (#1188). Compose reads a self
	// reference as "from outside"; here outside is the layer below.
	var fill func(n string, v val, under []val) (string, bool, bool, bool)
	fill = func(n string, v val, under []val) (value string, secret, unfilled, bare bool) {
		if !v.meta.Expand {
			return v.value, v.meta.Secret, false, false
		}
		self := func() (string, bool) {
			if len(under) == 0 {
				return "", false
			}
			sv, ss, _, _ := fill(n, under[len(under)-1], under[:len(under)-1])
			secret = secret || ss
			return sv, true
		}
		lookup := func(name string) (string, bool) {
			f, ok := filledOf(name)
			return f.value, ok
		}
		value, refs, unfilled, bare := expandRefsWith(v.value, lookup, n, self)
		secret = secret || v.meta.Secret
		// A value made from a secret is a secret itself, along the chain.
		for _, ref := range refs {
			if ref == n {
				continue
			}
			if f, ok := filledOf(ref); ok && f.secret || final[ref].meta.Secret {
				secret = true
			}
			if looped[ref] {
				unfilled = true
			}
		}
		return value, secret, unfilled, bare
	}
	filledOf = func(n string) (filledVal, bool) {
		v, ok := final[n]
		if !ok {
			return filledVal{}, false
		}
		if f, ok := memo[n]; ok {
			return f, true
		}
		if !v.meta.Expand {
			return filledVal{value: v.value, secret: v.meta.Secret}, true
		}
		if visiting[n] {
			looped[n] = true
			return filledVal{unfilled: true}, true
		}
		visiting[n] = true
		value, secret, unfilled, bare := fill(n, v, below[n])
		visiting[n] = false
		f := filledVal{value, secret, unfilled || looped[n], bare}
		memo[n] = f
		return f, true
	}
	// emptyAddresses is the addresses a value needs (no default) that are
	// empty here, its own name read in the layer below: an imported part's
	// BETTER_AUTH_URL: ${BETTER_AUTH_URL:?} needs what the shared
	// ${PUBLIC_URL} needs (review of #1221).
	var emptyAddresses func(n string, v val, under []val) []string
	emptyAddresses = func(n string, v val, under []val) []string {
		if !v.meta.Expand {
			return nil
		}
		var out []string
		required, _ := References(v.value)
		for _, r := range required {
			switch {
			case r == n && len(under) > 0:
				out = append(out, emptyAddresses(n, under[len(under)-1], under[:len(under)-1])...)
			case r != n && IsAddress(r) && base[r] == "":
				out = append(out, r)
			}
		}
		return out
	}
	// nestedAddresses is emptyAddresses for a value that came out empty: it
	// also names an address read inside a default that is used, as in
	// ${SITE_URL:-${PUBLIC_URL}} with no SITE_URL (#1692).
	nestedAddresses := func(n string, v val, under []val) []string {
		out := emptyAddresses(n, v, under)
		var r Reader
		r.At = func(name, op, arg string) string {
			var value string
			var set bool
			switch {
			case name != n:
				var f filledVal
				f, set = filledOf(name)
				value = f.value
			case len(under) > 0:
				value, _, _, _ = fill(n, under[len(under)-1], under[:len(under)-1])
				set = true
			}
			if (op == "" || op == ":?" || op == "?") && name != n && IsAddress(name) && base[name] == "" && !slices.Contains(out, name) {
				out = append(out, name)
			}
			filled, _ := Fill(op, arg, value, set, r.Read)
			return filled
		}
		r.Read(v.value)
		return out
	}
	// soft says whether a shared value lacks only values limited to other
	// parts (away) or addresses (address): every reference that leaves it
	// unfilled is one of these, none a value missing outright (#1242).
	soft := func(n string, v val) (ok, anyAway, anyAddress bool) {
		if v.source != FromEnvironment {
			return false, false, false
		}
		missing, selfToo := missingRefs(v.value, n, base)
		if selfToo || len(missing) == 0 {
			return false, false, false
		}
		for _, r := range missing {
			_, set := final[r]
			switch {
			case !set && away[r]:
				anyAway = true
			case IsAddress(r) && base[r] == "":
				anyAddress = true
			default:
				return false, false, false
			}
		}
		return true, anyAway, anyAddress
	}
	var unfilled, noAddress, noAppAddress, limitedAway, softUnfilled []string
	for n, v := range final {
		if !v.meta.Expand {
			continue
		}
		f, _ := filledOf(n)
		value, secret, hard, bare := f.value, f.secret, f.unfilled || looped[n], f.bare
		if len(value) > MaxValue {
			return Resolved{}, actions.Invalid(n + " is longer than 64 KB once its references are filled in. Shorten it or the variables it refers to.")
		}
		isSoft, anyAway, anyAddress := false, false, false
		if hard {
			isSoft, anyAway, anyAddress = soft(n, v)
		}
		if isSoft && anyAway && !anyAddress {
			// Said once, as a value limited away, not again as an address.
			limitedAway = append(limitedAway, n)
		} else {
			if hard || (bare && value == "" && v.source == FromService) {
				unfilled = append(unfilled, n)
				if isSoft {
					softUnfilled = append(softUnfilled, n)
				}
			}
			empty := emptyAddresses(n, v, below[n])
			if value == "" {
				empty = nestedAddresses(n, v, below[n])
			}
			if len(empty) > 0 {
				noAddress = append(noAddress, n)
				if n != "PUBLIC_URL" && slices.Contains(empty, "PUBLIC_URL") {
					noAppAddress = append(noAppAddress, n)
				}
			}
		}
		v.value, v.meta.Secret = value, secret
		final[n] = v
	}
	slices.Sort(unfilled)
	slices.Sort(noAddress)
	slices.Sort(noAppAddress)
	slices.Sort(limitedAway)
	slices.Sort(softUnfilled)
	own, err := ownNames(ctx, q, wsID, envID)
	if err != nil {
		return Resolved{}, err
	}
	r := Resolved{Env: map[string]string{}, Sources: map[string]Source{}, Secret: map[string]bool{}, Unfilled: unfilled, NoAddress: noAddress, NoAppAddress: noAppAddress, LimitedAway: limitedAway, SoftUnfilled: softUnfilled}
	names := make([]string, 0, len(final))
	for n := range final {
		names = append(names, n)
	}
	slices.Sort(names)
	for _, n := range names {
		v := final[n]
		r.Sources[n] = v.source
		if v.meta.Secret {
			r.Secret[n] = true
			if !own[strings.ToLower(strings.TrimSpace(v.value))] {
				r.secrets = append(r.secrets, v.value)
			}
		}
		if v.meta.AsFile != "" {
			r.Files = append(r.Files, proto.File{Path: v.meta.AsFile, Content: []byte(v.value), Mode: 0o444})
			continue
		}
		r.Env[n] = v.value
	}
	return r, nil
}

// ownNames are the words that are the environment's own: its project, its
// parts (by name and id) and their images' names, in lower case. A secret
// that is one of these is an ordinary word in the app's own log lines
// ("[telema] entrypoint"), so masking it blanks the very lines that explain a
// failure and tells readers what the secret is (#1158).
func ownNames(ctx context.Context, q db.Querier, wsID, envID uuid.UUID) (map[string]bool, error) {
	own := map[string]bool{}
	add := func(v string) {
		if v = strings.ToLower(strings.TrimSpace(v)); v != "" {
			own[v] = true
		}
	}
	var project string
	err := q.QueryRow(ctx, `select p.name from environments e join projects p on p.id = e.project_id where e.workspace_id = $1 and e.id = $2`, wsID, envID).Scan(&project)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	add(project)
	rows, err := q.Query(ctx, `select id::text, name, image from services where workspace_id = $1 and environment_id = $2`, wsID, envID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, name, image string
		if err := rows.Scan(&id, &name, &image); err != nil {
			return nil, err
		}
		add(id)
		add(name)
		// "ghcr.io/acme/telema" is called telema.
		add(image[strings.LastIndex(image, "/")+1:])
	}
	return own, rows.Err()
}

// MaskFrom is the length from which a secret value is hidden in any text.
// A shorter one would blank out ordinary words, so it is never hidden.
const MaskFrom = 4

// weakWhy says why a secret value is a poor one, or "".
func weakWhy(v string, own map[string]bool) string {
	switch {
	case v == "":
		return "" // nothing to guess: the page says it is empty (#2479)
	case own[strings.ToLower(strings.TrimSpace(v))]:
		return "name"
	case len(v) < MaskFrom:
		// Never hidden in logs at all, not only easy to guess (#1173).
		return "unmasked"
	case len(v) < WeakUnder:
		return "short"
	}
	return ""
}

// MaskWith is what replaces a secret value.
const MaskWith = "••••"

// Mask replaces every secret value (4 characters or longer) in text, longest
// first so one secret inside another is still hidden.
func Mask(r Resolved, text string) string { return MaskValues(r.secrets, text) }

// MaskValues is Mask for a plain list of secret values.
func MaskValues(values []string, text string) string {
	vs := slices.Clone(values)
	slices.SortFunc(vs, func(a, b string) int { return cmp.Compare(len(b), len(a)) })
	// A line cut short can end inside a secret, keeping its start (the first
	// words of a passphrase survive the cut): the end of a cut line that
	// starts a secret is hidden too (#1126). Done before whole values are
	// replaced, so a shorter secret inside a longer one cannot break the
	// match. A line not cut is left alone.
	if strings.Contains(text, proto.LineCutMark) {
		lines := strings.Split(text, "\n")
		for i, ln := range lines {
			body, ok := strings.CutSuffix(ln, proto.LineCutMark)
			if !ok {
				continue
			}
			lines[i] = maskCutLine(body, vs) + proto.LineCutMark
		}
		text = strings.Join(lines, "\n")
	}
	for _, v := range vs {
		if len(v) >= MaskFrom {
			text = strings.ReplaceAll(text, v, MaskWith)
		}
	}
	return text
}

// maskCutLine hides, on a cut line's text, every whole secret and the end
// that starts one, found on the original text and hidden in one pass, so
// neither can cut into the other and leave part of a secret showing (#1154).
func maskCutLine(body string, vs []string) string {
	type span struct{ a, b int }
	var spans []span
	for _, v := range vs {
		if len(v) < MaskFrom {
			continue
		}
		for off := 0; off < len(body); {
			j := strings.Index(body[off:], v)
			if j < 0 {
				break
			}
			spans = append(spans, span{off + j, off + j + len(v)})
			off += j + 1
		}
		if i := cutStart(body, v); i >= 0 {
			spans = append(spans, span{i, len(body)})
		}
	}
	if len(spans) == 0 {
		return body
	}
	slices.SortFunc(spans, func(x, y span) int { return cmp.Compare(x.a, y.a) })
	var b strings.Builder
	at := 0
	for i := 0; i < len(spans); {
		a, end := spans[i].a, spans[i].b
		for i++; i < len(spans) && spans[i].a <= end; i++ {
			end = max(end, spans[i].b)
		}
		b.WriteString(body[at:a])
		b.WriteString(MaskWith)
		at = end
	}
	b.WriteString(body[at:])
	return b.String()
}

// cutStart is where the end of body that is the start of secret v begins:
// the longest such end, of 4 bytes or more, or a shorter one that begins a
// word (a passphrase's short first word); -1 when none. Positions are tried
// from the longest end down, each only where body has v's first byte.
func cutStart(body, v string) int {
	for i := max(0, len(body)-(len(v)-1)); i < len(body); i++ {
		if body[i] != v[0] || !strings.HasPrefix(v, body[i:]) {
			continue
		}
		if len(body)-i >= 4 || i == 0 || !isWordByte(body[i-1]) {
			return i
		}
	}
	return -1
}

func isWordByte(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9' || b == '_' || b >= 0x80
}

// Scope says which parts of an environment a variable reaches. A variable
// shared by every part is ScopeAll; a shared one limited to some parts is
// ScopeParts (its LimitedTo names them); a part's own variable is ScopePart.
// A shared one limited only to parts since removed reaches none: ScopeNone.
type Scope string

// The scopes a variable can have.
const (
	ScopeAll   Scope = "all"
	ScopeParts Scope = "parts"
	ScopePart  Scope = "part"
	ScopeNone  Scope = "none"
)

// ScopeOf works out a variable's scope from where it is stored.
func ScopeOf(serviceID *uuid.UUID, limitedTo []uuid.UUID) Scope {
	switch {
	case serviceID != nil:
		return ScopePart
	case len(limitedTo) > 0:
		return ScopeParts
	default:
		return ScopeAll
	}
}

// Entry is a variable as the dashboard lists it. Value is set only for
// variables that are not secret. Scope says which parts it reaches, so one
// list can show every variable once (#900).
type Entry struct {
	ID          uuid.UUID   `json:"id"`
	Name        string      `json:"name"`
	ServiceID   *uuid.UUID  `json:"serviceId"`
	Scope       Scope       `json:"scope"`
	Secret      bool        `json:"secret"`
	Set         bool        `json:"set"`
	Value       *string     `json:"value,omitempty"`
	AsFile      string      `json:"asFile,omitempty"`
	LimitedTo   []uuid.UUID `json:"limitedTo,omitempty"`
	FromExample bool        `json:"fromExample,omitempty"`
	Version     int         `json:"version"`
	Pending     Change      `json:"pending,omitempty"` // what the next deploy changes
	// Weak says why a secret is a poor one: "name" when it is one of the
	// environment's own names (it is not hidden in logs, so ordinary words
	// stay readable, #1158), "unmasked" when under MaskFrom characters (it
	// is never hidden in logs, #1173), "short" when under WeakUnder.
	Weak string `json:"weak,omitempty"`
	// InPreviews: this secret is copied into inside previews made from its
	// copy (#1306, decision 0019 [R6]). Off by default.
	InPreviews bool `json:"inPreviews,omitempty"`
	// Empty: it is set, to nothing. Said for a secret too, whose value is not
	// sent (#2479).
	Empty bool `json:"empty,omitempty"`
	// Follows: a part's own value that only refers to its own name, so the
	// part reads the value set for every part (#2016, #2478).
	Follows bool `json:"follows,omitempty"`
	// SameAs is, for a secret, the first variable of this name with the same
	// value: the page puts them together and is never given the value (#2478).
	SameAs *uuid.UUID `json:"sameAs,omitempty"`
}

// WeakUnder is the length under which a secret is flagged as short.
const WeakUnder = 8

// List returns an environment's variables, shared and per service, as the
// next deploy will use them (deletions still pending are shown as such).
// Secret values are never included.
func List(ctx context.Context, q db.Querier, box *secrets.Box, a actions.Actor, wsID, envID uuid.UUID) ([]Entry, error) {
	if _, err := projects.GetEnvironment(ctx, q, a, wsID, envID); err != nil {
		return nil, err
	}
	rows, err := load(ctx, q, wsID, envID)
	if err != nil {
		return nil, err
	}
	// A shared variable limited to parts that were all removed since reaches
	// none of them: it says so, not "some parts" (#977, from #954).
	idRows, err := q.Query(ctx, `select id from services where workspace_id = $1 and environment_id = $2`, wsID, envID)
	if err != nil {
		return nil, err
	}
	here, err := pgx.CollectRows(idRows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return nil, err
	}
	own, err := ownNames(ctx, q, wsID, envID)
	if err != nil {
		return nil, err
	}
	out := make([]Entry, 0, len(rows))
	first := map[[2]string]uuid.UUID{} // by name and value, for SameAs
	for _, x := range rows {
		m, sealed := x.Next, x.NextSealed
		if m == nil {
			m, sealed = x.Live, x.LiveSealed
		}
		e := Entry{ID: x.ID, Name: x.Name, ServiceID: x.ServiceID, Scope: ScopeOf(x.ServiceID, m.LimitedTo), Secret: m.Secret, Set: true, AsFile: m.AsFile, LimitedTo: m.LimitedTo, FromExample: m.FromExample, Version: m.Version, Pending: change(x), InPreviews: x.InPreviews && m.Secret}
		if e.Scope == ScopeParts {
			// Only the parts still here are named; with none left, the list
			// keeps the ids it was limited to, so an edit is refused rather
			// than made to reach every part.
			if still := slices.DeleteFunc(slices.Clone(m.LimitedTo), func(id uuid.UUID) bool { return !slices.Contains(here, id) }); len(still) > 0 {
				e.LimitedTo = still
			} else {
				e.Scope = ScopeNone
			}
		}
		v, err := box.Open(sealed, aad(x.ID))
		if err != nil && !m.Secret {
			return nil, err
		}
		if err == nil {
			s := string(v)
			e.Empty = s == ""
			e.Follows = x.ServiceID != nil && m.Expand && Follows(x.Name, s)
			if !m.Secret {
				e.Value = &s
			} else {
				if !m.Expand {
					e.Weak = weakWhy(s, own)
				}
				key := [2]string{x.Name, s}
				if _, ok := first[key]; !ok {
					first[key] = x.ID
				}
				id := first[key]
				e.SameAs = &id
			}
		}
		out = append(out, e)
	}
	return out, nil
}

// References says which variables a value refers to, in Compose's forms
// (#745): required ones (${NAME}, ${NAME:?message} and ${NAME?message}), and
// optional ones: ${NAME:-default}, ${NAME-default}, ${NAME:+other} and
// ${NAME+other}, and every name in a default or other value, which is read
// only when it is used (${A:-${B}}, #1688). A message is not read.
func References(value string) (required, optional []string) {
	depth := 0
	var r Reader
	r.At = func(name, op, arg string) string {
		if depth == 0 && (op == "" || op == ":?" || op == "?") {
			required = append(required, name)
		} else {
			optional = append(optional, name)
		}
		if op != ":?" && op != "?" {
			depth++
			r.Read(arg)
			depth--
		}
		return ""
	}
	r.Read(value)
	return required, optional
}

// missingRefs are the references that leave a value unfilled given vars:
// ${X:?} with X empty and ${X?} with X unset, in a default only when it is
// used. selfToo is true when one of them is the value's own name, which
// reads the layer below.
func missingRefs(value, self string, vars map[string]string) (names []string, selfToo bool) {
	var r Reader
	r.At = func(name, op, arg string) string {
		v, set := vars[name]
		out, missing := Fill(op, arg, v, set, r.Read)
		if missing {
			if name == self {
				selfToo = true
			} else {
				names = append(names, name)
			}
		}
		return out
	}
	r.Read(value)
	return names, selfToo
}

// SelfDefault reads a value that refers only to its own variable, such as
// `BETTER_AUTH_URL: ${BETTER_AUTH_URL:-http://localhost:3000}`, the way Compose
// does with nothing set outside: the default. ok is false when the value has
// no default-form references, or refers to any other variable or asks for a value (#1086).
func SelfDefault(name, value string) (plain string, ok bool) {
	required, optional := References(value)
	// A self reference with no default (${X}, ${X:?msg}) is still a variable to
	// ask for, so only the default forms qualify.
	if len(required) > 0 || len(optional) == 0 || slices.ContainsFunc(optional, func(r string) bool { return r != name }) {
		return "", false
	}
	plain, _, _, _ = expandRefs(value, nil, name, nil)
	return plain, true
}

// expandRefs replaces each reference with the value of NAME (empty when
// unset, as Compose does), or its default: ":-" when NAME is unset or empty,
// "-" when it is unset. It says which names it used. $${NAME} stays as the
// text ${NAME}. A reference to self, the variable the value belongs to, reads
// selfValue: the layer under this value, since Compose reads `X: ${X:?why}`
// as "X from outside", and outside is not this very value (#1086, #1188). With
// no selfValue, or nothing under it, self is unset.
//
// unfilled reports a reference the value cannot do without: ${NAME:?why}
// with NAME empty, or ${NAME?why} with NAME unset. bare reports that the
// value has a reference with no default, which Resolve holds on when a
// part's own value comes out empty as a whole (#1188).
func expandRefs(value string, vars map[string]string, self string, selfValue func() (string, bool)) (out string, used []string, unfilled, bare bool) {
	return expandRefsWith(value, func(name string) (string, bool) { v, ok := vars[name]; return v, ok }, self, selfValue)
}

// expandRefsWith is expandRefs reading each other variable through lookup,
// which Resolve uses to give a referred variable's own value filled in.
func expandRefsWith(value string, lookup func(string) (string, bool), self string, selfValue func() (string, bool)) (out string, used []string, unfilled, bare bool) {
	var r Reader
	r.At = func(name, op, arg string) string {
		var v string
		var set bool
		if name == self {
			if selfValue != nil {
				v, set = selfValue()
			}
		} else {
			v, set = lookup(name)
		}
		if op == "" || op == ":?" || op == "?" {
			bare = true
		}
		if name != self {
			used = append(used, name)
		}
		filled, missing := Fill(op, arg, v, set, r.Read)
		unfilled = unfilled || missing
		return filled
	}
	out = r.Read(value)
	return out, used, unfilled, bare
}

// MaskerFor returns a function that hides the secret values a service's
// environment holds (its own and shared ones, next and live) in text such as
// logs. It does not fill references in, so it works even when a value is too
// big to deploy. On error, callers must not show the text (fail closed).
func MaskerFor(ctx context.Context, q db.Querier, box *secrets.Box, wsID, serviceID uuid.UUID, _ Which) (func(string) string, error) {
	values, err := secretValues(ctx, q, box, wsID, serviceID)
	if err != nil {
		return nil, err
	}
	return func(text string) string { return MaskValues(values, text) }, nil
}

// secretValues is every secret value a service's environment holds, next
// and live, including those filled in from other values.
func secretValues(ctx context.Context, q db.Querier, box *secrets.Box, wsID, serviceID uuid.UUID) ([]string, error) {
	var envID uuid.UUID
	err := q.QueryRow(ctx, `select environment_id from services where workspace_id = $1 and id = $2`, wsID, serviceID).Scan(&envID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, projects.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	rows, err := load(ctx, q, wsID, envID)
	if err != nil {
		return nil, err
	}
	// Every secret of the environment, next and live, whatever its scope:
	// masking more than the service sees is safe, masking less is not.
	var values []string
	for _, x := range rows {
		for _, w := range []Which{Next, Live} {
			m, sealed := x.pick(w)
			if m == nil || !m.Secret || sealed == nil {
				continue
			}
			v, err := box.Open(sealed, aad(x.ID))
			if err != nil {
				return nil, err
			}
			values = append(values, string(v))
		}
	}
	// Secrets filled in from other values: work them out from the service's
	// view (shared values it gets, then its own). Ones over MaxValue are
	// skipped; they cannot be deployed, and their secret parts are masked above.
	for _, w := range []Which{Next, Live} {
		// Each name's values, lowest layer first, as Resolve reads them: a
		// value that refers to its own name reads the one under it.
		type stored struct {
			value          string
			expand, secret bool
		}
		view := map[string][]stored{}
		for _, own := range []bool{false, true} {
			for _, x := range rows {
				if (x.ServiceID != nil) != own || own && *x.ServiceID != serviceID {
					continue
				}
				m, sealed := x.pick(w)
				if m == nil || sealed == nil {
					continue
				}
				if !own && len(m.LimitedTo) > 0 && !slices.Contains(m.LimitedTo, serviceID) {
					continue
				}
				v, err := box.Open(sealed, aad(x.ID))
				if err != nil {
					return nil, err
				}
				view[x.Name] = append(view[x.Name], stored{string(v), m.Expand, m.Secret})
			}
		}
		// Each is filled in along the whole chain, as Resolve does, so the
		// text hidden is the one the app gets. A loop's names stay empty.
		memo, visiting := map[string]string{}, map[string]bool{}
		var fill func(name string, layers []stored) string
		lookup := func(name string) (string, bool) {
			layers, ok := view[name]
			if !ok || visiting[name] {
				return "", ok
			}
			v, done := memo[name]
			if !done {
				visiting[name] = true
				v = fill(name, layers)
				visiting[name] = false
				memo[name] = v
			}
			return v, true
		}
		fill = func(name string, layers []stored) string {
			top, under := layers[len(layers)-1], layers[:len(layers)-1]
			if !top.expand {
				return top.value
			}
			out, _, _, _ := expandRefsWith(top.value, lookup, name, func() (string, bool) {
				if len(under) == 0 {
					return "", false
				}
				return fill(name, under), true
			})
			if len(out) > MaxValue {
				return "" // it cannot be deployed
			}
			return out
		}
		for name, layers := range view {
			for i, v := range layers {
				if v.expand && v.secret {
					values = append(values, fill(name, layers[:i+1]))
				}
			}
		}
	}
	// The deploy tokens of parts that update their app (#2473).
	tokens, err := selfupdate.Values(ctx, q, box, envID)
	if err != nil {
		return nil, err
	}
	values = append(values, tokens...)
	own, err := ownNames(ctx, q, wsID, envID)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(values, func(v string) bool { return own[strings.ToLower(strings.TrimSpace(v))] }), nil
}

// secretName matches variable names that usually hold secrets.
var secretName = regexp.MustCompile(`(?i)(PASS|SECRET|TOKEN|KEY|PRIVATE|CREDENTIAL)`)

// LooksSecret reports whether a variable's name suggests it holds a secret
// (a password, token, key or credential). Imports use it to keep such
// variables secret when the source does not say.
func LooksSecret(name string) bool { return secretName.MatchString(name) }

// OpenAll opens every value kept, next and live, secret or not, and counts
// each into the context's secrets.Tally (#1307): a rehearsal of a rebuild
// proves the restored master key opens them. It returns how many there were.
func OpenAll(ctx context.Context, q db.Querier, box *secrets.Box) (int, error) {
	rows, err := q.Query(ctx, `select id, next_value_sealed, live_value_sealed from variables`)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		var id uuid.UUID
		var next, live []byte
		if err := rows.Scan(&id, &next, &live); err != nil {
			return n, err
		}
		n++
		for _, sealed := range [][]byte{next, live} {
			if len(sealed) == 0 {
				continue
			}
			_, err := box.Open(sealed, aad(id))
			secrets.Note(ctx, "variables", id, err == nil)
		}
	}
	return n, rows.Err()
}
