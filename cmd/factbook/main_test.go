package main

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const catalog = `{"catalog":{"groups":[{"id":"PA","title":"Praktik A","props":[{"name":"alt-identifier","value":"a0000000-0000-4000-8000-000000000001"}],
"controls":[{"id":"PA.1","title":"T","props":[{"name":"alt-identifier","value":"c0000000-0000-4000-8000-000000000001"}],
"parts":[{"name":"statement","prose":"Etwas MUSS sein."}]}]}]}}`

func writeState(t *testing.T, cat string) (string, string) {
	t.Helper()
	dir := t.TempDir()
	ns := filepath.Join(dir, "ns")
	if err := os.Mkdir(ns, 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"practices.csv":                "K\u00fcrzel,Schwerpunkt,Nummerierung\nPA,M,1\n",
		"target_object_categories.csv": "Zielobjekt,UUID,ChildOfUUID,Typ,Kategorie\nServer,e0000000-0000-4000-8000-000000000001,,,\n",
		"basethreats.csv":              "ID,uuid\n",
		"tags.csv":                     "Tag\n",
		"documentation_guidelines.csv": "Begriff\n",
		"action_words.csv":             "Infinitiv,UUID\n",
	}
	for n, c := range files {
		if err := os.WriteFile(filepath.Join(ns, n), []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cf := filepath.Join(dir, "catalog.json")
	if err := os.WriteFile(cf, []byte(cat), 0o644); err != nil {
		t.Fatal(err)
	}
	return cf, ns
}

func TestRunStdout(t *testing.T) {
	cf, ns := writeState(t, catalog)
	var out, errb bytes.Buffer
	if code := run([]string{"-catalog", cf, "-namespaces", ns}, &out, &errb); code != 0 {
		t.Fatalf("exit %d: %s", code, errb.String())
	}
	if !regexp.MustCompile(`^fb1:[0-9a-f]{64}\n$`).MatchString(errb.String()) {
		t.Errorf("stderr %q", errb.String())
	}
	if n := strings.Count(out.String(), "\n"); n != 3 {
		t.Errorf("%d lines:\n%s", n, out.String())
	}
}

func TestRunOutFile(t *testing.T) {
	cf, ns := writeState(t, catalog)
	of := filepath.Join(t.TempDir(), "faktenbuch.jsonl")
	var out, errb bytes.Buffer
	if code := run([]string{"-catalog", cf, "-namespaces", ns, "-out", of}, &out, &errb); code != 0 {
		t.Fatalf("exit %d: %s", code, errb.String())
	}
	if out.Len() != 0 {
		t.Error("stdout used with -out")
	}
	data, err := os.ReadFile(of)
	if err != nil || len(data) == 0 {
		t.Fatalf("out file: %v", err)
	}
}

func TestRunErrors(t *testing.T) {
	cf, ns := writeState(t, strings.Replace(catalog, `"id":"PA.1"`, `"id":"PA"`, 1))
	of := filepath.Join(t.TempDir(), "faktenbuch.jsonl")
	var out, errb bytes.Buffer
	if code := run([]string{"-catalog", cf, "-namespaces", ns, "-out", of}, &out, &errb); code != 2 {
		t.Errorf("exit %d for a rejected state", code)
	}
	if !strings.Contains(errb.String(), "two elements with the id") {
		t.Errorf("stderr %q", errb.String())
	}
	if _, err := os.Stat(of); !os.IsNotExist(err) {
		t.Error("a fact book was written for a rejected state")
	}
	if out.Len() != 0 {
		t.Error("output for a rejected state")
	}
	// Usage errors, with a state that would be accepted.
	good, gns := writeState(t, catalog)
	for _, args := range [][]string{{}, {"-catalog", good}, {"-namespaces", gns}, {"-catalog", good, "-namespaces", gns, "extra"}, {"-bogus"}} {
		if code := run(args, &out, &errb); code != 2 {
			t.Errorf("args %q: exit %d", args, code)
		}
	}
	if code := run([]string{"-catalog", good + ".missing", "-namespaces", gns}, &out, &errb); code != 2 {
		t.Errorf("missing file: exit %d", code)
	}
}

func TestRunOutAtomic(t *testing.T) {
	cf, ns := writeState(t, catalog)
	dir := t.TempDir()
	of := filepath.Join(dir, "faktenbuch.jsonl")
	var out, errb bytes.Buffer
	if code := run([]string{"-catalog", cf, "-namespaces", ns, "-out", of}, &out, &errb); code != 0 {
		t.Fatalf("exit %d: %s", code, errb.String())
	}
	info, err := os.Stat(of)
	if err != nil || info.Mode().Perm() != 0o644 {
		t.Fatalf("out file: %v %v", info, err)
	}
	// The rename fails when -out names a non-empty directory: exit 2, and
	// the temporary file must be gone.
	target := filepath.Join(dir, "busy")
	if err := os.MkdirAll(filepath.Join(target, "x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if code := run([]string{"-catalog", cf, "-namespaces", ns, "-out", target}, &out, &errb); code != 2 {
		t.Errorf("exit %d for an -out that cannot be replaced", code)
	}
	entries, _ := os.ReadDir(dir)
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	if strings.Join(names, " ") != "busy faktenbuch.jsonl" {
		t.Errorf("files left in the output directory: %q", names)
	}
}
