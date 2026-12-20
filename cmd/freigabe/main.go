// Command freigabe writes and checks released BSI states in
// conformance/states/freigabe/ (docs/spec/freigabe-v1.md, ADR 0005).
//
//	freigabe erzeugen   -bsi DIR -commit SHA [-ref main]
//	freigabe pruefen
//	freigabe abgleichen -bsi DIR -seit COMMIT [-ref main]
//
// erzeugen replaces the folder with the state of a BSI commit. pruefen checks
// the folder in the working tree without the BSI repository. abgleichen
// checks every commit after COMMIT (in this repository) that changes
// freigabe.json against the BSI repository, oldest first; the newest one must
// have passed its settle time.
//
// Run from inside this repository. Exit codes: 0 as expected, 1 problems
// found, 2 usage or setup error.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"github.com/grundschutz-docs/catalog/internal/factbook"
	"github.com/grundschutz-docs/catalog/internal/freigabe"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr, time.Now()))
}

func fb1(catalog []byte, namespaces map[string][]byte) (string, error) {
	book, err := factbook.Build(catalog, namespaces)
	if err != nil {
		return "", err
	}
	return book.FB1, nil
}

func run(args []string, stdout, stderr io.Writer, now time.Time) int {
	usage := "usage: freigabe erzeugen -bsi DIR -commit SHA [-ref main] | pruefen | abgleichen -bsi DIR -seit COMMIT [-ref main]"
	if len(args) == 0 {
		fmt.Fprintln(stderr, usage)
		return 2
	}
	cmd := args[0]
	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	fs.SetOutput(stderr)
	bsi := fs.String("bsi", "", "full clone of the BSI repository")
	commit := fs.String("commit", "", "BSI commit to release")
	ref := fs.String("ref", "main", "the BSI's main branch in the clone")
	seit := fs.String("seit", "", "commit of this repository after which released states are compared")
	if err := fs.Parse(args[1:]); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "freigabe: unexpected argument %q\n", fs.Arg(0))
		return 2
	}
	top, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		fmt.Fprintln(stderr, "freigabe: run inside the repository")
		return 2
	}
	repo := strings.TrimSpace(string(top))
	dir := filepath.Join(repo, filepath.FromSlash(freigabe.Dir))

	switch cmd {
	case "erzeugen":
		if *bsi == "" || *commit == "" {
			fmt.Fprintln(stderr, usage)
			return 2
		}
		git := freigabe.GitIn(*bsi)
		if err := notShallow(git); err != nil {
			fmt.Fprintf(stderr, "freigabe: %v\n", err)
			return 2
		}
		f, files, err := freigabe.Build(git, *commit, *ref, fb1)
		if err != nil {
			fmt.Fprintf(stderr, "freigabe: %v\n", err)
			return 1
		}
		if err := freigabe.Write(dir, f, files); err != nil {
			fmt.Fprintf(stderr, "freigabe: %v\n", err)
			return 2
		}
		fmt.Fprintf(stdout, "released %s (%s, %d files, %s, ruhefrist_erfuellt %v)\n", f.BSICommit, f.BSIDatum, len(f.Dateien), f.FB1, f.RuhefristErfuellt)
		return 0

	case "pruefen":
		problems := freigabe.Check(dir, fb1)
		modes, err := freigabe.GitIn(repo)("ls-files", "-s", "--", freigabe.Dir)
		if err != nil {
			fmt.Fprintf(stderr, "freigabe: %v\n", err)
			return 2
		}
		problems = append(problems, freigabe.CheckModes(modes)...)
		return report(stdout, "pruefen", problems)

	case "abgleichen":
		if *bsi == "" || *seit == "" {
			fmt.Fprintln(stderr, usage)
			return 2
		}
		return compare(repo, *bsi, *ref, *seit, now, stdout, stderr)
	}
	fmt.Fprintln(stderr, usage)
	return 2
}

func notShallow(git freigabe.Git) error {
	out, err := git("rev-parse", "--is-shallow-repository")
	if err != nil {
		return err
	}
	if strings.TrimSpace(string(out)) == "true" {
		return errors.New("shallow clone: the history needed for the checks is missing")
	}
	return nil
}

// compare checks every commit in seit..HEAD that changes freigabe.json,
// oldest first, against the BSI repository and against the state released
// before it.
func compare(repo, bsiDir, ref, seit string, now time.Time, stdout, stderr io.Writer) int {
	own := freigabe.GitIn(repo)
	bsi := freigabe.GitIn(bsiDir)
	for _, g := range []freigabe.Git{own, bsi} {
		if err := notShallow(g); err != nil {
			fmt.Fprintf(stderr, "freigabe: %v\n", err)
			return 2
		}
	}
	jsonPath := freigabe.Dir + "/" + freigabe.FileName
	out, err := own("log", "--reverse", "--format=%H", seit+"..HEAD", "--", jsonPath)
	if err != nil {
		fmt.Fprintf(stderr, "freigabe: %v\n", err)
		return 2
	}
	commits := strings.Fields(string(out))
	if len(commits) == 0 {
		fmt.Fprintln(stdout, "abgleichen: no released state changed since", seit)
		return 0
	}
	var prev *freigabe.Freigabe
	if data, err := own("show", seit+":"+jsonPath); err == nil {
		if prev, err = freigabe.Parse(data); err != nil {
			fmt.Fprintf(stderr, "freigabe: state released before %s: %v\n", seit, err)
			return 1
		}
	}
	var problems []string
	for i, c := range commits {
		tmp, err := os.MkdirTemp("", "freigabe-")
		if err != nil {
			fmt.Fprintf(stderr, "freigabe: %v\n", err)
			return 2
		}
		defer os.RemoveAll(tmp)
		if err := export(own, c, tmp); err != nil {
			fmt.Fprintf(stderr, "freigabe: %v\n", err)
			return 2
		}
		label := c[:12]
		for _, p := range freigabe.Check(tmp, fb1) {
			problems = append(problems, label+": "+p)
		}
		modes, err := own("ls-tree", "-r", c, "--", freigabe.Dir)
		if err != nil {
			fmt.Fprintf(stderr, "freigabe: %v\n", err)
			return 2
		}
		for _, p := range freigabe.CheckModes(lsTreeAsLsFiles(modes)) {
			problems = append(problems, label+": "+p)
		}
		data, err := os.ReadFile(filepath.Join(tmp, freigabe.FileName))
		if err != nil {
			problems = append(problems, label+": "+err.Error())
			continue
		}
		f, err := freigabe.Parse(data)
		if err != nil {
			problems = append(problems, label+": "+err.Error())
			continue
		}
		newest := i == len(commits)-1
		for _, p := range freigabe.Compare(bsi, f, ref, prev, newest, now) {
			problems = append(problems, label+": "+p)
		}
		fmt.Fprintf(stdout, "abgleichen: %s releases BSI %s (%s)\n", label, f.BSICommit[:12], f.BSIDatum)
		prev = f
	}
	return report(stdout, "abgleichen", problems)
}

// export writes the folder as it is at commit c into dir, file by file from
// Git objects, so that nothing of the working tree is read.
func export(git freigabe.Git, c, dir string) error {
	out, err := git("ls-tree", "-r", "-z", c, "--", freigabe.Dir)
	if err != nil {
		return err
	}
	for _, rec := range strings.Split(string(out), "\x00") {
		if rec == "" {
			continue
		}
		meta, p, ok := strings.Cut(rec, "\t")
		f := strings.Fields(meta)
		if !ok || len(f) != 3 {
			return fmt.Errorf("unexpected ls-tree line %q", rec)
		}
		rel, ok := strings.CutPrefix(p, freigabe.Dir+"/")
		if !ok || strings.Contains(rel, "..") {
			return fmt.Errorf("unexpected path %q", p)
		}
		if f[1] != "blob" {
			return fmt.Errorf("%s at %s is a %s", p, c, f[1])
		}
		if f[0] == "120000" {
			// Written as a link, so that Check reports it like one in the working tree.
			target, err := git("cat-file", "blob", f[2])
			if err != nil {
				return err
			}
			full := filepath.Join(dir, filepath.FromSlash(rel))
			if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
				return err
			}
			if err := os.Symlink(string(target), full); err != nil {
				return err
			}
			continue
		}
		b, err := git("cat-file", "blob", f[2])
		if err != nil {
			return err
		}
		full := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(full, b, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// lsTreeAsLsFiles turns "mode type blob\tpath" into "mode blob 0\tpath".
func lsTreeAsLsFiles(out []byte) []byte {
	var b strings.Builder
	for _, line := range strings.Split(strings.TrimRight(string(out), "\n"), "\n") {
		meta, p, ok := strings.Cut(line, "\t")
		f := strings.Fields(meta)
		if !ok || len(f) != 3 {
			continue
		}
		fmt.Fprintf(&b, "%s %s 0\t%s\n", f[0], f[2], p)
	}
	return []byte(b.String())
}

func report(w io.Writer, what string, problems []string) int {
	if len(problems) == 0 {
		fmt.Fprintf(w, "%s: as expected\n", what)
		return 0
	}
	for _, p := range problems {
		fmt.Fprintf(w, "  ! %s\n", safe(p))
	}
	fmt.Fprintf(w, "%s: %d problem(s)\n", what, len(problems))
	return 1
}

// safe shows control and format characters as \uXXXX, so that a file name
// from the BSI cannot change what the report looks like (as in formguard).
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
