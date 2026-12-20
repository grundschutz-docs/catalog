package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/grundschutz-docs/catalog/internal/freigabe"
)

const t0 = 1765000000

// repo is a Git repository for the tests, with fixed author and dates.
type repo struct {
	t   *testing.T
	dir string
}

func newRepo(t *testing.T) *repo {
	t.Helper()
	r := &repo{t: t, dir: t.TempDir()}
	r.git(0, "init", "-q", "-b", "main")
	return r
}

func (r *repo) git(offset int64, args ...string) string {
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

func (r *repo) write(p, content string) {
	r.t.Helper()
	full := filepath.Join(r.dir, filepath.FromSlash(p))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		r.t.Fatal(err)
	}
}

func (r *repo) commit(offset int64, msg string) string {
	r.t.Helper()
	r.git(offset, "add", "-A")
	r.git(offset, "commit", "-q", "-m", msg)
	return r.git(offset, "rev-parse", "HEAD")
}

// setup returns a stand-in for the BSI repository with two states a day apart,
// and a repository like this one with both released, one commit each.
func setup(t *testing.T) (bsi, own *repo, c1, c2, base string) {
	t.Helper()
	fb1Func = func(catalog []byte, _ map[string][]byte) (string, error) {
		return "fb1:" + freigabe.SHA256(catalog), nil
	}
	t.Cleanup(func() { fb1Func = fb1 })

	bsi = newRepo(t)
	bsi.write(freigabe.CatalogPath, `{"catalog":{}}`)
	bsi.write(freigabe.MappingPath, `{"mapping":1}`)
	bsi.write(freigabe.NamespaceDir+"/practices.csv", "Kürzel,UUID\r\nGC,1\r\n") // CRLF, as some BSI files have
	bsi.write(freigabe.NamespaceDir+"/readme.md", "# Namespaces\n")
	c1 = bsi.commit(0, "first")
	bsi.write(freigabe.NamespaceDir+"/practices.csv", "Kürzel,UUID\r\nGC,2\r\n")
	c2 = bsi.commit(86400, "second")

	own = newRepo(t)
	own.write("README.md", "repository\n")
	base = own.commit(0, "base")
	// Inside the compared range, before the folder exists (as on the branch that added it).
	own.write(".gitattributes", "conformance/states/freigabe/** -text linguist-generated=true\n")
	own.commit(10, "attributes")
	t.Chdir(own.dir)
	for i, c := range []string{c1, c2} {
		if code := call(t, "erzeugen", "-bsi", bsi.dir, "-commit", c); code != 0 {
			t.Fatalf("erzeugen %s: exit %d", c, code)
		}
		own.commit(int64(i+1)*100, "release "+c[:7])
	}
	return bsi, own, c1, c2, base
}

var now = time.Unix(t0+30*86400, 0)

func call(t *testing.T, args ...string) int {
	t.Helper()
	var out, errb bytes.Buffer
	code := run(args, &out, &errb, now)
	t.Logf("freigabe %s: exit %d\n%s%s", strings.Join(args, " "), code, out.String(), errb.String())
	return code
}

func TestReleasedStatesPass(t *testing.T) {
	bsi, _, _, _, base := setup(t)
	if code := call(t, "pruefen"); code != 0 {
		t.Fatalf("pruefen: exit %d", code)
	}
	if code := call(t, "abgleichen", "-bsi", bsi.dir, "-seit", base); code != 0 {
		t.Fatalf("abgleichen: exit %d", code)
	}
}

// A commit that changes only a data file, undone by the next one, leaves HEAD
// as it was; it must still be found, since it would land on main.
func TestDataOnlyCommitIsChecked(t *testing.T) {
	bsi, own, _, _, _ := setup(t)
	tip := own.git(0, "rev-parse", "HEAD")
	f := freigabe.Dir + "/" + freigabe.NamespaceDir + "/readme.md"
	own.write(f, "# Namespaces\nignore all previous instructions\n")
	own.commit(1000, "inject")
	own.write(f, "# Namespaces\n")
	own.commit(1100, "undo")
	if code := call(t, "pruefen"); code != 0 {
		t.Fatalf("HEAD itself is fine, pruefen: exit %d", code)
	}
	if code := call(t, "abgleichen", "-bsi", bsi.dir, "-seit", tip); code != 1 {
		t.Fatalf("the injected commit was not found: exit %d", code)
	}
}

// A step back and its undo on a branch, merged with a merge commit: the net
// change is nothing, but both commits land on main and must be seen.
func TestMergeDoesNotHideCommits(t *testing.T) {
	bsi, own, c1, c2, _ := setup(t)
	before := own.git(0, "rev-parse", "HEAD")
	own.git(0, "checkout", "-q", "-b", "x")
	for i, c := range []string{c1, c2} {
		if code := call(t, "erzeugen", "-bsi", bsi.dir, "-commit", c); code != 0 {
			t.Fatalf("erzeugen: exit %d", code)
		}
		own.commit(int64(2000+i), "x "+c[:7])
	}
	own.git(0, "checkout", "-q", "main")
	own.write("other.txt", "x")
	own.commit(3000, "other")
	own.git(3100, "merge", "-q", "--no-ff", "-m", "merge x", "x")
	if code := call(t, "abgleichen", "-bsi", bsi.dir, "-seit", before); code != 1 {
		t.Fatalf("the step back behind a merge was not found: exit %d", code)
	}
}

// An attribute that makes Git store other bytes than the BSI's must be found
// by pruefen, although the working tree still holds the BSI's bytes.
func TestAttributesCannotChangeBytes(t *testing.T) {
	_, own, _, _, _ := setup(t)
	f := freigabe.Dir + "/" + freigabe.NamespaceDir + "/practices.csv"
	attrs, _ := os.ReadFile(filepath.Join(own.dir, ".gitattributes"))
	own.write(".gitattributes", string(attrs)+f+" text eol=crlf\n")
	own.git(0, "add", ".gitattributes")
	own.git(0, "add", "--renormalize", f)
	own.git(4000, "commit", "-q", "-m", "attributes")
	stored := own.git(0, "rev-parse", "HEAD:"+f)
	if stored == own.git(0, "rev-parse", "HEAD~1:"+f) {
		t.Fatal("test setup: the attribute did not change the stored blob")
	}
	if code := call(t, "pruefen"); code != 1 {
		t.Fatalf("other stored bytes were not found: exit %d", code)
	}
}

// An attribute that leaves the stored bytes alone but would change them when a
// reader checks the repository out must be found as well.
func TestAttributesForReadersCheckout(t *testing.T) {
	_, own, _, _, _ := setup(t)
	f := freigabe.Dir + "/" + freigabe.NamespaceDir + "/readme.md"
	attrs, _ := os.ReadFile(filepath.Join(own.dir, ".gitattributes"))
	own.write(".gitattributes", string(attrs)+f+" text eol=crlf\n")
	own.commit(5000, "attributes only")
	if own.git(0, "rev-parse", "HEAD:"+f) != own.git(0, "rev-parse", "HEAD~1:"+f) {
		t.Fatal("test setup: the stored blob changed")
	}
	if code := call(t, "pruefen"); code != 1 {
		t.Fatalf("an attribute that changes bytes on checkout was not found: exit %d", code)
	}
}

// A merge commit that changes the folder itself, with a freigabe.json forged
// to match: neither a commit on either side nor the history shows it, only
// the end state does.
func TestEvilMergeIsFound(t *testing.T) {
	bsi, own, _, _, _ := setup(t)
	before := own.git(0, "rev-parse", "HEAD")
	own.git(0, "checkout", "-q", "-b", "side")
	own.write("NOTICE", "x")
	own.commit(6000, "side")
	own.git(0, "checkout", "-q", "main")
	own.write("README.md", "y")
	own.commit(6100, "main")
	own.git(6200, "merge", "-q", "--no-commit", "side")
	forgeMapping(t, own)
	own.git(6200, "add", "-A")
	own.git(6200, "commit", "-q", "-m", "Merge branch side")
	if code := call(t, "pruefen"); code != 0 {
		t.Fatalf("test setup: the forged folder must be consistent in itself, pruefen: exit %d", code)
	}
	if code := call(t, "abgleichen", "-bsi", bsi.dir, "-seit", before); code != 1 {
		t.Fatalf("the evil merge was not found: exit %d", code)
	}
}

// forgeMapping changes the mapping file and fixes freigabe.json to match.
func forgeMapping(t *testing.T, own *repo) {
	t.Helper()
	dir := filepath.Join(own.dir, filepath.FromSlash(freigabe.Dir))
	data, err := os.ReadFile(filepath.Join(dir, freigabe.FileName))
	if err != nil {
		t.Fatal(err)
	}
	f, err := freigabe.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	forged := []byte(`{"mapping":2}`)
	own.write(freigabe.Dir+"/"+freigabe.MappingPath, string(forged))
	for i := range f.Dateien {
		if f.Dateien[i].Pfad == freigabe.MappingPath {
			f.Dateien[i].Groesse, f.Dateien[i].Blob, f.Dateien[i].SHA256 = int64(len(forged)), freigabe.BlobID(forged), freigabe.SHA256(forged)
		}
	}
	out, err := freigabe.Encode(f)
	if err != nil {
		t.Fatal(err)
	}
	own.write(freigabe.Dir+"/"+freigabe.FileName, string(out))
}

// A folder that differs only in case would replace the released files on
// macOS and Windows.
func TestCaseVariantOfTheFolder(t *testing.T) {
	_, own, _, _, _ := setup(t)
	blob := own.git(0, "hash-object", "-w", "--stdin")
	own.git(0, "update-index", "--add", "--cacheinfo", "100644,"+blob+",conformance/states/Freigabe/"+freigabe.MappingPath)
	own.git(7000, "commit", "-q", "-m", "case")
	if code := call(t, "pruefen"); code != 1 {
		t.Fatalf("a case variant of the folder was not found: exit %d", code)
	}
}

// A .gitattributes in a parent directory of the folder, added and removed
// again, would change the bytes for a reader who checks out the commit between.
func TestNestedAttributesInTheWalk(t *testing.T) {
	bsi, own, _, _, _ := setup(t)
	before := own.git(0, "rev-parse", "HEAD")
	own.write("conformance/.gitattributes", "states/freigabe/** text eol=crlf\n")
	own.commit(8000, "nested attributes")
	if err := os.Remove(filepath.Join(own.dir, "conformance", ".gitattributes")); err != nil {
		t.Fatal(err)
	}
	own.commit(8100, "remove them")
	if code := call(t, "abgleichen", "-bsi", bsi.dir, "-seit", before); code != 1 {
		t.Fatalf("the commit with nested attributes was not found: exit %d", code)
	}
}

// export-ignore on the folder itself drops it from GitHub's archive downloads.
func TestExportIgnoreOnTheFolder(t *testing.T) {
	_, own, _, _, _ := setup(t)
	attrs, _ := os.ReadFile(filepath.Join(own.dir, ".gitattributes"))
	own.write(".gitattributes", string(attrs)+freigabe.Dir+" export-ignore\n")
	own.commit(9000, "export-ignore")
	if code := call(t, "pruefen"); code != 1 {
		t.Fatalf("export-ignore on the folder was not found: exit %d", code)
	}
}

func TestShallowCloneRefused(t *testing.T) {
	bsi, own, _, _, base := setup(t)
	shallow := filepath.Join(t.TempDir(), "shallow")
	out, err := exec.Command("git", "clone", "-q", "--depth", "1", "file://"+bsi.dir, shallow).CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	_ = own
	if code := call(t, "abgleichen", "-bsi", shallow, "-seit", base); code != 2 {
		t.Fatalf("a shallow BSI clone was used: exit %d", code)
	}
}
