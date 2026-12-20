package freigabe

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fakeFB1 stands for the fact book: these tests are about the folder, not
// about reading the catalog.
func fakeFB1(catalog []byte, _ map[string][]byte) (string, error) {
	return "fb1:" + SHA256(catalog), nil
}

// bsiRepo is a small stand-in for the BSI repository.
type bsiRepo struct {
	t   *testing.T
	dir string
	git Git
}

const t0 = 1765000000 // a fixed committer time, Unix seconds

func newBSI(t *testing.T) *bsiRepo {
	t.Helper()
	r := &bsiRepo{t: t, dir: t.TempDir()}
	r.git = GitIn(r.dir)
	r.run(0, "init", "-q", "-b", "main")
	r.write(CatalogPath, `{"catalog":{}}`)
	r.write(MappingPath, `{"mapping":1}`)
	r.write(NamespaceDir+"/practices.csv", "Kürzel,UUID\nGC,1\n")
	r.write(NamespaceDir+"/readme.md", "# Namespaces\n")
	return r
}

func (r *bsiRepo) write(p, content string) {
	r.t.Helper()
	full := filepath.Join(r.dir, filepath.FromSlash(p))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		r.t.Fatal(err)
	}
}

// run runs git with a fixed author and committer at t0+offset seconds.
func (r *bsiRepo) run(offset int64, args ...string) string {
	r.t.Helper()
	cmd := exec.Command("git", append([]string{"-C", r.dir}, args...)...)
	date := fmt.Sprintf("%d +0000", t0+offset)
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.org", "GIT_COMMITTER_NAME=t",
		"GIT_COMMITTER_EMAIL=t@example.org", "GIT_AUTHOR_DATE="+date, "GIT_COMMITTER_DATE="+date, "GIT_CONFIG_GLOBAL=/dev/null")
	out, err := cmd.CombinedOutput()
	if err != nil {
		r.t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

func (r *bsiRepo) commit(offset int64, msg string) string {
	r.t.Helper()
	r.run(offset, "add", "-A")
	r.run(offset, "commit", "-q", "-m", msg)
	return r.run(offset, "rev-parse", "HEAD")
}

// released builds the state of c and writes it into a new folder.
func (r *bsiRepo) released(c string) (*Freigabe, string) {
	r.t.Helper()
	f, files, err := Build(r.git, c, "main", fakeFB1)
	if err != nil {
		r.t.Fatal(err)
	}
	dir := filepath.Join(r.t.TempDir(), "freigabe")
	if err := Write(dir, f, files); err != nil {
		r.t.Fatal(err)
	}
	return f, dir
}

var later = time.Unix(t0+30*86400, 0)

func TestRoundTrip(t *testing.T) {
	r := newBSI(t)
	c := r.commit(0, "first")
	f, dir := r.released(c)
	if p := Check(dir, fakeFB1); p != nil {
		t.Fatalf("check: %v", p)
	}
	if p := Compare(r.git, f, "main", nil, true, later); p != nil {
		t.Fatalf("compare: %v", p)
	}
	if len(f.Dateien) != 4 || f.Veraendert || !f.RuhefristErfuellt || f.Urheber != Urheber {
		t.Fatalf("unexpected freigabe: %+v", f)
	}
	// Writing the same state again replaces the folder in place.
	if err := Write(dir, f, map[string][]byte{CatalogPath: []byte(`{"catalog":{}}`), MappingPath: []byte(`{"mapping":1}`),
		NamespaceDir + "/practices.csv": []byte("Kürzel,UUID\nGC,1\n"), NamespaceDir + "/readme.md": []byte("# Namespaces\n")}); err != nil {
		t.Fatal(err)
	}
	if p := Check(dir, fakeFB1); p != nil {
		t.Fatalf("check after rewrite: %v", p)
	}
}

// Every change to the folder after it was written must be found without the
// BSI repository.
func TestCheckFindsTampering(t *testing.T) {
	r := newBSI(t)
	c := r.commit(0, "first")
	cases := []struct {
		name   string
		change func(dir string)
		want   string
	}{
		{"one byte changed", func(d string) { appendTo(t, filepath.Join(d, filepath.FromSlash(CatalogPath)), " ") }, "blob"},
		{"unlisted file", func(d string) { writeFile(t, filepath.Join(d, "extra.txt"), "x") }, "not in freigabe.json"},
		{"listed file missing", func(d string) { must(t, os.Remove(filepath.Join(d, filepath.FromSlash(MappingPath)))) }, "no such file"},
		{"file replaced by a link", func(d string) {
			p := filepath.Join(d, filepath.FromSlash(NamespaceDir+"/readme.md"))
			must(t, os.Remove(p))
			must(t, os.Symlink("/etc/hosts", p))
		}, "not a regular file"},
		{"not canonical", func(d string) { editJSON(t, d, func(s string) string { return strings.Replace(s, "  ", "   ", 1) }) }, "canonical"},
		{"unknown field", func(d string) {
			editJSON(t, d, func(s string) string { return strings.Replace(s, `"format": 1,`, `"format": 1, "x": 1,`, 1) })
		}, "unknown field"},
		{"changed copy claimed", func(d string) {
			editJSON(t, d, func(s string) string { return strings.Replace(s, `"veraendert": false`, `"veraendert": true`, 1) })
		}, "veraendert"},
		{"path outside the inputs", func(d string) {
			editJSON(t, d, func(s string) string {
				return strings.Replace(s, `"pfad": "documentation/namespaces/readme.md"`, `"pfad": "documentation/namespaces/../../x"`, 1)
			})
		}, "not an input path"},
		{"other license", func(d string) {
			editJSON(t, d, func(s string) string { return strings.Replace(s, `"lizenz": "CC-BY-SA-4.0"`, `"lizenz": "CC0-1.0"`, 1) })
		}, "lizenz"},
	}
	for _, c2 := range cases {
		t.Run(c2.name, func(t *testing.T) {
			_, dir := r.released(c)
			c2.change(dir)
			p := Check(dir, fakeFB1)
			if !strings.Contains(strings.Join(p, "\n"), c2.want) {
				t.Fatalf("want a problem with %q, got %v", c2.want, p)
			}
		})
	}
	// A wrong fact book is found too.
	_, dir := r.released(c)
	if p := Check(dir, func([]byte, map[string][]byte) (string, error) { return "fb1:" + strings.Repeat("0", 64), nil }); len(p) == 0 {
		t.Fatal("a different fb1 was not found")
	}
}

func TestCompareRejectsForkAndRegression(t *testing.T) {
	r := newBSI(t)
	c1 := r.commit(0, "first")
	r.write(NamespaceDir+"/practices.csv", "Kürzel,UUID\nGC,2\n")
	c2 := r.commit(86400, "second")
	f1, _ := r.released(c1)
	f2, _ := r.released(c2)
	if p := Compare(r.git, f2, "main", f1, true, later); p != nil {
		t.Fatalf("second after first: %v", p)
	}
	if p := Compare(r.git, f1, "main", f2, false, later); !strings.Contains(strings.Join(p, "\n"), "does not come after") {
		t.Fatalf("a step back was not found: %v", p)
	}
	if p := Compare(r.git, f2, "main", f2, false, later); !strings.Contains(strings.Join(p, "\n"), "does not come after") {
		t.Fatalf("the same state twice was not found: %v", p)
	}

	// A commit that is not on main (as from a fork) is refused by Build and by Compare.
	r.run(0, "checkout", "-q", "-b", "fork")
	r.write(CatalogPath, `{"catalog":{"evil":1}}`)
	fork := r.commit(2*86400, "fork")
	r.run(0, "checkout", "-q", "main")
	if _, _, err := Build(r.git, fork, "main", fakeFB1); err == nil || !strings.Contains(err.Error(), "not reachable") {
		t.Fatalf("Build took a commit that is not on main: %v", err)
	}
	forged := *f2
	forged.BSICommit = fork
	if p := Compare(r.git, &forged, "main", f2, false, later); !strings.Contains(strings.Join(p, "\n"), "not reachable") {
		t.Fatalf("Compare took a commit that is not on main: %v", p)
	}

	// Blobs that are not the BSI's are found.
	wrong := *f2
	wrong.Dateien = append([]Datei(nil), f2.Dateien...)
	wrong.Dateien[0].Blob = strings.Repeat("a", 40)
	if p := Compare(r.git, &wrong, "main", f1, false, later); !strings.Contains(strings.Join(p, "\n"), "the BSI has") {
		t.Fatalf("a wrong blob was not found: %v", p)
	}
	// A file left out is found.
	short := *f2
	short.Dateien = f2.Dateien[:len(f2.Dateien)-1]
	if p := Compare(r.git, &short, "main", f1, false, later); !strings.Contains(strings.Join(p, "\n"), "not released") {
		t.Fatalf("a missing input was not found: %v", p)
	}
}

func TestTreeRefusesLinksAndDirectories(t *testing.T) {
	r := newBSI(t)
	r.commit(0, "first")
	must(t, os.Symlink("../../etc/passwd", filepath.Join(r.dir, filepath.FromSlash(NamespaceDir+"/link.csv"))))
	withLink := r.commit(60, "link")
	if _, _, err := Build(r.git, withLink, "main", fakeFB1); err == nil || !strings.Contains(err.Error(), "120000") {
		t.Fatalf("a link was released: %v", err)
	}
	must(t, os.Remove(filepath.Join(r.dir, filepath.FromSlash(NamespaceDir+"/link.csv"))))
	r.write(NamespaceDir+"/sub/x.csv", "a\n")
	withDir := r.commit(120, "subdir")
	if _, _, err := Build(r.git, withDir, "main", fakeFB1); err == nil || !strings.Contains(err.Error(), "tree") {
		t.Fatalf("a directory was released: %v", err)
	}
}

// The settle time follows the BSI's history: a state followed within 12
// hours by the next input change carries that change and the minutes.
func TestSettleTime(t *testing.T) {
	r := newBSI(t)
	c1 := r.commit(0, "catalog first")
	r.write("README.md", "not an input")
	r.commit(60, "not an input")
	r.write(NamespaceDir+"/practices.csv", "Kürzel,UUID\nGC,2\n")
	c2 := r.commit(5*60+30, "namespaces a few minutes later")

	f1, _ := r.released(c1)
	if f1.RuhefristErfuellt || f1.AbgeloestDurch == nil || *f1.AbgeloestDurch != c2 || *f1.AbgeloestNachMinuten != 5 {
		t.Fatalf("first state: want superseded by %s after 5 minutes, got %v %v %v", c2, f1.RuhefristErfuellt, show(f1.AbgeloestDurch), show(f1.AbgeloestNachMinuten))
	}
	f2, _ := r.released(c2)
	if !f2.RuhefristErfuellt {
		t.Fatal("the last state must have its settle time")
	}
	// As the newest release, the first state is refused, and the second one
	// only once 12 hours have passed.
	if p := Compare(r.git, f1, "main", nil, true, later); !strings.Contains(strings.Join(p, "\n"), "ruhefrist_erfuellt true") {
		t.Fatalf("a superseded state was accepted as newest: %v", p)
	}
	early := time.Unix(t0+5*60+30+11*3600, 0)
	if p := Compare(r.git, f2, "main", f1, true, early); !strings.Contains(strings.Join(p, "\n"), "has not passed") {
		t.Fatalf("a state younger than 12 hours was accepted: %v", p)
	}
	// Fields that do not match the history are found.
	lie := *f1
	ok := true
	lie.RuhefristErfuellt, lie.AbgeloestDurch, lie.AbgeloestNachMinuten = ok, nil, nil
	if p := Compare(r.git, &lie, "main", nil, false, later); !strings.Contains(strings.Join(p, "\n"), "settle time fields") {
		t.Fatalf("wrong settle time fields were accepted: %v", p)
	}
}

func TestWriteRefusesStrayFiles(t *testing.T) {
	r := newBSI(t)
	c := r.commit(0, "first")
	f, dir := r.released(c)
	writeFile(t, filepath.Join(dir, "notes.txt"), "mine")
	if err := Write(dir, f, nil); err == nil || !strings.Contains(err.Error(), "notes.txt") {
		t.Fatalf("Write removed or ignored a file it does not own: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "notes.txt")); err != nil {
		t.Fatal("the stray file is gone")
	}
}

func TestBlobIDMatchesGit(t *testing.T) {
	r := newBSI(t)
	r.commit(0, "first")
	out, err := r.git("rev-parse", "HEAD:"+CatalogPath)
	if err != nil {
		t.Fatal(err)
	}
	if got := BlobID([]byte(`{"catalog":{}}`)); got != strings.TrimSpace(string(out)) {
		t.Fatalf("BlobID %s, git %s", got, out)
	}
}

func TestValidPath(t *testing.T) {
	for p, want := range map[string]bool{
		CatalogPath: true, MappingPath: true, NamespaceDir + "/practices.csv": true,
		NamespaceDir + "/../x": false, NamespaceDir + "/.hidden": false, NamespaceDir + "/a/b": false,
		NamespaceDir + "/": false, "README.md": false, "/" + CatalogPath: false, NamespaceDir + "/a\nb": false,
	} {
		if ValidPath(p) != want {
			t.Errorf("ValidPath(%q) = %v", p, !want)
		}
	}
}

func appendTo(t *testing.T, p, s string) {
	t.Helper()
	f, err := os.OpenFile(p, os.O_APPEND|os.O_WRONLY, 0)
	must(t, err)
	_, err = f.WriteString(s)
	must(t, err)
	must(t, f.Close())
}

func writeFile(t *testing.T, p, s string) {
	t.Helper()
	must(t, os.WriteFile(p, []byte(s), 0o644))
}

func editJSON(t *testing.T, dir string, edit func(string) string) {
	t.Helper()
	p := filepath.Join(dir, FileName)
	b, err := os.ReadFile(p)
	must(t, err)
	changed := edit(string(b))
	if changed == string(b) {
		t.Fatal("the edit changed nothing")
	}
	writeFile(t, p, changed)
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// Rules that the tests above do not reach on their own: each case changes one
// thing and expects the message of exactly that rule.
func TestCheckEveryField(t *testing.T) {
	r := newBSI(t)
	c := r.commit(0, "first")
	cases := []struct {
		name string
		edit func(string) string
		want string
	}{
		{"SHA-256 only", func(s string) string { return replaceSHA(s) }, "SHA-256"},
		{"size only", func(s string) string { return strings.Replace(s, `"groesse": 14,`, `"groesse": 15,`, 1) }, "bytes, freigabe.json says"},
		{"format", func(s string) string { return strings.Replace(s, `"format": 1,`, `"format": 2,`, 1) }, "format 2"},
		{"settle hours", func(s string) string {
			return strings.Replace(s, `"ruhefrist_stunden": 12,`, `"ruhefrist_stunden": 1,`, 1)
		}, "ruhefrist_stunden"},
		{"settle fields without settle", func(s string) string {
			return strings.Replace(s, `"abgeloest_nach_minuten": null,`, `"abgeloest_nach_minuten": 3,`, 1)
		}, "must be null"},
		{"listed twice", func(s string) string { return duplicateFirstFile(s) }, "listed twice"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, dir := r.released(c)
			editJSON(t, dir, tc.edit)
			if p := strings.Join(Check(dir, fakeFB1), "\n"); !strings.Contains(p, tc.want) {
				t.Fatalf("want %q, got %v", tc.want, p)
			}
		})
	}
	// A link that is not listed, anywhere in the folder.
	_, dir := r.released(c)
	must(t, os.Symlink(".", filepath.Join(dir, "loop")))
	if p := strings.Join(Check(dir, fakeFB1), "\n"); !strings.Contains(p, "a link") {
		t.Fatalf("an unlisted link was not found: %v", p)
	}
}

func TestCheckFieldsCounts(t *testing.T) {
	f := &Freigabe{Format: Format, BSIRepository: Repository, BSICommit: strings.Repeat("a", 40), BSIDatum: "2026-12-18T09:16:16+01:00",
		FB1: "fb1:" + strings.Repeat("b", 64), RuhefristStunden: FruehereRuhefristStunden, RuhefristErfuellt: true,
		Urheber: Urheber, Lizenz: Lizenz, LizenzURL: LizenzURL}
	d := func(p string) Datei {
		return Datei{Pfad: p, Groesse: 1, Blob: strings.Repeat("c", 40), SHA256: strings.Repeat("d", 64)}
	}
	f.Dateien = []Datei{d(CatalogPath), d(NamespaceDir + "/a.csv")}
	if p := strings.Join(checkFields(f), "\n"); !strings.Contains(p, "0 mapping") {
		t.Fatalf("a missing mapping file was not found: %v", p)
	}
	f.Dateien = []Datei{d(CatalogPath), d(MappingPath)}
	for i := 0; i < MaxFiles; i++ {
		f.Dateien = append(f.Dateien, d(fmt.Sprintf("%s/f%03d.csv", NamespaceDir, i)))
	}
	if p := strings.Join(checkFields(f), "\n"); !strings.Contains(p, "expected 1 to 64") {
		t.Fatalf("too many files were not found: %v", p)
	}
	f.Dateien = []Datei{d(CatalogPath), d(MappingPath), d(NamespaceDir + "/b.csv"), d(NamespaceDir + "/a.csv")}
	if p := strings.Join(checkFields(f), "\n"); !strings.Contains(p, "not sorted") {
		t.Fatalf("unsorted files were not found: %v", p)
	}
}

func TestCheckModesAndAttributes(t *testing.T) {
	ls := "100644 aaaa 0\tconformance/states/freigabe/a\n100755 bbbb 0\tconformance/states/freigabe/b\n" +
		"120000 cccc 0\tconformance/states/freigabe/c\n160000 dddd 0\tconformance/states/freigabe/d\n"
	if p := CheckModes([]byte(ls)); len(p) != 3 {
		t.Fatalf("want 3 wrong modes (100755, 120000, 160000), got %v", p)
	}
	ok := "f\x00text\x00unset\x00f\x00eol\x00unspecified\x00f\x00filter\x00unspecified\x00"
	if p := CheckAttributes([]byte(ok)); p != nil {
		t.Fatalf("our own attributes were refused: %v", p)
	}
	for _, bad := range []string{
		"f\x00text\x00set\x00", "f\x00text\x00unspecified\x00", "f\x00eol\x00crlf\x00", "f\x00filter\x00lfs\x00",
		"f\x00working-tree-encoding\x00UTF-16\x00", "f\x00ident\x00set\x00",
	} {
		if p := CheckAttributes([]byte(bad)); len(p) != 1 {
			t.Errorf("%q: want one problem, got %v", bad, p)
		}
	}
}

func TestCompareDateAndExtraFile(t *testing.T) {
	r := newBSI(t)
	c := r.commit(0, "first")
	f, _ := r.released(c)
	wrong := *f
	wrong.BSIDatum = "2020-01-01T00:00:00Z"
	if p := strings.Join(Compare(r.git, &wrong, "main", nil, false, later), "\n"); !strings.Contains(p, "bsi_datum") {
		t.Fatalf("a wrong date was not found: %v", p)
	}
	extra := *f
	extra.Dateien = append(append([]Datei(nil), f.Dateien...), Datei{Pfad: NamespaceDir + "/zz.csv", Blob: strings.Repeat("e", 40)})
	if p := strings.Join(Compare(r.git, &extra, "main", nil, false, later), "\n"); !strings.Contains(p, "not an input at") {
		t.Fatalf("a listed file that the BSI does not have was not found: %v", p)
	}
}

func replaceSHA(s string) string {
	i := strings.Index(s, `"sha256": "`)
	if i < 0 {
		return s
	}
	i += len(`"sha256": "`)
	return s[:i] + strings.Repeat("0", 64) + s[i+64:]
}

// duplicateFirstFile repeats the first entry of "dateien".
func duplicateFirstFile(s string) string {
	start := strings.Index(s, "    {\n")
	end := strings.Index(s[start:], "    },\n") + start + len("    },\n")
	return s[:start] + s[start:end] + s[start:]
}

func TestCheckCaseFolding(t *testing.T) {
	z := func(paths ...string) []byte { return []byte(strings.Join(paths, "\x00") + "\x00") }
	ok := z(Dir+"/freigabe.json", "conformance/states/factbook-vectors", "conformance/statesx/a", "README.md", "conformance/mutations/x")
	if p := CheckCase(ok); p != nil {
		t.Fatalf("ordinary paths were refused: %v", p)
	}
	for _, bad := range []string{
		"conformance/ſtates/freigabe/" + CatalogPath, // long s, equal to "s" on APFS
		"Conformance/states/freigabe/x",
		"conformance/STATES/freigabe/x",
		"conformance/states/Freigabe/x",
	} {
		if p := CheckCase(z(Dir+"/freigabe.json", bad)); len(p) != 1 {
			t.Errorf("%q: want one problem, got %v", bad, p)
		}
	}
	if p := CheckCase(z(Dir+"/a.json", Dir+"/A.json")); len(p) != 1 {
		t.Fatalf("two names that differ only in case: %v", p)
	}
}
