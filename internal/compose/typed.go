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
	"strconv"
	"strings"

	"github.com/compose-spec/compose-go/v2/types"
	"go.yaml.in/yaml/v3"
)

// varRef is one ${NAME}, ${NAME:-x}, ${NAME-x}, ${NAME:?m} or bare $NAME.
var varRef = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)(?:(:?[-?+])([^}]*))?\}|\$([A-Za-z_][A-Za-z0-9_]*)`)

// resolveTyped replaces each reference in s with its default. missing is
// true when one had none (it became empty), so the value cannot be trusted.
func resolveTyped(s string) (out string, missing bool) {
	out = varRef.ReplaceAllStringFunc(s, func(m string) string {
		g := varRef.FindStringSubmatch(m)
		if g[4] == "" && (g[2] == "-" || g[2] == ":-") {
			if g[3] != "" {
				return g[3]
			}
		}
		missing = true
		return ""
	})
	return out, missing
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
	say     func(format string, a ...any)
}

func (w *typedWalk) settle(s, where string) (any, bool) {
	w.changed = true
	if r, miss := resolveTyped(s); !miss && r != "" {
		return scalar(r), true
	}
	w.say("%s: %s is written as %q, with no default; it was left at its normal value.", w.svc, where, s)
	return nil, false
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
// says what it changed.
func settleTyped(file []byte) ([]byte, []ReportLine, error) {
	if !strings.Contains(string(file), "$") {
		return file, nil, nil
	}
	var doc map[string]any
	if err := yaml.Unmarshal(file, &doc); err != nil {
		return nil, nil, fmt.Errorf("this is not a Compose file: %w", err)
	}
	svcs, _ := doc["services"].(map[string]any)
	var notes []ReportLine
	changed := false
	say := func(format string, a ...any) {
		notes = append(notes, ReportLine{Level: Info, Text: fmt.Sprintf(format, a...)})
	}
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
		w := typedWalk{svc: n, say: say}
		rest = w.walk(rest, serviceFields, "").(map[string]any)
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
			w := typedWalk{svc: sec.word + n, say: say}
			entries[n] = w.walk(entries[n], sec.fields, "")
			changed = changed || w.changed
		}
	}
	if !changed {
		return file, nil, nil
	}
	out, err := yaml.Marshal(doc)
	return out, notes, err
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
func leaveOut(file, orig []byte, err error) (out []byte, notes []ReportLine, ok bool) {
	paths := fieldPath.FindAllStringSubmatch(err.Error(), -1)
	if len(paths) == 0 {
		return nil, nil, false
	}
	var doc, was map[string]any
	if yaml.Unmarshal(file, &doc) != nil {
		return nil, nil, false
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
		notes = append(notes, ReportLine{Level: Warn, Text: fmt.Sprintf("%s%s: %s is written as %v, which could not be read; it was left out.", word, name, pathText(steps), quoted(value))})
	}
	if !ok {
		return nil, nil, false
	}
	out, mErr := yaml.Marshal(doc)
	return out, notes, mErr == nil
}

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

// remove takes the value at at out of a map that holds it.
func remove(doc map[string]any, at []string) bool {
	parent, ok := lookup(doc, at[:len(at)-1])
	if !ok {
		return false
	}
	m, ok := parent.(map[string]any)
	if !ok {
		return false
	}
	if _, ok := m[at[len(at)-1]]; !ok {
		return false
	}
	delete(m, at[len(at)-1])
	return true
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
