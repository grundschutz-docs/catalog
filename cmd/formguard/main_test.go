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

func files(t *testing.T, catalogue string, csv string) (dir string) {
	t.Helper()
	dir = t.TempDir()
	must(t, os.WriteFile(filepath.Join(dir, "cat.json"), []byte(catalogue), 0o644))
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
}

func TestErrorsExitTwo(t *testing.T) {
	dir := files(t, `{"catalog":{"a":1,"a":2}}`, "A\n")
	cat := filepath.Join(dir, "cat.json")
	for name, args := range map[string][]string{
		"no command":        {},
		"unknown command":   {"frobnicate", "-catalog", cat},
		"missing -catalog":  {"derive"},
		"duplicate key":     {"derive", "-catalog", cat},
		"stray argument":    {"derive", "-catalog", cat, "extra"},
		"missing catalogue": {"derive", "-catalog", filepath.Join(dir, "nope.json")},
	} {
		if code, _, _ := call(args...); code != 2 {
			t.Errorf("%s: exit code %d, want 2", name, code)
		}
	}
}

func TestSafeEscapesControlCharacters(t *testing.T) {
	in := "a\x1b[31mb\u202ec\u2028d"
	got := safe(in)
	for _, bad := range []string{"\x1b", "\u202e", "\u2028"} {
		if strings.Contains(got, bad) {
			t.Fatalf("safe(%q) = %q still contains %q", in, got, bad)
		}
	}
	if !strings.Contains(got, `\u001b`) || !strings.HasPrefix(got, "a") {
		t.Fatalf("safe(%q) = %q", in, got)
	}
}
