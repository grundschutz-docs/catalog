package form

import (
	"strings"
	"testing"

	"github.com/grundschutz-docs/catalog/internal/strictjson"
)

const (
	uuidA = "aaaaaaaa-0000-4000-8000-000000000001" // GC.1
	uuidB = "aaaaaaaa-0000-4000-8000-000000000002" // GC.1.1
	uuidC = "aaaaaaaa-0000-4000-8000-000000000003" // GC.2
	uuidD = "aaaaaaaa-0000-4000-8000-000000000004" // GC.3
	uuidX = "aaaaaaaa-0000-4000-8000-00000000000f" // not in the catalog
)

const mappingCatalog = `{"catalog":{"groups":[{"id":"_1","controls":[
  {"id":"_` + uuidA + `","props":[{"name":"label","value":"GC.1"},{"name":"alt-identifier","value":"` + uuidA + `"}],"controls":[
    {"id":"_` + uuidB + `","props":[{"name":"label","value":"GC.1.1"},{"name":"alt-identifier","value":"` + uuidB + `"}]}]},
  {"id":"_` + uuidC + `","props":[{"name":"label","value":"GC.2"},{"name":"alt-identifier","value":"` + uuidC + `"}]},
  {"id":"_` + uuidD + `","props":[{"name":"label","value":"GC.3"},{"name":"alt-identifier","value":"` + uuidD + `"}]}]}]}}`

const mappingFile = `{"mapping-collection":{"uuid":"cccccccc-0000-4000-8000-000000000001",
  "metadata":{"title":"t","document-ids":[{"identifier":"dddddddd-0000-4000-8000-00000000000a"}],"oscal-version":"1.2.3"},
  "provenance":{"status":"draft"},
  "back-matter":{"resources":[{"uuid":"dddddddd-0000-4000-8000-000000000001"},{"uuid":"dddddddd-0000-4000-8000-000000000002"}]},
  "mappings":[{"uuid":"cccccccc-0000-4000-8000-000000000002","method":"human","status":"draft",
    "source-resource":{"type":"catalog","href":"#dddddddd-0000-4000-8000-000000000001"},
    "target-resource":{"type":"catalog","href":"#dddddddd-0000-4000-8000-000000000002"},
    "source-gap-summary":{"unmapped-controls":[{"with-ids":["APP.1.A3-UA.1"]}]},
    "target-gap-summary":{"unmapped-controls":[{"with-ids":["GC.2","GC.3"]}]},
    "maps":[
      {"uuid":"eeeeeeee-0000-4000-8000-000000000001","relationship":"subset-of",
       "sources":[{"type":"control","id-ref":"APP.1.A1-UA.1"}],
       "targets":[{"type":"control","id-ref":"GC.1","props":[{"name":"alt-identifier","value":"` + uuidA + `"}]}]},
      {"uuid":"eeeeeeee-0000-4000-8000-000000000002","relationship":"equal-to",
       "sources":[{"type":"control","id-ref":"APP.1.A2-UA.1"}],
       "targets":[{"type":"control","id-ref":"GC.1.1","props":[{"name":"alt-identifier","value":"` + uuidB + `"}]}]}]}]}}`

func deriveMapping(t *testing.T, doc, catalog string) *Form {
	t.Helper()
	d, err := strictjson.DecodeBytes([]byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	c, err := strictjson.DecodeBytes([]byte(catalog))
	if err != nil {
		t.Fatal(err)
	}
	f, err := DeriveMapping(d, c, nil)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// change replaces old, which must occur, once.
func change(t *testing.T, doc, old, new string) string {
	t.Helper()
	if !strings.Contains(doc, old) {
		t.Fatalf("fixture lacks %q", old)
	}
	return strings.Replace(doc, old, new, 1)
}

func TestMappingUnchangedIsQuiet(t *testing.T) {
	f := deriveMapping(t, mappingFile, mappingCatalog)
	if r := Compare(f, f); r.Stopped() || len(r.Note) > 0 {
		t.Fatalf("stop %v, note %v", r.Stop, r.Note)
	}
}

func TestMappingStops(t *testing.T) {
	acc := deriveMapping(t, mappingFile, mappingCatalog)
	target := `"id-ref":"GC.1","props":[{"name":"alt-identifier","value":"` + uuidA + `"}]`
	for _, c := range []struct{ name, old, new, want string }{
		{"half converted to UUIDs", `"id-ref":"GC.1",`, `"id-ref":"_` + uuidA + `",`, "new map.targets[].id-ref shapes=_uuid|kennung"},
		{"new relationship", `"relationship":"equal-to"`, `"relationship":"no-relationship"`, "new map.relationship value=no-relationship"},
		{"new status", `"status":"draft",
    "source`, `"status":"complete",
    "source`, "new mapping.status value=complete"},
		{"new OSCAL version", `"1.2.3"`, `"1.3.0"`, "new collection.metadata.oscal-version value=1.3.0"},
		{"field gone in one mapping", `"relationship":"equal-to",`, ``, "required map.relationship: present in 1 of 2"},
		{"new field", `"relationship":"equal-to",`, `"relationship":"equal-to","remarks":"x",`, "new map.remarks card=1"},
		{"two targets", `"targets":[{"type":"control","id-ref":"GC.1.1"`, `"targets":[{"type":"control","id-ref":"GC.1","props":[{"name":"alt-identifier","value":"` + uuidA + `"}]},{"type":"control","id-ref":"GC.1.1"`, "new map.targets[] card=n"},
		{"hidden character", `"APP.1.A2-UA.1"`, `"APP.1.A2-UA.1\u200b"`, "new map.sources[].id-ref char=U+200B"},
		{"new key at the top", `{"mapping-collection"`, `{"$schema":"x","mapping-collection"`, "new document has $schema"},
		{"UUID not in the catalog", target, strings.Replace(target, uuidA, uuidX, 1), "integrity: target GC.1 has the UUID " + uuidX + ", which is not in the catalog: in 1 place(s)"},
		{"no UUID", target, `"id-ref":"GC.1"`, "integrity: target GC.1 has no UUID: in 1 place(s)"},
		{"UUID form of another requirement", target, strings.Replace(target, "GC.1", "_"+uuidB, 1), "integrity: target _" + uuidB + " has another UUID, " + uuidA + ": in 1 place(s)"},
		{"unmapped requirement in UUID form", `["GC.2",`, `["_` + uuidX + `",`, "integrity: unmapped requirement _" + uuidX + " is not in the catalog: in 1 place(s)"},
		{"resource missing", `"href":"#dddddddd-0000-4000-8000-000000000002"`, `"href":"#dddddddd-0000-4000-8000-000000000003"`, "integrity: target-resource #dddddddd-0000-4000-8000-000000000003 names no resource of the back matter: in 1 place(s)"},
		{"same UUID twice", "eeeeeeee-0000-4000-8000-000000000002", "eeeeeeee-0000-4000-8000-000000000001", "integrity: uuid eeeeeeee-0000-4000-8000-000000000001 occurs 2 times: in 1 place(s)"},
	} {
		r := Compare(acc, deriveMapping(t, change(t, mappingFile, c.old, c.new), mappingCatalog))
		if !has(r.Stop, c.want) {
			t.Errorf("%s: want %q in %q", c.name, c.want, r.Stop)
		}
	}
}

// A requirement that leaves the catalog stops even if the mapping file is the same.
func TestMappingStopsWhenTheCatalogLosesATarget(t *testing.T) {
	acc := deriveMapping(t, mappingFile, mappingCatalog)
	r := Compare(acc, deriveMapping(t, mappingFile, strings.ReplaceAll(mappingCatalog, uuidB, uuidX)))
	if len(r.Stop) != 1 || !strings.Contains(r.Stop[0], "target GC.1.1 has the UUID "+uuidB) {
		t.Fatalf("stop %q", r.Stop)
	}
}

func TestMappingNotesStaleIdentifiers(t *testing.T) {
	acc := deriveMapping(t, mappingFile, mappingCatalog)
	catalog := change(t, mappingCatalog, `"value":"GC.1.1"`, `"value":"GC.1.2"`)
	r := Compare(acc, deriveMapping(t, mappingFile, change(t, catalog, `"value":"GC.3"`, `"value":"GC.4"`)))
	if r.Stopped() {
		t.Fatalf("stop %q", r.Stop)
	}
	if len(r.Note) != 2 || !strings.HasPrefix(r.Note[0], "1 mapping(s)") || !strings.Contains(r.Note[0], "GC.1.1 (today GC.1.2)") ||
		!strings.HasPrefix(r.Note[1], "1 unmapped") {
		t.Fatalf("note %q", r.Note)
	}
}

func TestMappingMetadataDoesNotStop(t *testing.T) {
	acc := deriveMapping(t, mappingFile, mappingCatalog)
	doc := change(t, mappingFile, `"title":"t"`, `"title":"t","remarks":"x"`)
	doc = change(t, doc, `"provenance":{"status":"draft"}`, `"provenance":{"status":"draft","method":"human"}`)
	r := Compare(acc, deriveMapping(t, doc, mappingCatalog))
	if r.Stopped() || len(r.Info) == 0 {
		t.Fatalf("stop %q, info %q", r.Stop, r.Info)
	}
}

// The exception holds for one identifier, with the UUID it is known by or none,
// and only while the catalog does not have it.
func TestMappingKnownUnresolvedTarget(t *testing.T) {
	with := func(props string) string {
		return change(t, mappingFile, `"id-ref":"GC.1","props":[{"name":"alt-identifier","value":"`+uuidA+`"}]`, `"id-ref":"VRB.1.2"`+props)
	}
	old := `,"props":[{"name":"oscal_uuid","value":"` + unresolvedTargets["VRB.1.2"] + `"}]`
	other := `,"props":[{"name":"alt-identifier","value":"` + uuidX + `"}]`
	in := change(t, mappingCatalog, `"value":"GC.1.1"`, `"value":"VRB.1.2"`)
	for _, c := range []struct {
		name, props, catalog string
		problems             int
	}{
		{"no UUID", "", mappingCatalog, 0}, {"its old UUID", old, mappingCatalog, 0},
		{"another UUID", other, mappingCatalog, 1}, {"now in the catalog", "", in, 1},
	} {
		if f := deriveMapping(t, with(c.props), c.catalog); len(f.problems) != c.problems {
			t.Errorf("%s: %q", c.name, f.problems)
		}
	}
}

func TestMappingContradictions(t *testing.T) {
	const in = "integrity: mapping cccccccc-0000-4000-8000-000000000002: "
	entry := func(uuid, source, target, alt string) string {
		return `"maps":[{"uuid":"` + uuid + `","relationship":"superset-of","sources":[{"type":"control","id-ref":"` + source +
			`"}],"targets":[{"type":"control","id-ref":"` + target + `","props":[{"name":"alt-identifier","value":"` + alt + `"}]}]},`
	}
	const u = "eeeeeeee-0000-4000-8000-000000000003"
	for _, c := range []struct{ name, old, new, want string }{
		{"one target in UUID form", `"id-ref":"GC.1",`, `"id-ref":"_` + uuidA + `",`,
			in + "targets are spelled in two ways, for example _" + uuidA + " and GC.1.1: in 1 place(s)"},
		{"unmapped list in UUID form", `["GC.2","GC.3"]`, `["_` + uuidC + `","_` + uuidD + `"]`,
			in + "targets are spelled in two ways, for example _" + uuidC + " and GC.1: in 1 place(s)"},
		{"one identifier, two UUIDs", `"maps":[`, entry(u, "APP.1.A4-UA.1", "GC.1", uuidB),
			in + `target GC.1 has two UUIDs, "` + uuidB + `" and "` + uuidA + `": in 1 place(s)`},
		{"pair twice", `"maps":[`, entry(u, "APP.1.A1-UA.1", "GC.1", uuidA),
			in + "APP.1.A1-UA.1 is assigned to GC.1 more than once: in 1 place(s)"},
		{"target mapped and unmapped", `"maps":[`, entry(u, "APP.1.A4-UA.1", "GC.2", uuidC),
			in + "target GC.2 is mapped and in the list of unmapped requirements: in 1 place(s)"},
		{"source mapped and unmapped", `"maps":[`, entry(u, "APP.1.A3-UA.1", "GC.1", uuidA),
			in + "source APP.1.A3-UA.1 is mapped and in the list of unmapped requirements: in 1 place(s)"},
		{"space in a mapped identifier", `"id-ref":"APP.1.A2-UA.1"`, `"id-ref":"APP.1.A2-UA.1 "`,
			`integrity: identifier "APP.1.A2-UA.1 " contains white space: in 1 place(s)`},
		{"space in an unmapped identifier", `["APP.1.A3-UA.1"]`, `["APP.1.A3-UA.1 "]`,
			`integrity: identifier "APP.1.A3-UA.1 " contains white space: in 1 place(s)`},
	} {
		f := deriveMapping(t, change(t, mappingFile, c.old, c.new), mappingCatalog)
		if len(f.problems) != 1 || f.problems[0] != c.want {
			t.Errorf("%s: want %q, got %q", c.name, c.want, f.problems)
		}
	}
	// A known unresolved target keeps its identifier when the others are converted.
	doc := strings.NewReplacer(`"id-ref":"GC.1",`, `"id-ref":"_`+uuidA+`",`, `"GC.2","GC.3"`, `"_`+uuidC+`"`,
		`"id-ref":"GC.1.1","props":[{"name":"alt-identifier","value":"`+uuidB+`"}]`, `"id-ref":"VRB.1.2"`).Replace(mappingFile)
	if f := deriveMapping(t, doc, mappingCatalog); len(f.problems) > 0 {
		t.Errorf("known unresolved target: %q", f.problems)
	}
}

func TestMappingReportsAnotherDocument(t *testing.T) {
	acc := deriveMapping(t, mappingFile, mappingCatalog)
	r := Compare(acc, deriveMapping(t, change(t, mappingFile, "00000000000a", "00000000000b"), mappingCatalog))
	if want := "new collection.metadata.document-ids[].identifier value=dddddddd-0000-4000-8000-00000000000b"; r.Stopped() || !has(r.Info, want) {
		t.Fatalf("stop %q, info %q", r.Stop, r.Info)
	}
}

// Versions before December 2026 call the property oscal_uuid.
func TestMappingReadsTheOldPropertyName(t *testing.T) {
	doc := strings.ReplaceAll(mappingFile, `"alt-identifier"`, `"oscal_uuid"`)
	if f := deriveMapping(t, doc, mappingCatalog); len(f.problems) > 0 {
		t.Errorf("old name: %q", f.problems)
	}
	doc = strings.ReplaceAll(mappingFile, `"alt-identifier"`, `"third-name"`)
	if f := deriveMapping(t, doc, mappingCatalog); len(f.problems) != 2 {
		t.Errorf("unknown name: %q", f.problems)
	}
}

func TestDeriveMappingRejects(t *testing.T) {
	cat, _ := strictjson.DecodeBytes([]byte(mappingCatalog))
	for _, doc := range []string{`[]`, `{}`, `{"mapping-collection":{}}`, `{"mapping-collection":{"mappings":{}}}`,
		`{"mapping-collection":{"mappings":[1]}}`, `{"mapping-collection":{"mappings":[{"maps":[null]}]}}`, `{"mapping-collection":{"mappings":[{}]}}`} {
		d, _ := strictjson.DecodeBytes([]byte(doc))
		if _, err := DeriveMapping(d, cat, nil); err == nil {
			t.Errorf("%s: accepted", doc)
		}
	}
	d, _ := strictjson.DecodeBytes([]byte(mappingFile))
	empty, _ := strictjson.DecodeBytes([]byte(`{"catalog":{}}`))
	if _, err := DeriveMapping(d, empty, nil); err == nil {
		t.Error("a catalog without requirements was accepted")
	}
}
