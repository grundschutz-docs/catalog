package form

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"unicode"
)

// The BSI's mapping file (ADR 0007) assigns requirements of the IT-Grundschutz
// compendium 2023 (sources) to requirements of the catalog (targets). Its shape
// follows the same rules as that of the catalog. The kinds of element are
//
//	collection   the whole file
//	mapping      one group of mappings (mappings[])
//	map          one mapping (mappings[].maps[])

// mappingEnums are the paths whose values are closed lists in OSCAL. Props are
// recognised by their number of values, fields are not: a uuid of the file would
// look like a list with one value and stop every new version. The two document
// ids are no lists, but they name the documents for good; another one is
// reported and does not stop, like everything in metadata and back matter.
var mappingEnums = map[string]bool{
	"collection.back-matter.resources[].document-ids[].identifier": true,
	"collection.metadata.document-ids[].identifier":                true,

	"map.relationship":             true,
	"map.sources[].type":           true,
	"map.targets[].type":           true,
	"mapping.matching-rationale":   true,
	"mapping.method":               true,
	"mapping.source-resource.type": true,
	"mapping.status":               true,
	"mapping.target-resource.type": true,
}

// unresolvedTargets are targets that are known not to be in the catalog, with the
// UUID they had in the versions before December 2026; later versions give none.
// An entry holds only while the catalog has no requirement of that name.
var unresolvedTargets = map[string]string{
	"VRB.1.2": "b7831de9-e3ff-4c82-b6d0-75a90f3f50df",
}

// maxExamples bounds the examples in a note.
const maxExamples = 10

// DeriveMapping returns the shape of a decoded mapping file. The catalog of the
// same state is used only to resolve references, by UUID: an identifier can be
// given to another requirement later (ADR 0007, points 2 and 3).
func DeriveMapping(doc, catalog any, knownEnums []string) (*Form, error) {
	root, ok := doc.(map[string]any)
	if !ok {
		return nil, errors.New("mapping file: not a JSON object")
	}
	coll, ok := root["mapping-collection"].(map[string]any)
	if !ok {
		return nil, errors.New(`mapping file: no object "mapping-collection"`)
	}
	labels, err := RequirementLabels(catalog)
	if err != nil {
		return nil, err
	}
	d := newDeriver()
	for key := range root {
		d.statements["document has "+key] = true
	}
	r := &references{d: d, labels: labels, uuids: map[string]string{}, problems: map[string]int{}, stale: map[string]int{}}
	for uuid, label := range labels {
		r.uuids[label] = uuid
	}
	if bm, ok := coll["back-matter"].(map[string]any); ok {
		for _, res := range objects(bm["resources"]) {
			if u, ok := res["uuid"].(string); ok {
				d.resources[u] = true
			}
		}
	}

	d.leaf(coll, "collection", "mappings")
	groups, err := objectList(coll, "collection", "mappings")
	if err != nil {
		return nil, err
	}
	for _, g := range groups {
		d.statements["collection has mapping"] = true
		d.leaf(g, "mapping", "maps")
		r.group(g)
		maps, err := objectList(g, "mapping", "maps")
		if err != nil {
			return nil, err
		}
		for _, m := range maps {
			d.statements["mapping has map"] = true
			d.leaf(m, "map", "")
			r.mapping(m)
		}
		r.contradictions(g, maps)
	}
	r.report()
	return d.form(knownEnums), nil
}

// leaf records the shape of one element without the child elements under key.
func (d *deriver) leaf(obj map[string]any, kind, key string) {
	d.total[kind]++
	own := make(map[string]any, len(obj))
	for k, v := range obj {
		if k != key {
			own[k] = v
		}
	}
	counts := map[string]int{}
	d.fields(own, kind, counts, false)
	for path, n := range counts {
		d.statements[path+" card="+card(n)] = true
		if n > 0 {
			d.present[path]++
		}
	}
}

// references checks what the mapping file points to. Problems and stale
// identifiers are counted per target, not listed per mapping.
type references struct {
	d        *deriver
	labels   map[string]string // UUID of a requirement -> its identifier today
	uuids    map[string]string // identifier today -> UUID
	problems map[string]int
	stale    map[string]int
	gaps     []string // identifiers in the lists of unmapped requirements that the catalog does not have
}

func (r *references) group(g map[string]any) {
	if u, ok := g["uuid"].(string); ok {
		r.d.ids[u]++
	}
	for _, side := range []string{"source-resource", "target-resource"} {
		res, _ := g[side].(map[string]any)
		href, _ := res["href"].(string)
		if frag, ok := strings.CutPrefix(href, "#"); ok && !r.d.resources[frag] {
			r.problems[fmt.Sprintf("%s %s names no resource of the back matter", side, href)]++
		}
	}
	for _, id := range Unmapped(g, "target") {
		if uuid, ok := strings.CutPrefix(id, "_"); ok {
			if r.labels[uuid] == "" {
				r.problems[fmt.Sprintf("unmapped requirement %s is not in the catalog", id)]++
			}
		} else if r.uuids[id] == "" {
			r.gaps = append(r.gaps, id)
		}
	}
}

func (r *references) mapping(m map[string]any) {
	if u, ok := m["uuid"].(string); ok {
		r.d.ids[u]++
	}
	for _, t := range objects(m["targets"]) {
		id, _ := t["id-ref"].(string)
		uuid := TargetUUID(t)
		label, known := r.labels[uuid]
		old, listed := unresolvedTargets[id]
		switch {
		case listed && r.uuids[id] == "" && (uuid == "" || uuid == old):
			// a known gap of the BSI's file
		case uuid == "":
			r.problems[fmt.Sprintf("target %s has no UUID", id)]++
		case !known:
			r.problems[fmt.Sprintf("target %s has the UUID %s, which is not in the catalog", id, uuid)]++
		case strings.HasPrefix(id, "_"):
			if id != "_"+uuid {
				r.problems[fmt.Sprintf("target %s has another UUID, %s", id, uuid)]++
			}
		case id != label:
			r.stale[fmt.Sprintf("%s (today %s)", id, label)]++
		}
	}
}

// contradictions checks one group of mappings against itself. Every version of
// the file so far satisfies these rules (conformance/mutations/README.md).
//
//   - The targets are spelled in one way, as UUIDs or as readable identifiers.
//     The set "shapes=" cannot show a mix here: the file has two groups, and in
//     December 2026 only one of them was converted.
//   - One identifier of a target stands for one UUID.
//   - A pair of requirements is assigned once.
//   - A requirement is mapped or in the list of unmapped ones, not both.
func (r *references) contradictions(g map[string]any, maps []map[string]any) {
	name, _ := g["uuid"].(string)
	problem := func(format string, args ...any) {
		r.problems["mapping "+name+": "+fmt.Sprintf(format, args...)]++
	}
	spelled := map[bool]string{} // UUID form or not -> an example
	spell := func(id string) {
		uuidForm := strings.HasPrefix(id, "_")
		if _, known := unresolvedTargets[id]; !known && spelled[uuidForm] == "" {
			spelled[uuidForm] = id
		}
	}
	uuidOf := map[string]string{}
	pairs := map[[2]string]bool{}
	mapped := map[string]map[string]bool{"source": {}, "target": {}}
	for _, m := range maps {
		for _, s := range objects(m["sources"]) {
			id, _ := s["id-ref"].(string)
			mapped["source"][id] = true
		}
		for _, t := range objects(m["targets"]) {
			id, _ := t["id-ref"].(string)
			mapped["target"][id] = true
			spell(id)
			uuid := TargetUUID(t)
			if first, ok := uuidOf[id]; ok && first != uuid {
				problem("target %s has two UUIDs, %q and %q", id, first, uuid)
			} else {
				uuidOf[id] = uuid
			}
			if uuid == "" {
				uuid = id
			}
			for _, s := range objects(m["sources"]) {
				source, _ := s["id-ref"].(string)
				if pair := [2]string{source, uuid}; pairs[pair] {
					problem("%s is assigned to %s more than once", source, id)
				} else {
					pairs[pair] = true
				}
			}
		}
	}
	for _, side := range []string{"source", "target"} {
		for _, id := range Unmapped(g, side) {
			if side == "target" {
				spell(id)
			}
			if mapped[side][id] {
				problem("%s %s is mapped and in the list of unmapped requirements", side, id)
			}
			r.spaces(id)
		}
		for id := range mapped[side] {
			r.spaces(id)
		}
	}
	if spelled[true] != "" && spelled[false] != "" {
		problem("targets are spelled in two ways, for example %s and %s", spelled[true], spelled[false])
	}
}

// spaces reports an identifier with white space, which printable ASCII hides
// from the character profile.
func (r *references) spaces(id string) {
	if strings.ContainsFunc(id, unicode.IsSpace) {
		r.problems[fmt.Sprintf("identifier %q contains white space", id)]++
	}
}

// Unmapped returns the identifiers in one list of unmapped requirements.
func Unmapped(g map[string]any, side string) []string {
	var out []string
	gap, _ := g[side+"-gap-summary"].(map[string]any)
	for _, c := range objects(gap["unmapped-controls"]) {
		ids, _ := c["with-ids"].([]any)
		for _, x := range ids {
			if id, ok := x.(string); ok {
				out = append(out, id)
			}
		}
	}
	return out
}

func (r *references) report() {
	for u, n := range r.d.ids {
		if n > 1 {
			r.problems[fmt.Sprintf("uuid %s occurs %d times", u, n)]++
		}
	}
	for p, n := range r.problems {
		r.d.problems = append(r.d.problems, fmt.Sprintf("integrity: %s: in %d place(s)", p, n))
	}
	if len(r.stale) > 0 {
		sum := 0
		for _, n := range r.stale {
			sum += n
		}
		r.d.notes = append(r.d.notes, fmt.Sprintf("%d mapping(s) name a target by an identifier that is not that of its UUID; the UUID counts: %s", sum, examples(sortedKeys(r.stale))))
	}
	if len(r.gaps) > 0 {
		sort.Strings(r.gaps)
		r.d.notes = append(r.d.notes, fmt.Sprintf("%d unmapped requirement(s) are not in the catalog under that identifier: %s", len(r.gaps), examples(r.gaps)))
	}
}

func examples(list []string) string {
	if len(list) > maxExamples {
		return strings.Join(list[:maxExamples], ", ") + fmt.Sprintf(" and %d more", len(list)-maxExamples)
	}
	return strings.Join(list, ", ")
}

// TargetUUID is the UUID of a target. The property was called oscal_uuid in the
// versions before December 2026; a third name changes the shape and stops.
func TargetUUID(t map[string]any) string {
	for _, name := range []string{"alt-identifier", "oscal_uuid"} {
		if v := propValue(t, name); v != "" {
			return v
		}
	}
	return ""
}

func propValue(obj map[string]any, name string) string {
	for _, p := range objects(obj["props"]) {
		if p["name"] == name {
			v, _ := p["value"].(string)
			return v
		}
	}
	return ""
}

// RequirementLabels maps the UUID of every requirement of a catalog to its
// identifier: the id before 2026-12-18, the prop label since then.
func RequirementLabels(catalog any) (map[string]string, error) {
	root, _ := catalog.(map[string]any)
	cat, ok := root["catalog"].(map[string]any)
	if !ok {
		return nil, errors.New(`document has no object "catalog"`)
	}
	labels := map[string]string{}
	var walk func(e map[string]any)
	walk = func(e map[string]any) {
		for _, g := range objects(e["groups"]) {
			walk(g)
		}
		for _, c := range objects(e["controls"]) {
			label, _ := c["id"].(string)
			if strings.HasPrefix(label, "_") {
				label = propValue(c, "label")
			}
			if uuid := propValue(c, "alt-identifier"); uuid != "" && label != "" {
				labels[uuid] = label
			}
			walk(c)
		}
	}
	walk(cat)
	if len(labels) == 0 {
		return nil, errors.New("catalog has no requirement with a UUID and an identifier; references cannot be resolved")
	}
	return labels, nil
}

// objects returns the objects of an array; anything else shows in the shape.
func objects(x any) []map[string]any {
	list, _ := x.([]any)
	var out []map[string]any
	for _, v := range list {
		if m, ok := v.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

func objectList(obj map[string]any, kind, key string) ([]map[string]any, error) {
	list, ok := obj[key].([]any)
	if !ok {
		return nil, fmt.Errorf("%s.%s is missing or not an array", kind, key)
	}
	out := objects(list)
	if len(out) != len(list) {
		return nil, fmt.Errorf("%s.%s holds a value that is not an object", kind, key)
	}
	return out, nil
}
