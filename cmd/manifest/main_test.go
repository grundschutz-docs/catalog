package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const fixture = "../../internal/manifest/testdata/"

var (
	state   = strings.Repeat("ab", 20)
	repo    = strings.Repeat("cd", 20)
	bsiHead = strings.Repeat("ef", 20)
)

func write(t *testing.T, path, content string) string {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// command runs manifest and returns its exit code and output.
func command(args ...string) (int, string, string) {
	var out, errb bytes.Buffer
	code := run(args, &out, &errb)
	return code, out.String(), errb.String()
}

// release builds a release as the release workflow does and returns its folder.
func release(t *testing.T) string {
	t.Helper()
	in, extra, out := t.TempDir(), t.TempDir(), filepath.Join(t.TempDir(), "release")
	write(t, filepath.Join(in, state+".jsonl"), read(t, fixture+"fixture.jsonl"))
	write(t, filepath.Join(in, "states.tsv"), state+" 2026-12-18 "+strings.TrimSpace(read(t, fixture+"fixture.fb1"))+"\n")
	code, stdout, stderr := command("build", "-in", in, "-out", out, "-version", "v0.2.0", "-repo-commit", repo,
		"-bsi-head", bsiHead, "-reader-go", "g", "-reader-python", "p",
		"-extra", write(t, filepath.Join(extra, "NOTICE"), "notice\n"),
		"-extra", write(t, filepath.Join(extra, "CC-BY-SA-4.0.txt"), "licence\n"))
	if code != 0 || !strings.Contains(stdout, "1 states, 2 other files") {
		t.Fatalf("build: exit %d, %q, %q", code, stdout, stderr)
	}
	return out
}

func TestBuildThenVerify(t *testing.T) {
	dir := release(t)
	code, stdout, stderr := command("verify", "-dir", dir, "-version", "v0.2.0", "-repo-commit", repo, "-bsi-head", bsiHead)
	if code != 0 || !strings.Contains(stdout, "every file, checksum and fb1 matches") {
		t.Fatalf("exit %d, %q, %q", code, stdout, stderr)
	}
}

// Each expectation must reach the check: a flag that is read but not passed on
// would let the release workflow publish a release of another commit.
func TestVerifyReportsEveryUnmetExpectation(t *testing.T) {
	dir := release(t)
	other := strings.Repeat("12", 20)
	vectors := write(t, filepath.Join(t.TempDir(), "vectors"), other+" fb1:"+strings.Repeat("0", 64)+" "+strings.Repeat("0", 64)+"\n")
	for _, args := range [][]string{
		{"-version", "v0.3.0"}, {"-repo-commit", other}, {"-bsi-head", other}, {"-vectors", vectors},
	} {
		code, stdout, stderr := command(append([]string{"verify", "-dir", dir}, args...)...)
		if code != 1 || !strings.Contains(stdout, "  ! ") || !strings.Contains(stdout, "problem(s)") {
			t.Errorf("%v: exit %d, %q, %q", args, code, stdout, stderr)
		}
	}
}

func TestVerifyFindsAChangedFile(t *testing.T) {
	dir := release(t)
	write(t, filepath.Join(dir, "NOTICE"), "changed\n")
	if code, stdout, _ := command("verify", "-dir", dir); code != 1 || !strings.Contains(stdout, "NOTICE") {
		t.Fatalf("exit %d, %q", code, stdout)
	}
}

func TestCheckVersion(t *testing.T) {
	dir := t.TempDir()
	changelog := write(t, filepath.Join(dir, "CHANGELOG.md"),
		"# Changelog\n\n## [Unreleased]\n\n## [0.10.0] - 2026-12-28\n\n## [0.9.0]\n\n## [0.2.0] - 2026-12-27\n\n## [0.1.0] - 2026-12-19\n")
	tags := func(s string) string { return write(t, filepath.Join(t.TempDir(), "tags"), s) }
	for _, c := range []struct {
		name, version, tags string
		code                int
		want                string
	}{
		{"next version", "v0.2.0", "v0.1.0\n", 0, `follows "v0.1.0"`},
		{"numbers, not text", "v0.10.0", "v0.1.0\nv0.2.0\n", 0, `follows "v0.2.0"`},
		{"first release", "v0.1.0", "", 0, "has a changelog section"},
		{"tag exists", "v0.1.0", "v0.1.0\n", 1, "exists already"},
		{"tag with build metadata exists", "v0.2.0", "v0.1.0\nv0.2.0+1\n", 1, "exists already"},
		{"older than the last", "v0.2.0", "v0.10.0\n", 1, "is not greater"},
		{"not a version", "0.2.0", "v0.1.0\n", 1, "is not greater"},
		{"no section", "v0.3.0", "v0.1.0\n", 1, "has no section"},
		{"section without a date", "v0.9.0", "v0.1.0\n", 1, "has no section"},
	} {
		code, stdout, stderr := command("check-version", "-version", c.version, "-tags", tags(c.tags), "-changelog", changelog)
		if code != c.code || !strings.Contains(stdout, c.want) {
			t.Errorf("%s: exit %d, %q, %q", c.name, code, stdout, stderr)
		}
	}
}

// Exit code 2, never 0 or 1: a wrong call must not look like a result.
func TestUsageAndInputErrors(t *testing.T) {
	dir := release(t)
	missing := filepath.Join(t.TempDir(), "missing")
	empty := write(t, filepath.Join(t.TempDir(), "empty"), "")
	for _, args := range [][]string{
		{}, {"publish"},
		{"build"}, {"build", "-in", missing, "-out", missing}, {"build", "-unknown"},
		{"verify"}, {"verify", "-dir", dir, "extra"}, {"verify", "-dir", missing}, {"verify", "-dir", dir, "-vectors", missing},
		{"check-version", "-version", "v0.2.0"},
		{"check-version", "-version", "v0.2.0", "-tags", missing, "-changelog", empty},
		{"check-version", "-version", "v0.2.0", "-tags", empty, "-changelog", missing},
	} {
		if code, stdout, stderr := command(args...); code != 2 || stderr == "" {
			t.Errorf("%v: exit %d, %q, %q", args, code, stdout, stderr)
		}
	}
}

func TestSafe(t *testing.T) {
	if got := safe("a\x1b[2J\u202eb\u2028ü"); got != `a\u001b[2J\u202eb\u2028ü` {
		t.Errorf("got %q", got)
	}
}
