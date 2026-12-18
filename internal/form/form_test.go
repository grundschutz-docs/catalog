package form

import (
	"strings"
	"testing"

	"github.com/grundschutz-docs/catalog/internal/strictjson"
)

// base is a small catalogue in the form used since 2026-12-18.
const base = `{"catalog":{
  "metadata":{"title":"t"},
  "groups":[{"id":"_11111111-1111-1111-1111-111111111111","title":"Praktik",
    "props":[{"name":"label","value":"GC"}],
    "controls":[
      {"id":"_22222222-2222-2222-2222-222222222222","class":"x","title":"A",
       "props":[{"name":"label","value":"GC.1"},{"name":"sec_level","value":"normal-SdT"}],
       "parts":[{"name":"statement","prose":"Text {{ insert: param, _33333333-3333-3333-3333-333333333333 }}."}],
       "params":[{"id":"_33333333-3333-3333-3333-333333333333","label":"regelmäßig"}],
       "links":[]},
      {"id":"_44444444-4444-4444-4444-444444444444","class":"x","title":"B",
       "props":[{"name":"label","value":"GC.2"},{"name":"sec_level","value":"erhöht"}],
       "parts":[{"name":"statement","prose":"Text."}],"params":[]}
    ]}]}}`

func derive(t *testing.T, doc string, csv map[string][]string, known []string) *Form {
	t.Helper()
	v, err := strictjson.DecodeBytes([]byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	f, err := Derive(v, csv, known)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func has(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}

func TestDeriveStatements(t *testing.T) {
	f := derive(t, base, map[string][]string{"practices.csv": {"Kürzel", "UUID"}}, nil)
	for _, want := range []string{
		"catalog has practice",
		"practice has control",
		"control.id shape=_uuid",
		"control.props[label] card=1",
		"control.props[label].value shape=kennung",
		"control.props[sec_level] value=erhöht",
		"control.params[] card=1",
		"control.params[] card=0", // an empty ordinary array counts as 0
		// An empty links array yields no statement: links, props and parts are
		// told apart by name or rel, so there is no item to name.
		"csv practices.csv columns=Kürzel|UUID",
	} {
		if !has(f.Statements, want) {
			t.Errorf("missing statement %q", want)
		}
	}
	if !has(f.Enums, "control.props[sec_level]") {
		t.Errorf("sec_level not recognised as enumeration: %v", f.Enums)
	}
}

func TestSameStateIsQuiet(t *testing.T) {
	a := derive(t, base, nil, nil)
	b := derive(t, base, nil, a.Enums)
	if r := Compare(a, b); r.Stopped() || len(r.Gone) > 0 || len(r.Info) > 0 {
		t.Fatalf("identical state reported: %+v", r)
	}
}

// Each change must stop the state. These mirror the breaks the guard exists for.
func TestChangesThatMustStop(t *testing.T) {
	accepted := derive(t, base, map[string][]string{"t.csv": {"A", "B"}}, nil)
	cases := []struct {
		name string
		doc  string
		csv  map[string][]string
	}{
		{"prop renamed", strings.Replace(base, `"name":"label","value":"GC.1"`, `"name":"kennung","value":"GC.1"`, 1), nil},
		{"new value in an enumeration", strings.Replace(base, `"value":"erhöht"`, `"value":"hoch"`, 1), nil},
		{"unknown prop on one element only", strings.Replace(base, `{"name":"label","value":"GC.2"}`, `{"name":"label","value":"GC.2"},{"name":"neu","value":"x"}`, 1), nil},
		{"id back to a readable identifier", strings.Replace(base, `"id":"_22222222-2222-2222-2222-222222222222"`, `"id":"GC.1"`, 1), nil},
		{"label now digits", strings.Replace(base, `"value":"GC.1"`, `"value":"1"`, 1), nil},
		{"group below a control", strings.Replace(base, `"links":[]}`, `"links":[],"groups":[{"id":"g","title":"t"}]}`, 1), nil},
		{"prop occurs twice on one element", strings.Replace(base, `{"name":"label","value":"GC.2"}`, `{"name":"label","value":"GC.2"},{"name":"label","value":"GC.2"}`, 1), nil},
		{"CSV column inserted", base, map[string][]string{"t.csv": {"A", "Neu", "B"}}},
	}
	for _, c := range cases {
		csv := c.csv
		if csv == nil {
			csv = map[string][]string{"t.csv": {"A", "B"}}
		}
		cur := derive(t, c.doc, csv, accepted.Enums)
		if r := Compare(accepted, cur); !r.Stopped() {
			t.Errorf("%s: not stopped", c.name)
		}
	}
}

func TestMetadataDoesNotStop(t *testing.T) {
	accepted := derive(t, base, nil, nil)
	cur := derive(t, strings.Replace(base, `"metadata":{"title":"t"}`, `"metadata":{"title":"t","remarks":"neu"}`, 1), nil, accepted.Enums)
	r := Compare(accepted, cur)
	if r.Stopped() || len(r.Info) == 0 {
		t.Fatalf("metadata change: want info only, got %+v", r)
	}
}

// A field that was accepted once and comes back must not stop again.
func TestAcceptedUnionIsQuiet(t *testing.T) {
	withParams := derive(t, base, nil, nil)
	without := derive(t, strings.Replace(base, `"params":[{"id":"_33333333-3333-3333-3333-333333333333","label":"regelmäßig"}],`, ``, 1), nil, withParams.Enums)
	accepted := Accept(without, withParams)
	if r := Compare(accepted, without); r.Stopped() {
		t.Fatalf("state without params stopped: %v", r.Stop)
	}
	if r := Compare(accepted, withParams); r.Stopped() {
		t.Fatalf("params coming back stopped: %v", r.Stop)
	}
	if r := Compare(withParams, without); len(r.Gone) == 0 {
		t.Fatal("disappearing params not reported as gone")
	}
}

// An enumeration stays one, even when it grows past EnumMax. Each control
// carries one sec_level, so only the values change, not the cardinality: the
// state can only be stopped through the frozen enumeration.
func TestEnumerationStaysFrozen(t *testing.T) {
	accepted := derive(t, base, nil, nil)
	controls := ""
	for i := 0; i < EnumMax+3; i++ {
		controls += `,{"id":"_55555555-5555-5555-5555-5555555555` + string(rune('a'+i/10)) + string(rune('0'+i%10)) +
			`","class":"x","title":"C","props":[{"name":"label","value":"GC.1"},{"name":"sec_level","value":"neu` +
			strings.Repeat("x", i) + `"}],"parts":[{"name":"statement","prose":"Text."}],"params":[]}`
	}
	grown := strings.Replace(base, `"params":[]}`, `"params":[]}`+controls, 1)
	if r := Compare(accepted, derive(t, grown, nil, accepted.Enums)); !r.Stopped() {
		t.Fatal("new values of a known enumeration did not stop once it grew past EnumMax")
	}
	// Counter-check: without the frozen list the same state passes. This shows
	// that the test above depends on freezing and on nothing else.
	if r := Compare(accepted, derive(t, grown, nil, nil)); r.Stopped() {
		t.Fatalf("test fixture changed more than the enumeration: %v", r.Stop)
	}
}

func TestParseRoundTrip(t *testing.T) {
	f := derive(t, base, nil, nil)
	b, err := Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	g, err := Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	if r := Compare(f, g); r.Stopped() || len(r.Gone) > 0 {
		t.Fatalf("round trip changed the shape: %+v", r)
	}
	if _, err := Parse([]byte(`{"format":1,"enums":[],"statements":[],"extra":1}`)); err == nil {
		t.Fatal("unknown field in accepted shape was accepted")
	}
	if _, err := Parse([]byte(`{"format":2,"enums":[],"statements":[]}`)); err == nil {
		t.Fatal("unknown format version was accepted")
	}
}

func TestDeriveRejectsMalformedTree(t *testing.T) {
	for name, doc := range map[string]string{
		"no catalog":          `{"x":{}}`,
		"groups not an array": `{"catalog":{"groups":{}}}`,
		"control not object":  `{"catalog":{"groups":[{"controls":[1]}]}}`,
	} {
		v, err := strictjson.DecodeBytes([]byte(doc))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := Derive(v, nil, nil); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
