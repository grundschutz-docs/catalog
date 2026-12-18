package factbook

import "testing"

func TestCanonicalStringEscapes(t *testing.T) {
	cases := []struct{ in, want string }{
		{"abc XYZ ~!", `"abc XYZ ~!"`},
		{`a"b`, `"a\u0022b"`},
		{`a\b`, `"a\u005cb"`},
		{"a/b", `"a/b"`},
		{"line\nbreak\ttab", `"line\u000abreak\u0009tab"`},
		{"\x00\x1f\x7f", `"\u0000\u001f\u007f"`},
		{"Gr\u00f6\u00dfe", `"Gr\u00f6\u00dfe"`},
		{"\u00a0\u20ac\uffff", `"\u00a0\u20ac\uffff"`},
		{"\U0001F600", `"\ud83d\ude00"`},
		{"\U0010FFFF", `"\udbff\udfff"`},
	}
	for _, c := range cases {
		got, err := Canonical(c.in)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != c.want {
			t.Errorf("Canonical(%q) = %s, want %s", c.in, got, c.want)
		}
	}
}

func TestCanonicalRejectsInvalidUTF8(t *testing.T) {
	if _, err := Canonical("a\xffb"); err == nil {
		t.Fatal("invalid UTF-8 accepted")
	}
}

func TestCanonicalObjectKeysSortedByBytes(t *testing.T) {
	v := map[string]any{"b": "1", "a": "2", "B": "3", "\u00e4": "4", "z": "5", "aa": "6"}
	got, err := Canonical(v)
	if err != nil {
		t.Fatal(err)
	}
	// "B" (0x42) < "a" < "aa" < "b" < "z" < "ä" (0xc3 0xa4)
	want := `{"B":"3","a":"2","aa":"6","b":"1","z":"5","\u00e4":"4"}`
	if string(got) != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

func TestCanonicalNoWhiteSpaceAndListOrder(t *testing.T) {
	v := map[string]any{"l": []any{"z", "a", Number("10"), Number("-1"), map[string]any{}, []any{}}}
	got, err := Canonical(v)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"l":["z","a",10,-1,{},[]]}`
	if string(got) != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

func TestCanonicalNumbers(t *testing.T) {
	for _, ok := range []string{"0", "7", "10", "123456789012345678901234567890", "-1"} {
		if _, err := Canonical(Number(ok)); err != nil {
			t.Errorf("Number(%q) rejected: %v", ok, err)
		}
	}
	for _, bad := range []string{"", "01", "-2", "-0", "1.5", "+1", "1e3"} {
		if _, err := Canonical(Number(bad)); err == nil {
			t.Errorf("Number(%q) accepted", bad)
		}
	}
}

func TestCanonicalRejectsOtherTypes(t *testing.T) {
	for _, v := range []any{true, nil, 3, 1.5} {
		if _, err := Canonical(v); err == nil {
			t.Errorf("Canonical(%#v) accepted", v)
		}
	}
}
