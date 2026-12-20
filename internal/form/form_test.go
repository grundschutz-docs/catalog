package form

import (
	"strings"
	"testing"

	"github.com/grundschutz-docs/catalog/internal/strictjson"
)

// newForm is a small catalog in the form used since 2026-12-18.
const newForm = `{"catalog":{
  "metadata":{"title":"t","oscal-version":"1.1.3","links":[{"rel":"alternate","href":"#77777777-7777-7777-7777-777777777777"}]},
  "back-matter":{"resources":[{"uuid":"77777777-7777-7777-7777-777777777777","title":"r"}]},
  "groups":[{"id":"_11111111-1111-1111-1111-111111111111","title":"Praktik",
    "props":[{"name":"label","value":"GC"}],
    "controls":[
      {"id":"_22222222-2222-2222-2222-222222222222","class":"x","title":"A",
       "props":[{"name":"label","value":"GC.1"},{"name":"sec_level","value":"normal-SdT","ns":"https://example.org/sec"}],
       "parts":[{"name":"statement","prose":"Text {{ insert: param, _33333333-3333-3333-3333-333333333333 }}.",
                 "props":[{"name":"modal_verb","value":"MUSS"}]}],
       "params":[{"id":"_33333333-3333-3333-3333-333333333333","label":"regelmäßig"}],
       "links":[{"rel":"related","href":"#_44444444-4444-4444-4444-444444444444"}],
       "controls":[{"id":"_66666666-6666-6666-6666-666666666666","class":"x","title":"A1",
         "props":[{"name":"label","value":"GC.1.1"}],"parts":[{"name":"statement","prose":"Unter."}]}]},
      {"id":"_44444444-4444-4444-4444-444444444444","class":"x","title":"B",
       "props":[{"name":"label","value":"GC.2"},{"name":"sec_level","value":"erhöht","ns":"https://example.org/sec"}],
       "parts":[{"name":"statement","prose":"Text.","props":[{"name":"modal_verb","value":"KANN"}]}],"params":[]}
    ]}]}}`

// oldForm is the same catalog with readable ids, as before 2026-12-18.
var oldForm = strings.NewReplacer(
	`"id":"_11111111-1111-1111-1111-111111111111"`, `"id":"GC"`,
	`"id":"_22222222-2222-2222-2222-222222222222"`, `"id":"GC.1"`,
	`"id":"_44444444-4444-4444-4444-444444444444"`, `"id":"GC.2"`,
	`"id":"_66666666-6666-6666-6666-666666666666"`, `"id":"GC.1.1"`,
	`"#_44444444-4444-4444-4444-444444444444"`, `"#GC.2"`,
	`_33333333-3333-3333-3333-333333333333`, `gc.1-prm1`,
).Replace(newForm)

var testNS = Namespace{
	Files:   []string{"practices.csv", "readme.md"},
	Headers: map[string][]string{"practices.csv": {"Kürzel", "UUID"}},
	Rows:    map[string]int{"practices.csv": 2},
	Cells:   map[string][][]string{"practices.csv": {{"GC", "u1"}, {"Ä\u00a0B", "u2"}}},
}

func derive(t *testing.T, doc string, ns Namespace, known []string) *Form {
	t.Helper()
	v, err := strictjson.DecodeBytes([]byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	f, err := Derive(v, ns, known)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// accepted is the shape after accepting the old and then the new form, like the
// real accepted shape: the new form, with the old one in Earlier.
func accepted(t *testing.T) *Form {
	t.Helper()
	acc := Accept(&Form{Format: FormatVersion}, derive(t, oldForm, testNS, nil))
	return Accept(acc, derive(t, newForm, testNS, acc.Enums))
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
	f := derive(t, newForm, testNS, nil)
	for _, want := range []string{
		"catalog has practice",
		"practice has control",
		"control has subcontrol",
		"control.id shapes=_uuid",
		"control.props[label] card=1",
		"control.props[sec_level] value=erhöht",
		"control.props[sec_level] ns=https://example.org/sec",
		"control.parts[statement].prose marks=dbrace|insert",
		"control.params[] card=1",
		"control.params[] card=0", // an empty ordinary array counts as 0
		"catalog.metadata.oscal-version value=1.1.3",
		"csv practices.csv columns=Kürzel|UUID",
		"file readme.md",
	} {
		if !has(f.Statements, want) {
			t.Errorf("missing statement %q", want)
		}
	}
	for _, want := range []string{"control.props[sec_level]", "control.parts[statement].props[modal_verb]", "file practices.csv", "csv practices.csv has rows"} {
		if !has(f.Required, want) {
			t.Errorf("missing required %q", want)
		}
	}
	if has(f.Required, "control.params[]") {
		t.Error("params[] is empty in one control and must not be required")
	}
}

// The last accepted form is quiet; an earlier accepted form stops and is
// reported as coming back (ADR 0004).
func TestEarlierFormComesBack(t *testing.T) {
	acc := accepted(t)
	if r := Compare(acc, derive(t, newForm, testNS, acc.Enums)); r.Stopped() {
		t.Fatalf("last accepted form stopped: %v", r.Stop)
	}
	r := Compare(acc, derive(t, oldForm, testNS, acc.Enums))
	if !r.Stopped() || !has(r.Stop, "back control.id shapes=kennung") {
		t.Fatalf("earlier form: want a stop with \"back control.id shapes=kennung\", got %v", r.Stop)
	}
	for _, s := range r.Stop {
		if strings.HasPrefix(s, "new ") {
			t.Errorf("the earlier form had %q, it must be reported as back", s)
		}
	}
}

// Each change must stop the state, measured against the last accepted state
// (the new form, with the old one in Earlier).
func TestChangesThatMustStop(t *testing.T) {
	acc := accepted(t)
	csvNS := func(cols ...string) Namespace {
		return Namespace{Files: testNS.Files, Headers: map[string][]string{"practices.csv": cols}, Rows: testNS.Rows}
	}
	cases := []struct {
		name, doc string
		ns        Namespace
	}{
		// mixed or broken identifiers (review S1)
		{"one control back to a readable id", strings.Replace(newForm, `"id":"_22222222-2222-2222-2222-222222222222"`, `"id":"GC.1"`, 1), testNS},
		{"parameter ids changed, placeholders not", strings.Replace(newForm, `"id":"_33333333-3333-3333-3333-333333333333"`, `"id":"x.1-prm1"`, 1), testNS},
		{"link to an id that does not exist", strings.Replace(newForm, `"href":"#_44444444-4444-4444-4444-444444444444"`, `"href":"#GC.2"`, 1), testNS},
		{"metadata link to a resource that does not exist", strings.Replace(newForm, `"uuid":"77777777-7777-7777-7777-777777777777"`, `"uuid":"88888888-8888-8888-8888-888888888888"`, 1), testNS},
		{"duplicate id", strings.Replace(newForm, `"id":"_44444444-4444-4444-4444-444444444444"`, `"id":"_22222222-2222-2222-2222-222222222222"`, 1), testNS},
		// syntax inside texts (S2)
		// only the combining mark differs: shapes and other marks stay the same
		{"decomposed umlaut (not NFC)", strings.Replace(newForm, `"prose":"Text.","props":[{"name":"modal_verb","value":"KANN"}]`, "\"prose\":\"Text Bu\u0308ro.\",\"props\":[{\"name\":\"modal_verb\",\"value\":\"KANN\"}]", 1), testNS},
		{"placeholder syntax changed", strings.Replace(newForm, `{{ insert: param, _33333333-3333-3333-3333-333333333333 }}`, `[[param:_33333333-3333-3333-3333-333333333333]]`, 1), testNS},
		// missing content (S3)
		{"modal verb gone everywhere", strings.NewReplacer(`,
                 "props":[{"name":"modal_verb","value":"MUSS"}]`, ``, `,"props":[{"name":"modal_verb","value":"KANN"}]`, ``).Replace(newForm), testNS},
		{"sec_level gone on one control only", strings.Replace(newForm, `,{"name":"sec_level","value":"erhöht","ns":"https://example.org/sec"}`, ``, 1), testNS},
		// subcontrols moved where the walk does not see them as elements (S4)
		{"subcontrols moved under another key", strings.Replace(newForm, `"controls":[{"id":"_66666666`, `"moved":[{"id":"_66666666`, 1), testNS},
		// a "controls" key deep inside a part, with every element still in place:
		// only seen if such keys are skipped on the element itself, not at every depth
		{"controls key inside a part", strings.Replace(newForm, `"prose":"Text.","props":[{"name":"modal_verb","value":"KANN"}]}`, `"prose":"Text.","props":[{"name":"modal_verb","value":"KANN"}],"controls":[{"title":"x"}]}`, 1), testNS},
		// values and namespaces (M4)
		{"new value in an enumeration", strings.Replace(newForm, `"value":"erhöht"`, `"value":"hoch"`, 1), testNS},
		{"prop refers to another namespace", strings.Replace(newForm, `"ns":"https://example.org/sec"`, `"ns":"https://example.org/other"`, 1), testNS},
		{"oscal version changed", strings.Replace(newForm, `"oscal-version":"1.1.3"`, `"oscal-version":"2.0.0"`, 1), testNS},
		// form of fields
		{"prop renamed", strings.Replace(newForm, `"name":"label","value":"GC.1"}`, `"name":"kennung","value":"GC.1"}`, 1), testNS},
		{"unknown prop on one element only", strings.Replace(newForm, `{"name":"label","value":"GC.2"}`, `{"name":"label","value":"GC.2"},{"name":"neu","value":"x"}`, 1), testNS},
		{"prop occurs twice on one element", strings.Replace(newForm, `{"name":"label","value":"GC.2"}`, `{"name":"label","value":"GC.2"},{"name":"label","value":"GC.2"}`, 1), testNS},
		// namespace files (M2)
		{"CSV column inserted", newForm, csvNS("Kürzel", "Neu", "UUID")},
		{"CSV file missing", newForm, Namespace{Files: []string{"readme.md"}, Headers: map[string][]string{}, Rows: map[string]int{}}},
		{"CSV without rows", newForm, Namespace{Files: testNS.Files, Headers: testNS.Headers, Rows: map[string]int{"practices.csv": 0}}},
		{"new file", newForm, Namespace{Files: append([]string{"neu.txt"}, testNS.Files...), Headers: testNS.Headers, Rows: testNS.Rows}},
		// characters (ADR 0004): invisible ones and letters of another script
		{"zero-width space in a statement", strings.Replace(newForm, `"prose":"Text."`, "\"prose\":\"Te\u200bxt.\"", 1), testNS},
		{"soft hyphen in a statement", strings.Replace(newForm, `"prose":"Text."`, "\"prose\":\"Te\u00adxt.\"", 1), testNS},
		{"Cyrillic a in a title", strings.Replace(newForm, `"title":"B"`, "\"title\":\"B\u0430\"", 1), testNS},
		{"zero-width space in a CSV cell", newForm, Namespace{Files: testNS.Files, Headers: testNS.Headers, Rows: testNS.Rows,
			Cells: map[string][][]string{"practices.csv": {{"G\u200bC", "u1"}, {"Ä\u00a0B", "u2"}}}}},
	}
	for _, c := range cases {
		cur := derive(t, c.doc, c.ns, acc.Enums)
		if strings.Join(cur.Statements, "\n") == strings.Join(derive(t, newForm, testNS, acc.Enums).Statements, "\n") &&
			strings.Join(cur.Required, "\n") == strings.Join(derive(t, newForm, testNS, acc.Enums).Required, "\n") && len(cur.problems) == 0 {
			t.Errorf("%s: the replacement did not change the fixture", c.name)
			continue
		}
		if r := Compare(acc, cur); !r.Stopped() {
			t.Errorf("%s: not stopped (info %v, gone %v)", c.name, r.Info, r.Gone)
		}
	}
}

func TestMetadataDoesNotStop(t *testing.T) {
	acc := accepted(t)
	cur := derive(t, strings.Replace(newForm, `"title":"t"`, `"title":"t","remarks":"neu"`, 1), testNS, acc.Enums)
	r := Compare(acc, cur)
	if r.Stopped() || len(r.Info) == 0 {
		t.Fatalf("metadata change: want info only, got %+v", r)
	}
}

// A field the last accepted state did not have stops when it comes back, even
// if an earlier state had it; a field every element of the last accepted state
// had is required, even if an earlier state lacked it.
func TestComparedWithLastState(t *testing.T) {
	without := derive(t, newForm, testNS, nil)
	with := derive(t, strings.Replace(newForm, `{"name":"label","value":"GC.1.1"}`, `{"name":"label","value":"GC.1.1"},{"name":"selten","value":"x"}`, 1), testNS, nil)
	acc := Accept(Accept(&Form{Format: FormatVersion}, with), without)
	if r := Compare(acc, without); r.Stopped() {
		t.Fatalf("last accepted state stopped: %v", r.Stop)
	}
	if r := Compare(acc, with); !r.Stopped() || !has(r.Stop, "back subcontrol.props[selten] card=1") {
		t.Fatalf("rare prop coming back: want a stop with back, got %v", r.Stop)
	}
	if !has(acc.Earlier, "subcontrol.props[selten] card=1") || has(acc.Statements, "subcontrol.props[selten] card=1") {
		t.Fatalf("the rare prop must be in Earlier only: %v", acc.Earlier)
	}

	acc = Accept(Accept(&Form{Format: FormatVersion}, without), with)
	if !has(acc.Required, "subcontrol.props[selten]") {
		t.Fatalf("a prop every subcontrol of the last state has must be required: %v", acc.Required)
	}
	if r := Compare(acc, without); !r.Stopped() || !has(r.Stop, "required subcontrol.props[selten]: present in 0 of 1") {
		t.Fatalf("required prop missing: want a stop, got %v", r.Stop)
	}
}

// A character any accepted state had at its path does not stop when it comes
// back; characters come and go with the text (ADR 0004).
func TestCharacterSeenBeforeIsQuiet(t *testing.T) {
	bullet := strings.Replace(newForm, `"prose":"Unter."`, "\"prose\":\"\u2022 Unter.\"", 1)
	with := derive(t, bullet, testNS, nil)
	const stmt = "subcontrol.parts[statement].prose char=U+2022"
	if !has(with.Statements, stmt) {
		t.Fatalf("missing statement %q", stmt)
	}
	acc := Accept(Accept(&Form{Format: FormatVersion}, with), derive(t, newForm, testNS, nil))
	if r := Compare(acc, derive(t, bullet, testNS, acc.Enums)); r.Stopped() {
		t.Fatalf("a character seen before stopped: %v", r.Stop)
	}
	// Counter-check: without the earlier state the same character stops.
	fresh := Accept(&Form{Format: FormatVersion}, derive(t, newForm, testNS, nil))
	if r := Compare(fresh, derive(t, bullet, testNS, fresh.Enums)); !has(r.Stop, "new "+stmt) {
		t.Fatalf("a new character did not stop: %v", r.Stop)
	}
}

// Only a statement derived as a character statement is let through from
// Earlier: an enumeration value that merely ends in " char=..." is not.
func TestValueThatLooksLikeACharacterStatement(t *testing.T) {
	odd := strings.Replace(newForm, `"value":"erhöht"`, `"value":"x char=Latin"`, 1)
	acc := Accept(Accept(&Form{Format: FormatVersion}, derive(t, odd, testNS, nil)), derive(t, newForm, testNS, nil))
	if r := Compare(acc, derive(t, odd, testNS, acc.Enums)); !has(r.Stop, "back control.props[sec_level] value=x char=Latin") {
		t.Fatalf("an enumeration value coming back must stop: %v", r.Stop)
	}
}

func TestCharClass(t *testing.T) {
	for r, want := range map[rune]string{
		'ä': "Latin-1", 'ß': "Latin-1", 'À': "Latin-1", 'ÿ': "Latin-1", 'é': "Latin-1",
		'×': "U+00D7", '÷': "U+00F7", 'µ': "U+00B5", '\u007f': "U+007F", '\t': "U+0009",
		// look-alikes of ASCII and letters of other scripts are named one by one
		'\u0430': "U+0430", '\u01c0': "U+01C0", '\u0131': "U+0131", '\uff21': "U+FF21", '\ufb01': "U+FB01",
		'\u00ad': "U+00AD", '\u200b': "U+200B", '\u0308': "U+0308", '🔒': "U+1F512",
	} {
		if got := charClass(r); got != want {
			t.Errorf("charClass(%U) = %s, want %s", r, got, want)
		}
	}
}

// Every character of a text counts, not only the first unusual one, and DEL is
// not printable ASCII.
func TestProfileSeesEveryCharacter(t *testing.T) {
	f := derive(t, strings.Replace(newForm, `"prose":"Unter."`, "\"prose\":\"ä Unter\u00ad\u007f.\"", 1), testNS, nil)
	for _, c := range []string{"Latin-1", "U+00AD", "U+007F"} {
		if !has(f.Statements, "subcontrol.parts[statement].prose char="+c) {
			t.Errorf("missing char=%s", c)
		}
	}
}

// Earlier carries statements over more than one accepted state, and only those
// the last state does not have.
func TestEarlierSpansStates(t *testing.T) {
	a := derive(t, strings.Replace(newForm, `{"name":"label","value":"GC.1.1"}`, `{"name":"label","value":"GC.1.1"},{"name":"selten","value":"x"}`, 1), testNS, nil)
	b := derive(t, newForm, testNS, nil)
	c := derive(t, strings.Replace(newForm, `"title":"B"`, `"title":"B","remarks":"r"`, 1), testNS, nil)
	acc := Accept(Accept(Accept(&Form{Format: FormatVersion}, a), b), c)
	const rare, remarks = "subcontrol.props[selten] card=1", "control.remarks card=1"
	if !has(acc.Earlier, rare) {
		t.Fatalf("a statement of the first state is lost after two more states: %v", acc.Earlier)
	}
	if !has(acc.Statements, remarks) {
		t.Fatal("a statement only the last state has is missing")
	}
	for _, e := range acc.Earlier {
		if has(acc.Statements, e) {
			t.Errorf("%q is in Statements and in Earlier", e)
		}
	}
	if r := Compare(acc, a); !has(r.Stop, "back "+rare) {
		t.Fatalf("the first state coming back: want back %s, got %v", rare, r.Stop)
	}
}

// An enumeration stays one, even when it grows past EnumMax. Each control
// carries one sec_level, so only the values change, not the cardinality: the
// state can only be stopped through the frozen enumeration.
func TestEnumerationStaysFrozen(t *testing.T) {
	acc := Accept(&Form{Format: FormatVersion}, derive(t, newForm, testNS, nil))
	controls := ""
	for i := 0; i < EnumMax+3; i++ {
		controls += `,{"id":"_55555555-5555-5555-5555-5555555555` + string(rune('a'+i/10)) + string(rune('0'+i%10)) +
			`","class":"x","title":"C","props":[{"name":"label","value":"GC.1"},{"name":"sec_level","value":"neu` +
			strings.Repeat("x", i) + `","ns":"https://example.org/sec"}],"parts":[{"name":"statement","prose":"Text.","props":[{"name":"modal_verb","value":"KANN"}]}],"params":[]}`
	}
	grown := strings.Replace(newForm, `"params":[]}`, `"params":[]}`+controls, 1)
	if r := Compare(acc, derive(t, grown, testNS, acc.Enums)); !r.Stopped() {
		t.Fatal("new values of a known enumeration did not stop once it grew past EnumMax")
	}
	// Counter-check: without the frozen list the same state passes. This shows
	// that the test above depends on freezing and on nothing else.
	if r := Compare(acc, derive(t, grown, testNS, nil)); r.Stopped() {
		t.Fatalf("test fixture changed more than the enumeration: %v", r.Stop)
	}
}

func TestParseRoundTrip(t *testing.T) {
	f := Accept(&Form{Format: FormatVersion}, derive(t, newForm, testNS, nil))
	b, err := Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	g, err := Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(g.Statements, "\n") != strings.Join(f.Statements, "\n") || strings.Join(g.Required, "\n") != strings.Join(f.Required, "\n") ||
		strings.Join(g.Earlier, "\n") != strings.Join(f.Earlier, "\n") {
		t.Fatal("round trip changed the shape")
	}
	if _, err := Parse([]byte(`{"format":2,"enums":[],"required":[],"statements":[],"earlier":[],"extra":1}`)); err == nil {
		t.Fatal("unknown field in accepted shape was accepted")
	}
	if _, err := Parse([]byte(`{"format":1,"enums":[],"required":[],"statements":[]}`)); err == nil || !strings.Contains(err.Error(), "ADR 0004") {
		t.Fatalf("format 1 (the union) was accepted or not explained: %v", err)
	}
	if _, err := Parse([]byte(`{"format":2,"enums":[],"required":[],"statements":[]}`)); err == nil {
		t.Fatal("a format 2 shape without earlier was accepted")
	}
	if _, err := Parse([]byte(`{"format":3,"enums":[],"required":[],"statements":[],"earlier":[]}`)); err == nil {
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
		if _, err := Derive(v, testNS, nil); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
