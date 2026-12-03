// Typed Compose fields written with variables ("${HOST_PORT:-5432}:5432").
// The planner keeps ${VAR} references as written (so they can be found), but
// a port, number or switch has to be read as one, and one that cannot be
// read must never make the whole file fail (#894). This file settles those
// fields before the file is loaded.
package compose

import (
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/compose-spec/compose-go/v2/types"
	"go.yaml.in/yaml/v3"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
)

// unset looks up a variable that is not set: at import, nothing outside the
// file is.
func unset(string) (string, bool) { return "", false }

// resolveTyped replaces each reference in s with its default, as Compose
// does with nothing set ($${X} is the text ${X}). missing is true when one
// had no default (${X}, ${X:?msg}), so the value cannot be trusted.
func resolveTyped(s string) (out string, missing bool) {
	r := services.Interpolate(s, unset)
	return r.Value, len(r.Needs) > 0
}

var (
	portTail = regexp.MustCompile(`^\d+(-\d+)?(/(tcp|udp|sctp))?$`)
	portHead = regexp.MustCompile(`^(\d+(-\d+)?|[0-9a-fA-F.\[\]]+)?$`)
)

// readablePort turns a short-form port string into one the planner can load:
// the host side is dropped when it cannot be known, and "" is returned when
// the container side cannot be read at all.
func readablePort(s string) (string, bool) {
	r, missing := resolveTyped(strings.TrimSpace(s))
	parts := strings.Split(r, ":")
	last := strings.TrimSpace(parts[len(parts)-1])
	if !portTail.MatchString(last) {
		return "", false
	}
	if missing || len(parts) > 3 {
		return last, true
	}
	for _, h := range parts[:len(parts)-1] {
		if !portHead.MatchString(h) {
			return last, true
		}
	}
	return strings.Join(parts, ":"), true
}

// typedField is how compose-go decodes a key of a Compose file: typed when a
// value written there is read as a number, byte size, duration or switch (so
// a ${NAME:-default} in it has to be settled first), with the keys under it.
// It is worked out from compose-go's own types, not a list, so a typed field
// compose-go adds is settled too (#1229).
type typedField struct {
	typed  bool
	fields map[string]*typedField // a struct's keys
	elem   *typedField            // a list's or map's items
}

// serviceFields is a service's keys, as compose-go decodes them.
var serviceFields = fieldsOf(reflect.TypeOf(types.ServiceConfig{}), map[reflect.Type]*typedField{})

// sections are the parts of a Compose file whose entries have typed fields,
// with what an entry is called in a note.
var sections = []struct {
	key, word string
	fields    *typedField
}{
	{"services", "", serviceFields},
	{"networks", "network ", fieldsOf(reflect.TypeOf(types.NetworkConfig{}), map[reflect.Type]*typedField{})},
	{"volumes", "volume ", fieldsOf(reflect.TypeOf(types.VolumeConfig{}), map[reflect.Type]*typedField{})},
	{"configs", "config ", fieldsOf(reflect.TypeOf(types.ConfigObjConfig{}), map[reflect.Type]*typedField{})},
	{"secrets", "secret ", fieldsOf(reflect.TypeOf(types.SecretConfig{}), map[reflect.Type]*typedField{})},
}

func fieldsOf(t reflect.Type, seen map[reflect.Type]*typedField) *typedField {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if f, ok := seen[t]; ok {
		return f
	}
	f := &typedField{}
	seen[t] = f
	switch t.Kind() {
	case reflect.Bool, reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Float32, reflect.Float64:
		// types.UnitBytes, types.Duration and NanoCPUs are numbers too.
		f.typed = true
	case reflect.Struct:
		f.fields = map[string]*typedField{}
		named, numbers := 0, true
		for i := range t.NumField() {
			sf := t.Field(i)
			if !sf.IsExported() {
				continue
			}
			name, opts, _ := strings.Cut(sf.Tag.Get("yaml"), ",")
			if name == "-" || strings.HasPrefix(name, "#") {
				continue // extensions (x-...) are kept as written
			}
			child := fieldsOf(sf.Type, seen)
			if strings.Contains(opts, "inline") {
				for k, v := range child.fields {
					f.fields[k] = v
					named++
					numbers = numbers && v.typed
				}
				continue
			}
			if name == "" {
				name = strings.ToLower(sf.Name)
			}
			f.fields[name] = child
			named++
			numbers = numbers && child.typed
		}
		// A struct of numbers only (ulimits) is also written as one number.
		f.typed = named > 0 && numbers
	case reflect.Slice, reflect.Array, reflect.Map:
		f.elem = fieldsOf(t.Elem(), seen)
	}
	return f
}

// typedWalk settles each typed value under node, as f says how it is read.
type typedWalk struct {
	svc     string
	changed bool
	say     func(level, format string, a ...any)
	// vars keeps each value written with a variable, by its path, so a
	// setting can be read from the variable again at each deploy (#1236).
	vars map[string]string
}

// settle reads a typed value written with variables as Compose does with
// nothing set: its default. One with no default is left out: a variable it
// cannot do without (${X}, ${X:?msg}) is required, as Compose refuses to
// start without it; any other is empty, and the note says what that means.
func (w *typedWalk) settle(s, where string) (any, bool) {
	w.changed = true
	if w.vars != nil {
		w.vars[where] = s
	}
	r := services.Interpolate(s, unset)
	v := strings.TrimSpace(r.Value)
	switch {
	case len(r.Needs) > 0:
		w.say(Info, "%s: %s is written as %q, so %s must be set in Stackstead.", w.svc, where, s, strings.Join(r.Needs, " and "))
		return nil, false
	case v == "":
		w.say(Warn, "%s: %s is written as %q, which is empty while %s is not set, %s.", w.svc, where, s, strings.Join(r.Uses, " or "), emptyMeans(where))
		return nil, false
	}
	return scalar(v), true
}

// emptyMeans says plainly what a typed field left out means for the part.
func emptyMeans(where string) string {
	switch {
	case where == "mem_limit" || where == "deploy.resources.limits.memory":
		return "so it has no memory limit"
	case where == "cpus" || where == "deploy.resources.limits.cpus":
		return "so it has no CPU limit"
	case where == "pids_limit" || where == "deploy.resources.limits.pids":
		return "so it has no limit on its processes"
	case where == "shm_size":
		return "so it gets Docker's 64 MB of shared memory"
	case where == "stop_grace_period":
		return "so it gets 30 seconds to stop"
	case where == "deploy.replicas":
		return "so one copy runs"
	case strings.HasPrefix(where, "healthcheck."):
		return "so its health check keeps Compose's usual timing"
	}
	return "so it was left out"
}

// walk settles node and returns it (a list may lose items).
func (w *typedWalk) walk(node any, f *typedField, where string) any {
	switch x := node.(type) {
	case map[string]any:
		for _, k := range sortedKeys(x) {
			child := f.elem
			if f.fields != nil {
				child = f.fields[k]
			}
			if child == nil {
				continue
			}
			at := k
			if where != "" {
				at = where + "." + k
			}
			if s, ok := x[k].(string); ok {
				if child.typed && strings.Contains(s, "$") {
					if v, ok := w.settle(s, at); ok {
						x[k] = v
					} else {
						delete(x, k)
					}
				}
				continue
			}
			x[k] = w.walk(x[k], child, at)
		}
	case []any:
		if f.elem == nil {
			return x
		}
		kept := make([]any, 0, len(x))
		for i, e := range x {
			at := where + "[" + strconv.Itoa(i) + "]"
			if s, ok := e.(string); ok && f.elem.typed && strings.Contains(s, "$") {
				if v, ok := w.settle(s, at); ok {
					kept = append(kept, v)
				}
				continue
			}
			kept = append(kept, w.walk(e, f.elem, at))
		}
		return kept
	}
	return node
}

// settleTyped rewrites the fields above in a Compose file so it loads, and
// says what it changed. written is each service's typed values written with
// a variable, by path (deploy.resources.limits.memory), as written.
func settleTyped(file []byte) (out []byte, notes []ReportLine, written map[string]map[string]string, err error) {
	if !strings.Contains(string(file), "$") {
		return file, nil, nil, nil
	}
	var doc map[string]any
	if err := yaml.Unmarshal(file, &doc); err != nil {
		return nil, nil, nil, fmt.Errorf("this is not a Compose file: %w", err)
	}
	svcs, _ := doc["services"].(map[string]any)
	changed := false
	sayAt := func(level, format string, a ...any) {
		notes = append(notes, ReportLine{Level: level, Text: fmt.Sprintf(format, a...)})
	}
	say := func(format string, a ...any) { sayAt(Info, format, a...) }
	written = map[string]map[string]string{}
	for _, n := range sortedKeys(svcs) {
		svc, ok := svcs[n].(map[string]any)
		if !ok {
			continue
		}
		if ports, ok := svc["ports"].([]any); ok {
			var kept []any
			for _, e := range ports {
				switch v := e.(type) {
				case string:
					if !strings.Contains(v, "$") {
						kept = append(kept, e)
						continue
					}
					changed = true
					if r, ok := readablePort(v); ok {
						kept = append(kept, r)
						if r != v {
							say("%s: port %q was read as %q (its host port is Stackstead's to publish).", n, v, r)
						}
					} else {
						say("%s: port %q could not be read and was left out; the web address needs its app port set in Settings.", n, v)
					}
				case map[string]any:
					if tgt, ok := v["target"].(string); ok && strings.Contains(tgt, "$") {
						changed = true
						r, miss := resolveTyped(tgt)
						var num int
						if _, err := fmt.Sscan(r, &num); err != nil || miss || num <= 0 {
							say("%s: a port whose number is %q could not be read and was left out.", n, tgt)
							continue
						}
						v["target"] = num
					}
					if pub, ok := v["published"].(string); ok && strings.Contains(pub, "$") {
						changed = true
						r, miss := resolveTyped(pub)
						if miss || r == "" {
							delete(v, "published")
						} else {
							v["published"] = r
						}
					}
					kept = append(kept, v)
				default:
					kept = append(kept, e)
				}
			}
			svc["ports"] = kept
		}
		if ex, ok := svc["expose"].([]any); ok {
			var kept []any
			for _, e := range ex {
				s, isStr := e.(string)
				if !isStr || !strings.Contains(s, "$") {
					kept = append(kept, e)
					continue
				}
				changed = true
				if r, miss := resolveTyped(s); !miss && portTail.MatchString(r) {
					kept = append(kept, r)
				} else {
					say("%s: expose %q could not be read and was left out.", n, s)
				}
			}
			svc["expose"] = kept
		}
		// Every other typed field, ports and expose done above.
		rest := map[string]any{}
		for k, v := range svc {
			if k != "ports" && k != "expose" {
				rest[k] = v
			}
		}
		w := typedWalk{svc: n, say: sayAt, vars: map[string]string{}}
		rest = w.walk(rest, serviceFields, "").(map[string]any)
		if len(w.vars) > 0 {
			written[n] = w.vars
		}
		if w.changed {
			changed = true
			for k := range svc {
				if _, ok := rest[k]; !ok && k != "ports" && k != "expose" {
					delete(svc, k)
				}
			}
			for k, v := range rest {
				svc[k] = v
			}
		}
	}
	for _, sec := range sections[1:] {
		entries, _ := doc[sec.key].(map[string]any)
		for _, n := range sortedKeys(entries) {
			w := typedWalk{svc: sec.word + n, say: sayAt}
			entries[n] = w.walk(entries[n], sec.fields, "")
			changed = changed || w.changed
		}
	}
	if !changed {
		return file, nil, nil, nil
	}
	out, err = yaml.Marshal(doc)
	return out, notes, written, err
}

// scalar reads a resolved text as a number or a switch, as YAML would.
func scalar(s string) any {
	var v any
	if err := yaml.Unmarshal([]byte(s), &v); err != nil {
		return s
	}
	return v
}

// fieldPath is a field compose-go names in an error:
// 'services[worker-video].deploy.resources.limits.memory'.
var (
	fieldPath = regexp.MustCompile(`'((?:services|networks|volumes|configs|secrets)\[[^\]]+\](?:\.[^.\[' ]+|\[[^\]]+\])*)'`)
	pathStep  = regexp.MustCompile(`\.([^.\[]+)|\[([^\]]+)\]`)
)

// leaveOut takes out of file each field compose-go could not read (err names
// them), so one field never makes the whole file unreadable (#1229). The
// note shows the value as orig, the file as written, has it. ok is false
// when err names no field that could be taken out.
//
// A service's field written with a variable whose default cannot be read
// (shm_size: ${S:-lots}) is taken out of what is loaded but kept in left
// only when it is not in written: it is still read from the variable at each
// deploy, so setting the variable sets it (#1238).
func leaveOut(file, orig []byte, err error, written map[string]map[string]string) (out []byte, notes []ReportLine, left [][2]string, ok bool) {
	paths := fieldPath.FindAllStringSubmatch(err.Error(), -1)
	if len(paths) == 0 {
		return nil, nil, nil, false
	}
	var doc, was map[string]any
	if yaml.Unmarshal(file, &doc) != nil {
		return nil, nil, nil, false
	}
	_ = yaml.Unmarshal(orig, &was)
	for _, m := range paths {
		top, rest, _ := strings.Cut(m[1], "[")
		name, tail, _ := strings.Cut(rest, "]")
		var steps []string
		for _, st := range pathStep.FindAllStringSubmatch(tail, -1) {
			steps = append(steps, st[1]+st[2])
		}
		if len(steps) == 0 {
			continue
		}
		// Only a number, size, duration or switch is left out: anything
		// else compose-go cannot read refuses the file, as before.
		word, f := "", (*typedField)(nil)
		for _, sec := range sections {
			if sec.key == top {
				word, f = sec.word, sec.fields
			}
		}
		if !typedAt(f, steps) {
			continue
		}
		at := []string{top, name}
		at = append(at, steps...)
		value, found := lookup(was, at)
		if !found {
			value, _ = lookup(doc, at)
		}
		if !remove(doc, at) {
			continue
		}
		ok = true
		if top == "services" {
			if e, viaVar := written[name][pathText(steps)]; viaVar && fromVarPaths[pathText(steps)] && len(services.Interpolate(e, unset).Uses) > 0 {
				notes = append(notes, ReportLine{Level: Warn, Text: fmt.Sprintf("%s: %s is written as %s, whose default cannot be read; it is read from %s at each deploy, which waits until that is a value it can read.",
					name, pathText(steps), quoted(e), strings.Join(varNames(e), " or "))})
				continue
			}
			left = append(left, [2]string{name, pathText(steps)})
		}
		notes = append(notes, ReportLine{Level: Warn, Text: fmt.Sprintf("%s%s: %s is written as %v, which could not be read; it was left out.", word, name, pathText(steps), quoted(value))})
	}
	if !ok {
		return nil, nil, nil, false
	}
	out, mErr := yaml.Marshal(doc)
	return out, notes, left, mErr == nil
}

// fromVarPaths are the fields a variable sets at each deploy (fromVars).
var fromVarPaths = map[string]bool{"shm_size": true, "stop_grace_period": true, "deploy.replicas": true, "mem_limit": true, "cpus": true,
	"deploy.resources.limits.memory": true, "deploy.resources.limits.cpus": true,
	"healthcheck.interval": true, "healthcheck.timeout": true, "healthcheck.start_period": true, "healthcheck.retries": true}

// varNames are the variables a value refers to, in order, each once.
func varNames(s string) []string {
	var out []string
	for _, m := range varRef.FindAllStringSubmatch(s, -1) {
		if !slices.Contains(out, m[1]) {
			out = append(out, m[1])
		}
	}
	return out
}

var varRef = regexp.MustCompile(`\$\{?([A-Za-z_][A-Za-z0-9_]*)`)

func quoted(v any) string {
	if s, ok := v.(string); ok {
		return strconv.Quote(s)
	}
	return fmt.Sprint(v)
}

// step goes one key or list index down a decoded YAML value.
func step(node any, key string) (any, bool) {
	switch x := node.(type) {
	case map[string]any:
		v, ok := x[key]
		return v, ok
	case []any:
		i, err := strconv.Atoi(key)
		if err != nil || i < 0 || i >= len(x) {
			return nil, false
		}
		return x[i], true
	}
	return nil, false
}

func lookup(node any, at []string) (any, bool) {
	for _, k := range at {
		var ok bool
		if node, ok = step(node, k); !ok {
			return nil, false
		}
	}
	return node, true
}

// remove takes the value at at out of the map or list that holds it.
func remove(doc map[string]any, at []string) bool {
	parent, ok := lookup(doc, at[:len(at)-1])
	if !ok {
		return false
	}
	last := at[len(at)-1]
	switch x := parent.(type) {
	case map[string]any:
		if _, ok := x[last]; !ok {
			return false
		}
		delete(x, last)
		return true
	case []any:
		// A list item: the list is put back without it (#1236).
		i, err := strconv.Atoi(last)
		if err != nil || i < 0 || i >= len(x) || len(at) < 2 {
			return false
		}
		holder, ok := lookup(doc, at[:len(at)-2])
		m, isMap := holder.(map[string]any)
		if !ok || !isMap {
			return false
		}
		m[at[len(at)-2]] = append(append([]any{}, x[:i]...), x[i+1:]...)
		return true
	}
	return false
}

// typedAt says whether the field at steps under f is a typed one.
func typedAt(f *typedField, steps []string) bool {
	for _, k := range steps {
		if f == nil {
			return false
		}
		if f.fields != nil {
			f = f.fields[k]
		} else {
			f = f.elem
		}
	}
	return f != nil && f.typed
}

// pathText writes a field's path as a person reads it: devices[0].count.
func pathText(steps []string) string {
	var b strings.Builder
	for i, k := range steps {
		if _, err := strconv.Atoi(k); err == nil {
			b.WriteString("[" + k + "]")
			continue
		}
		if i > 0 {
			b.WriteString(".")
		}
		b.WriteString(k)
	}
	return b.String()
}
