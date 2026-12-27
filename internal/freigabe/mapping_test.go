package freigabe

import (
	"fmt"
	"strings"
	"testing"
)

const mapA, mapB, mapC = "aaaaaaaa-0000-4000-8000-00000000000a", "aaaaaaaa-0000-4000-8000-00000000000b", "aaaaaaaa-0000-4000-8000-00000000000c"

// mapCatalog has three requirements with the given identifiers.
func mapCatalog(a, b, c string) string {
	ctl := func(uuid, label string) string {
		return `{"id":"_` + uuid + `","props":[{"name":"alt-identifier","value":"` + uuid + `"},{"name":"label","value":"` + label + `"}]}`
	}
	return `{"catalog":{"groups":[{"id":"g","controls":[` + ctl(mapA, a) + "," + ctl(mapB, b) + "," + ctl(mapC, c) + `]}]}}`
}

func mapItem(id, source, target, uuid, rel string) string {
	return `{"uuid":"` + id + `","relationship":"` + rel + `","sources":[{"type":"control","id-ref":"` + source +
		`"}],"targets":[{"type":"control","id-ref":"` + target + `","props":[{"name":"alt-identifier","value":"` + uuid + `"}]}]}`
}

func mapDoc(unmapped string, items ...string) string {
	return `{"mapping-collection":{"metadata":{"document-ids":[{"identifier":"doc-1"}]},"mappings":[{"uuid":"group",
	  "target-gap-summary":{"unmapped-controls":[{"with-ids":[` + unmapped + `]}]},
	  "source-gap-summary":{"unmapped-controls":[{"with-ids":["S.9"]}]},"maps":[` + strings.Join(items, ",") + `]}]}}`
}

func section(t *testing.T, oldMap, newMap, oldCat, newCat string) string {
	t.Helper()
	s, err := MappingSection([]byte(oldMap), []byte(newMap), []byte(oldCat), []byte(newCat))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestMappingSection(t *testing.T) {
	cat := mapCatalog("GC.1", "GC.2", "GC.3")
	one, two := mapItem("m1", "S.1", "GC.1", mapA, "subset-of"), mapItem("m2", "S.2", "GC.2", mapB, "subset-of")
	base := mapDoc(`"GC.3"`, one, two)
	zero := []string{"New | 0", "Removed | 0", "new UUID | 0", "Another target | 0", "Another source | 0", "Another relationship | 0",
		"other fields changed | 0", "unmapped requirements | 0", "Removed from them | 0", "any more | 0"}
	for _, c := range []struct {
		name, doc string
		want      []string // rows with another number, and texts
	}{
		{"new", mapDoc(`"GC.3"`, one, two, mapItem("m3", "S.1", "GC.2", mapB, "equal-to")), []string{"New | 1", "**New mappings:** `S.1 → GC.2 (equal-to)`"}},
		{"removed", mapDoc(`"GC.3","GC.2"`, one), []string{"Removed | 1", "unmapped requirements | 1", "any more | 1",
			"**Removed mappings:** `S.2 → GC.2 (subset-of)`", "**Neither mapped nor listed any more:** `source S.2`"}},
		{"target", mapDoc(`"GC.1"`, mapItem("m1", "S.1", "GC.3", mapC, "subset-of"), two), []string{"Another target | 1", "unmapped requirements | 1", "Removed from them | 1",
			"`S.1 → GC.1 (subset-of) ⇒ S.1 → GC.3 (subset-of)`"}},
		{"source", mapDoc(`"GC.3"`, mapItem("m1", "S.9", "GC.1", mapA, "subset-of"), two), []string{"Another source | 1", "any more | 1", "`source S.1`"}},
		{"relationship", mapDoc(`"GC.3"`, mapItem("m1", "S.1", "GC.1", mapA, "superset-of"), two), []string{"Another relationship | 1", "`S.1 → GC.1 (subset-of) ⇒ superset-of`"}},
		{"new UUID", mapDoc(`"GC.3"`, mapItem("m9", "S.1", "GC.1", mapA, "subset-of"), two), []string{"new UUID | 1"}},
		{"only another spelling", mapDoc(`"_`+mapC+`"`, mapItem("m1", "S.1", "_"+mapA, mapA, "subset-of"), mapItem("m2", "S.2", "_"+mapB, mapB, "subset-of")),
			[]string{"other fields changed | 2"}},
		{"lost from the list", mapDoc(``, one, two), []string{"Removed from them | 1", "any more | 1", "**Neither mapped nor listed any more:** `target GC.3`"}},
		{"another document", strings.Replace(base, "doc-1", "doc-2", 1), []string{"**Metadata and back matter:** `new collection.metadata.document-ids[].identifier value=doc-2`"}},
	} {
		s := section(t, base, c.doc, cat, cat)
		for _, w := range c.want {
			if !strings.Contains(s, w) {
				t.Errorf("%s: lacks %q in\n%s", c.name, w, s)
			}
		}
		for _, z := range zero {
			row := z[:strings.Index(z, " | ")+3]
			changed := false
			for _, w := range c.want {
				changed = changed || strings.HasPrefix(w, row)
			}
			if !changed && !strings.Contains(s, z+" |") {
				t.Errorf("%s: want %q in\n%s", c.name, z, s)
			}
		}
	}
}

// The file is the same, but the catalog gave its identifiers to other
// requirements: the person reads it although nothing else is reported.
func TestMappingSectionUnchanged(t *testing.T) {
	doc := mapDoc(`"GC.3"`, mapItem("m1", "S.1", "GC.1", mapA, "subset-of"))
	s := section(t, doc, doc, mapCatalog("GC.1", "GC.2", "GC.3"), mapCatalog("GC.7", "GC.1", "GC.3"))
	if !strings.Contains(s, "The mapping file did not change.") || !strings.Contains(s, "GC.1 (today GC.7)") || strings.Contains(s, "| New |") {
		t.Fatal(s)
	}
}

// The versions before December 2026 give a UUID for a target the catalog never
// had, the later ones none. The target is still the same.
func TestMappingSectionUnresolvedTarget(t *testing.T) {
	cat := mapCatalog("GC.1", "GC.2", "GC.3")
	old := mapDoc(`"GC.3"`, mapItem("m1", "S.1", "VRB.1.2", "b7831de9-e3ff-4c82-b6d0-75a90f3f50df", "subset-of"))
	s := section(t, old, strings.Replace(old, `,"props":[{"name":"alt-identifier","value":"b7831de9-e3ff-4c82-b6d0-75a90f3f50df"}]`, "", 1), cat, cat)
	if !strings.Contains(s, "Another target | 0") || !strings.Contains(s, "other fields changed | 1") {
		t.Fatal(s)
	}
}

func TestMappingSectionRejects(t *testing.T) {
	cat := mapCatalog("GC.1", "GC.2", "GC.3")
	one := mapItem("m1", "S.1", "GC.1", mapA, "subset-of")
	good := mapDoc(`"GC.3"`, one)
	for _, c := range [][4]string{{"{", good, cat, cat}, {good, `{}`, cat, cat}, {good, good, "{", cat}, {good, good, cat, "{}"},
		{good, mapDoc(`"GC.3"`, one, one), cat, cat}} {
		if _, err := MappingSection([]byte(c[0]), []byte(c[1]), []byte(c[2]), []byte(c[3])); err == nil {
			t.Errorf("accepted: %.60q", c)
		}
	}
}

// GitHub refuses a body of more than 65536 characters, and the gate a file of
// more than 65536 bytes. Everything changes at once here, in both parts.
func TestBodyStaysBelowTheLimit(t *testing.T) {
	var before, after []string
	var oldBook, newBook []Entry
	text := func(s string) map[string]any { return map[string]any{"anforderung": s} }
	for i := range 1200 {
		src, id := fmt.Sprintf("CON.11.1.A%d-UA.10", i), fmt.Sprintf("m%d", i)
		before = append(before, mapItem(id, src, "GC.1", mapA, "intersects-with"), mapItem("r"+id, src, "GC.2", mapB, "intersects-with"))
		after = append(after, mapItem(id, "X."+src, "GC.3", mapC, "superset-of"), mapItem("n"+id, "Y."+src, "GC.2", mapB, "intersects-with"))
		oldBook = append(oldBook, Entry{"art": "anforderung", "uuid": id, "kennung": fmt.Sprintf("KONF.11.%d.10", i), "pflichtgrad": "SOLLTE", "texte": text("a")},
			Entry{"art": "anforderung", "uuid": "r" + id, "kennung": fmt.Sprintf("KONF.12.%d.10", i)})
		newBook = append(newBook, Entry{"art": "anforderung", "uuid": id, "kennung": fmt.Sprintf("KONF.13.%d.10", i), "pflichtgrad": "MUSS", "texte": text("b")},
			Entry{"art": "anforderung", "uuid": "n" + id, "kennung": fmt.Sprintf("KONF.14.%d.10", i)})
	}
	cat := mapCatalog("GC.1", "GC.2", "GC.3")
	s := section(t, mapDoc(``, before...), mapDoc(``, after...), cat, cat)
	r := BuildReport(oldBook, newBook, nil, nil, &Freigabe{}, &Freigabe{}, s, "halt-mapping halt-form")
	t.Logf("section %d bytes, body %d bytes", len(s), len(r.Body))
	if len(r.Body) > 60000 {
		t.Fatalf("body of %d bytes", len(r.Body))
	}
}
