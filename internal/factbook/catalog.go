package factbook

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// uuidID is the uuid form of an id (section 1.3); the whole id must match.
var uuidID = regexp.MustCompile(`^_[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// element is a practice, group or requirement (section 1.3).
type element struct {
	art      string // praktik, gruppe or anforderung
	raw      object
	where    string
	id       string
	form     string // uuid or kennung
	kennung  string
	uuid     string
	props    props
	practice *element // the practice the element is below
	group    *element // the nearest group, if any
	parent   *element // the requirement directly above, if any
}

type reader struct {
	tables   map[string]*table
	byID     map[string]*element
	elements []*element // in document order
}

// walk reads the tree of section 1.3 and collects every element.
func (r *reader) walk(root object) error {
	v, ok := root["catalog"]
	if !ok {
		return fmt.Errorf("catalogue: no \"catalog\" object")
	}
	cat, ok := v.(object)
	if !ok {
		return fmt.Errorf("catalogue: \"catalog\" is not an object")
	}
	if _, ok := cat["controls"]; ok {
		return fmt.Errorf("catalogue: catalog.controls is a placement the specification does not allow")
	}
	practices, _, err := getObjects(cat, "groups", "catalog")
	if err != nil {
		return err
	}
	for i, p := range practices {
		pe, err := r.add("praktik", p, fmt.Sprintf("catalog.groups[%d]", i), nil, nil, nil)
		if err != nil {
			return err
		}
		groups, _, err := getObjects(p, "groups", pe.where)
		if err != nil {
			return err
		}
		for j, g := range groups {
			ge, err := r.add("gruppe", g, fmt.Sprintf("%s.groups[%d]", pe.where, j), pe, nil, nil)
			if err != nil {
				return err
			}
			// SPEC-QUESTION: "Any other placement of groups or controls is
			// an error." Here a key "groups" under a group is an error even
			// when its list is empty.
			if _, ok := g["groups"]; ok {
				return fmt.Errorf("%s: groups below a group are not allowed", ge.where)
			}
			if err := r.controls(g, ge.where, pe, ge, nil); err != nil {
				return err
			}
		}
		if err := r.controls(p, pe.where, pe, nil, nil); err != nil {
			return err
		}
	}
	return nil
}

func (r *reader) controls(o object, where string, practice, group, parent *element) error {
	list, _, err := getObjects(o, "controls", where)
	if err != nil {
		return err
	}
	for i, c := range list {
		ce, err := r.add("anforderung", c, fmt.Sprintf("%s.controls[%d]", where, i), practice, group, parent)
		if err != nil {
			return err
		}
		if _, ok := c["groups"]; ok {
			return fmt.Errorf("%s: groups below a requirement are not allowed", ce.where)
		}
		if err := r.controls(c, ce.where, practice, group, ce); err != nil {
			return err
		}
	}
	return nil
}

// add reads id, form, kennung and UUID of one element (section 1.3).
func (r *reader) add(art string, o object, where string, practice, group, parent *element) (*element, error) {
	e := &element{art: art, raw: o, where: where, practice: practice, group: group, parent: parent}
	if art == "praktik" {
		e.practice = e
	}
	id, ok, err := getString(o, "id", where)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("%s: element without id", where)
	}
	e.id = id
	e.where = fmt.Sprintf("%s (id %s)", where, id)
	if _, dup := r.byID[id]; dup {
		return nil, fmt.Errorf("%s: two elements with the id %q", e.where, id)
	}
	if e.props, err = readProps(o, e.where); err != nil {
		return nil, err
	}
	if err := checkPartProps(o, e.where); err != nil {
		return nil, err
	}
	uuid, ok, err := e.props.value("alt-identifier")
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("%s: element without the prop alt-identifier", e.where)
	}
	e.uuid = uuid
	if uuidID.MatchString(id) {
		e.form = "uuid"
		label, ok, err := e.props.value("label")
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, fmt.Errorf("%s: form uuid without the prop label", e.where)
		}
		e.kennung = label
	} else {
		e.form = "kennung"
		e.kennung = id
	}
	r.byID[id] = e
	r.elements = append(r.elements, e)
	return e, nil
}

// checkPartProps applies the rule "a prop name that occurs more than once on
// one part is an error" to every part of the element, at any depth.
func checkPartProps(o object, where string) error {
	parts, _, err := getObjects(o, "parts", where)
	if err != nil {
		return err
	}
	for i, p := range parts {
		at := fmt.Sprintf("%s, parts[%d]", where, i)
		if _, err := readProps(p, at); err != nil {
			return err
		}
		if err := checkPartProps(p, at); err != nil {
			return err
		}
	}
	return nil
}

// entries builds every entry of the fact book, unsorted.
func (r *reader) entries() ([]map[string]any, error) {
	var out []map[string]any
	var practices []map[string]any
	for _, e := range r.elements {
		var entry map[string]any
		var err error
		switch e.art {
		case "praktik":
			entry, err = r.praktik(e)
			practices = append(practices, entry)
		case "gruppe":
			entry, err = r.gruppe(e)
		case "anforderung":
			entry, err = r.anforderung(e)
		}
		if err != nil {
			return nil, err
		}
		out = append(out, entry)
	}
	markDoubleSortIDs(practices)
	z, err := r.zielobjekte()
	if err != nil {
		return nil, err
	}
	out = append(out, z...)
	for _, e := range out {
		e["widersprueche"] = sortedUnique(e["widersprueche"].([]string))
	}
	return out, nil
}

func sortedUnique(codes []string) []any {
	sort.Strings(codes)
	out := []any{}
	for i, c := range codes {
		if i > 0 && codes[i-1] == c {
			continue
		}
		out = append(out, c)
	}
	return out
}

// base starts an entry with the fields every element entry has.
func base(e *element) map[string]any {
	entry := map[string]any{
		"art":           e.art,
		"form":          e.form,
		"uuid":          e.uuid,
		"kennung":       e.kennung,
		"widersprueche": []string{},
	}
	if e.form == "uuid" && e.id != "_"+e.uuid {
		addCode(entry, "id-ungleich-alt-identifier")
	}
	return entry
}

func addCode(entry map[string]any, code string) {
	entry["widersprueche"] = append(entry["widersprueche"].([]string), code)
}

// title returns the name of the element's title. A missing title is an error
// where the field is always present.
func (r *reader) title(e *element, ids paramIDs) (string, bool, error) {
	t, ok, err := getString(e.raw, "title", e.where)
	if err != nil || !ok {
		return "", ok, err
	}
	h, err := name(t, ids)
	if err != nil {
		return "", false, fmt.Errorf("%s, title: %w", e.where, err)
	}
	return h, true, nil
}

// praktik builds the entry of section 3.1.
func (r *reader) praktik(e *element) (map[string]any, error) {
	entry := base(e)
	t, ok, err := r.title(e, nil)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("%s: practice without title", e.where)
	}
	entry["titel"] = t

	var desc string
	var hasDesc bool
	if e.form == "uuid" {
		overview, err := namedParts(e.raw, e.where, "overview")
		if err != nil {
			return nil, err
		}
		switch len(overview) {
		case 0:
		case 1:
			if desc, hasDesc, err = getString(overview[0], "prose", e.where); err != nil {
				return nil, err
			}
		default:
			// SPEC-QUESTION: "prose of the part named overview" assumes one
			// such part. Two of them are an error here, as the text does
			// not say which one to take.
			return nil, fmt.Errorf("%s: more than one part named overview", e.where)
		}
	} else if p, ok := e.props.byName["label"]; ok && p.hasRemarks {
		desc, hasDesc = p.remarks, true
	}
	if hasDesc {
		h, err := name(desc, nil)
		if err != nil {
			return nil, fmt.Errorf("%s, beschreibung: %w", e.where, err)
		}
		entry["beschreibung"] = h
	}

	sortID, hasSortID, err := e.props.value("sort-id")
	if err != nil {
		return nil, err
	}
	if hasSortID {
		entry["sort_id"] = sortID
	}

	// SPEC-QUESTION: "the row of practices.csv whose Kürzel equals kennung"
	// is read as byte equality, not as the norm comparison of section 4.1
	// (which the text names only for lookups of list props and handlungswort).
	// A cell "GC " would not match the practice GC.
	t2 := r.tables["practices.csv"]
	row := -1
	for i := range t2.rows {
		if t2.cell(i, "Kürzel") == e.kennung {
			row = i
			break
		}
	}
	if row < 0 {
		addCode(entry, "praktik-nicht-in-csv")
		return entry, nil
	}
	// SPEC-QUESTION: schwerpunkt is "absent if there is no such row"; an
	// empty cell in an existing row is written as "" here, unlike the
	// zielobjekt columns, which the text makes absent when empty.
	entry["schwerpunkt"] = t2.cell(row, "Schwerpunkt")
	num := t2.cell(row, "Nummerierung")
	if !digitsNoLeadingZero(num) {
		return nil, fmt.Errorf("practices.csv: Nummerierung %q of %s is not decimal digits without leading zeros", num, e.kennung)
	}
	entry["nummerierung"] = Number(num)
	if hasSortID && sortID != num {
		addCode(entry, "sort-id-ungleich-nummerierung")
	}
	return entry, nil
}

// namedParts returns the direct parts of o with the given name.
func namedParts(o object, where, partName string) ([]object, error) {
	parts, _, err := getObjects(o, "parts", where)
	if err != nil {
		return nil, err
	}
	var out []object
	for i, p := range parts {
		n, _, err := getString(p, "name", fmt.Sprintf("%s, parts[%d]", where, i))
		if err != nil {
			return nil, err
		}
		if n == partName {
			out = append(out, p)
		}
	}
	return out, nil
}

// uniqueKuerzel: two rows of practices.csv with the same Kürzel are an error.
func uniqueKuerzel(t *table) error {
	seen := map[string]bool{}
	for i := range t.rows {
		k := t.cell(i, "Kürzel")
		if seen[k] {
			return fmt.Errorf("practices.csv: two rows with the Kürzel %q", k)
		}
		seen[k] = true
	}
	return nil
}

// digitsNoLeadingZero: decimal digits without leading zeros. "0" itself has
// no leading zero and is accepted.
func digitsNoLeadingZero(s string) bool {
	if s == "" || (len(s) > 1 && s[0] == '0') {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// markDoubleSortIDs adds sort-id-doppelt to every practice whose sort_id
// another practice has as well.
func markDoubleSortIDs(practices []map[string]any) {
	count := map[string]int{}
	for _, p := range practices {
		if s, ok := p["sort_id"].(string); ok {
			count[s]++
		}
	}
	for _, p := range practices {
		if s, ok := p["sort_id"].(string); ok && count[s] > 1 {
			addCode(p, "sort-id-doppelt")
		}
	}
}

// gruppe builds the entry of section 3.2.
func (r *reader) gruppe(e *element) (map[string]any, error) {
	entry := base(e)
	entry["praktik"] = e.practice.uuid
	t, ok, err := r.title(e, nil)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("%s: group without title", e.where)
	}
	entry["titel"] = t
	return entry, nil
}

// zielobjekte builds the entries of section 3.4.
func (r *reader) zielobjekte() ([]map[string]any, error) {
	t := r.tables["target_object_categories.csv"]
	var out []map[string]any
	seen := map[string]bool{}
	for i := range t.rows {
		u := t.cell(i, "UUID")
		if seen[u] {
			return nil, fmt.Errorf("target_object_categories.csv: two rows with the UUID %q", u)
		}
		seen[u] = true
		n, err := name(t.cell(i, "Zielobjekt"), nil)
		if err != nil {
			return nil, fmt.Errorf("target_object_categories.csv, row %d, Zielobjekt: %w", i+2, err)
		}
		entry := map[string]any{"art": "zielobjekt", "uuid": u, "name": n, "widersprueche": []string{}}
		for col, field := range map[string]string{"ChildOfUUID": "eltern", "Typ": "typ", "Kategorie": "kategorie"} {
			if v := t.cell(i, col); v != "" {
				entry[field] = v
			}
		}
		out = append(out, entry)
	}
	return out, nil
}

// splitList splits a list prop (section 4.1): at every ",", each item trimmed
// of white space. An empty item, or two items with the same norm, is an error.
// It returns the items and their norms.
func splitList(value string, ids paramIDs, where string) ([]string, []string, error) {
	var items, norms []string
	seen := map[string]bool{}
	for _, it := range strings.Split(value, ",") {
		it = trimSpace(it)
		if it == "" {
			return nil, nil, fmt.Errorf("%s: empty item in the list %q", where, value)
		}
		n, err := norm(it, ids)
		if err != nil {
			return nil, nil, fmt.Errorf("%s: %w", where, err)
		}
		if seen[n] {
			return nil, nil, fmt.Errorf("%s: the item %q occurs twice in the list %q", where, it, value)
		}
		seen[n] = true
		items = append(items, it)
		norms = append(norms, n)
	}
	return items, norms, nil
}
