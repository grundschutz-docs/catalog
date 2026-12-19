package manifest

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// testdata/fixture.jsonl and fixture.fb1 were written by the Go fact book reader from
// its synthetic test catalogue (no BSI data). This package recomputes fb1 with code of
// its own; both must agree.
func TestFB1AgreesWithTheReader(t *testing.T) {
	data, err := os.ReadFile("testdata/fixture.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	want, _ := os.ReadFile("testdata/fixture.fb1")
	got, err := FB1(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if got != strings.TrimSpace(string(want)) {
		t.Fatalf("fb1 %s, the reader wrote %s", got, want)
	}
}

func TestFB1RejectsWhatIsNotAFactBook(t *testing.T) {
	data, _ := os.ReadFile("testdata/fixture.jsonl")
	first := string(data[:bytes.IndexByte(data, '\n')+1])
	cases := map[string]string{
		"no line end at the end":   strings.TrimSuffix(string(data), "\n"),
		"white space between keys": strings.Replace(first, `","`, `", "`, 1),
		"keys out of order":        `{"uuid":"x","art":"zielobjekt","widersprueche":[]}` + "\n",
		"unknown kind":             `{"art":"neu","widersprueche":[]}` + "\n",
		"escape not canonical":     `{"art":"zielobjekt","name":"ü","uuid":"x","widersprueche":[]}` + "\n",
		"fraction":                 `{"art":"praktik","nummerierung":1.5,"widersprueche":[]}` + "\n",
		"true is not allowed":      `{"art":"praktik","titel":true,"widersprueche":[]}` + "\n",
	}
	for name, in := range cases {
		if _, err := FB1(strings.NewReader(in)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	// Counter-check: the canonical form of the escape case is accepted.
	ok := `{"art":"zielobjekt","name":"\u00fc","uuid":"x","widersprueche":[]}` + "\n"
	if _, err := FB1(strings.NewReader(ok)); err != nil {
		t.Errorf("canonical escape rejected: %v", err)
	}
}

// The Merkle tree hash of RFC 6962 for small trees, written out by hand.
func TestMerkleSmallTrees(t *testing.T) {
	h := func(b ...[]byte) []byte {
		s := sha256.New()
		for _, x := range b {
			s.Write(x)
		}
		return s.Sum(nil)
	}
	leaf := func(x string) []byte { return h([]byte{0}, []byte(x)) }
	node := func(l, r []byte) []byte { return h([]byte{1}, l, r) }
	a, b, c := []byte("a"), []byte("b"), []byte("c")
	cases := []struct {
		leaves [][]byte
		want   []byte
	}{
		{nil, h()},
		{[][]byte{a}, leaf("a")},
		{[][]byte{a, b}, node(leaf("a"), leaf("b"))},
		// n = 3: k = 2, left = first two, right = the third
		{[][]byte{a, b, c}, node(node(leaf("a"), leaf("b")), leaf("c"))},
	}
	for i, c := range cases {
		if got := merkle(c.leaves); !bytes.Equal(got, c.want) {
			t.Errorf("case %d: %s, want %s", i, hex.EncodeToString(got), hex.EncodeToString(c.want))
		}
	}
}

func buildFixtureRelease(t *testing.T) (in, out string) {
	t.Helper()
	in, out = t.TempDir(), filepath.Join(t.TempDir(), "release")
	data, _ := os.ReadFile("testdata/fixture.jsonl")
	fb1, _ := os.ReadFile("testdata/fixture.fb1")
	commit := strings.Repeat("ab", 20)
	if err := os.WriteFile(filepath.Join(in, commit+".jsonl"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(in, "states.tsv"), []byte(commit+" 2026-12-18 "+strings.TrimSpace(string(fb1))+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	extra := t.TempDir()
	notice := filepath.Join(extra, "NOTICE")
	licence := filepath.Join(extra, "CC-BY-SA-4.0.txt")
	os.WriteFile(notice, []byte("notice\n"), 0o644)
	os.WriteFile(licence, []byte("licence\n"), 0o644)
	_, err := Build(in, out, Input{
		Version: "v0.1.0", Specification: "faktenbuch-v1", RepositoryCommit: strings.Repeat("cd", 20),
		BSIHead: strings.Repeat("ef", 20), Readers: Readers{Go: "g", Python: "p", Agreed: true}, ExtraFiles: []string{notice, licence},
	})
	if err != nil {
		t.Fatal(err)
	}
	return in, out
}

func TestBuildThenVerify(t *testing.T) {
	_, out := buildFixtureRelease(t)
	problems, err := Verify(out, nil, Expect{})
	if err != nil || len(problems) > 0 {
		t.Fatalf("fresh release: %v %v", err, problems)
	}
	// Building twice gives the same bytes (gzip without name and time).
	_, out2 := buildFixtureRelease(t)
	for _, n := range []string{Name, "faktenbuch-" + strings.Repeat("ab", 6) + ".jsonl.gz"} {
		a, _ := os.ReadFile(filepath.Join(out, n))
		b, _ := os.ReadFile(filepath.Join(out2, n))
		if !bytes.Equal(a, b) {
			t.Errorf("%s differs between two builds", n)
		}
	}
}

func TestVerifyFindsTampering(t *testing.T) {
	gzName := "faktenbuch-" + strings.Repeat("ab", 6) + ".jsonl.gz"
	cases := map[string]func(dir string){
		"file changed":   func(d string) { appendTo(t, filepath.Join(d, gzName), "x") },
		"extra file":     func(d string) { os.WriteFile(filepath.Join(d, "extra"), []byte("x"), 0o644) },
		"file missing":   func(d string) { os.Remove(filepath.Join(d, "NOTICE")) },
		"notice changed": func(d string) { appendTo(t, filepath.Join(d, "NOTICE"), "x") },
		"fb1 forged":     func(d string) { replaceIn(t, filepath.Join(d, Name), `"fb1": "fb1:`, `"fb1": "fb1:0`) },
		"agreement off":  func(d string) { replaceIn(t, filepath.Join(d, Name), `"agreed": true`, `"agreed": false`) },
		"unknown field":  func(d string) { replaceIn(t, filepath.Join(d, Name), `"format": 1,`, `"format": 1, "extra": 1,`) },
		// a well-formed but wrong fb1: only the recomputation can find it
		"fb1 valid but wrong": func(d string) {
			fb1, _ := os.ReadFile("testdata/fixture.fb1")
			replaceIn(t, filepath.Join(d, Name), strings.TrimSpace(string(fb1)), "fb1:"+strings.Repeat("1", 64))
		},
		// a valid gzip of the same content with another level: only the checksum of the .gz finds it
		"gz recompressed": func(d string) { recompress(t, filepath.Join(d, gzName)) },
		"wrong specification": func(d string) {
			replaceIn(t, filepath.Join(d, Name), `"specification": "faktenbuch-v1"`, `"specification": "faktenbuch-v9"`)
		},
		"other BSI repository": func(d string) {
			replaceIn(t, filepath.Join(d, Name), `"repository": "https://github.com/BSI-Bund/`, `"repository": "https://evil.example/`)
		},
		"repository commit not a commit": func(d string) {
			replaceIn(t, filepath.Join(d, Name), `"repository_commit": "cdcd`, `"repository_commit": "zz`)
		},
		"reader id empty": func(d string) { replaceIn(t, filepath.Join(d, Name), `"python": "p"`, `"python": ""`) },
		"licence text dropped from manifest and release": func(d string) {
			os.Remove(filepath.Join(d, "CC-BY-SA-4.0.txt"))
			dropFile(t, filepath.Join(d, Name), "CC-BY-SA-4.0.txt")
		},
		"fact book is a symbolic link": func(d string) {
			target := filepath.Join(t.TempDir(), "elsewhere.gz")
			os.Rename(filepath.Join(d, gzName), target)
			if err := os.Symlink(target, filepath.Join(d, gzName)); err != nil {
				t.Fatal(err)
			}
		},
	}
	for name, tamper := range cases {
		_, out := buildFixtureRelease(t)
		before, _ := os.ReadFile(filepath.Join(out, Name))
		tamper(out)
		after, _ := os.ReadFile(filepath.Join(out, Name))
		problems, err := Verify(out, nil, Expect{})
		if err == nil && len(problems) == 0 {
			t.Errorf("%s: not found (manifest changed by the case: %v)", name, !bytes.Equal(before, after))
		}
	}
}

func TestVerifyAgainstVectors(t *testing.T) {
	_, out := buildFixtureRelease(t)
	fb1, _ := os.ReadFile("testdata/fixture.fb1")
	data, _ := os.ReadFile("testdata/fixture.jsonl")
	h := sha256.Sum256(data)
	good := strings.Repeat("ab", 20) + " " + strings.TrimSpace(string(fb1)) + " " + hex.EncodeToString(h[:]) + "\n"
	if p, err := Verify(out, strings.NewReader(good), Expect{}); err != nil || len(p) > 0 {
		t.Fatalf("matching vectors: %v %v", err, p)
	}
	bad := strings.Replace(good, strings.TrimSpace(string(fb1)), "fb1:"+strings.Repeat("1", 64), 1)
	if p, _ := Verify(out, strings.NewReader(bad), Expect{}); len(p) == 0 {
		t.Fatal("different vectors not found")
	}
}

func TestVerifyExpectations(t *testing.T) {
	_, out := buildFixtureRelease(t)
	if p, _ := Verify(out, nil, Expect{Version: "v0.1.0", RepositoryCommit: strings.Repeat("cd", 20), BSIHead: strings.Repeat("ef", 20)}); len(p) > 0 {
		t.Fatalf("matching expectations: %v", p)
	}
	for name, e := range map[string]Expect{
		"other version":  {Version: "v0.2.0"},
		"other commit":   {RepositoryCommit: strings.Repeat("ab", 20)},
		"other BSI head": {BSIHead: strings.Repeat("ab", 20)},
	} {
		if p, _ := Verify(out, nil, e); len(p) == 0 {
			t.Errorf("%s: not found", name)
		}
	}
}

func TestVectorsAreReadStrictly(t *testing.T) {
	_, out := buildFixtureRelease(t)
	fb1, _ := os.ReadFile("testdata/fixture.fb1")
	data, _ := os.ReadFile("testdata/fixture.jsonl")
	h := sha256.Sum256(data)
	line := strings.Repeat("ab", 20) + " " + strings.TrimSpace(string(fb1)) + " " + hex.EncodeToString(h[:]) + "\n"
	for name, vec := range map[string]string{
		"duplicate line":  line + line,
		"two fields only": strings.Repeat("ab", 20) + " " + strings.TrimSpace(string(fb1)) + "\n",
		"empty line":      line + "\n",
	} {
		if _, err := Verify(out, strings.NewReader(vec), Expect{}); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	// a state missing from the vectors, or in another order, is found
	other := strings.Repeat("12", 20) + " " + strings.TrimSpace(string(fb1)) + " " + hex.EncodeToString(h[:]) + "\n"
	if p, _ := Verify(out, strings.NewReader(other+line), Expect{}); len(p) == 0 {
		t.Error("vectors with an extra state: not found")
	}
	if p, _ := Verify(out, strings.NewReader(other), Expect{}); len(p) == 0 {
		t.Error("vectors with another state: not found")
	}
}

func TestVersions(t *testing.T) {
	tags := []string{"v0.1.0", "v0.10.0", "v0.2.0", "junk", "v1.0.0-rc1"}
	if got := LastVersion(tags); got != "v0.10.0" {
		t.Errorf("last version %q, want v0.10.0 (numeric, not text order)", got)
	}
	for _, c := range []struct {
		a, b string
		want bool
	}{{"v0.1.0", "", true}, {"v0.11.0", "v0.10.0", true}, {"v0.10.0", "v0.10.0", false}, {"v0.9.0", "v0.10.0", false}, {"0.1.0", "", false}} {
		if Greater(c.a, c.b) != c.want {
			t.Errorf("Greater(%q, %q) != %v", c.a, c.b, c.want)
		}
	}
}

func TestBuildRefusesWhatIsNotAgreed(t *testing.T) {
	in, _ := buildFixtureRelease(t)
	base := Input{Version: "v0.1.0", RepositoryCommit: strings.Repeat("cd", 20), BSIHead: strings.Repeat("ef", 20), Readers: Readers{Go: "g", Python: "p", Agreed: true}}
	for name, mod := range map[string]func(*Input){
		"bad version":     func(i *Input) { i.Version = "0.1.0" },
		"readers missing": func(i *Input) { i.Readers.Python = "" },
		"not agreed":      func(i *Input) { i.Readers.Agreed = false },
		"short commit":    func(i *Input) { i.RepositoryCommit = "abc" },
	} {
		i := base
		mod(&i)
		if _, err := Build(in, filepath.Join(t.TempDir(), "r"), i); err == nil {
			t.Errorf("%s: built", name)
		}
	}
	// A reader fb1 that differs from the recomputed one stops the build.
	os.WriteFile(filepath.Join(in, "states.tsv"), []byte(strings.Repeat("ab", 20)+" 2026-12-18 fb1:"+strings.Repeat("0", 64)+"\n"), 0o644)
	if _, err := Build(in, filepath.Join(t.TempDir(), "r"), base); err == nil {
		t.Error("built with a reader fb1 that does not match")
	}
}

func recompress(t *testing.T, p string) {
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	r, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	plain, _ := io.ReadAll(r)
	var b bytes.Buffer
	w, _ := gzip.NewWriterLevel(&b, gzip.BestSpeed)
	w.Write(plain)
	w.Close()
	if bytes.Equal(b.Bytes(), raw) {
		t.Fatal("recompressing changed nothing: the case would test nothing")
	}
	os.WriteFile(p, b.Bytes(), 0o644)
}

// dropFile removes one entry from "files" of the manifest.
func dropFile(t *testing.T, p, name string) {
	b, _ := os.ReadFile(p)
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	var keep []any
	for _, f := range m["files"].([]any) {
		if f.(map[string]any)["name"] != name {
			keep = append(keep, f)
		}
	}
	if len(keep) == len(m["files"].([]any)) {
		t.Fatalf("%s not in files: the case would change nothing", name)
	}
	m["files"] = keep
	out, _ := json.MarshalIndent(m, "", "  ")
	os.WriteFile(p, out, 0o644)
}

func appendTo(t *testing.T, p, s string) {
	f, err := os.OpenFile(p, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	f.WriteString(s)
	f.Close()
}

func replaceIn(t *testing.T, p, old, new string) {
	b, _ := os.ReadFile(p)
	if !bytes.Contains(b, []byte(old)) {
		t.Fatalf("%s does not contain %q: the case would change nothing", p, old)
	}
	os.WriteFile(p, bytes.Replace(b, []byte(old), []byte(new), 1), 0o644)
}
