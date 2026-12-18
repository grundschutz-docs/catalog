package factbook

import (
	"strings"
	"testing"
)

// The white space code points of section 4.3, listed independently of isSpace.
var specSpace = []rune{
	0x09, 0x0a, 0x0b, 0x0c, 0x0d, 0x20, 0x85, 0xa0, 0x1680,
	0x2000, 0x2001, 0x2002, 0x2003, 0x2004, 0x2005, 0x2006, 0x2007, 0x2008, 0x2009, 0x200a,
	0x2028, 0x2029, 0x202f, 0x205f, 0x3000,
}

func TestWhiteSpaceIsExactlyTheList(t *testing.T) {
	in := map[rune]bool{}
	for _, r := range specSpace {
		in[r] = true
	}
	for r := rune(0); r <= 0x10ffff; r++ {
		if isSpace(r) != in[r] {
			t.Errorf("isSpace(U+%04X) = %v, want %v", r, isSpace(r), in[r])
		}
	}
}

func TestNormCollapsesWhiteSpace(t *testing.T) {
	for _, r := range specSpace {
		s := string(r) + "a" + string(r) + string(r) + "b" + string(r)
		got, err := norm(s, nil)
		if err != nil {
			t.Fatal(err)
		}
		if got != "a b" {
			t.Errorf("norm with U+%04X = %q, want %q", r, got, "a b")
		}
	}
	// U+200B (zero width space) and U+180E are not white space.
	got, _ := norm("a\u200bb \u180e c", nil)
	if got != "a\u200bb \u180e c" {
		t.Errorf("norm changed non-space code points: %q", got)
	}
	// Line breaks, no-break spaces and spaces are equal in a hash.
	a, _ := name("eine\nZeile mit\u00a0Raum\u202fund  Leer", nil)
	b, _ := name("eine Zeile mit Raum und Leer", nil)
	if a != b {
		t.Error("white space variants hash differently")
	}
}

func TestNormNoCaseFoldingNoNormalisation(t *testing.T) {
	a, _ := name("Gro\u00df", nil)
	b, _ := name("gro\u00df", nil)
	if a == b {
		t.Error("norm folded case")
	}
}

func TestNormRejectsNonSpacingMarks(t *testing.T) {
	// "u" followed by U+0308 COMBINING DIAERESIS (category Mn).
	if _, err := norm("Mu\u0308ller", nil); err == nil {
		t.Error("decomposed text accepted")
	}
	// A spacing combining mark (Mc) and an enclosing mark (Me) are not Mn.
	if _, err := norm("a\u0903b\u20dd", nil); err != nil {
		t.Errorf("Mc/Me rejected: %v", err)
	}
	// Precomposed text is fine.
	if _, err := norm("M\u00fcller", nil); err != nil {
		t.Error(err)
	}
}

func TestNormRejectsMarksInCatalogueTexts(t *testing.T) {
	c := fixture()
	req1(c)["title"] = "Pru\u0308fen"
	buildErr(t, c, namespaces(), "non-spacing mark")
}

func TestSha256Hex(t *testing.T) {
	// sha256("abc"), FIPS 180-2 example.
	if got := sha256hex("abc"); got != "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad" {
		t.Errorf("sha256hex = %s", got)
	}
}

func TestPlaceholdersBothSyntaxes(t *testing.T) {
	ids := paramIDs{"p1": 1, "_0a-b": 1}
	cases := []struct {
		text  string
		kinds []int
		vals  []string
	}{
		{"x {{ insert: param, p1 }} y", []int{kindInsert}, []string{"p1"}},
		{"{{insert:param,p1}}", []int{kindInsert}, []string{"p1"}},
		{"{{\u00a0insert:\u2003param,\n_0a-b\t}}", []int{kindInsert}, []string{"_0a-b"}},
		{"{{einer Frist}} und {{ zwei }}", []int{kindLabel, kindLabel}, []string{"einer Frist", " zwei "}},
		{"{{}}", []int{kindLabel}, []string{""}},
		{"{{ insertion }}", []int{kindLabel}, []string{" insertion "}},
		{"{{ insert: param, p1 }}{{a}}", []int{kindInsert, kindLabel}, []string{"p1", "a"}},
		{"a { b } c }} d {", nil, nil},
	}
	for _, c := range cases {
		ps, err := scanPlaceholders(c.text, ids)
		if err != nil {
			t.Errorf("%q: %v", c.text, err)
			continue
		}
		if len(ps) != len(c.kinds) {
			t.Errorf("%q: %d placeholders, want %d", c.text, len(ps), len(c.kinds))
			continue
		}
		for i := range ps {
			if ps[i].kind != c.kinds[i] || ps[i].value != c.vals[i] {
				t.Errorf("%q: placeholder %d = %v %q, want %v %q", c.text, i, ps[i].kind, ps[i].value, c.kinds[i], c.vals[i])
			}
		}
	}
}

func TestPlaceholderErrors(t *testing.T) {
	ids := paramIDs{"p1": 1, "dup": 2}
	for _, text := range []string{
		"{{ insert: param, p2 }}",  // names no parameter
		"{{ insert: param, dup }}", // names two parameters
		"{{ insert: param, }}",     // no id
		"{{ insert: param p1 }}",   // no comma
		"{{ insert: param, p1 x }}",
		"{{ insert:param, p1}", // not closed: neither form matches
		"{{ insert: param, p1", // not closed
		"{{ offen",
		"{{{a}}",                   // "{" inside the label form
		"{{a{b}}",                  // "{" inside the label form
		"{{a}b}}",                  // single "}" ends the label text, but "}}" does not follow
		"ok {{a}} {{",              // the second "{{" starts nothing
		"{{ \u00a0insert: frei }}", // label text starts with insert: after white space
	} {
		if _, err := scanPlaceholders(text, ids); err == nil {
			t.Errorf("%q accepted", text)
		}
		if _, err := norm(text, ids); err == nil {
			t.Errorf("norm(%q) accepted", text)
		}
	}
}

func TestPlaceholderInsertWithoutParameters(t *testing.T) {
	// A text of an element without parameters (nil ids): every insert
	// placeholder names no parameter.
	if _, err := scanPlaceholders("{{ insert: param, p1 }}", nil); err == nil {
		t.Error("insert placeholder accepted without parameters")
	}
	c := fixture()
	practiceA(c)["title"] = "Praktik {{ insert: param, x }}"
	buildErr(t, c, namespaces(), "names no parameter")
}

func TestNormReplacesPlaceholders(t *testing.T) {
	ids := paramIDs{"p1": 1}
	got, err := norm("  a {{ insert: param, p1 }}\n b{{ Label }}c  ", ids)
	if err != nil {
		t.Fatal(err)
	}
	if want := "a {{param}} b{{param}}c"; got != want {
		t.Errorf("norm = %q, want %q", got, want)
	}
}

func TestSimpleLowercase(t *testing.T) {
	cases := map[string]string{
		"ABC":                "abc",
		"\u00c4\u00d6\u00dc": "\u00e4\u00f6\u00fc",
		"\u00df":             "\u00df",             // no special casing to "ss"
		"\u0130":             "i",                  // U+0130 becomes U+0069 alone, no combining dot
		"\u03a3\u0391\u03a3": "\u03c3\u03b1\u03c3", // final sigma is not used: no context
		"\u1e9e":             "\u00df",             // capital sharp s
		"\u2160":             "\u2170",             // Roman numeral one
		"\U00010400":         "\U00010428",
	}
	for in, want := range cases {
		if got := simpleLower(in); got != want {
			t.Errorf("simpleLower(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSubstituteKey(t *testing.T) {
	params := []param{{id: "p1", label: "Einer  FRIST"}, {id: "p2", label: "x"}}
	ids := paramIDs{"p1": 1, "p2": 1}
	got, err := substituteKey("Die\u00a0Stelle MUSS  innerhalb {{ insert: param, p1 }} und {{  Freier\nText }} PR\u00dcFEN. ", params, ids)
	if err != nil {
		t.Fatal(err)
	}
	// Step 2: insert -> {{label}}, label -> {{text trimmed}}; step 3 lower
	// case; step 4 collapse white space (also inside the inserted text).
	want := sha256hex("die stelle muss innerhalb {{einer frist}} und {{freier text}} pr\u00fcfen.")
	if got != want {
		t.Errorf("ersatz = %s, want %s", got, want)
	}
}

func TestSubstituteKeyDistinguishesParameters(t *testing.T) {
	// GEB.9.1.3 and GEB.9.1.4 differ only in the parameter (ADR 0002).
	a, _ := substituteKey("x {{ insert: param, p }}", []param{{id: "p", label: "A"}}, paramIDs{"p": 1})
	b, _ := substituteKey("x {{ insert: param, p }}", []param{{id: "p", label: "B"}}, paramIDs{"p": 1})
	if a == b {
		t.Error("ersatz ignores the label")
	}
}

func TestStatementTextWithItems(t *testing.T) {
	stmt := map[string]any{
		"name": "statement", "prose": "Kopf:",
		"parts": []any{
			map[string]any{"name": "item", "prose": "eins", "parts": []any{
				map[string]any{"name": "item", "prose": "eins.a"},
			}},
			map[string]any{"name": "other", "prose": "nicht", "parts": []any{
				map[string]any{"name": "item", "prose": "tief"},
			}},
			map[string]any{"name": "item", "prose": "zwei"},
		},
	}
	got, ok, err := statementText(stmt, "s")
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	if want := "Kopf: eins eins.a tief zwei"; got != want {
		t.Errorf("statement text = %q, want %q", got, want)
	}
	if !strings.Contains(got, "tief") {
		t.Error("item below a non-item part missing")
	}
}
