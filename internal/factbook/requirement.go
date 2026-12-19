package factbook

import (
	"fmt"
	"sort"
	"strings"
)

// textKeys are the keys of texte in a fixed order (section 3.3).
var textKeys = []string{"titel", "anforderung", "erlaeuterung", "ergebnis", "ergebnis_zusatz"}

// lists are the list fields of section 3.3 and 4.1: where the prop is, which
// file and column it is looked up in, and what is written per item.
var lists = []struct {
	field, prop  string
	onStatement  bool
	file, column string
	result       string // column written, or "" to write the item as a name
}{
	{"zielobjekte", "target_object_categories", true, "target_object_categories.csv", "Zielobjekt", "UUID"},
	{"gefaehrdungen", "threats", false, "basethreats.csv", "ID", "uuid"},
	{"tags", "tags", false, "tags.csv", "Tag", ""},
	{"dokumente", "documentation", true, "documentation_guidelines.csv", "Begriff", ""},
}

// schutzziele maps the props of section 3.3 to their keys.
var schutzziele = map[string]string{
	"confidentiality": "vertraulichkeit",
	"integrity":       "integritaet",
	"availability":    "verfuegbarkeit",
	"authenticity":    "authentizitaet",
}

type param struct {
	id        string
	label     string
	normLabel string
}

// anforderung builds the entry of section 3.3.
func (r *reader) anforderung(e *element) (map[string]any, error) {
	entry := base(e)
	entry["praktik"] = e.practice.uuid
	if e.group != nil {
		entry["gruppe"] = e.group.uuid
	}
	if e.parent != nil {
		entry["eltern"] = e.parent.uuid
	}

	params, ids, err := r.params(e, entry)
	if err != nil {
		return nil, err
	}
	byLabel := labelIndex(params)

	// The part statement exactly once; a second part with the same name
	// (guidance included) is rejected by checkParts (section 1.3).
	statements, err := namedParts(e.raw, e.where, "statement")
	if err != nil {
		return nil, err
	}
	if len(statements) != 1 {
		return nil, fmt.Errorf("%s: the part statement occurs %d times, it must occur exactly once", e.where, len(statements))
	}
	stmt := statements[0]
	stmtWhere := e.where + ", part statement"
	stmtProps, err := readProps(stmt, stmtWhere)
	if err != nil {
		return nil, err
	}
	guidance, err := namedParts(e.raw, e.where, "guidance")
	if err != nil {
		return nil, err
	}

	// Raw values of the props written as they are.
	for field, src := range map[string]struct {
		ps   props
		name string
	}{
		"pflichtgrad": {stmtProps, "modal_verb"},
		"stufe":       {e.props, "sec_level"},
		"aufwand":     {e.props, "effort_level"},
	} {
		v, ok, err := src.ps.value(src.name)
		if err != nil {
			return nil, err
		}
		if ok {
			entry[field] = v
		}
	}
	goals := map[string]any{}
	for p, key := range schutzziele {
		v, ok, err := e.props.value(p)
		if err != nil {
			return nil, err
		}
		if ok {
			goals[key] = v
		}
	}
	entry["schutzziele"] = goals

	// Texts, their names and their bindings.
	texts := map[string]string{}
	if t, ok, err := getString(e.raw, "title", e.where); err != nil {
		return nil, err
	} else if ok {
		texts["titel"] = t
	}
	stmtText, hasStmtText, err := statementText(stmt, stmtWhere)
	if err != nil {
		return nil, err
	}
	if hasStmtText {
		texts["anforderung"] = stmtText
	}
	if len(guidance) > 0 {
		if t, ok, err := getString(guidance[0], "prose", e.where+", part guidance"); err != nil {
			return nil, err
		} else if ok {
			texts["erlaeuterung"] = t
		}
	}
	for key, p := range map[string]string{"ergebnis": "result", "ergebnis_zusatz": "result_specification"} {
		v, ok, err := stmtProps.value(p)
		if err != nil {
			return nil, err
		}
		if ok {
			texts[key] = v
		}
	}
	texte := map[string]any{}
	bindung := map[string]any{}
	for _, key := range textKeys {
		t, ok := texts[key]
		if !ok {
			continue
		}
		where := fmt.Sprintf("%s, text %s", e.where, key)
		n, err := norm(t, ids)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", where, err)
		}
		texte[key] = sha256hex(n)
		ps, _ := scanPlaceholders(t, ids) // norm has checked the text
		if len(ps) == 0 {
			continue
		}
		positions := []any{}
		for _, p := range ps {
			pos, err := bind(p, ids, byLabel)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", where, err)
			}
			if pos < 0 {
				addCode(entry, "platzhalter-ohne-parameter:"+key)
				positions = append(positions, Number("-1"))
				continue
			}
			positions = append(positions, Number(fmt.Sprint(pos)))
		}
		bindung[key] = positions
	}
	entry["texte"] = texte
	entry["bindung"] = bindung

	ersatz, err := substituteKey(stmtText, params, ids)
	if err != nil {
		return nil, fmt.Errorf("%s, ersatz: %w", e.where, err)
	}
	entry["ersatz"] = ersatz

	if err := r.links(e, entry); err != nil {
		return nil, err
	}
	if err := r.lookups(e, entry, stmtProps, ids); err != nil {
		return nil, err
	}

	// praktik_prop and its contradiction with the tree.
	pp, ok, err := stmtProps.value("practice")
	if err != nil {
		return nil, err
	}
	if ok {
		h, err := name(pp, ids)
		if err != nil {
			return nil, fmt.Errorf("%s, praktik_prop: %w", e.where, err)
		}
		entry["praktik_prop"] = h
		pt, _, err := r.title(e.practice, nil)
		if err != nil {
			return nil, err
		}
		if h != pt {
			addCode(entry, "praktik-prop-ungleich-baum")
		}
	}
	return entry, nil
}

// params reads the parameters: the field parameter and the ids an insert
// placeholder may name.
func (r *reader) params(e *element, entry map[string]any) ([]param, paramIDs, error) {
	list, _, err := getObjects(e.raw, "params", e.where)
	if err != nil {
		return nil, nil, err
	}
	ids := paramIDs{}
	var params []param
	for i, p := range list {
		at := fmt.Sprintf("%s, params[%d]", e.where, i)
		id, ok, err := getString(p, "id", at)
		if err != nil {
			return nil, nil, err
		}
		if !ok {
			// Section 1.3: a parameter without id is an error.
			return nil, nil, fmt.Errorf("%s: parameter without id", at)
		}
		if _, dup := ids[id]; dup {
			// Section 1.3: two parameters with the same id are an error.
			return nil, nil, fmt.Errorf("%s: two parameters with the id %+q", at, clip(id))
		}
		ids[id] = i
		label, ok, err := getString(p, "label", at)
		if err != nil {
			return nil, nil, err
		}
		if !ok {
			// Section 1.3: a parameter without label is an error.
			return nil, nil, fmt.Errorf("%s: parameter without label", at)
		}
		params = append(params, param{id: id, label: label})
		if e.form == "uuid" && !uuidID.MatchString(id) {
			addCode(entry, "form-gemischt:parameter")
		}
	}
	out := []any{}
	for i, p := range list {
		at := fmt.Sprintf("%s, params[%d]", e.where, i)
		n, err := norm(params[i].label, ids)
		if err != nil {
			return nil, nil, fmt.Errorf("%s, label: %w", at, err)
		}
		params[i].normLabel = n
		// Section 1.3: a prop name twice on a parameter is an error.
		ps, err := readProps(p, at)
		if err != nil {
			return nil, nil, err
		}
		o := map[string]any{"label": sha256hex(n)}
		alt, ok, err := ps.value("alt-identifier")
		if err != nil {
			return nil, nil, err
		}
		if ok {
			if !isUUID(alt) {
				return nil, nil, fmt.Errorf("%s: alt-identifier %+q is not a UUID in lowercase form", at, clip(alt))
			}
			o["alt"] = alt
		}
		out = append(out, o)
	}
	entry["parameter"] = out
	return params, ids, nil
}

// bind returns the 0-based position of the parameter a placeholder names, or
// -1 if a label placeholder names none (section 4.2, 3.3 bindung).
// ids maps a parameter id to its position, byLabel norm(label) to the
// positions with that label; both are built once per element, so binding
// costs no scan over the parameters.
func bind(p placeholder, ids paramIDs, byLabel map[string][]int) (int, error) {
	if p.kind == kindInsert {
		pos, ok := ids[p.value]
		if !ok {
			return 0, fmt.Errorf("internal: insert placeholder %+q without parameter", clip(p.value))
		}
		return pos, nil
	}
	n, err := norm(p.value, ids)
	if err != nil {
		return 0, err
	}
	switch found := byLabel[n]; len(found) {
	case 0:
		return -1, nil
	case 1:
		return found[0], nil
	}
	return 0, fmt.Errorf("label placeholder %+q names more than one parameter", clip("{{"+p.value+"}}"))
}

// labelIndex maps norm(label) to the positions of the parameters.
func labelIndex(params []param) map[string][]int {
	idx := map[string][]int{}
	for i, p := range params {
		idx[p.normLabel] = append(idx[p.normLabel], i)
	}
	return idx
}

// statementText is the prose of the part statement followed, for every part
// named item inside it (depth first, in document order), by one U+0020 and
// that part's prose (section 4.3).
func statementText(stmt object, where string) (string, bool, error) {
	prose, ok, err := getString(stmt, "prose", where)
	if err != nil {
		return "", false, err
	}
	var b strings.Builder
	b.WriteString(prose)
	var items func(o object, at string) error
	items = func(o object, at string) error {
		parts, _, err := getObjects(o, "parts", at)
		if err != nil {
			return err
		}
		for i, p := range parts {
			pat := fmt.Sprintf("%s, parts[%d]", at, i)
			n, _, err := getString(p, "name", pat)
			if err != nil {
				return err
			}
			if n == "item" {
				ip, iok, err := getString(p, "prose", pat)
				if err != nil {
					return err
				}
				if !iok {
					// Section 3.3: an item without prose is an error.
					return fmt.Errorf("%s: part item without prose", pat)
				}
				b.WriteString(" ")
				b.WriteString(ip)
				ok = true
			}
			if err := items(p, pat); err != nil {
				return err
			}
		}
		return nil
	}
	// Section 3.3: a statement without prose and without items gives no
	// texte.anforderung; ersatz is then computed from the empty text.
	if err := items(stmt, where); err != nil {
		return "", false, err
	}
	return b.String(), ok, nil
}

// substituteKey is ersatz (section 4.4).
func substituteKey(stmtText string, params []param, ids paramIDs) (string, error) {
	ps, err := scanPlaceholders(stmtText, ids)
	if err != nil {
		return "", err
	}
	s := replacePlaceholders(stmtText, ps, func(p placeholder) string {
		if p.kind == kindLabel {
			return "{{" + trimSpace(p.value) + "}}"
		}
		// scanPlaceholders has made sure the id names a parameter.
		return "{{" + params[ids[p.value]].label + "}}"
	})
	return sha256hex(collapseSpace(simpleLower(s))), nil
}

// links resolves the links of a requirement (section 3.3).
func (r *reader) links(e *element, entry map[string]any) error {
	links, _, err := getObjects(e.raw, "links", e.where)
	if err != nil {
		return err
	}
	// Section 3.3: each UUID once, sorted.
	sets := map[string]map[string]bool{"required": {}, "related": {}}
	for i, l := range links {
		at := fmt.Sprintf("%s, links[%d]", e.where, i)
		rel, _, err := getString(l, "rel", at)
		if err != nil {
			return err
		}
		set, ok := sets[rel]
		if !ok {
			return fmt.Errorf("%s: link with rel %+q, only required and related are allowed", at, clip(rel))
		}
		href, _, err := getString(l, "href", at)
		if err != nil {
			return err
		}
		target, ok := r.byID[strings.TrimPrefix(href, "#")]
		if !strings.HasPrefix(href, "#") || !ok {
			return fmt.Errorf("%s: href %+q names no element", at, clip(href))
		}
		set[target.uuid] = true
	}
	for field, rel := range map[string]string{"voraussetzungen": "required", "verwandt": "related"} {
		var us []string
		for u := range sets[rel] {
			us = append(us, u)
		}
		sort.Strings(us)
		out := []any{}
		for _, u := range us {
			out = append(out, u)
		}
		entry[field] = out
	}
	return nil
}

// lookups fills handlungswort and the list fields (section 4.1).
func (r *reader) lookups(e *element, entry map[string]any, stmtProps props, ids paramIDs) error {
	for _, l := range lists {
		ps := e.props
		if l.onStatement {
			ps = stmtProps
		}
		v, ok, err := ps.value(l.prop)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		where := fmt.Sprintf("%s, prop %s", e.where, l.prop)
		_, norms, err := splitList(v, ids, where)
		if err != nil {
			return err
		}
		t := r.tables[l.file]
		var vals []string
		for _, n := range norms {
			row, err := t.lookup(l.column, n)
			if err != nil {
				return fmt.Errorf("%s: %w", where, err)
			}
			if row < 0 {
				addCode(entry, "unbekannt:"+l.field+":"+sha256hex(n))
				continue
			}
			if l.result == "" {
				vals = append(vals, sha256hex(n))
			} else {
				u, err := readUUID(t, row, l.result)
				if err != nil {
					return err
				}
				vals = append(vals, u)
			}
		}
		sort.Strings(vals)
		out := []any{}
		for _, s := range vals {
			out = append(out, s)
		}
		entry[l.field] = out
	}

	v, ok, err := stmtProps.value("action_word")
	if err != nil {
		return err
	}
	if ok {
		n, err := norm(v, ids)
		if err != nil {
			return fmt.Errorf("%s, prop action_word: %w", e.where, err)
		}
		t := r.tables["action_words.csv"]
		row := -1
		// Section 4.1: an empty action_word is looked up as the empty
		// string and matches no row, not even a row with an empty cell.
		if n != "" {
			if row, err = t.lookup("Infinitiv", n); err != nil {
				return fmt.Errorf("%s, prop action_word: %w", e.where, err)
			}
		}
		if row < 0 {
			addCode(entry, "unbekannt:handlungswort:"+sha256hex(n))
		} else {
			u, err := readUUID(t, row, "UUID")
			if err != nil {
				return err
			}
			entry["handlungswort"] = u
		}
	}
	return nil
}
