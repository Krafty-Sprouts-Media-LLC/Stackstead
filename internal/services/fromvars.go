package services

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/compose-spec/compose-go/v2/types"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
)

// The settings an imported Compose file may write with a variable, such as
// shm_size: ${CHROME_WORKER_SHM:-1gb}. Settings.FromVars keeps each one as
// written, so the environment's value is read at every deploy and changing
// the variable changes the setting (#1236). The setting itself holds the
// value with no variable set: what the dashboard shows.
const (
	FromMemory      = "memoryBytes"
	FromCPU         = "cpu"
	FromShm         = "shmBytes"
	FromStopGrace   = "stopGrace"
	FromReplicas    = "replicas"
	FromInterval    = "health.interval"
	FromTimeout     = "health.timeout"
	FromStartPeriod = "health.startPeriod"
	FromRetries     = "health.retries"
)

// fromWords names each setting in a deploy's problem, and says what it must be.
var fromWords = map[string][2]string{
	FromMemory:      {"memory limit", "a size such as 512m or 2g"},
	FromCPU:         {"CPU limit", "a number of cores such as 0.5 or 2"},
	FromShm:         {"shared memory", "a size such as 256m or 1g"},
	FromStopGrace:   {"time to stop", "a duration such as 30s or 2m"},
	FromReplicas:    {"number of copies", "a whole number"},
	FromInterval:    {"health check interval", "a duration such as 30s or 2m"},
	FromTimeout:     {"health check timeout", "a duration such as 30s or 2m"},
	FromStartPeriod: {"health check start period", "a duration such as 30s or 2m"},
	FromRetries:     {"health check retries", "a whole number"},
}

// Compose's own health check timing when a field is not written.
const (
	composeInterval = 30 * time.Second
	composeTimeout  = 30 * time.Second
	composeRetries  = 3
)

// HealthWindow is how long a health check may fail before the part counts as
// failed: Compose's start period plus each retry's interval and timeout,
// within Stackstead's bounds.
func HealthWindow(start, interval, timeout time.Duration, retries uint64) time.Duration {
	w := start + time.Duration(retries)*(interval+timeout)
	return min(max(w, DefaultHealthTimeout), MaxHealthTimeout)
}

// Interpolated is a value with its Compose references filled in.
type Interpolated struct {
	Value string
	// Uses names each variable the value refers to.
	Uses []string
	// Needs names each variable the value cannot do without: ${NAME} and
	// ${NAME:?message} (or ${NAME?message}) with nothing set, as Compose
	// refuses to start then.
	Needs []string
	// Refused is Compose's own message for each ${NAME:?message} or
	// ${NAME?message} with nothing set: what docker compose says when it
	// refuses the file. ${NAME} unset is not refused: Compose fills it in
	// with nothing.
	Refused []string
	// Defaults is what each ${NAME:-default} or ${NAME-default} that was
	// used gave, by name.
	Defaults map[string]string
}

// Interpolate fills in s's references as Compose does: $NAME and ${NAME},
// ${NAME:-default} and ${NAME-default}, ${NAME:?message} and ${NAME?message},
// ${NAME:+other} and ${NAME+other}, a default or other value that itself
// holds references (${A:-${B:-3g}}), and $$ for a plain $. lookup says what
// each variable is, and whether it is set.
func Interpolate(s string, lookup func(name string) (string, bool)) Interpolated {
	var r Interpolated
	r.Value = interpolate(s, lookup, &r)
	slices.Sort(r.Uses)
	r.Uses = slices.Compact(r.Uses)
	slices.Sort(r.Needs)
	r.Needs = slices.Compact(r.Needs)
	return r
}

func interpolate(s string, lookup func(string) (string, bool), r *Interpolated) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		if s[i] != '$' || i+1 == len(s) {
			b.WriteByte(s[i])
			i++
			continue
		}
		switch c := s[i+1]; {
		case c == '$':
			b.WriteByte('$')
			i += 2
		case c == '{':
			end := closing(s, i+2)
			if end < 0 {
				b.WriteString(s[i:])
				return b.String()
			}
			b.WriteString(reference(s[i+2:end], lookup, r))
			i = end + 1
		case nameStart(c):
			j := i + 2
			for j < len(s) && nameByte(s[j]) {
				j++
			}
			b.WriteString(reference(s[i+1:j], lookup, r))
			i = j
		default:
			b.WriteByte('$')
			i++
		}
	}
	return b.String()
}

// closing finds the } that ends the reference whose body starts at from,
// counting the references nested inside it; -1 when there is none.
func closing(s string, from int) int {
	depth := 0
	for i := from; i < len(s); i++ {
		switch {
		case s[i] == '$' && i+1 < len(s) && s[i+1] == '$':
			i++
		case s[i] == '$' && i+1 < len(s) && s[i+1] == '{':
			depth++
			i++
		case s[i] == '}':
			if depth == 0 {
				return i
			}
			depth--
		}
	}
	return -1
}

func nameStart(c byte) bool { return c == '_' || c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' }
func nameByte(c byte) bool  { return nameStart(c) || c >= '0' && c <= '9' }

// reference fills in one reference's body: NAME, then perhaps an operator
// and its argument.
func reference(body string, lookup func(string) (string, bool), r *Interpolated) string {
	j := 0
	for j < len(body) && nameByte(body[j]) {
		j++
	}
	name, rest := body[:j], body[j:]
	if name == "" || !nameStart(name[0]) {
		return "${" + body + "}"
	}
	r.Uses = append(r.Uses, name)
	v, set := lookup(name)
	op := ""
	for _, o := range []string{":-", ":?", ":+", "-", "?", "+"} {
		if strings.HasPrefix(rest, o) {
			op, rest = o, rest[len(o):]
			break
		}
	}
	if op == "" && rest != "" {
		return "${" + body + "}" // not a reference Compose reads
	}
	full := set && v != ""
	switch op {
	case "":
		if !set {
			r.Needs = append(r.Needs, name)
		}
		return v
	case ":-":
		if full {
			return v
		}
		d := interpolate(rest, lookup, r)
		r.fallback(name, d)
		return d
	case "-":
		if set {
			return v
		}
		d := interpolate(rest, lookup, r)
		r.fallback(name, d)
		return d
	case ":?":
		if !full {
			r.Needs = append(r.Needs, name)
			r.refuse(name, rest)
		}
		return v
	case "?":
		if !set {
			r.Needs = append(r.Needs, name)
			r.refuse(name, rest)
		}
		return v
	case ":+":
		if full {
			return interpolate(rest, lookup, r)
		}
		return ""
	default: // "+"
		if set {
			return interpolate(rest, lookup, r)
		}
		return ""
	}
}

// refuse records Compose's message for a required variable with no value
// (compose-go's MissingRequiredError).
func (r *Interpolated) refuse(name, message string) {
	if message == "" {
		r.Refused = append(r.Refused, "required variable "+name+" is missing a value")
		return
	}
	r.Refused = append(r.Refused, "required variable "+name+" is missing a value: "+message)
}

// fallback records the default a reference gives with nothing set; the
// first one written wins.
func (r *Interpolated) fallback(name, value string) {
	if r.Defaults == nil {
		r.Defaults = map[string]string{}
	}
	if _, ok := r.Defaults[name]; !ok {
		r.Defaults[name] = value
	}
}

// checkFromVars refuses a setting that is not one a variable can set.
func (s *Settings) checkFromVars() error {
	for k, v := range s.FromVars {
		if _, ok := fromWords[k]; !ok {
			return actions.Invalid(fmt.Sprintf("%s cannot be set from a variable.", k))
		}
		if len(v) > 1024 {
			return actions.Invalid("A setting written with a variable can be at most 1024 characters.")
		}
	}
	if len(s.CommandLine) > 8192 || len(s.EntrypointLine) > 8192 {
		return actions.Invalid("A command written on one line can be at most 8192 characters.")
	}
	return nil
}

// KeepFromVars drops each setting a person changed by hand from FromVars, so
// what they set is what runs: before is the settings as they were.
func (s *Settings) KeepFromVars(before Settings) {
	changed := map[string]bool{
		FromMemory:      s.MemoryBytes != before.MemoryBytes,
		FromCPU:         s.CPU != before.CPU,
		FromShm:         s.ShmBytes != before.ShmBytes,
		FromStopGrace:   s.StopGrace != before.StopGrace,
		FromReplicas:    s.Replicas != before.Replicas,
		FromInterval:    s.Health.Kind != before.Health.Kind || s.Health.Timeout != before.Health.Timeout,
		FromTimeout:     s.Health.Kind != before.Health.Kind || s.Health.Timeout != before.Health.Timeout,
		FromStartPeriod: s.Health.Kind != before.Health.Kind || s.Health.Timeout != before.Health.Timeout,
		FromRetries:     s.Health.Kind != before.Health.Kind || s.Health.Timeout != before.Health.Timeout,
	}
	for k := range s.FromVars {
		if changed[k] {
			delete(s.FromVars, k)
		}
	}
	if len(s.FromVars) == 0 {
		s.FromVars = nil
	}
	// A command or entrypoint written by hand runs as written (#1427).
	if !slices.Equal(s.Command, before.Command) {
		s.FillCommand = false
	}
	if !slices.Equal(s.Entrypoint, before.Entrypoint) || s.NoEntrypoint != before.NoEntrypoint {
		s.FillEntrypoint = false
	}
	if !s.FillCommand {
		s.CommandLine = ""
	}
	if !s.FillEntrypoint {
		s.EntrypointLine = ""
	}
}

// CommandWords are the command's words as the file wrote them, the line
// as one word when it wrote one: what is filled in at each deploy.
func (s Settings) CommandWords() []string {
	if s.CommandLine != "" {
		return []string{s.CommandLine}
	}
	return s.Command
}

// EntrypointWords is CommandWords for the entrypoint.
func (s Settings) EntrypointWords() []string {
	if s.EntrypointLine != "" {
		return []string{s.EntrypointLine}
	}
	return s.Entrypoint
}

// Filled is s with each setting in FromVars read from vars, the variables
// the part gets at this deploy. A setting whose variables give it no value
// keeps the value it has (a required variable that is not set holds the
// deploy on its own). problems says each value that cannot be read, or that
// is out of bounds; a deploy is held on them, as Compose refuses to start.
func (s Settings) Filled(vars map[string]string) (out Settings, problems []string) {
	out = s
	if len(s.FromVars) == 0 && !s.FillCommand && !s.FillEntrypoint {
		return out, nil
	}
	lookup := func(n string) (string, bool) { v, ok := vars[n]; return v, ok }
	// The command and the entrypoint, as Compose fills them in (#1427): a
	// list word by word, a line whole and then split into words.
	fill := func(what string, words []string, line string) []string {
		if line != "" {
			r := Interpolate(line, lookup)
			for _, m := range r.Refused {
				problems = append(problems, "its "+what+" says: "+m+".")
			}
			var split types.ShellCommand
			if err := split.DecodeMapstructure(r.Value); err != nil {
				problems = append(problems, "its "+what+" is written as "+line+", which cannot be split into words once filled in.")
				return words
			}
			return []string(split)
		}
		filled := make([]string, len(words))
		for i, w := range words {
			r := Interpolate(w, lookup)
			filled[i] = r.Value
			for _, m := range r.Refused {
				problems = append(problems, "its "+what+" says: "+m+".")
			}
		}
		return filled
	}
	if s.FillEntrypoint {
		out.Entrypoint = fill("entrypoint", s.Entrypoint, s.EntrypointLine)
	}
	if s.FillCommand {
		out.Command = fill("command", s.Command, s.CommandLine)
	}
	keys := make([]string, 0, len(s.FromVars))
	for k := range s.FromVars {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	values := map[string]string{}
	for _, k := range keys {
		r := Interpolate(s.FromVars[k], lookup)
		values[k] = strings.TrimSpace(r.Value)
		// A variable set but empty that leaves the setting empty: Compose
		// refuses it, so the deploy is held too, never the stored value
		// used in its place (#1238).
		if values[k] == "" {
			for _, u := range r.Uses {
				// Only when it matters: ${C:-} is empty either way, while
				// ${M} and ${M-x} read the empty value as given.
				without := Interpolate(s.FromVars[k], func(n string) (string, bool) {
					if n == u {
						return "", false
					}
					return lookup(n)
				})
				if v, set := vars[u]; set && strings.TrimSpace(v) == "" && (strings.TrimSpace(without.Value) != "" || slices.Contains(without.Needs, u)) {
					problems = append(problems, fmt.Sprintf("its %s is written as %s, and %s is set but empty; give it a value, or remove it.", fromWords[k][0], s.FromVars[k], u))
					break
				}
			}
		}
	}
	bad := func(k string) {
		w := fromWords[k]
		problems = append(problems, fmt.Sprintf("its %s is written as %s, which gives \"%s\"; it must be %s.", w[0], s.FromVars[k], values[k], w[1]))
	}
	size := func(k string, to *int64) {
		if v := values[k]; v != "" {
			var u types.UnitBytes
			if err := u.DecodeMapstructure(v); err != nil || u < 0 {
				bad(k)
				return
			}
			*to = int64(u)
		}
	}
	duration := func(k string, to *time.Duration) bool {
		v := values[k]
		if v == "" {
			return false
		}
		var d types.Duration
		if err := d.DecodeMapstructure(v); err != nil || d < 0 {
			bad(k)
			return false
		}
		*to = time.Duration(d)
		return true
	}
	size(FromMemory, &out.MemoryBytes)
	size(FromShm, &out.ShmBytes)
	if v := values[FromCPU]; v != "" {
		if c, err := strconv.ParseFloat(v, 64); err == nil && c >= 0 {
			out.CPU = c
		} else {
			bad(FromCPU)
		}
	}
	if v := values[FromReplicas]; v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			out.Replicas = n
		} else {
			bad(FromReplicas)
		}
	}
	var grace time.Duration
	if duration(FromStopGrace, &grace) {
		out.StopGrace = Duration{grace}
	}
	// The health check's window is worked out from all four of its timings
	// again, Compose's own for those not written.
	if out.Health.Kind == "exec" && slices.ContainsFunc(keys, func(k string) bool { return strings.HasPrefix(k, "health.") }) {
		interval, timeout, start, retries := composeInterval, composeTimeout, time.Duration(0), uint64(composeRetries)
		duration(FromInterval, &interval)
		duration(FromTimeout, &timeout)
		duration(FromStartPeriod, &start)
		if v := values[FromRetries]; v != "" {
			if n, err := strconv.ParseUint(v, 10, 32); err == nil {
				retries = n
			} else {
				bad(FromRetries)
			}
		}
		out.Health.Timeout = Duration{HealthWindow(start, interval, timeout, retries)}
	}
	if len(problems) == 0 {
		if out.ShmBytes > MaxShmBytes {
			out.ShmBytes = MaxShmBytes // as an import does (#761)
		}
		if err := out.Check(); err != nil {
			problems = append(problems, err.Error())
		}
	}
	return out, problems
}

// ReadableAlone says whether a setting written as e (a key of FromVars) can
// be used with no variable set: a default that cannot be read or is out of
// bounds (shm_size: ${S:-lots}, mem_limit: ${M:-5m}) needs a value (#1238).
func ReadableAlone(key, e string) bool {
	st := Defaults()
	st.Health = Health{Kind: "exec", Command: []string{"true"}}
	st.FromVars = map[string]string{key: e}
	_, problems := st.Filled(map[string]string{})
	return len(problems) == 0
}
