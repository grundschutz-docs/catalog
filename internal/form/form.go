// Package form derives the shape of a BSI catalog state and compares it with
// the shape that has been accepted before.
//
// The shape is a set of plain statements, derived without a hand-picked list of
// fields:
//
//	control.props[label] card=1           a path occurs once per element
//	control.id shapes=_uuid               the kinds of value found at a path in one state
//	control.parts[statement].prose marks=insert|dbrace
//	                                      micro-syntax found in the texts at a path,
//	                                      and "combining" for combining marks (texts
//	                                      must be NFC, readers do not normalise)
//	control.parts[statement].prose char=U+00AD
//	                                      a character in the texts at a path: printable
//	                                      ASCII is left out, the letters of Latin-1 are
//	                                      one class (char=Latin-1), everything else is
//	                                      named by its code point
//	control.props[sec_level] value=...    a value of a closed enumeration
//	control.props[sec_level] ns=...       the namespace a prop refers to
//	control has subcontrol                which element contains which
//	csv practices.csv columns=...         the header of a namespace CSV file
//	csv practices.csv column Kürzel char=U+00AD
//	                                      a character in the cells of a CSV column
//	file practices.csv                    a file in the namespace directory
//
// A path is abstract: props and parts are told apart by their name, links by
// their rel. Elements are practice (top-level group), group, control and
// subcontrol.
//
// A state is compared with the last state a person has accepted (ADR 0004). It
// stops when one of these holds:
//   - a statement about catalog content is not in the last accepted state, for
//     example a mix of old and new identifiers, which forms a new set in
//     "shapes=". The report says "back" for a statement an earlier accepted
//     state had, and "new" for one no accepted state had;
//   - a character statement is new: characters come and go with the text, so
//     one that any accepted state had at its path does not stop;
//   - a required field is missing: a path every element of its kind had in the
//     last accepted state, or a namespace file it had;
//   - an integrity check fails: duplicate ids, a placeholder that names no
//     parameter of its element, a link fragment that names no element.
//
// Enumerations, once found, stay enumerations. Statements that disappear are
// reported but do not stop on their own; required fields cover the ones that
// matter.
package form

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode"
)

// FormatVersion is the version of the accepted-shape file. Format 1 held the
// union of all accepted states (before ADR 0004).
const FormatVersion = 2

// EnumMax is the largest number of distinct values for which a prop is treated
// as a closed enumeration when it is seen for the first time. Once a prop has
// been accepted as an enumeration it stays one, whatever its number of values.
const EnumMax = 12

// markers are the pieces of micro-syntax recorded per text path. A marker that
// appears or disappears at a path changes its "marks=" statement.
var markers = []struct{ name, text string }{
	{"insert", "{{ insert:"},
	{"dbrace", "{{"},
	{"dbracket", "[["},
	{"mdlink", "]("},
	{"lt", "<"},
	{"gt", ">"},
	{"newline", "\n"},
	{"pipe", "|"},
}

// Form is the shape of a catalog state. As an accepted shape it is the shape
// of the last accepted state, with the statements of all earlier accepted
// states that it does not have in Earlier.
type Form struct {
	Format     int      `json:"format"`
	Enums      []string `json:"enums"`
	Required   []string `json:"required"`
	Statements []string `json:"statements"`
	Earlier    []string `json:"earlier"`

	// Only for a derived state, not stored:
	present  map[string]int  // presence token -> number of elements (or files) that have it
	total    map[string]int  // kind -> number of elements
	problems []string        // integrity problems
	notes    []string        // see Report.Note
	chars    map[string]bool // the character statements among Statements
}

// Report is the difference between an accepted shape and a current one.
type Report struct {
	Stop []string // reasons to stop
	Info []string // reported, but do not stop
	Gone []string // accepted statements not seen in the current state
	Note []string // facts about the current state on its own, do not stop
}

// Stopped tells whether the current state must not be processed further.
func (r Report) Stopped() bool { return len(r.Stop) > 0 }

// Relevant tells whether a statement or presence token concerns content that
// facts are read from. Metadata, back matter and, in the mapping file, the
// provenance are reported without stopping, except the OSCAL version.
func Relevant(s string) bool {
	for _, p := range []string{"catalog.metadata.oscal-version", "collection.metadata.oscal-version"} {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	for _, p := range []string{"catalog.metadata", "catalog.back-matter", "collection.metadata", "collection.back-matter", "collection.provenance"} {
		if strings.HasPrefix(s, p) {
			return false
		}
	}
	return true
}

// Namespace describes the namespace directory of a state.
type Namespace struct {
	Files   []string              // every file name in the directory
	Dirs    []string              // every subdirectory name
	Headers map[string][]string   // CSV file name -> header
	Rows    map[string]int        // CSV file name -> number of data rows
	Cells   map[string][][]string // CSV file name -> data rows, for the character profile
}

// Derive returns the shape of a decoded catalog document and its namespace
// directory. knownEnums lists props that are enumerations from earlier states.
func Derive(doc any, ns Namespace, knownEnums []string) (*Form, error) {
	root, ok := doc.(map[string]any)
	if !ok {
		return nil, errors.New("document is not a JSON object")
	}
	cat, ok := root["catalog"].(map[string]any)
	if !ok {
		return nil, errors.New(`document has no object "catalog"`)
	}
	d := newDeriver()
	if err := d.element(cat, "catalog"); err != nil {
		return nil, err
	}
	d.checkLinks()

	for _, name := range ns.Files {
		d.statements["file "+name] = true
		d.present["file "+name] = 1
	}
	for _, name := range ns.Dirs {
		d.statements["namespace directory "+name] = true
	}
	for name, cols := range ns.Headers {
		d.statements["csv "+name+" columns="+strings.Join(cols, "|")] = true
		if ns.Rows[name] > 0 {
			d.present["csv "+name+" has rows"] = 1
		}
		for _, row := range ns.Cells[name] {
			for i, cell := range row {
				if i < len(cols) {
					d.profile("csv "+name+" column "+cols[i], cell)
				}
			}
		}
	}
	d.total["file"] = 1
	d.total["csv"] = 1

	return d.form(knownEnums), nil
}

// Compare returns why current must stop, and what else changed, against accepted.
func Compare(accepted, current *Form) Report {
	var r Report
	r.Stop = append(r.Stop, current.problems...)
	r.Note = append(r.Note, current.notes...)
	for _, token := range accepted.Required {
		have := current.present[token]
		want := current.total[kindOf(token)]
		if have == want && want > 0 {
			continue
		}
		msg := fmt.Sprintf("required %s: present in %d of %d", token, have, want)
		if Relevant(token) {
			r.Stop = append(r.Stop, msg)
		} else {
			r.Info = append(r.Info, msg)
		}
	}
	acc := set(accepted.Statements)
	earlier := set(accepted.Earlier)
	cur := set(current.Statements)
	for _, s := range current.Statements {
		if acc[s] {
			continue
		}
		label := "new "
		if earlier[s] {
			if current.chars[s] {
				continue
			}
			label = "back "
		}
		if Relevant(s) {
			r.Stop = append(r.Stop, label+s)
		} else {
			r.Info = append(r.Info, label+s)
		}
	}
	for _, s := range accepted.Statements {
		if !cur[s] {
			r.Gone = append(r.Gone, s)
		}
	}
	return r
}

// Accept returns the shape after a person has accepted current: its own
// statements and required fields, the enumerations of both, and in Earlier
// every statement an accepted state had that current does not have.
func Accept(accepted, current *Form) *Form {
	cur := set(current.Statements)
	earlier := map[string]bool{}
	for _, list := range [][]string{accepted.Statements, accepted.Earlier} {
		for _, s := range list {
			if !cur[s] {
				earlier[s] = true
			}
		}
	}
	en := set(accepted.Enums)
	for _, e := range current.Enums {
		en[e] = true
	}
	return &Form{
		Format: FormatVersion, Enums: sortedKeys(en), Required: sortedKeys(set(current.Required)),
		Statements: sortedKeys(cur), Earlier: sortedKeys(earlier),
	}
}

// Parse reads an accepted-shape file.
func Parse(data []byte) (*Form, error) {
	var f Form
	dec := json.NewDecoder(strings.NewReader(string(data)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&f); err != nil {
		return nil, fmt.Errorf("accepted shape: %w", err)
	}
	if f.Format == 1 {
		return nil, errors.New("accepted shape: format 1 holds the union of all states (before ADR 0004); rebuild it by replaying the states")
	}
	if f.Format != FormatVersion {
		return nil, fmt.Errorf("accepted shape: format %d, expected %d", f.Format, FormatVersion)
	}
	if f.Enums == nil || f.Required == nil || f.Statements == nil || f.Earlier == nil {
		return nil, errors.New("accepted shape: enums, required, statements and earlier must all be present")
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

type link struct{ from, href string }

type deriver struct {
	statements map[string]bool
	shapes     map[string]map[string]bool // path -> kinds of value in this state
	marks      map[string]map[string]bool // path -> markers in this state
	values     map[string]map[string]bool // prop path -> values
	chars      map[string]map[string]bool // path -> character classes in this state
	classes    map[rune]string            // cache of charClass
	present    map[string]int             // path -> elements that have it
	total      map[string]int             // kind -> elements
	ids        map[string]int             // element id -> occurrences
	resources  map[string]bool            // back-matter resource uuids
	links      []link
	problems   []string
	notes      []string // see Report.Note
}

func newDeriver() *deriver {
	return &deriver{
		statements: map[string]bool{},
		shapes:     map[string]map[string]bool{},
		marks:      map[string]map[string]bool{},
		values:     map[string]map[string]bool{},
		chars:      map[string]map[string]bool{},
		classes:    map[rune]string{},
		present:    map[string]int{},
		total:      map[string]int{},
		ids:        map[string]int{},
		resources:  map[string]bool{},
	}
}

// form closes a derived state: sets of values become statements, and paths that
// every element of a kind has become required.
func (d *deriver) form(knownEnums []string) *Form {
	for path, set := range d.shapes {
		d.statements[path+" shapes="+join(set)] = true
	}
	for path, set := range d.marks {
		d.statements[path+" marks="+join(set)] = true
	}
	known := set(knownEnums)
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

	chars := map[string]bool{}
	for path, set := range d.chars {
		for c := range set {
			chars[path+" char="+c] = true
			d.statements[path+" char="+c] = true
		}
	}

	required := []string{}
	for token, n := range d.present {
		if n == d.total[kindOf(token)] {
			required = append(required, token)
		}
	}
	sort.Strings(required)
	sort.Strings(d.problems)
	return &Form{
		Format: FormatVersion, Enums: sortedKeys(enums), Required: required, Statements: sortedKeys(d.statements),
		Earlier: []string{}, present: d.present, total: d.total, problems: d.problems, notes: d.notes, chars: chars,
	}
}

var insertRE = regexp.MustCompile(`\{\{\s*insert:\s*param,\s*([^}\s]+)\s*\}\}`)

// element records the shape of one element of the given kind and recurses into
// its child elements.
func (d *deriver) element(obj map[string]any, kind string) error {
	d.total[kind]++
	counts := map[string]int{}
	d.fields(obj, kind, counts, true)
	for path, n := range counts {
		d.statements[path+" card="+card(n)] = true
		if n > 0 {
			d.present[path]++
		}
	}
	d.integrity(obj, kind)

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

// fields records every path below one element. Child elements (groups and
// controls directly on the element) are left to element; the same keys deeper
// down are ordinary fields. counts collects how often each path occurs.
func (d *deriver) fields(x any, path string, counts map[string]int, top bool) {
	switch v := x.(type) {
	case map[string]any:
		for _, key := range sortedKeys(v) {
			if top && (key == "groups" || key == "controls") {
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
						d.recordProp(q, item)
					}
					d.fields(item, q, counts, false)
				}
			case isList:
				q := path + "." + key + "[]"
				counts[q] += len(list)
				for _, item := range list {
					d.fields(item, q, counts, false)
				}
			default:
				q := path + "." + key
				counts[q]++
				d.fields(val, q, counts, false)
			}
		}
	case []any: // an array directly inside an array
		for _, item := range v {
			d.fields(item, path+"[]", counts, false)
		}
	default:
		add(d.shapes, path, shape(v))
		if s, ok := v.(string); ok {
			for _, m := range markers {
				if strings.Contains(s, m.text) {
					add(d.marks, path, m.name)
				}
			}
			// Readers do not normalise Unicode (ADR 0002): texts must already be
			// NFC. For German text, decomposed characters show up as combining
			// marks, so their first appearance at a path stops the state.
			if strings.ContainsFunc(s, func(r rune) bool { return unicode.Is(unicode.Mn, r) }) {
				add(d.marks, path, "combining")
			}
			d.profile(path, s)
			if path == "catalog.metadata.oscal-version" || path == "collection.metadata.oscal-version" || mappingEnums[path] {
				d.statements[path+" value="+s] = true
			}
		}
	}
}

func (d *deriver) recordProp(path string, item any) {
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
	add(d.values, path, val)
	if ns, ok := obj["ns"].(string); ok {
		d.statements[path+" ns="+ns] = true
	}
}

// integrity records the id of an element, checks that every placeholder in its
// texts names one of its parameters, and keeps its link fragments for later.
func (d *deriver) integrity(obj map[string]any, kind string) {
	id, _ := obj["id"].(string)
	if id != "" {
		d.ids[id]++
	}
	// A link fragment may also name a resource in the back matter (OSCAL).
	if bm, ok := obj["back-matter"].(map[string]any); ok {
		if res, ok := bm["resources"].([]any); ok {
			for _, r := range res {
				if rm, ok := r.(map[string]any); ok {
					if u, ok := rm["uuid"].(string); ok {
						d.resources[u] = true
					}
				}
			}
		}
	}
	params := map[string]bool{}
	if list, ok := obj["params"].([]any); ok {
		for _, p := range list {
			if pm, ok := p.(map[string]any); ok {
				if pid, ok := pm["id"].(string); ok {
					params[pid] = true
				}
			}
		}
	}
	var texts func(x any, top bool)
	texts = func(x any, top bool) {
		switch v := x.(type) {
		case map[string]any:
			for key, val := range v {
				if top && (key == "groups" || key == "controls" || key == "params") {
					continue
				}
				if key == "links" {
					if list, ok := val.([]any); ok {
						for _, l := range list {
							if lm, ok := l.(map[string]any); ok {
								if h, ok := lm["href"].(string); ok && strings.HasPrefix(h, "#") {
									d.links = append(d.links, link{from: kind + " " + id, href: h})
								}
							}
						}
					}
				}
				texts(val, false)
			}
		case []any:
			for _, item := range v {
				texts(item, false)
			}
		case string:
			for _, m := range insertRE.FindAllStringSubmatch(v, -1) {
				if !params[m[1]] {
					d.problems = append(d.problems, fmt.Sprintf("integrity: %s %s has a placeholder for parameter %s, which it does not have", kind, id, m[1]))
				}
			}
		}
	}
	texts(obj, true)
}

func (d *deriver) checkLinks() {
	for id, n := range d.ids {
		if n > 1 {
			d.problems = append(d.problems, fmt.Sprintf("integrity: id %s occurs %d times", id, n))
		}
	}
	for _, l := range d.links {
		target := strings.TrimPrefix(l.href, "#")
		if d.ids[target] == 0 && !d.resources[target] {
			d.problems = append(d.problems, fmt.Sprintf("integrity: link in %s points to %s, which is no element", l.from, l.href))
		}
	}
}

// kindOf returns the kind a presence token is counted against.
func kindOf(token string) string {
	switch {
	case strings.HasPrefix(token, "file "):
		return "file"
	case strings.HasPrefix(token, "csv "):
		return "csv"
	}
	if i := strings.IndexByte(token, '.'); i >= 0 {
		return token[:i]
	}
	return token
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

// profile records the characters of s at path, except printable ASCII.
func (d *deriver) profile(path, s string) {
	for _, r := range s {
		if r >= 0x20 && r <= 0x7e {
			continue
		}
		c, ok := d.classes[r]
		if !ok {
			c = charClass(r)
			d.classes[r] = c
		}
		add(d.chars, path, c)
	}
}

// charClass names a character outside printable ASCII. The letters of
// Latin-1 (U+00C0 to U+00FF without × and ÷: umlauts, ß, accented letters)
// form one class, so that a German word with an umlaut new to a path does not
// stop. Everything else is named by its code point: letters of other scripts
// and look-alikes of ASCII (U+01C0, U+0131, U+FF21, U+FB01), marks, spaces, control and
// format characters. A range, not a Unicode property: the rule does not
// depend on the Unicode version or on a script table (ADR 0004).
func charClass(r rune) string {
	if r >= 0xc0 && r <= 0xff && r != 0xd7 && r != 0xf7 {
		return "Latin-1"
	}
	return fmt.Sprintf("U+%04X", r)
}

func add(m map[string]map[string]bool, key, val string) {
	if m[key] == nil {
		m[key] = map[string]bool{}
	}
	m[key][val] = true
}

func join(s map[string]bool) string { return strings.Join(sortedKeys(s), "|") }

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
