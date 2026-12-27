package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const doc = `{"catalog":{"groups":[{"id":"_11111111-1111-1111-1111-111111111111","title":"P",
  "props":[{"name":"label","value":"GC"}],
  "controls":[{"id":"_22222222-2222-2222-2222-222222222222","class":"x","title":"A",
    "props":[{"name":"label","value":"GC.1"}]}]}]}}`

func files(t *testing.T, catalog string, csv string) (dir string) {
	t.Helper()
	dir = t.TempDir()
	must(t, os.WriteFile(filepath.Join(dir, "cat.json"), []byte(catalog), 0o644))
	must(t, os.Mkdir(filepath.Join(dir, "ns"), 0o755))
	must(t, os.WriteFile(filepath.Join(dir, "ns", "practices.csv"), []byte(csv), 0o644))
	return dir
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func call(args ...string) (int, string, string) {
	var out, errb bytes.Buffer
	code := run(args, &out, &errb)
	return code, out.String(), errb.String()
}

func TestAcceptThenCheck(t *testing.T) {
	dir := files(t, doc, "Kürzel,UUID\nGC,x\n")
	acc := filepath.Join(dir, "accepted.json")
	cat := filepath.Join(dir, "cat.json")
	ns := filepath.Join(dir, "ns")

	if code, _, e := call("check", "-catalog", cat, "-namespaces", ns, "-accepted", acc); code != 2 {
		t.Fatalf("check without an accepted file: code %d, %s", code, e)
	}
	if code, _, e := call("accept", "-catalog", cat, "-namespaces", ns, "-accepted", acc); code != 0 {
		t.Fatalf("accept: code %d, %s", code, e)
	}
	if code, out, _ := call("check", "-catalog", cat, "-namespaces", ns, "-accepted", acc); code != 0 || !strings.Contains(out, "quiet") {
		t.Fatalf("same state: code %d, %s", code, out)
	}

	// A new column in the CSV has to stop.
	must(t, os.WriteFile(filepath.Join(ns, "practices.csv"), []byte("Kürzel,Neu,UUID\nGC,y,x\n"), 0o644))
	code, out, _ := call("check", "-catalog", cat, "-namespaces", ns, "-accepted", acc)
	if code != 1 || !strings.Contains(out, "STOP") || !strings.Contains(out, "columns=Kürzel|Neu|UUID") {
		t.Fatalf("new CSV column: code %d, %s", code, out)
	}

	// An invisible character in a CSV cell has to stop (ADR 0004); the report
	// shows the cell's column and the code point.
	must(t, os.WriteFile(filepath.Join(ns, "practices.csv"), []byte("Kürzel,UUID\nG\u200bC,x\n"), 0o644))
	code, out, _ = call("check", "-catalog", cat, "-namespaces", ns, "-accepted", acc)
	if code != 1 || !strings.Contains(out, "new csv practices.csv column Kürzel char=U+200B") {
		t.Fatalf("zero-width space in a CSV cell: code %d, %s", code, out)
	}

	// A missing namespace file has to stop.
	must(t, os.Remove(filepath.Join(ns, "practices.csv")))
	must(t, os.WriteFile(filepath.Join(ns, "other.csv"), []byte("A\n1\n"), 0o644))
	code, out, _ = call("check", "-catalog", cat, "-namespaces", ns, "-accepted", acc)
	if code != 1 || !strings.Contains(out, "required file practices.csv") {
		t.Fatalf("missing CSV file: code %d, %s", code, out)
	}
}

func TestErrorsExitTwo(t *testing.T) {
	dir := files(t, doc, "A\n1\n")
	cat := filepath.Join(dir, "cat.json")
	ns := filepath.Join(dir, "ns")
	bad := filepath.Join(dir, "bad.json")
	must(t, os.WriteFile(bad, []byte(`{"catalog":{"a":1,"a":2}}`), 0o644))
	ragged := filepath.Join(dir, "ragged")
	must(t, os.Mkdir(ragged, 0o755))
	must(t, os.WriteFile(filepath.Join(ragged, "x.csv"), []byte("A,B\n1,2\n3\n"), 0o644))
	acc := filepath.Join(dir, "acc.json")
	for name, args := range map[string][]string{
		"no command":            {},
		"unknown command":       {"frobnicate", "-catalog", cat}, // a valid catalog: only the command is wrong
		"missing -catalog":      {"derive"},
		"duplicate key":         {"derive", "-catalog", bad},
		"stray argument":        {"derive", "-catalog", cat, "extra"},
		"missing catalog":       {"derive", "-catalog", filepath.Join(dir, "nope.json")},
		"check without ns":      {"check", "-catalog", cat, "-accepted", acc},
		"accept without ns":     {"accept", "-catalog", cat, "-accepted", acc},
		"CSV row with too few":  {"derive", "-catalog", cat, "-namespaces", ragged},
		"namespaces not a dir":  {"derive", "-catalog", cat, "-namespaces", cat},
		"check without -accept": {"check", "-catalog", cat, "-namespaces", ns},
	} {
		if code, _, _ := call(args...); code != 2 {
			t.Errorf("%s: exit code %d, want 2", name, code)
		}
	}
}

func TestSafeEscapesControlCharacters(t *testing.T) {
	in := "a\x1b[31mb\u202ec\u2028d\ufeffe\u200bf"
	got := safe(in)
	for _, bad := range []string{"\x1b", "\u202e", "\u2028", "\ufeff", "\u200b"} {
		if strings.Contains(got, bad) {
			t.Fatalf("safe(%q) = %q still contains %q", in, got, bad)
		}
	}
	if !strings.Contains(got, `\u001b`) || !strings.HasPrefix(got, "a") {
		t.Fatalf("safe(%q) = %q", in, got)
	}
}

func TestMapping(t *testing.T) {
	const uuid = "22222222-2222-4222-8222-222222222222"
	catalog := `{"catalog":{"groups":[{"id":"g","controls":[{"id":"GC.1","props":[{"name":"alt-identifier","value":"` + uuid + `"}]}]}]}}`
	mapping := `{"mapping-collection":{"mappings":[{"maps":[{"relationship":"equal-to","targets":[{"id-ref":"GC.1","props":[{"name":"alt-identifier","value":"` + uuid + `"}]}]}]}]}}`
	dir := files(t, catalog, "Kürzel\nGC\n")
	cat, m, acc := filepath.Join(dir, "cat.json"), filepath.Join(dir, "map.json"), filepath.Join(dir, "accepted.json")
	must(t, os.WriteFile(m, []byte(mapping), 0o644))
	if code, _, e := call("accept", "-mapping", m, "-catalog", cat, "-accepted", acc); code != 0 {
		t.Fatalf("accept: code %d, %s", code, e)
	}
	if code, out, _ := call("check", "-mapping", m, "-catalog", cat, "-accepted", acc); code != 0 || !strings.Contains(out, "quiet") {
		t.Fatalf("check: code %d, %s", code, out)
	}
	must(t, os.WriteFile(m, []byte(strings.Replace(mapping, "equal-to", "subset-of", 1)), 0o644))
	if code, out, _ := call("check", "-mapping", m, "-catalog", cat, "-accepted", acc); code != 1 || !strings.Contains(out, "value=subset-of") {
		t.Fatalf("changed: code %d, %s", code, out)
	}
	must(t, os.WriteFile(m, []byte(strings.Replace(mapping, `"GC.1"`, `"GC.9"`, 1)), 0o644))
	if code, out, _ := call("check", "-mapping", m, "-catalog", cat, "-accepted", acc); code != 0 || !strings.Contains(out, "GC.9 (today GC.1)") {
		t.Fatalf("stale identifier: code %d, %s", code, out)
	}
	for _, args := range [][]string{
		{"check", "-mapping", m, "-catalog", cat, "-namespaces", filepath.Join(dir, "ns"), "-accepted", acc},
		{"check", "-mapping", m, "-accepted", acc}, {"check", "-mapping", dir + "/missing", "-catalog", cat, "-accepted", acc},
	} {
		if code, _, e := call(args...); code != 2 || e == "" {
			t.Errorf("%v: code %d, %q", args, code, e)
		}
	}
}
