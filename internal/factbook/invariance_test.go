package factbook

import (
	"bytes"
	"encoding/json"
	"sort"
	"strings"
	"testing"
)

// Section 7: the three invariances, each as a mutation of a fixture.

// writeShuffled writes v as JSON with object keys in reverse order and
// changing white space between tokens.
func writeShuffled(b *bytes.Buffer, v any, depth int) {
	ws := []string{"", " ", "\n", "\t", "\r\n  ", "   "}
	pad := func() { b.WriteString(ws[(b.Len()+depth)%len(ws)]) }
	switch t := v.(type) {
	case map[string]any:
		keys := make([]string, 0, len(t))
		for k := range t {
			keys = append(keys, k)
		}
		sort.Sort(sort.Reverse(sort.StringSlice(keys)))
		b.WriteString("{")
		for i, k := range keys {
			if i > 0 {
				pad()
				b.WriteString(",")
			}
			pad()
			kb, _ := json.Marshal(k)
			b.Write(kb)
			pad()
			b.WriteString(":")
			pad()
			writeShuffled(b, t[k], depth+1)
		}
		pad()
		b.WriteString("}")
	case []any:
		b.WriteString("[")
		for i, e := range t {
			if i > 0 {
				b.WriteString(" ,\n")
			}
			writeShuffled(b, e, depth+1)
		}
		b.WriteString("\n]")
	default:
		eb, _ := json.Marshal(t)
		b.Write(eb)
	}
}

// uuidFixture is the fixture in the uuid form: every element id is _<uuid>,
// the readable identifier is in the prop label.
func uuidFixture() map[string]any {
	c := fixture()
	for _, x := range []struct {
		o       map[string]any
		uuid, l string
	}{
		{practiceA(c), uPA, "PA"}, {practiceB(c), uPB, "PB"}, {group1(c), uG1, "PA.1"},
		{req1(c), uR1, "PA.1.1"}, {req11(c), uR11, "PA.1.1.1"}, {req2(c), uR2, "PA.2"},
	} {
		x.o["id"] = "_" + x.uuid
		setProp(x.o, "label", x.l)
	}
	r := req1(c)
	r["params"].([]any)[0].(map[string]any)["id"] = "_" + uP1
	r["params"].([]any)[1].(map[string]any)["id"] = "_" + uP2
	statementOf(r)["prose"] = "Praktik A MUSS innerhalb {{ insert: param, _" + uP1 + " }} mit {{ insert: param, _" + uP2 + " }} pr\u00fcfen."
	r["links"] = []any{
		map[string]any{"href": "#_" + uR2, "rel": "related"},
		map[string]any{"href": "#_" + uR11, "rel": "required"},
	}
	req2(c)["links"] = []any{map[string]any{"href": "#_" + uR1, "rel": "required"}}
	return c
}

// kennungFixture adds a link to PA.1.1 so that renumbering has a link to follow.
func kennungFixture() map[string]any {
	c := fixture()
	req2(c)["links"] = []any{map[string]any{"href": "#PA.1.1", "rel": "required"}}
	return c
}

func TestInvarianceKeyOrderAndWhiteSpace(t *testing.T) {
	for name, c := range map[string]map[string]any{"kennung": kennungFixture(), "uuid": uuidFixture()} {
		base, err := Build(encode(t, c), nsBytes(namespaces()))
		if err != nil {
			t.Fatal(err)
		}
		var buf bytes.Buffer
		buf.WriteString("\n\t ")
		writeShuffled(&buf, c, 0)
		buf.WriteString(" \r\n")
		if bytes.Equal(buf.Bytes(), encode(t, c)) {
			t.Fatal("the shuffled input is not different")
		}
		got, err := Build(buf.Bytes(), nsBytes(namespaces()))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !bytes.Equal(got.JSONL(), base.JSONL()) || got.FB1 != base.FB1 {
			t.Errorf("%s: fact book changed with key order and white space", name)
		}
	}
}

// onlyChanged builds both catalogues and checks that the fact books differ
// exactly by what patch does to the base entries.
func onlyChanged(t *testing.T, before, after map[string]any, patch func(entries []map[string]any)) {
	t.Helper()
	b := build(t, before, namespaces())
	a := build(t, after, namespaces())
	if bytes.Equal(a.JSONL(), b.JSONL()) {
		t.Fatal("the mutation changed nothing")
	}
	// Patch a copy of the base entries.
	var want []map[string]any
	for _, e := range b.Entries {
		cp := map[string]any{}
		for k, v := range e {
			cp[k] = v
		}
		want = append(want, cp)
	}
	patch(want)
	if len(want) != len(a.Entries) {
		t.Fatalf("%d entries, want %d", len(a.Entries), len(want))
	}
	for i := range want {
		g, w := line(t, a.Entries[i]), line(t, want[i])
		if g != w {
			t.Errorf("entry %d\n got  %s\n want %s", i, g, w)
		}
	}
}

func setOn(entries []map[string]any, uuid, field string, v any) {
	for _, e := range entries {
		if e["art"] == "anforderung" && e["uuid"] == uuid {
			e[field] = v
		}
	}
}

func TestInvarianceRenumberKennungForm(t *testing.T) {
	before := kennungFixture()
	after := kennungFixture()
	r := req1(after)
	r["id"] = "PA.1.7"
	r["parts"].([]any)[0].(map[string]any)["id"] = "PA.1.7_smt"
	r["params"].([]any)[0].(map[string]any)["id"] = "pa.1.7-prm1"
	r["params"].([]any)[1].(map[string]any)["id"] = "pa.1.7-prm2"
	statementOf(r)["prose"] = strings.ReplaceAll(statementOf(r)["prose"].(string), "pa.1.1-", "pa.1.7-")
	req2(after)["links"] = []any{map[string]any{"href": "#PA.1.7", "rel": "required"}}
	if !strings.Contains(statementOf(r)["prose"].(string), "pa.1.7-prm2") {
		t.Fatal("placeholder not renumbered")
	}
	onlyChanged(t, before, after, func(es []map[string]any) { setOn(es, uR1, "kennung", "PA.1.7") })
}

func TestInvarianceRenumberUUIDForm(t *testing.T) {
	before := uuidFixture()
	after := uuidFixture()
	setProp(req1(after), "label", "PA.1.7")
	onlyChanged(t, before, after, func(es []map[string]any) { setOn(es, uR1, "kennung", "PA.1.7") })
}

func TestInvarianceParameterLabel(t *testing.T) {
	for name, mk := range map[string]func() map[string]any{"kennung": kennungFixture, "uuid": uuidFixture} {
		t.Run(name, func(t *testing.T) {
			before := mk()
			after := mk()
			r := req1(after)
			r["params"].([]any)[0].(map[string]any)["label"] = "einer   Woche"
			// The label placeholder that named the parameter changes with it.
			setProp(statementOf(r), "result", "Ergebnis innerhalb {{einer Woche}}")
			prose := statementOf(r)["prose"].(string)
			onlyChanged(t, before, after, func(es []map[string]any) {
				for _, e := range es {
					if e["art"] != "anforderung" || e["uuid"] != uR1 {
						continue
					}
					ps := append([]any(nil), e["parameter"].([]any)...)
					p0 := map[string]any{}
					for k, v := range ps[0].(map[string]any) {
						p0[k] = v
					}
					p0["label"] = h("einer Woche")
					ps[0] = p0
					e["parameter"] = ps
					ers, err := substituteKey(prose, []param{{id: idOf(r, 0), label: "einer   Woche"}, {id: idOf(r, 1), label: "den Beteiligten"}},
						paramIDs{idOf(r, 0): 1, idOf(r, 1): 1})
					if err != nil {
						t.Fatal(err)
					}
					if ers != h("praktik a muss innerhalb {{einer woche}} mit {{den beteiligten}} pr\u00fcfen.") {
						t.Fatal("ersatz of the new label")
					}
					e["ersatz"] = ers
				}
			})
		})
	}
}

func idOf(r map[string]any, i int) string {
	return r["params"].([]any)[i].(map[string]any)["id"].(string)
}
