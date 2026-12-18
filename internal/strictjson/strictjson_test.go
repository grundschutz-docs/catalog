package strictjson

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestAcceptsValidJSON(t *testing.T) {
	v, err := DecodeBytes([]byte(`{"a":[1,"ü",true,null,{"b":{}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	arr := v.(map[string]any)["a"].([]any)
	if arr[0].(json.Number) != "1" || arr[1] != "ü" || arr[2] != true || arr[3] != nil {
		t.Fatalf("unexpected values: %#v", arr)
	}
}

func TestRejects(t *testing.T) {
	deep := strings.Repeat("[", MaxDepth+2) + strings.Repeat("]", MaxDepth+2)
	cases := map[string]string{
		"duplicate key":          `{"a":1,"a":2}`,
		"duplicate nested key":   `{"x":{"id":"A","id":"B"}}`,
		"invalid UTF-8":          "{\"a\":\"\xff\"}",
		"trailing data":          `{"a":1} {"b":2}`,
		"trailing garbage":       `{"a":1} x`,
		"truncated":              `{"a":[1,2`,
		"nesting beyond the cap": deep,
		"lone high surrogate":    `["\ud800"]`,
		"lone low surrogate":     `["\udc00"]`,
		"high then non-low":      `["\ud800\u0041"]`,
		"high at the end":        `["x\ud83d"]`,
	}
	for name, in := range cases {
		if _, err := DecodeBytes([]byte(in)); err == nil {
			t.Errorf("%s: accepted %q", name, in)
		}
	}
}

func TestAcceptsPairsAndEscapedBackslash(t *testing.T) {
	for _, in := range []string{
		`["\ud83d\ude00"]`, // a valid pair (emoji)
		`["\\ud800"]`,      // a literal backslash followed by the text ud800
		`["\u00fc\n\"x"]`,
	} {
		if _, err := DecodeBytes([]byte(in)); err != nil {
			t.Errorf("rejected %s: %v", in, err)
		}
	}
}

func TestSizeLimit(t *testing.T) {
	if _, err := Decode(strings.NewReader(`{"a":"12345"}`), 5); err == nil {
		t.Fatal("input above the limit was accepted")
	}
	if _, err := Decode(strings.NewReader(`{"a":1}`), 7); err != nil {
		t.Fatalf("input exactly at the limit was rejected: %v", err)
	}
}
