package factbook

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestUUIDFormIsChecked(t *testing.T) {
	upper := strings.ToUpper(uR2)
	cases := []struct {
		name string
		mut  func(c map[string]any, ns map[string]string)
		want string
	}{
		{"element alt-identifier upper case", func(c map[string]any, ns map[string]string) {
			setProp(req2(c), "alt-identifier", upper)
		}, "alt-identifier"},
		{"element alt-identifier not a UUID", func(c map[string]any, ns map[string]string) {
			setProp(group1(c), "alt-identifier", "G1")
		}, "not a UUID"},
		{"parameter alt-identifier", func(c map[string]any, ns map[string]string) {
			req1(c)["params"].([]any)[0].(map[string]any)["props"] = []any{p("alt-identifier", "{"+uP1+"}")}
		}, "not a UUID"},
		{"target object UUID", func(c map[string]any, ns map[string]string) {
			// A row that no requirement names: every row is read for the
			// zielobjekt entries.
			ns["target_object_categories.csv"] += "Drucker,x,,,,E0000000-0000-4000-8000-000000000003\n"
		}, "column UUID"},
		{"target object ChildOfUUID", func(c map[string]any, ns map[string]string) {
			ns["target_object_categories.csv"] = strings.Replace(ns["target_object_categories.csv"], ","+uZ2+","+uZ1, ",x,"+uZ1, 1)
		}, "column ChildOfUUID"},
		{"threat uuid when read", func(c map[string]any, ns map[string]string) {
			ns["basethreats.csv"] = "ID,Begriff,uuid\nG 0.1,Feuer,f-1\n"
		}, "column uuid"},
		{"action word UUID when read", func(c map[string]any, ns map[string]string) {
			ns["action_words.csv"] = "Infinitiv,UUID\npr\u00fcfen,\n"
		}, "column UUID"},
		// Section 4.1: every row is checked, whether a lookup hits it or not.
		{"threat uuid in a row no lookup hits", func(c map[string]any, ns map[string]string) {
			ns["basethreats.csv"] += "G 0.2,Wasser,nicht-gelesen\n"
		}, "column uuid"},
		{"action word UUID in a row no lookup hits", func(c map[string]any, ns map[string]string) {
			ns["action_words.csv"] += "lesen,9\n"
		}, "column UUID"},
		{"ChildOfUUID in a row no lookup hits", func(c map[string]any, ns map[string]string) {
			ns["target_object_categories.csv"] += "Drucker,x,,,X," + uZ2[:35] + "3\n"
		}, "column ChildOfUUID"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c, ns := fixture(), namespaces()
			tc.mut(c, ns)
			buildErr(t, c, ns, tc.want)
		})
	}
	// Counter-checks: the fixture has an empty ChildOfUUID (no parent); the
	// column UUID of practices.csv is not read and may hold anything.
	ns := namespaces()
	ns["practices.csv"] = "K\u00fcrzel,Schwerpunkt,Nummerierung,UUID\nPA,Methodik,1,nicht-gelesen\nPX,,,nicht-gelesen\n"
	build(t, fixture(), ns)
}

func TestNamespaceUUIDsUnique(t *testing.T) {
	for _, tc := range []struct{ file, add, want string }{
		{"basethreats.csv", "G 0.2,Wasser," + uT1 + "\n", "two rows with the uuid"},
		{"action_words.csv", "lesen," + uAct1 + "\n", "two rows with the UUID"},
		{"target_object_categories.csv", "Drucker,x,,,," + uZ1 + "\n", "two rows with the UUID"},
	} {
		ns := namespaces()
		ns[tc.file] += tc.add
		buildErr(t, fixture(), ns, tc.want)
	}
	// Counter-check: ChildOfUUID repeats by nature.
	ns := namespaces()
	ns["target_object_categories.csv"] += "Drucker,x,,,," + uZ2[:35] + "3\n"
	ns["target_object_categories.csv"] += "Scanner,x,,," + uZ2 + "," + uZ2[:35] + "4\n"
	ns["target_object_categories.csv"] += "Kamera,x,,," + uZ2 + "," + uZ2[:35] + "5\n"
	build(t, fixture(), ns)
}

func TestNestingLimit(t *testing.T) {
	// The top-level object counts as 1, so 255 arrays below it are allowed.
	for _, tc := range []struct {
		arrays int
		ok     bool
	}{{255, true}, {256, false}} {
		cat := string(encode(t, fixture()))
		extra := `,"x":` + strings.Repeat("[", tc.arrays) + strings.Repeat("]", tc.arrays) + "}"
		in := cat[:len(cat)-1] + extra
		_, err := Build([]byte(in), nsBytes(namespaces()))
		if tc.ok && err != nil {
			t.Errorf("%d arrays: %v", tc.arrays, err)
		}
		if !tc.ok && (err == nil || !strings.Contains(err.Error(), "nested")) {
			t.Errorf("%d arrays: error %v, want one about nesting", tc.arrays, err)
		}
	}
}

func TestCSVSizeAndBOM(t *testing.T) {
	ns := namespaces()
	ns["tags.csv"] = "\ufeff" + ns["tags.csv"]
	buildErr(t, fixture(), ns, "byte order mark")

	// One long cell, so that no two lookup cells share a norm. Exactly at
	// the limit is read, one byte more is an error.
	ns = namespaces()
	pad := MaxCSVBytes - len(ns["tags.csv"]) - len("Tag C,\n")
	ns["tags.csv"] += "Tag C," + strings.Repeat("y", pad+1) + "\n"
	buildErr(t, fixture(), ns, "larger than")
	ns["tags.csv"] = namespaces()["tags.csv"] + "Tag C," + strings.Repeat("y", pad) + "\n"
	if len(ns["tags.csv"]) != MaxCSVBytes {
		t.Fatalf("test file has %d bytes", len(ns["tags.csv"]))
	}
	build(t, fixture(), ns)
}

func TestLookupCellWithComma(t *testing.T) {
	ns := namespaces()
	ns["tags.csv"] = "Tag,Bedeutung\nTag A,a\nTag B,b\n\"Tag C, D\",c\n"
	buildErr(t, fixture(), ns, "contains a comma")
	// handlungswort is not a list lookup: a comma there is no error.
	ns = namespaces()
	ns["action_words.csv"] += "\"a, b\"," + uP2 + "\n"
	build(t, fixture(), ns)
}

func writeNamespaces(t *testing.T, dir string) {
	t.Helper()
	for n, c := range namespaces() {
		if err := os.WriteFile(filepath.Join(dir, n), []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestReadFilesRegularOnly(t *testing.T) {
	dir := t.TempDir()
	ns := filepath.Join(dir, "ns")
	if err := os.Mkdir(ns, 0o755); err != nil {
		t.Fatal(err)
	}
	writeNamespaces(t, ns)
	cat := filepath.Join(dir, "catalog.json")
	if err := os.WriteFile(cat, encode(t, fixture()), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadFiles(cat, ns); err != nil {
		t.Fatalf("regular files: %v", err)
	}

	link := filepath.Join(dir, "link.json")
	if err := os.Symlink(cat, link); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadFiles(link, ns); err == nil || !strings.Contains(err.Error(), "not a regular file") {
		t.Errorf("symbolic link: %v", err)
	}

	if _, err := ReadFiles(dir, ns); err == nil || !strings.Contains(err.Error(), "not a regular file") {
		t.Errorf("directory: %v", err)
	}

	// Section 1.1: only the file itself is checked, not the directories on
	// its path.
	linkDir := filepath.Join(t.TempDir(), "linked")
	if err := os.Symlink(dir, linkDir); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadFiles(filepath.Join(linkDir, "catalog.json"), filepath.Join(linkDir, "ns")); err != nil {
		t.Errorf("regular files below a linked directory: %v", err)
	}

	tags := filepath.Join(ns, "tags.csv")
	if err := os.Remove(tags); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(tags, 0o644); err != nil {
		t.Skip("no FIFO:", err)
	}
	done := make(chan error, 1)
	go func() { _, err := ReadFiles(cat, ns); done <- err }()
	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), "not a regular file") {
			t.Errorf("FIFO: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("ReadFiles blocked on a FIFO")
	}
}

// safeMessage: printable ASCII only, and not the whole of a long input.
func safeMessage(t *testing.T, err error, long string) {
	t.Helper()
	if err == nil {
		t.Fatal("no error")
	}
	msg := err.Error()
	for _, c := range []byte(msg) {
		if c < 0x20 || c > 0x7e {
			t.Fatalf("message has byte %#x: %q", c, msg)
		}
	}
	if long != "" && strings.Contains(msg, long) {
		t.Fatalf("message holds the whole long input (%d bytes)", len(msg))
	}
}

func TestMessagesEscapeInput(t *testing.T) {
	esc := "\x1b]8;;evil\x07\x1b[31mRED\u202e"
	long := strings.Repeat("Langer Text ", 50)

	c := fixture()
	req2(c)["id"] = esc
	req11(c)["id"] = esc
	_, err := Build(encode(t, c), nsBytes(namespaces()))
	safeMessage(t, err, "")

	c = fixture()
	setProp(req2(c), "alt-identifier", uR1)
	req2(c)["id"] = "PA.2" + esc
	_, err = Build(encode(t, c), nsBytes(namespaces()))
	safeMessage(t, err, "")

	c = fixture()
	r := req1(c)
	r["params"].([]any)[0].(map[string]any)["label"] = "einer Frist" + esc
	r["params"].([]any)[1].(map[string]any)["label"] = "einer Frist" + esc
	setProp(statementOf(r), "result", "{{einer Frist"+esc+"}}")
	_, err = Build(encode(t, c), nsBytes(namespaces()))
	safeMessage(t, err, "")

	c = fixture()
	setProp(statementOf(req1(c)), "result", "{{einer\u00a0Frist}} {{ offen "+esc+long)
	_, err = Build(encode(t, c), nsBytes(namespaces()))
	safeMessage(t, err, long)

	ns := namespaces()
	ns["practices.csv"] = "K\u00fcrzel,Schwerpunkt,Nummerierung\n" + esc + ",M,1x" + esc + "\n"
	c = fixture()
	practiceA(c)["id"] = esc
	_, err = Build(encode(t, c), nsBytes(ns))
	safeMessage(t, err, "")

	c = fixture()
	req1(c)["title"] = long + "u\u0308" + esc
	_, err = Build(encode(t, c), nsBytes(namespaces()))
	safeMessage(t, err, long)

	c = fixture()
	setProp(req1(c), "tags", long+","+long)
	_, err = Build(encode(t, c), nsBytes(namespaces()))
	safeMessage(t, err, long)
}

func TestClip(t *testing.T) {
	s := strings.Repeat("\u00e4", maxQuoted+10)
	got := clip(s)
	if got != strings.Repeat("\u00e4", maxQuoted)+"..." {
		t.Errorf("clip: %q", got)
	}
	if clip("kurz") != "kurz" {
		t.Error("clip changed a short text")
	}
}

func TestManyParametersAndPlaceholders(t *testing.T) {
	if testing.Short() {
		t.Skip("timing test")
	}
	// 20000 parameters and 100000 label placeholders: a scan over all
	// parameters per placeholder needs 2*10^9 comparisons.
	const nParams, nPlace = 20000, 100000
	c := fixture()
	r := req1(c)
	var params []any
	for i := 0; i < nParams; i++ {
		params = append(params, map[string]any{"id": fmt.Sprintf("p%d", i), "label": fmt.Sprintf("L%d", i)})
	}
	r["params"] = params
	var b strings.Builder
	for i := 0; i < nPlace; i++ {
		fmt.Fprintf(&b, "{{L%d}} ", (i*7919)%nParams)
	}
	setProp(statementOf(r), "result", b.String())
	statementOf(r)["prose"] = "kein Platzhalter"
	delProp(statementOf(r), "result_specification")
	start := time.Now()
	book := build(t, c, namespaces())
	if d := time.Since(start); d > 3*time.Second {
		t.Errorf("Build took %v", d)
	}
	got := entry(t, book, "anforderung", uR1)["bindung"].(map[string]any)["ergebnis"].([]any)
	if len(got) != nPlace || got[1] != Number(fmt.Sprint(7919%nParams)) {
		t.Errorf("bindung: %d entries, second %v", len(got), got[1])
	}
}
