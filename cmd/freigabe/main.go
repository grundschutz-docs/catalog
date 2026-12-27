// Command freigabe writes and checks released BSI states in
// conformance/states/freigabe/ (docs/spec/freigabe-v1.md, ADR 0005).
//
//	freigabe erzeugen   -bsi DIR -commit SHA [-ref main]
//	freigabe pruefen
//	freigabe abgleichen -bsi DIR -seit COMMIT [-ref main]
//	freigabe kandidat   -bsi DIR [-ref main] [-stand FILE]
//	freigabe bericht    -alt DIR -neu DIR -body FILE -kommentar FILE [-halt TEXT]
//
// erzeugen replaces the folder with the state of a BSI commit. pruefen checks
// the folder as Git stores it at HEAD, and as it is in the working tree,
// without the BSI repository. abgleichen checks every commit after COMMIT (in
// this repository) that changes the folder or .gitattributes, oldest first,
// with the full history (a merge must not hide a commit); a commit that
// releases a new state is compared with the BSI repository and with the state
// before it, and the newest one must have passed its settle time. kandidat
// prints, as JSON, what the gate decides about the BSI's newest state
// (internal/freigabe.FindCandidate), measured against the released state in
// the folder or in FILE. bericht compares two released-state folders and
// writes the body and the comment of a release pull request.
//
// Run from inside this repository. Exit codes: 0 as expected, 1 problems
// found, 2 usage or setup error.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/grundschutz-docs/catalog/internal/factbook"
	"github.com/grundschutz-docs/catalog/internal/freigabe"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr, time.Now()))
}

// fb1Func computes fb1; a variable so that tests can stand in for the fact book.
var fb1Func freigabe.FB1Func = fb1

func fb1(catalog []byte, namespaces map[string][]byte) (string, error) {
	book, err := factbook.Build(catalog, namespaces)
	if err != nil {
		return "", err
	}
	return book.FB1, nil
}

func run(args []string, stdout, stderr io.Writer, now time.Time) int {
	usage := "usage: freigabe erzeugen -bsi DIR -commit SHA [-ref main] | pruefen | abgleichen -bsi DIR -seit COMMIT [-ref main] | kandidat -bsi DIR [-ref main] [-stand FILE] | bericht -alt DIR -neu DIR -body FILE -kommentar FILE [-halt TEXT]"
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
	stand := fs.String("stand", "", "freigabe.json of the released state (default: the one in the folder)")
	alt := fs.String("alt", "", "folder of the released state")
	neu := fs.String("neu", "", "folder of the new state")
	bodyOut := fs.String("body", "", "file for the pull request body")
	commentOut := fs.String("kommentar", "", "file for the comment with the word diffs")
	halt := fs.String("halt", "", "halts a person accepted by hand, for the body")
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
		f, files, err := freigabe.Build(git, *commit, *ref, fb1Func)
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
		// What Git stores at HEAD is what every reader gets; the working tree is
		// checked as well, so that a local filter or an uncommitted change shows.
		problems, err := checkCommit(freigabe.GitIn(repo), "HEAD")
		if err != nil {
			fmt.Fprintf(stderr, "freigabe: %v\n", err)
			return 2
		}
		for _, p := range freigabe.Check(dir, fb1Func) {
			problems = append(problems, "working tree: "+p)
		}
		return report(stdout, "pruefen", problems)

	case "kandidat":
		if *bsi == "" {
			fmt.Fprintln(stderr, usage)
			return 2
		}
		p := *stand
		if p == "" {
			p = filepath.Join(dir, freigabe.FileName)
		}
		data, err := os.ReadFile(p)
		if err != nil {
			fmt.Fprintf(stderr, "freigabe: %v\n", err)
			return 2
		}
		cur, err := freigabe.Parse(data)
		if err != nil {
			fmt.Fprintf(stderr, "freigabe: %v\n", err)
			return 2
		}
		git := freigabe.GitIn(*bsi)
		if err := notShallow(git); err != nil {
			fmt.Fprintf(stderr, "freigabe: %v\n", err)
			return 2
		}
		k, err := freigabe.FindCandidate(git, cur, *ref, now)
		if err != nil {
			fmt.Fprintf(stderr, "freigabe: %v\n", err)
			return 2
		}
		out, _ := json.MarshalIndent(k, "", "  ")
		fmt.Fprintln(stdout, string(out))
		return 0

	case "bericht":
		if *alt == "" || *neu == "" || *bodyOut == "" || *commentOut == "" {
			fmt.Fprintln(stderr, usage)
			return 2
		}
		oldBook, oldTexts, oldF, err := loadState(*alt)
		if err != nil {
			fmt.Fprintf(stderr, "freigabe: %s: %v\n", *alt, err)
			return 2
		}
		newBook, newTexts, newF, err := loadState(*neu)
		if err != nil {
			fmt.Fprintf(stderr, "freigabe: %s: %v\n", *neu, err)
			return 2
		}
		mapping, err := mappingSection(*alt, *neu)
		if err != nil {
			fmt.Fprintf(stderr, "freigabe: %v\n", err)
			return 2
		}
		r := freigabe.BuildReport(oldBook, newBook, oldTexts, newTexts, oldF, newF, mapping, *halt)
		if err := os.WriteFile(*bodyOut, []byte(r.Body), 0o644); err != nil {
			fmt.Fprintf(stderr, "freigabe: %v\n", err)
			return 2
		}
		if err := os.WriteFile(*commentOut, []byte(r.Comment), 0o644); err != nil {
			fmt.Fprintf(stderr, "freigabe: %v\n", err)
			return 2
		}
		fmt.Fprintf(stdout, "bericht: body %d, comment %d characters\n", len(r.Body), len(r.Comment))
		return 0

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

// checkCommit checks the folder as it is stored at commit c: its content
// (from Git objects, not from the working tree), the Git mode of every file,
// and that no attribute at c can change bytes on checkout.
func checkCommit(git freigabe.Git, c string) ([]string, error) {
	tmp, err := os.MkdirTemp("", "freigabe-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	if err := export(git, c, tmp); err != nil {
		return nil, err
	}
	problems := freigabe.Check(tmp, fb1Func)
	// A path that differs from the folder only in case would replace its files
	// on a case-insensitive file system (macOS, Windows).
	all, err := git("ls-tree", "-r", "-z", "--name-only", c)
	if err != nil {
		return nil, err
	}
	problems = append(problems, freigabe.CheckCase(all)...)
	tree, err := git("ls-tree", "-r", c, "--", freigabe.Dir)
	if err != nil {
		return nil, err
	}
	problems = append(problems, freigabe.CheckModes(lsTreeAsLsFiles(tree))...)
	var paths []string
	for _, line := range strings.Split(strings.TrimRight(string(tree), "\n"), "\n") {
		if _, p, ok := strings.Cut(line, "\t"); ok {
			paths = append(paths, p)
		}
	}
	if len(paths) > 0 {
		attrs, err := git(append([]string{"check-attr", "-z", "--source", c, "text", "eol", "filter", "working-tree-encoding", "ident", "export-subst", "export-ignore", "--"}, paths...)...)
		if err != nil {
			return nil, err
		}
		problems = append(problems, freigabe.CheckAttributes(attrs)...)
	}
	// Attributes on a directory are not inherited by its files in check-attr,
	// but export-ignore on a directory drops it from archive downloads.
	dirs := map[string]bool{}
	for _, p := range paths {
		for d := path.Dir(p); d != "." && d != "/"; d = path.Dir(d) {
			dirs[d] = true
		}
	}
	if len(dirs) > 0 {
		list := make([]string, 0, len(dirs))
		for d := range dirs {
			list = append(list, d)
		}
		sort.Strings(list)
		attrs, err := git(append([]string{"check-attr", "-z", "--source", c, "export-ignore", "export-subst", "--"}, list...)...)
		if err != nil {
			return nil, err
		}
		problems = append(problems, freigabe.CheckAttributes(attrs)...)
	}
	return problems, nil
}

// compare checks every commit in seit..HEAD that changes the folder or
// .gitattributes, oldest first. Every one is checked on its own; one that
// releases a new state is also compared with the BSI repository and with the
// state released before it.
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
	// --full-history: Git would otherwise drop commits whose changes a later
	// commit or a merge undoes, and exactly those must be seen.
	// Merges are included: a merge can change the folder itself.
	// Every .gitattributes counts, not only the one at the top: one in a parent
	// directory of the folder changes its files as well.
	out, err := own("log", "--reverse", "--topo-order", "--full-history", "--format=%H", seit+"..HEAD", "--", freigabe.Dir, ":(glob)**/.gitattributes")
	if err != nil {
		fmt.Fprintf(stderr, "freigabe: %v\n", err)
		return 2
	}
	commits := strings.Fields(string(out))
	if len(commits) == 0 {
		fmt.Fprintln(stdout, "abgleichen: nothing in the folder changed since", seit)
	}
	var prev *freigabe.Freigabe
	var prevData []byte
	if data, err := own("show", seit+":"+jsonPath); err == nil {
		if prev, err = freigabe.Parse(data); err != nil {
			fmt.Fprintf(stderr, "freigabe: state released before %s: %v\n", seit, err)
			return 1
		}
		prevData = data
	}
	seitState, seitData := prev, prevData
	type state struct {
		label string
		f     *freigabe.Freigabe
		prev  *freigabe.Freigabe
	}
	var problems []string
	var states []state
	for _, c := range commits {
		label := c[:12]
		if prev == nil {
			if t, err := own("ls-tree", c, "--", freigabe.Dir); err == nil && len(t) == 0 {
				continue // nothing released yet at this commit (for example .gitattributes before the folder)
			}
		}
		ps, err := checkCommit(own, c)
		if err != nil {
			fmt.Fprintf(stderr, "freigabe: %s: %v\n", label, err)
			return 2
		}
		for _, p := range ps {
			problems = append(problems, label+": "+p)
		}
		data, err := own("show", c+":"+jsonPath)
		if err != nil {
			problems = append(problems, label+": no "+freigabe.FileName)
			continue
		}
		f, err := freigabe.Parse(data)
		if err != nil {
			problems = append(problems, label+": "+err.Error())
			continue
		}
		if prev != nil && bytes.Equal(data, prevData) {
			continue // the same released state; its files were checked above
		}
		states = append(states, state{label, f, prev})
		prev, prevData = f, data
	}
	for i, st := range states {
		newest := i == len(states)-1
		for _, p := range freigabe.Compare(bsi, st.f, ref, st.prev, newest, now) {
			problems = append(problems, st.label+": "+p)
		}
		fmt.Fprintf(stdout, "abgleichen: %s releases BSI %s (%s)\n", st.label, st.f.BSICommit[:12], st.f.BSIDatum)
	}
	// Whatever the history looks like, the end state counts: HEAD as a whole is
	// checked and, if it differs from the state at seit, compared with the BSI.
	head, err := checkCommit(own, "HEAD")
	if err != nil {
		fmt.Fprintf(stderr, "freigabe: HEAD: %v\n", err)
		return 2
	}
	for _, p := range head {
		problems = append(problems, "HEAD: "+p)
	}
	if data, err := own("show", "HEAD:"+jsonPath); err == nil && !bytes.Equal(data, seitData) {
		if f, err := freigabe.Parse(data); err != nil {
			problems = append(problems, "HEAD: "+err.Error())
		} else {
			for _, p := range freigabe.Compare(bsi, f, ref, seitState, true, now) {
				problems = append(problems, "HEAD: "+p)
			}
		}
	}
	return report(stdout, "abgleichen", problems)
}

// loadState reads a released-state folder: it must pass Check, and its fact
// book and texts are built from its files.
func loadState(dir string) ([]freigabe.Entry, map[string]map[string]string, *freigabe.Freigabe, error) {
	if p := freigabe.Check(dir, fb1Func); len(p) > 0 {
		return nil, nil, nil, fmt.Errorf("not a valid released state: %s", strings.Join(p, "; "))
	}
	data, err := os.ReadFile(filepath.Join(dir, freigabe.FileName))
	if err != nil {
		return nil, nil, nil, err
	}
	f, err := freigabe.Parse(data)
	if err != nil {
		return nil, nil, nil, err
	}
	catalog, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(freigabe.CatalogPath)))
	if err != nil {
		return nil, nil, nil, err
	}
	ns := map[string][]byte{}
	for _, d := range f.Dateien {
		if name, ok := strings.CutPrefix(d.Pfad, freigabe.NamespaceDir+"/"); ok {
			if ns[name], err = os.ReadFile(filepath.Join(dir, filepath.FromSlash(d.Pfad))); err != nil {
				return nil, nil, nil, err
			}
		}
	}
	book, err := factbook.Build(catalog, ns)
	if err != nil {
		return nil, nil, nil, err
	}
	entries := make([]freigabe.Entry, len(book.Entries))
	for i, e := range book.Entries {
		entries[i] = e
	}
	texts, err := freigabe.CatalogTexts(catalog)
	if err != nil {
		return nil, nil, nil, err
	}
	return entries, texts, f, nil
}

// mappingSection compares the mapping files of two released-state folders.
func mappingSection(alt, neu string) (string, error) {
	var data [4][]byte
	for i, p := range []string{freigabe.MappingPath, freigabe.CatalogPath} {
		for j, dir := range []string{alt, neu} {
			b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(p)))
			if err != nil {
				return "", err
			}
			data[2*i+j] = b
		}
	}
	return freigabe.MappingSection(data[0], data[1], data[2], data[3])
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
