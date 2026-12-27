package freigabe

import (
	"fmt"
	"reflect"
	"sort"
	"strings"

	"github.com/grundschutz-docs/catalog/internal/form"
	"github.com/grundschutz-docs/catalog/internal/strictjson"
)

// maxMappingListed bounds each list about the mapping file in the body. An
// item is longer than an identifier, and the body has a limit (see maxListed).
const maxMappingListed = 30

// mapEntry is one mapping (mappings[].maps[]) as the report compares it.
type mapEntry struct {
	raw          map[string]any
	sources      string
	targets      string // UUIDs, or the identifier where the catalogs do not have the UUID
	relationship string
	shown        string // "APP.1.A1-UA.1 → GC.1.1 (subset-of)"
}

// requirement is one a group of mappings names. The lists of unmapped ones
// give no UUID, only an identifier, which may be outdated. So two are taken for
// the same if either the UUID or the identifier fits: a new spelling must not
// look like hundreds of changes. The price is that a change can be missed when
// an outdated identifier has been given to another requirement.
type requirement struct{ side, id, uuid string }

type requirements struct {
	list []requirement
	has  map[string]bool // by side and identifier, and by side and UUID
}

func (r *requirements) add(q requirement) {
	r.list = append(r.list, q)
	r.has[q.side+" "+q.id] = true
	if q.uuid != "" {
		r.has[q.side+" "+q.uuid] = true
	}
}

func (r *requirements) contains(q requirement) bool {
	return r.has[q.side+" "+q.id] || q.uuid != "" && r.has[q.side+" "+q.uuid]
}

// mapGroup is one group of mappings with its lists of unmapped requirements.
type mapGroup struct{ mapped, unmapped *requirements }

type mappingFile struct {
	entries map[string]mapEntry // by the UUID of the mapping
	groups  map[string]mapGroup // by the UUID of the group
	form    *form.Form
}

// MappingSection tells a person what changed in the BSI's mapping file (ADR
// 0007, points 3 and 4). Mappings are compared by their own UUID, targets by
// the UUID of the requirement. The form guard has accepted the form before;
// whether a mapping is right is for the person to judge.
func MappingSection(oldMapping, newMapping, oldCatalog, newCatalog []byte) (string, error) {
	labels := map[string]string{}
	// The new catalog last: a requirement is shown by the identifier it has now.
	for _, c := range [][]byte{oldCatalog, newCatalog} {
		if err := catalogLabels(c, labels); err != nil {
			return "", err
		}
	}
	name := func(q requirement) string {
		if l := labels[q.uuid]; l != "" {
			return q.side + " " + l
		}
		return q.side + " " + q.id
	}
	o, err := readMapping(oldMapping, oldCatalog, labels)
	if err != nil {
		return "", fmt.Errorf("released mapping file: %w", err)
	}
	n, err := readMapping(newMapping, newCatalog, labels)
	if err != nil {
		return "", fmt.Errorf("new mapping file: %w", err)
	}
	r := form.Compare(o.form, n.form)

	var b strings.Builder
	b.WriteString("### Mapping file\n\n")
	if string(oldMapping) == string(newMapping) {
		b.WriteString("The mapping file did not change.\n\n")
	} else {
		compareMappings(&b, o, n, name)
		writeList(&b, "Metadata and back matter", r.Info, maxMappingListed)
	}
	for _, note := range r.Note {
		fmt.Fprintf(&b, "- %s\n", strings.ReplaceAll(sanitize(note), "`", "'"))
	}
	if len(r.Note) > 0 {
		b.WriteString("\n")
	}
	return b.String(), nil
}

func compareMappings(b *strings.Builder, o, n *mappingFile, name func(requirement) string) {
	var added, removed, targets, sources, relationships, other, groups, lost []string
	listed, unlisted := 0, 0
	for u, e := range n.entries {
		old, ok := o.entries[u]
		if !ok {
			added = append(added, u)
			continue
		}
		if old.targets != e.targets {
			targets = append(targets, old.shown+" ⇒ "+e.shown)
		}
		if old.sources != e.sources {
			sources = append(sources, old.shown+" ⇒ "+e.shown)
		}
		if old.relationship != e.relationship {
			relationships = append(relationships, fmt.Sprintf("%s ⇒ %s", old.shown, e.relationship))
		}
		if old.targets == e.targets && old.sources == e.sources && old.relationship == e.relationship && !reflect.DeepEqual(old.raw, e.raw) {
			other = append(other, e.shown)
		}
	}
	for u := range o.entries {
		if _, ok := n.entries[u]; !ok {
			removed = append(removed, u)
		}
	}
	added, removed, renamed := matchRenamed(o, n, added, removed)

	for u, g := range n.groups {
		old, ok := o.groups[u]
		if !ok {
			groups = append(groups, u+" (new)")
			continue
		}
		for _, q := range g.unmapped.list {
			if !old.unmapped.contains(q) {
				listed++
			}
		}
		for _, q := range old.unmapped.list {
			if !g.unmapped.contains(q) {
				unlisted++
			}
		}
		gone := map[string]bool{} // a mapped requirement is in the list once per mapping
		for _, was := range []*requirements{old.mapped, old.unmapped} {
			for _, q := range was.list {
				if !g.mapped.contains(q) && !g.unmapped.contains(q) {
					gone[name(q)] = true
				}
			}
		}
		for q := range gone {
			lost = append(lost, q)
		}
	}
	for u := range o.groups {
		if _, ok := n.groups[u]; !ok {
			groups = append(groups, u+" (removed)")
		}
	}

	b.WriteString("Mappings are compared by their own UUID, targets by the UUID of the requirement. The form guard checks the form and the references, not whether a mapping is right.\n\n| | |\n|---|---|\n")
	fmt.Fprintf(b, "| Mappings before / after | %d / %d |\n", len(o.entries), len(n.entries))
	for _, row := range []struct {
		name  string
		count int
	}{
		{"New", len(added)}, {"Removed", len(removed)}, {"Same mapping under a new UUID", renamed},
		{"Another target", len(targets)}, {"Another source", len(sources)}, {"Another relationship", len(relationships)},
		{"Only other fields changed", len(other)},
		{"Added to the lists of unmapped requirements", listed}, {"Removed from them", unlisted},
		{"Neither mapped nor listed any more", len(lost)},
	} {
		fmt.Fprintf(b, "| %s | %d |\n", row.name, row.count)
	}
	b.WriteString("\n")
	for _, l := range []struct {
		name  string
		items []string
	}{
		{"New mappings", added}, {"Removed mappings", removed}, {"Another target", targets}, {"Another source", sources},
		{"Another relationship", relationships}, {"Only other fields changed", other}, {"Groups of mappings", groups},
		{"Neither mapped nor listed any more", lost},
	} {
		sort.Strings(l.items)
		writeList(b, l.name, l.items, maxMappingListed)
	}
}

// matchRenamed takes mappings that only got another UUID out of the added and
// removed ones, counts them, and returns the rest as shown to a person.
func matchRenamed(o, n *mappingFile, added, removed []string) (plus, minus []string, renamed int) {
	key := func(e mapEntry) string { return e.sources + "\x00" + e.targets + "\x00" + e.relationship }
	gone := map[string]int{}
	for _, u := range removed {
		gone[key(o.entries[u])]++
	}
	matched := map[string]int{}
	for _, u := range added {
		k := key(n.entries[u])
		if matched[k] < gone[k] {
			matched[k]++
			renamed++
			continue
		}
		plus = append(plus, n.entries[u].shown)
	}
	for _, u := range removed {
		k := key(o.entries[u])
		if matched[k] > 0 {
			matched[k]--
			continue
		}
		minus = append(minus, o.entries[u].shown)
	}
	return plus, minus, renamed
}

func readMapping(data, catalog []byte, labels map[string]string) (*mappingFile, error) {
	doc, err := strictjson.DecodeBytes(data)
	if err != nil {
		return nil, err
	}
	cat, err := strictjson.DecodeBytes(catalog)
	if err != nil {
		return nil, err
	}
	m := &mappingFile{entries: map[string]mapEntry{}, groups: map[string]mapGroup{}}
	if m.form, err = form.DeriveMapping(doc, cat, nil); err != nil {
		return nil, err
	}
	own, err := form.RequirementLabels(cat)
	if err != nil {
		return nil, err
	}
	uuidOf := map[string]string{}
	for uuid, label := range own {
		uuidOf[label] = uuid
	}
	root, _ := doc.(map[string]any) // DeriveMapping has checked the structure
	coll, _ := root["mapping-collection"].(map[string]any)
	for _, g := range list(coll["mappings"]) {
		group := mapGroup{&requirements{has: map[string]bool{}}, &requirements{has: map[string]bool{}}}
		for _, x := range list(g["maps"]) {
			var sources, targets, shown []string
			for _, s := range list(x["sources"]) {
				id, _ := s["id-ref"].(string)
				group.mapped.add(requirement{"source", id, ""})
				sources = append(sources, id)
			}
			for _, t := range list(x["targets"]) {
				id, _ := t["id-ref"].(string)
				uuid := form.TargetUUID(t)
				if labels[uuid] == "" { // not in the catalogs: only the identifier says what is meant
					group.mapped.add(requirement{"target", id, ""})
					targets, shown = append(targets, id), append(shown, id)
					continue
				}
				group.mapped.add(requirement{"target", id, uuid})
				targets, shown = append(targets, uuid), append(shown, labels[uuid])
			}
			for _, l := range [][]string{sources, targets, shown} {
				sort.Strings(l)
			}
			rel, _ := x["relationship"].(string)
			uuid, _ := x["uuid"].(string)
			if _, twice := m.entries[uuid]; twice || uuid == "" {
				return nil, fmt.Errorf("a mapping has no UUID of its own: %q", uuid)
			}
			m.entries[uuid] = mapEntry{
				raw: x, sources: strings.Join(sources, " + "), targets: strings.Join(targets, " + "), relationship: rel,
				shown: fmt.Sprintf("%s → %s (%s)", strings.Join(sources, " + "), strings.Join(shown, " + "), rel),
			}
		}
		for _, id := range form.Unmapped(g, "source") {
			group.unmapped.add(requirement{"source", id, ""})
		}
		for _, id := range form.Unmapped(g, "target") {
			uuid, ok := strings.CutPrefix(id, "_")
			if !ok {
				uuid = uuidOf[id]
			}
			group.unmapped.add(requirement{"target", id, uuid})
		}
		uuid, _ := g["uuid"].(string)
		m.groups[uuid] = group
	}
	return m, nil
}

func catalogLabels(catalog []byte, into map[string]string) error {
	doc, err := strictjson.DecodeBytes(catalog)
	if err != nil {
		return err
	}
	labels, err := form.RequirementLabels(doc)
	if err != nil {
		return err
	}
	for uuid, label := range labels {
		into[uuid] = label
	}
	return nil
}
