// Command manifest builds and verifies a release of fact books (ADR 0003).
//
//	manifest build  -in DIR -out DIR -version vX.Y.Z -repo-commit SHA -bsi-head SHA \
//	                -reader-go TREE -reader-python TREE [-extra FILE ...]
//	manifest verify -dir DIR [-vectors FILE] [-version V] [-repo-commit SHA] [-bsi-head SHA]
//	manifest check-version -version vX.Y.Z -tags FILE -changelog FILE
//
// verify needs nothing but the release: it recomputes fb1 from every fact book with its
// own code. Exit codes: 0 fine, 1 a check failed, 2 usage or input error.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
	"unicode"

	"github.com/grundschutz-docs/catalog/internal/manifest"
)

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

type multi []string

func (m *multi) String() string     { return strings.Join(*m, ",") }
func (m *multi) Set(v string) error { *m = append(*m, v); return nil }

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "usage: manifest build|verify|check-version ...")
		return 2
	}
	fs := flag.NewFlagSet(args[0], flag.ContinueOnError)
	fs.SetOutput(stderr)
	switch args[0] {
	case "build":
		in := fs.String("in", "", "directory with states.tsv and <commit>.jsonl")
		out := fs.String("out", "", "release directory to write")
		version := fs.String("version", "", "release version vX.Y.Z")
		repo := fs.String("repo-commit", "", "commit of this repository")
		head := fs.String("bsi-head", "", "BSI commit up to which states were read")
		rgo := fs.String("reader-go", "", "git tree id of internal/factbook")
		rpy := fs.String("reader-python", "", "git tree id of python/factbook")
		var extra multi
		fs.Var(&extra, "extra", "file to include as it is (repeatable)")
		if fs.Parse(args[1:]) != nil || fs.NArg() > 0 || *in == "" || *out == "" {
			fmt.Fprintln(stderr, "manifest build: -in and -out are required")
			return 2
		}
		m, err := manifest.Build(*in, *out, manifest.Input{
			Version: *version, Specification: manifest.Specification, RepositoryCommit: *repo, BSIHead: *head,
			Readers:    manifest.Readers{Go: *rgo, Python: *rpy, Agreed: true},
			ExtraFiles: extra,
		})
		if err != nil {
			fmt.Fprintf(stderr, "manifest build: %s\n", safe(err.Error()))
			return 2
		}
		fmt.Fprintf(stdout, "manifest build: %d states, %d other files\n", len(m.States), len(m.Files))
		return 0
	case "verify":
		dir := fs.String("dir", "", "release directory")
		vec := fs.String("vectors", "", "conformance/states/factbook-vectors (optional)")
		wantVersion := fs.String("version", "", "expected version (optional)")
		wantRepo := fs.String("repo-commit", "", "expected commit of this repository (optional)")
		wantHead := fs.String("bsi-head", "", "expected BSI head (optional)")
		if fs.Parse(args[1:]) != nil || fs.NArg() > 0 || *dir == "" {
			fmt.Fprintln(stderr, "manifest verify: -dir is required")
			return 2
		}
		var vr io.Reader
		if *vec != "" {
			f, err := os.Open(*vec)
			if err != nil {
				fmt.Fprintf(stderr, "manifest verify: %s\n", safe(err.Error()))
				return 2
			}
			defer f.Close()
			vr = f
		}
		problems, err := manifest.Verify(*dir, vr, manifest.Expect{Version: *wantVersion, RepositoryCommit: *wantRepo, BSIHead: *wantHead})
		if err != nil {
			fmt.Fprintf(stderr, "manifest verify: %s\n", safe(err.Error()))
			return 2
		}
		for _, p := range problems {
			fmt.Fprintf(stdout, "  ! %s\n", safe(p))
		}
		if len(problems) > 0 {
			fmt.Fprintf(stdout, "manifest verify: %d problem(s)\n", len(problems))
			return 1
		}
		fmt.Fprintln(stdout, "manifest verify: every file, checksum and fb1 matches")
		return 0
	case "check-version":
		version := fs.String("version", "", "release version vX.Y.Z")
		tagsPath := fs.String("tags", "", "file with the existing tags, one per line")
		changelog := fs.String("changelog", "", "CHANGELOG.md")
		if fs.Parse(args[1:]) != nil || fs.NArg() > 0 || *version == "" || *tagsPath == "" || *changelog == "" {
			fmt.Fprintln(stderr, "manifest check-version: -version, -tags and -changelog are required")
			return 2
		}
		tags, err := readLines(*tagsPath)
		if err != nil {
			fmt.Fprintf(stderr, "manifest check-version: %s\n", safe(err.Error()))
			return 2
		}
		last := manifest.LastVersion(tags)
		for _, t := range tags {
			if t == *version || strings.HasPrefix(t, *version+"+") {
				fmt.Fprintf(stdout, "check-version: tag %s exists already\n", safe(t))
				return 1
			}
		}
		if !manifest.Greater(*version, last) {
			fmt.Fprintf(stdout, "check-version: %s is not greater than the last version %q\n", safe(*version), last)
			return 1
		}
		cl, err := os.ReadFile(*changelog)
		if err != nil {
			fmt.Fprintf(stderr, "manifest check-version: %s\n", safe(err.Error()))
			return 2
		}
		head := regexp.MustCompile(`(?m)^## \[` + regexp.QuoteMeta(strings.TrimPrefix(*version, "v")) + `\] - [0-9]{4}-[0-9]{2}-[0-9]{2}$`)
		if !head.Match(cl) {
			fmt.Fprintf(stdout, "check-version: CHANGELOG.md has no section \"## [%s] - YYYY-MM-DD\"\n", strings.TrimPrefix(safe(*version), "v"))
			return 1
		}
		fmt.Fprintf(stdout, "check-version: %s follows %q and has a changelog section\n", safe(*version), last)
		return 0
	}
	fmt.Fprintf(stderr, "manifest: unknown command %s\n", safe(args[0]))
	return 2
}

func readLines(path string) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if s := strings.TrimSpace(sc.Text()); s != "" {
			out = append(out, s)
		}
	}
	return out, sc.Err()
}

// safe shows control and format characters as \uXXXX.
func safe(s string) string {
	var b strings.Builder
	for _, r := range s {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || r == '\u2028' || r == '\u2029' {
			fmt.Fprintf(&b, `\u%04x`, r)
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}
