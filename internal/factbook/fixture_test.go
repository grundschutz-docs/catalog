package factbook

import (
	"encoding/json"
	"strings"
	"testing"
)

// UUIDs of the fixture. The first character tells the kind: a practice, b
// group, c requirement, d parameter, e target object, f threat, 9 action word.
const (
	uPA   = "a0000000-0000-4000-8000-000000000001"
	uPB   = "a0000000-0000-4000-8000-000000000002"
	uG1   = "b0000000-0000-4000-8000-000000000001"
	uR1   = "c0000000-0000-4000-8000-000000000001"
	uR11  = "c0000000-0000-4000-8000-000000000011"
	uR2   = "c0000000-0000-4000-8000-000000000002"
	uP1   = "d0000000-0000-4000-8000-000000000001"
	uP2   = "d0000000-0000-4000-8000-000000000002"
	uZ1   = "e0000000-0000-4000-8000-000000000001"
	uZ2   = "e0000000-0000-4000-8000-000000000002"
	uT1   = "f0000000-0000-4000-8000-000000000001"
	uAct1 = "90000000-0000-4000-8000-000000000001"
)

func p(name, value string) map[string]any { return map[string]any{"name": name, "value": value} }

// fixture is a small catalogue in the kennung form: practice PA with group
// PA.1, requirement PA.1.1 (two parameters, a sub-requirement PA.1.1.1) and
// requirement PA.2 directly below the practice; practice PB without rows in
// practices.csv.
func fixture() map[string]any {
	r1 := map[string]any{
		"id":    "PA.1.1",
		"title": "Erste Anforderung",
		"params": []any{
			map[string]any{"id": "pa.1.1-prm1", "label": "einer Frist", "props": []any{p("alt-identifier", uP1)}},
			map[string]any{"id": "pa.1.1-prm2", "label": "den Beteiligten"},
		},
		"props": []any{
			p("alt-identifier", uR1), p("sec_level", "normal-SdT"), p("effort_level", "2"),
			p("confidentiality", "1"), p("availability", "0"),
			p("tags", "Tag A, Tag B"), p("threats", "G 0.1"),
		},
		"links": []any{
			map[string]any{"href": "#PA.2", "rel": "related"},
			map[string]any{"href": "#PA.1.1.1", "rel": "required"},
		},
		"parts": []any{
			map[string]any{
				"id": "PA.1.1_smt", "name": "statement",
				"props": []any{
					p("modal_verb", "MUSS"), p("action_word", "pr\u00fcfen"),
					p("result", "Ergebnis innerhalb {{einer Frist}}"),
					p("result_specification", "mit {{ den Beteiligten }}"),
					p("target_object_categories", "Server, Clients"),
					p("documentation", "Konzept"),
					p("practice", "Praktik A"),
				},
				"prose": "Praktik A MUSS innerhalb {{ insert: param, pa.1.1-prm1 }} mit {{ insert: param, pa.1.1-prm2 }} pr\u00fcfen.",
			},
			map[string]any{"id": "PA.1.1_gdn", "name": "guidance", "prose": "Hinweis."},
		},
		"controls": []any{map[string]any{
			"id": "PA.1.1.1", "title": "Unteranforderung",
			"props": []any{p("alt-identifier", uR11)},
			"parts": []any{map[string]any{"name": "statement", "prose": "Etwas SOLLTE sein."}},
		}},
	}
	r2 := map[string]any{
		"id": "PA.2", "title": "Zweite Anforderung",
		"props": []any{p("alt-identifier", uR2)},
		"parts": []any{map[string]any{"name": "statement", "prose": "Etwas KANN sein."}},
	}
	return map[string]any{"catalog": map[string]any{
		"uuid": "00000000-0000-4000-8000-000000000000",
		"groups": []any{
			map[string]any{
				"id": "PA", "title": "Praktik A",
				"props": []any{
					map[string]any{"name": "label", "value": "PA", "remarks": "Beschreibung der Praktik."},
					p("alt-identifier", uPA), p("sort-id", "1"),
				},
				"groups": []any{map[string]any{
					"id": "PA.1", "title": "Gruppe Eins",
					"props":    []any{p("label", "1"), p("alt-identifier", uG1)},
					"controls": []any{r1},
				}},
				"controls": []any{r2},
			},
			map[string]any{
				"id": "PB", "title": "Praktik B",
				"props": []any{p("alt-identifier", uPB)},
			},
		},
	}}
}

func namespaces() map[string]string {
	return map[string]string{
		"practices.csv": "K\u00fcrzel,Begriff,Schwerpunkt,Nummerierung\n" +
			"PA,Praktik A,Methodik,1\n" +
			"PX,Praktik X,Technisch,2\n",
		"target_object_categories.csv": "Zielobjekt,Definition,Typ,Kategorie,ChildOfUUID,UUID\n" +
			"Server,\"Ein Rechner, der dient\",IT-Systeme,Technisch,," + uZ2 + "\n" +
			"Clients,Endger\u00e4te,,-," + uZ2 + "," + uZ1 + "\n",
		"basethreats.csv":              "ID,Begriff,uuid\nG 0.1,Feuer," + uT1 + "\n",
		"tags.csv":                     "Tag,Bedeutung\nTag A,a\nTag B,b\n",
		"documentation_guidelines.csv": "Begriff,Definition\nKonzept,ein Konzept\n",
		"action_words.csv":             "Infinitiv,UUID\npr\u00fcfen," + uAct1 + "\n",
	}
}

func encode(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func nsBytes(ns map[string]string) map[string][]byte {
	out := map[string][]byte{}
	for k, v := range ns {
		out[k] = []byte(v)
	}
	return out
}

// build runs Build on a catalogue value and namespace files and fails the
// test on an error.
func build(t *testing.T, cat map[string]any, ns map[string]string) *Book {
	t.Helper()
	b, err := Build(encode(t, cat), nsBytes(ns))
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	return b
}

// buildErr runs Build and expects an error that contains want.
func buildErr(t *testing.T, cat map[string]any, ns map[string]string, want string) {
	t.Helper()
	_, err := Build(encode(t, cat), nsBytes(ns))
	if err == nil {
		t.Fatalf("Build succeeded, want an error with %q", want)
	}
	if !strings.Contains(err.Error(), want) {
		t.Fatalf("Build error %q, want it to contain %q", err, want)
	}
}

// entry returns the entry of kind art with the given uuid.
func entry(t *testing.T, b *Book, art, uuid string) map[string]any {
	t.Helper()
	for _, e := range b.Entries {
		if e["art"] == art && e["uuid"] == uuid {
			return e
		}
	}
	t.Fatalf("no %s entry %s", art, uuid)
	return nil
}

// line returns the canonical line of an entry.
func line(t *testing.T, e map[string]any) string {
	t.Helper()
	b, err := Canonical(e)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// Paths into the fixture.
func catalogOf(c map[string]any) map[string]any { return c["catalog"].(map[string]any) }
func practiceA(c map[string]any) map[string]any {
	return catalogOf(c)["groups"].([]any)[0].(map[string]any)
}
func practiceB(c map[string]any) map[string]any {
	return catalogOf(c)["groups"].([]any)[1].(map[string]any)
}
func group1(c map[string]any) map[string]any {
	return practiceA(c)["groups"].([]any)[0].(map[string]any)
}
func req1(c map[string]any) map[string]any {
	return group1(c)["controls"].([]any)[0].(map[string]any)
}
func req11(c map[string]any) map[string]any {
	return req1(c)["controls"].([]any)[0].(map[string]any)
}
func req2(c map[string]any) map[string]any {
	return practiceA(c)["controls"].([]any)[0].(map[string]any)
}
func statementOf(r map[string]any) map[string]any {
	return r["parts"].([]any)[0].(map[string]any)
}

// setProp sets (or adds) the prop name on o.
func setProp(o map[string]any, name, value string) {
	list, _ := o["props"].([]any)
	for _, x := range list {
		if x.(map[string]any)["name"] == name {
			x.(map[string]any)["value"] = value
			return
		}
	}
	o["props"] = append(list, p(name, value))
}

// delProp removes the prop name from o.
func delProp(o map[string]any, name string) {
	list, _ := o["props"].([]any)
	var out []any
	for _, x := range list {
		if x.(map[string]any)["name"] != name {
			out = append(out, x)
		}
	}
	o["props"] = out
}
