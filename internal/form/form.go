// Package form derives the shape of a BSI catalogue state and compares it with
// the shape that has been accepted before.
//
// The shape is a set of plain statements, derived without a hand-picked list of
// features:
//
//	control.props[label] card=1          a path occurs once per element
//	control.id shape=_uuid               the kind of value found at a path
//	control.props[sec_level] value=…     a value of a closed enumeration
//	control has subcontrol               which element contains which
//	csv practices.csv columns=…          the header of an input CSV
//
// A path is abstract: props and parts are told apart by their name, links by
// their rel. Elements are practice (top-level group), group, control and
// subcontrol.
//
// The accepted shape is the union of every shape a person has accepted. A
// state is stopped only by something new: a statement that is not in the
// accepted shape. Statements that disappear are reported but do not stop,
// because a reader that misses a required field fails loudly anyway, while a
// new field or a new kind of value is what a reader can misread silently.
package form

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// FormatVersion is the version of the accepted-shape file.
const FormatVersion = 1

// EnumMax is the largest number of distinct values for which a prop is treated
// as a closed enumeration when it is seen for the first time. Once a prop has
// been accepted as an enumeration it stays one, whatever its number of values.
const EnumMax = 12

// Form is the shape of one or more catalogue states.
type Form struct {
	Format     int      `json:"format"`
	Enums      []string `json:"enums"`
	Statements []string `json:"statements"`
}

// Report is the difference between an accepted shape and a current one.
type Report struct {
	Stop []string // new statements about catalogue content: stop
	Info []string // new statements about metadata and back matter: report only
	Gone []string // accepted statements not seen in the current state: report only
}

// Stopped tells whether the current state must not be processed further.
func (r Report) Stopped() bool { return len(r.Stop) > 0 }

// Relevant tells whether a statement concerns content that facts are read from.
// Metadata and back matter are reported but never stop a state.
func Relevant(statement string) bool {
	return !strings.HasPrefix(statement, "catalog.metadata") &&
		!strings.HasPrefix(statement, "catalog.back-matter")
}

// Derive returns the shape of a decoded catalogue document and the CSV headers
// of its namespace files (file name -> columns). knownEnums lists props that
// are enumerations from earlier states.
func Derive(doc any, csvHeaders map[string][]string, knownEnums []string) (*Form, error) {
	root, ok := doc.(map[string]any)
	if !ok {
		return nil, errors.New("document is not a JSON object")
	}
	cat, ok := root["catalog"].(map[string]any)
	if !ok {
		return nil, errors.New(`document has no object "catalog"`)
	}
	d := deriver{statements: map[string]bool{}, values: map[string]map[string]bool{}}
	if err := d.element(cat, "catalog"); err != nil {
		return nil, err
	}

	known := map[string]bool{}
	for _, e := range knownEnums {
		known[e] = true
	}
	enums := map[string]bool{}
	for path, vals := range d.values {
		if len(vals) <= EnumMax || known[path] {
			enums[path] = true
			for v := range vals {
				d.statements[path+" value="+v] = true
			}
		}
	}
	for e := range known { // an enumeration keeps its place even if the prop is gone
		enums[e] = true
	}

	for name, cols := range csvHeaders {
		d.statements["csv "+name+" columns="+strings.Join(cols, "|")] = true
	}
	return &Form{Format: FormatVersion, Enums: sortedKeys(enums), Statements: sortedKeys(d.statements)}, nil
}

// Compare returns what is new and what is gone in current against accepted.
func Compare(accepted, current *Form) Report {
	acc := set(accepted.Statements)
	cur := set(current.Statements)
	var r Report
	for _, s := range current.Statements {
		if !acc[s] {
			if Relevant(s) {
				r.Stop = append(r.Stop, s)
			} else {
				r.Info = append(r.Info, s)
			}
		}
	}
	for _, s := range accepted.Statements {
		if !cur[s] {
			r.Gone = append(r.Gone, s)
		}
	}
	return r
}

// Accept returns the union of accepted and current: the shape after a person
// has accepted current.
func Accept(accepted, current *Form) *Form {
	st := set(accepted.Statements)
	for _, s := range current.Statements {
		st[s] = true
	}
	en := set(accepted.Enums)
	for _, e := range current.Enums {
		en[e] = true
	}
	return &Form{Format: FormatVersion, Enums: sortedKeys(en), Statements: sortedKeys(st)}
}

// Parse reads an accepted-shape file.
func Parse(data []byte) (*Form, error) {
	var f Form
	dec := json.NewDecoder(strings.NewReader(string(data)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&f); err != nil {
		return nil, fmt.Errorf("accepted shape: %w", err)
	}
	if f.Format != FormatVersion {
		return nil, fmt.Errorf("accepted shape: format %d, expected %d", f.Format, FormatVersion)
	}
	return &f, nil
}

// Marshal writes a shape as indented JSON with one statement per line.
func Marshal(f *Form) ([]byte, error) {
	b, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

type deriver struct {
	statements map[string]bool
	values     map[string]map[string]bool // prop path -> values seen
}

// element records the shape of one element of the given kind and recurses into
// its child elements.
func (d *deriver) element(obj map[string]any, kind string) error {
	counts := map[string]int{}
	d.fields(obj, kind, counts)
	for path, n := range counts {
		d.statements[path+" card="+card(n)] = true
	}
	for _, key := range []string{"groups", "controls"} {
		raw, present := obj[key]
		if !present {
			continue
		}
		children, ok := raw.([]any)
		if !ok {
			return fmt.Errorf("%s.%s is not an array", kind, key)
		}
		childKind := childKind(kind, key)
		for _, c := range children {
			child, ok := c.(map[string]any)
			if !ok {
				return fmt.Errorf("%s.%s holds a value that is not an object", kind, key)
			}
			d.statements[kind+" has "+childKind] = true
			if err := d.element(child, childKind); err != nil {
				return err
			}
		}
	}
	return nil
}

// fields records every path below one element, without descending into child
// elements. counts collects how often each path occurs in this element.
func (d *deriver) fields(x any, path string, counts map[string]int) {
	switch v := x.(type) {
	case map[string]any:
		for _, key := range sortedKeys(v) {
			if key == "groups" || key == "controls" {
				continue
			}
			val := v[key]
			list, isList := val.([]any)
			switch {
			case isList && (key == "props" || key == "parts" || key == "links"):
				for _, item := range list {
					q := path + "." + key + "[" + qualifier(key, item) + "]"
					counts[q]++
					if key == "props" {
						d.recordValue(q, item)
					}
					d.fields(item, q, counts)
				}
			case isList:
				q := path + "." + key + "[]"
				counts[q] += len(list)
				for _, item := range list {
					d.fields(item, q, counts)
				}
			default:
				q := path + "." + key
				counts[q]++
				d.fields(val, q, counts)
			}
		}
	case []any: // an array directly inside an array
		for _, item := range v {
			d.fields(item, path+"[]", counts)
		}
	default:
		d.statements[path+" shape="+shape(v)] = true
	}
}

func (d *deriver) recordValue(path string, item any) {
	obj, ok := item.(map[string]any)
	if !ok {
		return
	}
	val := "<missing>"
	if raw, present := obj["value"]; present {
		if s, ok := raw.(string); ok {
			val = s
		} else {
			val = "<" + shape(raw) + ">"
		}
	}
	if d.values[path] == nil {
		d.values[path] = map[string]bool{}
	}
	d.values[path][val] = true
}

// qualifier names an item of props or parts by its name and a link by its rel.
func qualifier(key string, item any) string {
	field := "name"
	if key == "links" {
		field = "rel"
	}
	obj, ok := item.(map[string]any)
	if !ok {
		return "?"
	}
	s, ok := obj[field].(string)
	if !ok {
		return "?"
	}
	return s
}

func childKind(parent, key string) string {
	if key == "groups" {
		if parent == "catalog" {
			return "practice"
		}
		return "group"
	}
	if parent == "practice" || parent == "group" {
		return "control"
	}
	return "subcontrol"
}

func card(n int) string {
	switch n {
	case 0:
		return "0"
	case 1:
		return "1"
	}
	return "n"
}

const uuidRE = `[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`

var shapes = []struct {
	name string
	re   *regexp.Regexp
}{
	{"uuid", regexp.MustCompile(`^` + uuidRE + `$`)},
	{"_uuid", regexp.MustCompile(`^_` + uuidRE + `$`)},
	{"#uuid", regexp.MustCompile(`^#_?` + uuidRE + `$`)},
	{"#other", regexp.MustCompile(`^#`)},
	{"kennung", regexp.MustCompile(`^[A-Z]+(\.[0-9]+)*$`)},
	{"ziffern", regexp.MustCompile(`^[0-9]+$`)},
	{"param-alt", regexp.MustCompile(`^[a-z]+(\.[0-9]+)+-prm[0-9]+$`)},
}

// shape names the kind of a leaf value. The order of the patterns matters.
func shape(v any) string {
	switch t := v.(type) {
	case nil:
		return "null"
	case bool:
		return "bool"
	case json.Number:
		return "num"
	case string:
		for _, s := range shapes {
			if s.re.MatchString(t) {
				return s.name
			}
		}
		return "text"
	}
	return fmt.Sprintf("unknown-%T", v)
}

func set(list []string) map[string]bool {
	m := make(map[string]bool, len(list))
	for _, s := range list {
		m[s] = true
	}
	return m
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
