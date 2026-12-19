package factbook

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"unicode"
)

func h(s string) string { return sha256hex(s) }

func strs(ss ...string) []any {
	out := []any{}
	for _, s := range ss {
		out = append(out, s)
	}
	return out
}

func nums(ns ...int) []any {
	out := []any{}
	for _, n := range ns {
		out = append(out, Number(fmt.Sprint(n)))
	}
	return out
}

func sameEntry(t *testing.T, got, want map[string]any) {
	t.Helper()
	g, w := line(t, got), line(t, want)
	if g != w {
		t.Errorf("entry\n got  %s\n want %s", g, w)
	}
}

func TestFixtureRequirement(t *testing.T) {
	b := build(t, fixture(), namespaces())
	want := map[string]any{
		"art": "anforderung", "form": "kennung", "uuid": uR1, "kennung": "PA.1.1",
		"praktik": uPA, "gruppe": uG1,
		"pflichtgrad": "MUSS", "stufe": "normal-SdT", "aufwand": "2",
		"schutzziele":     map[string]any{"vertraulichkeit": "1", "verfuegbarkeit": "0"},
		"handlungswort":   uAct1,
		"zielobjekte":     strs(uZ1, uZ2),
		"gefaehrdungen":   strs(uT1),
		"tags":            strs(sortedStrs(h("Tag A"), h("Tag B"))...),
		"dokumente":       strs(h("Konzept")),
		"voraussetzungen": strs(uR11),
		"verwandt":        strs(uR2),
		"parameter": []any{
			map[string]any{"alt": uP1, "label": h("einer Frist")},
			map[string]any{"label": h("den Beteiligten")},
		},
		"texte": map[string]any{
			"titel":           h("Erste Anforderung"),
			"anforderung":     h("Praktik A MUSS innerhalb {{param}} mit {{param}} pr\u00fcfen."),
			"erlaeuterung":    h("Hinweis."),
			"ergebnis":        h("Ergebnis innerhalb {{param}}"),
			"ergebnis_zusatz": h("mit {{param}}"),
		},
		"bindung": map[string]any{
			"anforderung":     nums(0, 1),
			"ergebnis":        nums(0),
			"ergebnis_zusatz": nums(1),
		},
		"ersatz":        h("praktik a muss innerhalb {{einer frist}} mit {{den beteiligten}} pr\u00fcfen."),
		"praktik_prop":  h("Praktik A"),
		"widersprueche": strs(),
	}
	sameEntry(t, entry(t, b, "anforderung", uR1), want)

	sub := entry(t, b, "anforderung", uR11)
	sameEntry(t, sub, map[string]any{
		"art": "anforderung", "form": "kennung", "uuid": uR11, "kennung": "PA.1.1.1",
		"praktik": uPA, "gruppe": uG1, "eltern": uR1,
		"schutzziele": map[string]any{}, "voraussetzungen": strs(), "verwandt": strs(),
		"parameter": []any{}, "texte": map[string]any{"titel": h("Unteranforderung"), "anforderung": h("Etwas SOLLTE sein.")},
		"bindung": map[string]any{}, "ersatz": h("etwas sollte sein."), "widersprueche": strs(),
	})
	// Directly below a practice: no gruppe, no eltern.
	r2 := entry(t, b, "anforderung", uR2)
	if _, ok := r2["gruppe"]; ok {
		t.Error("gruppe present for a requirement below a practice")
	}
	if _, ok := r2["eltern"]; ok {
		t.Error("eltern present for a requirement below a practice")
	}
}

func sortedStrs(ss ...string) []string {
	out := append([]string(nil), ss...)
	for i := range out {
		for j := i + 1; j < len(out); j++ {
			if out[j] < out[i] {
				out[i], out[j] = out[j], out[i]
			}
		}
	}
	return out
}

func TestFixturePracticeGroupTarget(t *testing.T) {
	b := build(t, fixture(), namespaces())
	sameEntry(t, entry(t, b, "praktik", uPA), map[string]any{
		"art": "praktik", "form": "kennung", "uuid": uPA, "kennung": "PA",
		"titel": h("Praktik A"), "beschreibung": h("Beschreibung der Praktik."),
		"sort_id": "1", "schwerpunkt": "Methodik", "nummerierung": Number("1"),
		"widersprueche": strs(),
	})
	sameEntry(t, entry(t, b, "praktik", uPB), map[string]any{
		"art": "praktik", "form": "kennung", "uuid": uPB, "kennung": "PB",
		"titel": h("Praktik B"), "widersprueche": strs("praktik-nicht-in-csv"),
	})
	sameEntry(t, entry(t, b, "gruppe", uG1), map[string]any{
		"art": "gruppe", "form": "kennung", "praktik": uPA, "uuid": uG1, "kennung": "PA.1",
		"titel": h("Gruppe Eins"), "widersprueche": strs(),
	})
	sameEntry(t, entry(t, b, "zielobjekt", uZ1), map[string]any{
		"art": "zielobjekt", "uuid": uZ1, "name": h("Clients"), "eltern": uZ2, "kategorie": "-",
		"widersprueche": strs(),
	})
	sameEntry(t, entry(t, b, "zielobjekt", uZ2), map[string]any{
		"art": "zielobjekt", "uuid": uZ2, "name": h("Server"), "typ": "IT-Systeme", "kategorie": "Technisch",
		"widersprueche": strs(),
	})
}

func TestFileFormat(t *testing.T) {
	b := build(t, fixture(), namespaces())
	out := b.JSONL()
	if !bytes.HasSuffix(out, []byte("\n")) {
		t.Fatal("no line end at the end")
	}
	lines := strings.Split(strings.TrimSuffix(string(out), "\n"), "\n")
	if len(lines) != len(b.Entries) {
		t.Fatalf("%d lines, %d entries", len(lines), len(b.Entries))
	}
	for _, l := range lines {
		for _, c := range []byte(l) {
			if c < 0x20 || c > 0x7e {
				t.Fatalf("non-ASCII byte %#x in %s", c, l)
			}
		}
		if strings.Contains(l, ": ") || strings.Contains(l, ", ") && !strings.Contains(l, `", "`) {
			// keys and values never contain ", " in the fixture
			t.Errorf("white space between tokens: %s", l)
		}
	}
}

func TestOrder(t *testing.T) {
	b := build(t, fixture(), namespaces())
	var got []string
	for _, e := range b.Entries {
		k := e["art"].(string) + " "
		if e["art"] == "gruppe" {
			k += e["praktik"].(string) + "/"
		}
		got = append(got, k+e["uuid"].(string))
	}
	want := []string{
		"anforderung " + uR1, "anforderung " + uR2, "anforderung " + uR11,
		"gruppe " + uPA + "/" + uG1,
		"praktik " + uPA, "praktik " + uPB,
		"zielobjekt " + uZ1, "zielobjekt " + uZ2,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("order\n got  %q\n want %q", got, want)
	}
}

func TestOrderGroupsByPracticeThenUUID(t *testing.T) {
	// The same group UUID below two practices (as before 91e640d), and a
	// smaller group UUID in the later practice.
	c := fixture()
	g := group1(c)
	practiceB(c)["groups"] = []any{
		map[string]any{"id": "PB.1", "title": "Gruppe Eins", "props": []any{p("alt-identifier", uG1)}},
		map[string]any{"id": "PB.2", "title": "Gruppe Null", "props": []any{p("alt-identifier", "00000000-0000-4000-8000-000000000009")}},
	}
	_ = g
	b := build(t, c, namespaces())
	var got []string
	for _, e := range b.Entries {
		if e["art"] == "gruppe" {
			got = append(got, e["kennung"].(string))
		}
	}
	if want := []string{"PA.1", "PB.2", "PB.1"}; !reflect.DeepEqual(got, want) {
		t.Errorf("groups %q, want %q", got, want)
	}
}

func TestDuplicateKeysAreErrors(t *testing.T) {
	c := fixture()
	setProp(req2(c), "alt-identifier", uR1)
	buildErr(t, c, namespaces(), "two anforderung entries")
	c = fixture()
	setProp(practiceB(c), "alt-identifier", uPA)
	buildErr(t, c, namespaces(), "two praktik entries")
	c = fixture()
	practiceA(c)["groups"] = append(practiceA(c)["groups"].([]any),
		map[string]any{"id": "PA.9", "title": "x", "props": []any{p("alt-identifier", uG1)}})
	buildErr(t, c, namespaces(), "two gruppe entries")
}

func TestUUIDForm(t *testing.T) {
	c := fixture()
	r := req1(c)
	r["id"] = "_" + uR1
	setProp(r, "label", "PA.1.1")
	// A link to the new id, and one parameter id in the old form.
	r2 := req2(c)
	r2["links"] = []any{map[string]any{"href": "#_" + uR1, "rel": "required"}}
	pa := practiceA(c)
	pa["id"] = "_" + uPA
	pa["parts"] = []any{map[string]any{"name": "overview", "prose": "Neue  Beschreibung"}}
	b := build(t, c, namespaces())
	e := entry(t, b, "anforderung", uR1)
	if e["form"] != "uuid" || e["kennung"] != "PA.1.1" {
		t.Errorf("form %v kennung %v", e["form"], e["kennung"])
	}
	if got := e["widersprueche"]; !reflect.DeepEqual(got, strs("form-gemischt:parameter")) {
		t.Errorf("widersprueche %v", got)
	}
	if got := entry(t, b, "anforderung", uR2)["voraussetzungen"]; !reflect.DeepEqual(got, strs(uR1)) {
		t.Errorf("link to uuid form: %v", got)
	}
	pe := entry(t, b, "praktik", uPA)
	if pe["form"] != "uuid" || pe["kennung"] != "PA" || pe["beschreibung"] != h("Neue Beschreibung") {
		t.Errorf("practice in uuid form: %s", line(t, pe))
	}

	// All parameters in the uuid form: no contradiction.
	r["params"] = []any{
		map[string]any{"id": "_" + uP1, "label": "einer Frist"},
		map[string]any{"id": "_" + uP2, "label": "den Beteiligten"},
	}
	statementOf(r)["prose"] = "Praktik A MUSS innerhalb {{ insert: param, _" + uP1 + " }} mit {{ insert: param, _" + uP2 + " }} pr\u00fcfen."
	b = build(t, c, namespaces())
	if got := entry(t, b, "anforderung", uR1)["widersprueche"]; !reflect.DeepEqual(got, strs()) {
		t.Errorf("widersprueche %v", got)
	}
}

func TestFormIsDecidedByWholeID(t *testing.T) {
	for _, id := range []string{
		"_" + strings.ToUpper(uR1), // upper-case hex
		uR1,                        // no underscore
		"_" + uR1 + "x",            // trailing text
		"x_" + uR1,
	} {
		c := fixture()
		req1(c)["id"] = id
		// no label: in the kennung form that is fine, in the uuid form an error
		e := entry(t, build(t, c, namespaces()), "anforderung", uR1)
		if e["form"] != "kennung" || e["kennung"] != id {
			t.Errorf("id %q: form %v kennung %v", id, e["form"], e["kennung"])
		}
	}
}

func TestIDNotAltIdentifier(t *testing.T) {
	c := fixture()
	r := req1(c)
	r["id"] = "_" + uR2[:len(uR2)-1] + "9"
	setProp(r, "label", "PA.1.1")
	e := entry(t, build(t, c, namespaces()), "anforderung", uR1)
	if !reflect.DeepEqual(e["widersprueche"], strs("form-gemischt:parameter", "id-ungleich-alt-identifier")) {
		t.Errorf("widersprueche %v", e["widersprueche"])
	}
	c = fixture()
	g := group1(c)
	g["id"] = "_" + uR2
	setProp(g, "label", "PA.1")
	e = entry(t, build(t, c, namespaces()), "gruppe", uG1)
	if !reflect.DeepEqual(e["widersprueche"], strs("id-ungleich-alt-identifier")) {
		t.Errorf("gruppe widersprueche %v", e["widersprueche"])
	}
}

func TestElementErrors(t *testing.T) {
	cases := []struct {
		name string
		mut  func(c map[string]any)
		want string
	}{
		{"no id", func(c map[string]any) { delete(req1(c), "id") }, "without id"},
		{"no alt-identifier", func(c map[string]any) { delProp(group1(c), "alt-identifier") }, "without the prop alt-identifier"},
		{"uuid form without label", func(c map[string]any) { req2(c)["id"] = "_" + uR2 }, "without the prop label"},
		{"same id", func(c map[string]any) { req2(c)["id"] = "PA.1.1.1" }, "two elements with the id"},
		{"same id across kinds", func(c map[string]any) { group1(c)["id"] = "PB" }, "two elements with the id"},
		{"prop twice on element", func(c map[string]any) {
			req2(c)["props"] = append(req2(c)["props"].([]any), p("sec_level", "a"), p("sec_level", "b"))
		}, "occurs more than once"},
		{"prop twice on practice", func(c map[string]any) {
			practiceB(c)["props"] = append(practiceB(c)["props"].([]any), p("sort-id", "1"), p("sort-id", "1"))
		}, "occurs more than once"},
		{"prop twice on part", func(c map[string]any) {
			s := statementOf(req1(c))
			s["props"] = append(s["props"].([]any), p("tags", "x"), p("tags", "y"))
		}, "occurs more than once"},
		{"prop twice on nested part", func(c map[string]any) {
			req1(c)["parts"] = append(req1(c)["parts"].([]any), map[string]any{"name": "x", "parts": []any{
				map[string]any{"name": "y", "props": []any{p("a", "1"), p("a", "2")}}}})
		}, "occurs more than once"},
		{"statement twice", func(c map[string]any) {
			req2(c)["parts"] = append(req2(c)["parts"].([]any), map[string]any{"name": "statement", "prose": "x"})
		}, "part name \"statement\" occurs more than once"},
		{"statement missing", func(c map[string]any) { req2(c)["parts"] = []any{} }, "statement occurs 0 times"},
		{"guidance twice", func(c map[string]any) {
			req2(c)["parts"] = append(req2(c)["parts"].([]any),
				map[string]any{"name": "guidance", "prose": "x"}, map[string]any{"name": "guidance", "prose": "y"})
		}, "part name \"guidance\" occurs more than once"},
		{"other part name twice", func(c map[string]any) {
			req2(c)["parts"] = append(req2(c)["parts"].([]any),
				map[string]any{"name": "assessment-method"}, map[string]any{"name": "assessment-method"})
		}, "part name \"assessment-method\" occurs more than once"},
		{"overview twice on a practice", func(c map[string]any) {
			practiceB(c)["parts"] = []any{map[string]any{"name": "overview", "prose": "a"}, map[string]any{"name": "overview", "prose": "b"}}
		}, "part name \"overview\" occurs more than once"},
		{"controls in a part", func(c map[string]any) {
			statementOf(req1(c))["controls"] = []any{}
		}, "\"controls\" key is not allowed"},
		{"groups in a parameter", func(c map[string]any) {
			req1(c)["params"].([]any)[0].(map[string]any)["groups"] = []any{}
		}, "\"groups\" key is not allowed"},
		{"controls at the top level", func(c map[string]any) { c["controls"] = []any{} }, "\"controls\" key is not allowed"},
		{"groups in metadata", func(c map[string]any) {
			catalogOf(c)["metadata"] = map[string]any{"x": []any{map[string]any{"groups": []any{}}}}
		}, "\"groups\" key is not allowed"},
		{"catalog.controls", func(c map[string]any) { catalogOf(c)["controls"] = []any{} }, "catalog.controls"},
		{"groups below a group", func(c map[string]any) { group1(c)["groups"] = []any{} }, "groups below a group"},
		{"groups below a requirement", func(c map[string]any) { req2(c)["groups"] = []any{} }, "groups below a requirement"},
		{"link rel", func(c map[string]any) {
			req2(c)["links"] = []any{map[string]any{"href": "#PA.1.1", "rel": "reference"}}
		}, "rel"},
		{"link without rel", func(c map[string]any) {
			req2(c)["links"] = []any{map[string]any{"href": "#PA.1.1"}}
		}, "rel"},
		{"link to nothing", func(c map[string]any) {
			req2(c)["links"] = []any{map[string]any{"href": "#PA.9", "rel": "related"}}
		}, "names no element"},
		{"link without #", func(c map[string]any) {
			req2(c)["links"] = []any{map[string]any{"href": "PA.1.1", "rel": "related"}}
		}, "names no element"},
		{"practice without title", func(c map[string]any) { delete(practiceB(c), "title") }, "without title"},
		{"title not a string", func(c map[string]any) { req2(c)["title"] = 5 }, "not a string"},
		{"no catalog", func(c map[string]any) { delete(c, "catalog") }, "no \"catalog\""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := fixture()
			tc.mut(c)
			buildErr(t, c, namespaces(), tc.want)
		})
	}
}

func TestJSONErrors(t *testing.T) {
	ns := nsBytes(namespaces())
	good := string(encode(t, fixture()))
	for name, in := range map[string]string{
		"duplicate key": `{"catalog":{},"catalog":{}}`,
		"trailing data": good + " {}",
		"invalid UTF-8": `{"catalog":{"x":"` + "\xff" + `"}}`,
		"surrogate":     `{"catalog":{"x":"\ud800"}}`,
		"deep":          strings.Repeat("[", 300) + strings.Repeat("]", 300),
	} {
		if _, err := Build([]byte(in), ns); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	big := make([]byte, MaxCatalogBytes+1)
	if _, err := Build(big, ns); err == nil || !strings.Contains(err.Error(), "larger") {
		t.Errorf("oversized catalogue: %v", err)
	}
}

func TestPracticeFields(t *testing.T) {
	ns := namespaces()
	ns["practices.csv"] = "K\u00fcrzel,Schwerpunkt,Nummerierung\nPA,Methodik,2\nPB,,0\n"
	c := fixture()
	setProp(practiceB(c), "sort-id", "1") // the same as PA
	b := build(t, c, ns)
	pa := entry(t, b, "praktik", uPA)
	if !reflect.DeepEqual(pa["widersprueche"], strs("sort-id-doppelt", "sort-id-ungleich-nummerierung")) {
		t.Errorf("PA widersprueche %v", pa["widersprueche"])
	}
	pb := entry(t, b, "praktik", uPB)
	if !reflect.DeepEqual(pb["widersprueche"], strs("sort-id-doppelt", "sort-id-ungleich-nummerierung")) {
		t.Errorf("PB widersprueche %v", pb["widersprueche"])
	}
	if _, ok := pb["schwerpunkt"]; ok || pb["nummerierung"] != Number("0") {
		t.Errorf("PB: %s", line(t, pb))
	}
	if _, ok := pb["beschreibung"]; ok {
		t.Error("beschreibung without label remarks")
	}
	// sort_id "01" is not the decimal string of 1.
	c = fixture()
	setProp(practiceA(c), "sort-id", "01")
	pa = entry(t, build(t, c, namespaces()), "praktik", uPA)
	if !reflect.DeepEqual(pa["widersprueche"], strs("sort-id-ungleich-nummerierung")) {
		t.Errorf("sort-id 01: %v", pa["widersprueche"])
	}
	// Kürzel is compared exactly.
	ns = namespaces()
	ns["practices.csv"] = "K\u00fcrzel,Schwerpunkt,Nummerierung\npa,Methodik,1\n"
	pa = entry(t, build(t, fixture(), ns), "praktik", uPA)
	if !reflect.DeepEqual(pa["widersprueche"], strs("praktik-nicht-in-csv")) {
		t.Errorf("lower-case Kuerzel matched: %v", pa["widersprueche"])
	}
}

func TestPraktikPropContradiction(t *testing.T) {
	c := fixture()
	setProp(statementOf(req1(c)), "practice", "  Praktik\nA ") // same after norm
	e := entry(t, build(t, c, namespaces()), "anforderung", uR1)
	if !reflect.DeepEqual(e["widersprueche"], strs()) {
		t.Errorf("widersprueche %v", e["widersprueche"])
	}
	setProp(statementOf(req1(c)), "practice", "PA")
	e = entry(t, build(t, c, namespaces()), "anforderung", uR1)
	if !reflect.DeepEqual(e["widersprueche"], strs("praktik-prop-ungleich-baum")) {
		t.Errorf("widersprueche %v", e["widersprueche"])
	}
	if e["praktik_prop"] != h("PA") {
		t.Error("praktik_prop not the name of the prop")
	}
}

func TestBindungLabelPlaceholders(t *testing.T) {
	c := fixture()
	s := statementOf(req1(c))
	setProp(s, "result", "{{ einer\u00a0Frist }} und {{ unbekannt }} und {{einer Frist}}")
	delProp(s, "result_specification")
	e := entry(t, build(t, c, namespaces()), "anforderung", uR1)
	bind := e["bindung"].(map[string]any)
	if got := line(t, map[string]any{"b": bind["ergebnis"]}); got != `{"b":[0,-1,0]}` {
		t.Errorf("bindung.ergebnis %s", got)
	}
	if _, ok := bind["ergebnis_zusatz"]; ok {
		t.Error("bindung for an absent text")
	}
	if !reflect.DeepEqual(e["widersprueche"], strs("platzhalter-ohne-parameter:ergebnis")) {
		t.Errorf("widersprueche %v", e["widersprueche"])
	}
	if e["texte"].(map[string]any)["ergebnis"] != h("{{param}} und {{param}} und {{param}}") {
		t.Error("texte.ergebnis")
	}

	// A label placeholder that matches two parameters is an error.
	c = fixture()
	req1(c)["params"].([]any)[1].(map[string]any)["label"] = "einer  Frist"
	buildErr(t, c, namespaces(), "more than one parameter")

	// The title is a text too: a placeholder in it is bound.
	c = fixture()
	req1(c)["title"] = "Titel {{ insert: param, pa.1.1-prm2 }}"
	e = entry(t, build(t, c, namespaces()), "anforderung", uR1)
	if got := line(t, map[string]any{"b": e["bindung"].(map[string]any)["titel"]}); got != `{"b":[1]}` {
		t.Errorf("bindung.titel %s", got)
	}
}

func TestInsertPlaceholderErrorsInCatalogue(t *testing.T) {
	c := fixture()
	statementOf(req1(c))["prose"] = "x {{ insert: param, pa.1.2-prm1 }}"
	buildErr(t, c, namespaces(), "names no parameter")
	c = fixture()
	setProp(statementOf(req1(c)), "result", "x {{ offen")
	buildErr(t, c, namespaces(), "starts no placeholder")
	// Two parameters with the same id are an error even if no placeholder
	// names them (section 1.3).
	c = fixture()
	r := req1(c)
	r["params"].([]any)[1].(map[string]any)["id"] = "pa.1.1-prm1"
	statementOf(r)["prose"] = "kein Platzhalter"
	delProp(statementOf(r), "result")
	delProp(statementOf(r), "result_specification")
	buildErr(t, c, namespaces(), "two parameters with the id")
}

func TestParameterErrors(t *testing.T) {
	c := fixture()
	delete(req1(c)["params"].([]any)[1].(map[string]any), "label")
	buildErr(t, c, namespaces(), "parameter without label")
	c = fixture()
	delete(req1(c)["params"].([]any)[1].(map[string]any), "id")
	buildErr(t, c, namespaces(), "parameter without id")
	c = fixture()
	req1(c)["params"].([]any)[0].(map[string]any)["props"] = []any{p("alt-identifier", "a"), p("alt-identifier", "b")}
	buildErr(t, c, namespaces(), "occurs more than once")
}

func TestListsAndLookups(t *testing.T) {
	c := fixture()
	s := statementOf(req1(c))
	setProp(s, "target_object_categories", "Server, Drucker, Clients ")
	setProp(s, "documentation", "Unbekannt")
	setProp(s, "action_word", "  pr\u00fcfen ")
	setProp(req1(c), "tags", "Tag\u00a0B,Tag A")
	e := entry(t, build(t, c, namespaces()), "anforderung", uR1)
	if !reflect.DeepEqual(e["zielobjekte"], strs(uZ1, uZ2)) {
		t.Errorf("zielobjekte %v", e["zielobjekte"])
	}
	// Written even if every item was left out.
	if !reflect.DeepEqual(e["dokumente"], strs()) {
		t.Errorf("dokumente %v", e["dokumente"])
	}
	if !reflect.DeepEqual(e["tags"], strs(sortedStrs(h("Tag A"), h("Tag B"))...)) {
		t.Errorf("tags %v", e["tags"])
	}
	if e["handlungswort"] != uAct1 {
		t.Errorf("handlungswort %v", e["handlungswort"])
	}
	want := strs(sortedStrs("unbekannt:dokumente:"+h("Unbekannt"), "unbekannt:zielobjekte:"+h("Drucker"))...)
	if !reflect.DeepEqual(e["widersprueche"], want) {
		t.Errorf("widersprueche %v, want %v", e["widersprueche"], want)
	}

	// Unknown action word: left out, contradiction.
	setProp(s, "action_word", "Zaubern  ")
	e = entry(t, build(t, c, namespaces()), "anforderung", uR1)
	if _, ok := e["handlungswort"]; ok {
		t.Error("handlungswort for an unknown word")
	}
	found := false
	for _, w := range e["widersprueche"].([]any) {
		if w == "unbekannt:handlungswort:"+h("Zaubern") {
			found = true
		}
	}
	if !found {
		t.Errorf("no unbekannt:handlungswort in %v", e["widersprueche"])
	}

	// Absent prop: no field. Lists of requirement 2 are all absent.
	e2 := entry(t, build(t, c, namespaces()), "anforderung", uR2)
	for _, f := range []string{"zielobjekte", "gefaehrdungen", "tags", "dokumente", "handlungswort", "pflichtgrad", "stufe", "aufwand", "praktik_prop"} {
		if _, ok := e2[f]; ok {
			t.Errorf("%s present without its prop", f)
		}
	}
}

func TestListErrors(t *testing.T) {
	for _, v := range []string{"Server,,Clients", "Server, ", ",Server", "Server, Server", "Server,Server\u2003"} {
		c := fixture()
		setProp(statementOf(req1(c)), "target_object_categories", v)
		_, err := Build(encode(t, c), nsBytes(namespaces()))
		if err == nil {
			t.Errorf("%q accepted", v)
		}
	}
}

func TestContradictionsSortedUnique(t *testing.T) {
	c := fixture()
	s := statementOf(req1(c))
	setProp(s, "target_object_categories", "Zeta, Alpha")
	setProp(s, "result", "{{x}} {{x}}")
	e := entry(t, build(t, c, namespaces()), "anforderung", uR1)
	want := strs(sortedStrs("platzhalter-ohne-parameter:ergebnis", "unbekannt:zielobjekte:"+h("Zeta"), "unbekannt:zielobjekte:"+h("Alpha"))...)
	if !reflect.DeepEqual(e["widersprueche"], want) {
		t.Errorf("widersprueche %v, want %v", e["widersprueche"], want)
	}
}

func TestLinksSortedAndUnique(t *testing.T) {
	c := fixture()
	req2(c)["links"] = []any{
		map[string]any{"href": "#PA.1.1.1", "rel": "related"},
		map[string]any{"href": "#PA.1.1", "rel": "related"},
		map[string]any{"href": "#PA.1.1", "rel": "related"},
		map[string]any{"href": "#PA", "rel": "required"},
	}
	e := entry(t, build(t, c, namespaces()), "anforderung", uR2)
	if !reflect.DeepEqual(e["verwandt"], strs(uR1, uR11)) {
		t.Errorf("verwandt %v", e["verwandt"])
	}
	if !reflect.DeepEqual(e["voraussetzungen"], strs(uPA)) {
		t.Errorf("voraussetzungen %v", e["voraussetzungen"])
	}
}

func TestErsatzInEntry(t *testing.T) {
	c := fixture()
	statementOf(req1(c))["prose"] = "\u0130M {{ insert: param, pa.1.1-prm1 }} \u03a3 {{  Frei }}"
	e := entry(t, build(t, c, namespaces()), "anforderung", uR1)
	if want := h("im {{einer frist}} \u03c3 {{frei}}"); e["ersatz"] != want {
		t.Errorf("ersatz %v, want %v", e["ersatz"], want)
	}
}

func TestStatementItemsInEntry(t *testing.T) {
	c := fixture()
	s := statementOf(req2(c))
	s["parts"] = []any{map[string]any{"name": "item", "prose": "Punkt  eins"}}
	e := entry(t, build(t, c, namespaces()), "anforderung", uR2)
	if e["texte"].(map[string]any)["anforderung"] != h("Etwas KANN sein. Punkt eins") {
		t.Error("items not in the statement text")
	}
}

func TestSchwerpunktEmptyIsAbsent(t *testing.T) {
	// Section 3.1: schwerpunkt is absent if the cell is empty; the row still
	// exists, so there is no praktik-nicht-in-csv and nummerierung is written.
	ns := namespaces()
	ns["practices.csv"] = "K\u00fcrzel,Schwerpunkt,Nummerierung\nPA,,1\n"
	pa := entry(t, build(t, fixture(), ns), "praktik", uPA)
	if _, ok := pa["schwerpunkt"]; ok {
		t.Errorf("schwerpunkt present for an empty cell: %s", line(t, pa))
	}
	if pa["nummerierung"] != Number("1") || len(pa["widersprueche"].([]any)) != 0 {
		t.Errorf("PA: %s", line(t, pa))
	}
	// Counter-check: a filled cell is written.
	pa = entry(t, build(t, fixture(), namespaces()), "praktik", uPA)
	if pa["schwerpunkt"] != "Methodik" {
		t.Errorf("schwerpunkt %v", pa["schwerpunkt"])
	}
}

func TestNummerierungEmptyIsAbsent(t *testing.T) {
	ns := namespaces()
	ns["practices.csv"] = "K\u00fcrzel,Schwerpunkt,Nummerierung\nPA,M,\n"
	pa := entry(t, build(t, fixture(), ns), "praktik", uPA)
	if _, ok := pa["nummerierung"]; ok {
		t.Errorf("nummerierung present for an empty cell: %s", line(t, pa))
	}
	if len(pa["widersprueche"].([]any)) != 0 {
		t.Errorf("sort-id compared with an absent nummerierung: %v", pa["widersprueche"])
	}
}

func TestUnicodeVersion(t *testing.T) {
	if UnicodeVersion != "17.0.0" {
		t.Fatalf("UnicodeVersion %s", UnicodeVersion)
	}
	if unicode.Version != UnicodeVersion {
		t.Fatalf("built with Unicode %s", unicode.Version)
	}
}

func TestNoPracticeIsAnError(t *testing.T) {
	c := fixture()
	catalogOf(c)["groups"] = []any{}
	buildErr(t, c, namespaces(), "no practice")
	c = fixture()
	delete(catalogOf(c), "groups")
	buildErr(t, c, namespaces(), "no practice")
}

func TestPropValueMustBeString(t *testing.T) {
	// Section 1.3: every prop value is a string, whether this text reads the
	// prop or not.
	notString := func(name string) map[string]any { return map[string]any{"name": name, "value": json.Number("1")} }
	cases := map[string]func(c map[string]any){
		"unread prop on a requirement": func(c map[string]any) {
			req2(c)["props"] = append(req2(c)["props"].([]any), notString("unbekannt"))
		},
		"read prop on a requirement": func(c map[string]any) {
			req2(c)["props"] = append(req2(c)["props"].([]any), notString("sec_level"))
		},
		"unread prop on a practice": func(c map[string]any) {
			practiceB(c)["props"] = append(practiceB(c)["props"].([]any), map[string]any{"name": "x", "value": []any{}})
		},
		"unread prop on a nested part": func(c map[string]any) {
			req2(c)["parts"] = append(req2(c)["parts"].([]any), map[string]any{"name": "x", "parts": []any{
				map[string]any{"name": "y", "props": []any{notString("z")}}}})
		},
		"unread prop on a parameter": func(c map[string]any) {
			req1(c)["params"].([]any)[1].(map[string]any)["props"] = []any{notString("z")}
		},
		"prop on a parameter of a practice": func(c map[string]any) {
			practiceB(c)["params"] = []any{map[string]any{"id": "pb-prm1", "label": "x", "props": []any{notString("z")}}}
		},
	}
	for name, mut := range cases {
		t.Run(name, func(t *testing.T) {
			c := fixture()
			mut(c)
			buildErr(t, c, namespaces(), "is not a string")
		})
	}
}

func TestParameterLabelWithBraces(t *testing.T) {
	// Section 1.3: a parameter label that contains "{{" is an error.
	for _, label := range []string{"{{x}}", "a {{ insert: param, pa.1.1-prm2 }}", "{{"} {
		c := fixture()
		req1(c)["params"].([]any)[1].(map[string]any)["label"] = label
		buildErr(t, c, namespaces(), "contains \"{{\"")
	}
	// Also on an element whose parameters this text does not read.
	c := fixture()
	practiceB(c)["params"] = []any{map[string]any{"id": "pb-prm1", "label": "{{x}}"}}
	buildErr(t, c, namespaces(), "contains \"{{\"")
	// Counter-check: single braces are no placeholder.
	c = fixture()
	req1(c)["params"].([]any)[1].(map[string]any)["label"] = "den {Beteiligten}"
	statementOf(req1(c))["props"] = []any{p("modal_verb", "MUSS")}
	build(t, c, namespaces())
}

func TestLinksOfPracticesAndGroupsAreNotRead(t *testing.T) {
	c := fixture()
	practiceB(c)["links"] = []any{map[string]any{"href": "#nirgends", "rel": "reference"}}
	group1(c)["links"] = []any{map[string]any{"href": "https://example.org", "rel": "other"}}
	build(t, c, namespaces())
}

func TestEmptyActionWordIsAContradiction(t *testing.T) {
	// Section 4.1: an action_word that is empty after norm (white space
	// only included) matches no row and becomes a contradiction.
	ns := namespaces()
	for _, v := range []string{"", "  ", "\u00a0\n"} {
		c := fixture()
		setProp(statementOf(req1(c)), "action_word", v)
		e := entry(t, build(t, c, ns), "anforderung", uR1)
		if _, ok := e["handlungswort"]; ok {
			t.Errorf("%q: handlungswort %v", v, e["handlungswort"])
		}
		want := strs("unbekannt:handlungswort:" + h(""))
		if !reflect.DeepEqual(e["widersprueche"], want) {
			t.Errorf("%q: widersprueche %v, want %v", v, e["widersprueche"], want)
		}
	}
}

func TestByteOrderMarkBeforeJSON(t *testing.T) {
	// Section 1.1: a byte order mark before the top-level value is an error.
	// encoding/json rejects U+FEFF as it is no JSON white space.
	ns := nsBytes(namespaces())
	good := encode(t, fixture())
	if _, err := Build(good, ns); err != nil {
		t.Fatal(err)
	}
	for _, prefix := range []string{"\ufeff", " \ufeff", "\ufeff "} {
		if _, err := Build(append([]byte(prefix), good...), ns); err == nil {
			t.Errorf("byte order mark %+q accepted", prefix)
		}
	}
}

func TestPropValueStringEverywhere(t *testing.T) {
	// Section 1.3: every prop value anywhere in the document is a string,
	// metadata included.
	for name, mut := range map[string]func(c map[string]any){
		"metadata": func(c map[string]any) {
			catalogOf(c)["metadata"] = map[string]any{"props": []any{map[string]any{"name": "x", "value": json.Number("1")}}}
		},
		"back-matter": func(c map[string]any) {
			catalogOf(c)["back-matter"] = map[string]any{"resources": []any{map[string]any{
				"props": []any{map[string]any{"name": "x", "value": nil}}}}}
		},
		"link": func(c map[string]any) {
			req2(c)["links"] = []any{map[string]any{"href": "#PA.1.1", "rel": "related",
				"props": []any{map[string]any{"name": "x", "value": map[string]any{}}}}}
		},
	} {
		t.Run(name, func(t *testing.T) {
			c := fixture()
			mut(c)
			buildErr(t, c, namespaces(), "is not a string")
		})
	}
	// Counter-check: string values in metadata are no error.
	c := fixture()
	catalogOf(c)["metadata"] = map[string]any{"props": []any{p("x", "1")}}
	build(t, c, namespaces())
}
