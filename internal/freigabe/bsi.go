package freigabe

import (
	"bytes"
	"errors"
	"fmt"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Git runs git with the given arguments in one repository and returns its
// standard output. An exit status other than 0 is an error of type
// *exec.ExitError (wrapped).
type Git func(args ...string) ([]byte, error)

// GitIn returns a Git for the repository in dir.
func GitIn(dir string) Git {
	return func(args ...string) ([]byte, error) {
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err != nil {
			return out, fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
		}
		return out, nil
	}
}

// isAncestor tells whether a is an ancestor of (or equal to) b.
func isAncestor(git Git, a, b string) (bool, error) {
	_, err := git("merge-base", "--is-ancestor", a, b)
	var exit *exec.ExitError
	switch {
	case err == nil:
		return true, nil
	case errors.As(err, &exit) && exit.ExitCode() == 1:
		return false, nil
	}
	return false, err
}

// entry is one line of git ls-tree.
type entry struct{ mode, kind, blob, pfad string }

// tree lists the inputs in the tree of commit: the catalog, the mapping file
// and every entry of the namespace directory. A link, submodule or directory
// among them, a name that is not an input name, or more than MaxFiles
// entries is an error: nothing is guessed.
func tree(git Git, commit string) ([]entry, error) {
	var out []entry
	for _, args := range [][]string{
		{"ls-tree", "-z", commit, "--", CatalogPath, MappingPath},
		{"ls-tree", "-z", commit, "--", NamespaceDir + "/"},
	} {
		raw, err := git(args...)
		if err != nil {
			return nil, err
		}
		for _, rec := range strings.Split(string(raw), "\x00") {
			if rec == "" {
				continue
			}
			meta, pfad, ok := strings.Cut(rec, "\t")
			f := strings.Fields(meta)
			if !ok || len(f) != 3 {
				return nil, fmt.Errorf("unexpected ls-tree line %q", rec)
			}
			out = append(out, entry{mode: f[0], kind: f[1], blob: f[2], pfad: pfad})
		}
	}
	if len(out) > MaxFiles {
		return nil, fmt.Errorf("%d inputs at %s, at most %d", len(out), commit, MaxFiles)
	}
	have := map[string]bool{}
	for _, e := range out {
		if e.mode != "100644" || e.kind != "blob" {
			return nil, fmt.Errorf("%s at %s: mode %s %s, only regular files (100644) are released", e.pfad, commit, e.mode, e.kind)
		}
		if !ValidPath(e.pfad) {
			return nil, fmt.Errorf("%q at %s is not a valid input name", e.pfad, commit)
		}
		have[e.pfad] = true
	}
	if !have[CatalogPath] || !have[MappingPath] {
		return nil, fmt.Errorf("catalog or mapping file missing at %s", commit)
	}
	return out, nil
}

// Facts are what the BSI's history says about a commit (specification,
// sections 3 and 4).
type Facts struct {
	Datum    string  // committer date, %cI
	Time     int64   // committer time, Unix seconds
	Stunden  int     // ruhefrist_stunden for this commit, RuhefristFuer(Time)
	Erfuellt bool    // ruhefrist_erfuellt
	Durch    *string // abgeloest_durch
	Minuten  *int    // abgeloest_nach_minuten
}

// HistoryFacts reads the facts about commit from the BSI repository, with
// ref as the BSI's main.
func HistoryFacts(git Git, commit, ref string) (Facts, error) {
	var f Facts
	out, err := git("log", "-1", "--format=%cI%x00%ct", commit)
	if err != nil {
		return f, err
	}
	datum, ct, _ := strings.Cut(strings.TrimSpace(string(out)), "\x00")
	f.Datum = datum
	if f.Time, err = strconv.ParseInt(ct, 10, 64); err != nil {
		return f, fmt.Errorf("committer time of %s: %w", commit, err)
	}
	f.Stunden = RuhefristFuer(time.Unix(f.Time, 0))
	args := append([]string{"log", "--reverse", "--ancestry-path", "--full-history", "--no-merges", "--format=%H %ct", commit + ".." + ref, "--"}, Inputs...)
	out, err = git(args...)
	if err != nil {
		return f, err
	}
	first, _, _ := strings.Cut(strings.TrimSpace(string(out)), "\n")
	if first == "" {
		f.Erfuellt = true
		return f, nil
	}
	next, nt, _ := strings.Cut(first, " ")
	t, err := strconv.ParseInt(nt, 10, 64)
	if err != nil {
		return f, fmt.Errorf("committer time of %s: %w", next, err)
	}
	d := t - f.Time
	if d >= int64(f.Stunden)*3600 {
		f.Erfuellt = true
		return f, nil
	}
	if d < 0 {
		d = 0 // committer clocks are not ordered; the next change came at the same time
	}
	m := int(d / 60)
	f.Durch, f.Minuten = &next, &m
	return f, nil
}

// Build reads a released state of commit from the BSI repository: the input
// files and freigabe.json for them. ref is the BSI's main.
func Build(git Git, commit, ref string, fb1 FB1Func) (*Freigabe, map[string][]byte, error) {
	full, err := git("rev-parse", "--verify", commit+"^{commit}")
	if err != nil {
		return nil, nil, err
	}
	commit = strings.TrimSpace(string(full))
	if ok, err := isAncestor(git, commit, ref); err != nil {
		return nil, nil, err
	} else if !ok {
		return nil, nil, fmt.Errorf("%s is not reachable from %s", commit, ref)
	}
	entries, err := tree(git, commit)
	if err != nil {
		return nil, nil, err
	}
	files := map[string][]byte{}
	ns := map[string][]byte{}
	f := &Freigabe{
		Format: Format, BSIRepository: Repository, BSICommit: commit,
		Urheber: Urheber, Lizenz: Lizenz, LizenzURL: LizenzURL,
	}
	for _, e := range entries {
		size, err := git("cat-file", "-s", e.blob)
		if err != nil {
			return nil, nil, err
		}
		n, err := strconv.ParseInt(strings.TrimSpace(string(size)), 10, 64)
		if err != nil || n > limit(e.pfad) {
			return nil, nil, fmt.Errorf("%s: size %s, at most %d", e.pfad, strings.TrimSpace(string(size)), limit(e.pfad))
		}
		b, err := git("cat-file", "blob", e.blob)
		if err != nil {
			return nil, nil, err
		}
		if BlobID(b) != e.blob {
			return nil, nil, fmt.Errorf("%s: content does not match blob %s", e.pfad, e.blob)
		}
		files[e.pfad] = b
		f.Dateien = append(f.Dateien, Datei{Pfad: e.pfad, Groesse: int64(len(b)), Blob: e.blob, SHA256: SHA256(b)})
		if name, ok := strings.CutPrefix(e.pfad, NamespaceDir+"/"); ok {
			ns[name] = b
		}
	}
	sortDateien(f.Dateien)
	facts, err := HistoryFacts(git, commit, ref)
	if err != nil {
		return nil, nil, err
	}
	f.BSIDatum, f.RuhefristStunden = facts.Datum, facts.Stunden
	f.RuhefristErfuellt, f.AbgeloestDurch, f.AbgeloestNachMinuten = facts.Erfuellt, facts.Durch, facts.Minuten
	if f.FB1, err = fb1(files[CatalogPath], ns); err != nil {
		return nil, nil, fmt.Errorf("fact book of %s: %w", commit, err)
	}
	return f, files, nil
}

// Compare checks a released state against the BSI repository
// (specification, section 5, second part). prev is the state released
// before it, or nil. newest marks the state that would be released as new
// now: it must have passed its settle time at the time now.
func Compare(git Git, f *Freigabe, ref string, prev *Freigabe, newest bool, now time.Time) []string {
	var problems []string
	add := func(format string, a ...any) { problems = append(problems, fmt.Sprintf(format, a...)) }

	kind, err := git("cat-file", "-t", f.BSICommit)
	if err != nil || strings.TrimSpace(string(kind)) != "commit" {
		return []string{fmt.Sprintf("bsi_commit %s is not a commit in the BSI repository", f.BSICommit)}
	}
	if ok, err := isAncestor(git, f.BSICommit, ref); err != nil {
		return []string{err.Error()}
	} else if !ok {
		add("bsi_commit %s is not reachable from the BSI's %s (a commit from a fork?)", f.BSICommit, ref)
	}
	if prev != nil {
		ok, err := isAncestor(git, prev.BSICommit, f.BSICommit)
		switch {
		case err != nil:
			add("%v", err)
		case !ok || prev.BSICommit == f.BSICommit:
			add("bsi_commit %s does not come after the state released before, %s", f.BSICommit, prev.BSICommit)
		}
	}

	entries, err := tree(git, f.BSICommit)
	if err != nil {
		add("%v", err)
	} else {
		want := map[string]string{}
		for _, e := range entries {
			want[e.pfad] = e.blob
		}
		got := map[string]string{}
		for _, d := range f.Dateien {
			got[d.Pfad] = d.Blob
		}
		for _, p := range sortedKeys(want) {
			b := want[p]
			if g, ok := got[p]; !ok {
				add("%s is an input at %s but not released", p, f.BSICommit)
			} else if g != b {
				add("%s: blob %s, the BSI has %s", p, g, b)
			}
		}
		for _, p := range sortedKeys(got) {
			if _, ok := want[p]; !ok {
				add("%s is released but not an input at %s", p, f.BSICommit)
			}
		}
	}

	facts, err := HistoryFacts(git, f.BSICommit, ref)
	if err != nil {
		add("%v", err)
		return problems
	}
	if facts.Datum != f.BSIDatum {
		add("bsi_datum %s, the BSI has %s", f.BSIDatum, facts.Datum)
	}
	if facts.Stunden != f.RuhefristStunden {
		add("ruhefrist_stunden %d, the BSI commit's date %s calls for %d", f.RuhefristStunden, facts.Datum, facts.Stunden)
	}
	if facts.Erfuellt != f.RuhefristErfuellt || !equalPtr(facts.Durch, f.AbgeloestDurch) || !equalPtr(facts.Minuten, f.AbgeloestNachMinuten) {
		add("settle time fields do not match the BSI's history (expected ruhefrist_erfuellt %v, abgeloest_durch %s, abgeloest_nach_minuten %s)",
			facts.Erfuellt, show(facts.Durch), show(facts.Minuten))
	}
	if newest {
		if !f.RuhefristErfuellt {
			add("the newest released state must have ruhefrist_erfuellt true")
		}
		if age := now.Unix() - facts.Time; age < int64(facts.Stunden)*3600 {
			add("the settle time of %d hours has not passed yet (%d minutes since the BSI commit)", facts.Stunden, age/60)
		}
		// The settle time fields see commits, not merges. On the BSI's main a
		// state also ends when a merge changes the inputs: two merges in a row.
		next, t, err := nextMainChange(git, f.BSICommit, ref)
		switch {
		case err != nil:
			add("%v", err)
		case next != "" && t-facts.Time < int64(facts.Stunden)*3600:
			add("on the BSI's %s, %s changed the inputs %d minutes after %s, within the settle time of %d hours",
				ref, short(next), max(t-facts.Time, 0)/60, short(f.BSICommit), facts.Stunden)
		}
	}
	return problems
}

// nextMainChange is the first commit on the first-parent line of ref after
// commit whose inputs differ from those of commit, with its committer time,
// or "" if there is none. A merge that only brings the same inputs onto main
// (as the BSI's merge of a released branch commit does) is not a change.
//
// The commits are listed without a path filter and compared by inputKey:
// with a path filter, Git's history simplification drops a merge that equals
// one of its parents, even with --full-history (measured with git 2.54).
func nextMainChange(git Git, commit, ref string) (string, int64, error) {
	// The commits on the first-parent line of ref that descend from commit.
	// --first-parent and --ancestry-path together are not enough: Git then
	// takes a merge as a descendant only if commit is its direct parent, and a
	// released branch commit followed by more commits on its branch would get
	// no check at all (found in review; 7 of the 20 recorded states are such
	// commits). So the two lists are intersected.
	desc, err := git("rev-list", "--ancestry-path", commit+".."+ref)
	if err != nil {
		return "", 0, err
	}
	isDesc := map[string]bool{}
	for _, c := range strings.Fields(string(desc)) {
		isDesc[c] = true
	}
	out, err := git("log", "--reverse", "--first-parent", "--format=%H %ct", commit+".."+ref)
	if err != nil {
		return "", 0, err
	}
	base, err := inputKey(git, commit)
	if err != nil {
		return "", 0, err
	}
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if line == "" {
			continue
		}
		c, ct, _ := strings.Cut(line, " ")
		if !isDesc[c] {
			continue // on main before the merge that brought commit in
		}
		k, err := inputKey(git, c)
		if err != nil {
			return "", 0, err
		}
		if k != base {
			t, err := strconv.ParseInt(ct, 10, 64)
			if err != nil {
				return "", 0, fmt.Errorf("committer time of %s: %w", c, err)
			}
			return c, t, nil
		}
	}
	return "", 0, nil
}

// inputKey identifies the inputs of commit: mode and object of the catalog,
// the mapping file and the namespace directory as a whole. Two commits with
// the same key have byte for byte the same inputs. Unlike tree, it does not
// judge the entries, so it can be asked of any commit in the history.
func inputKey(git Git, commit string) (string, error) {
	out, err := git(append([]string{"ls-tree", "-z", commit, "--"}, Inputs...)...)
	if err != nil {
		return "", err
	}
	return string(out), nil
}
func sortDateien(d []Datei) {
	for i := 1; i < len(d); i++ {
		for j := i; j > 0 && d[j].Pfad < d[j-1].Pfad; j-- {
			d[j], d[j-1] = d[j-1], d[j]
		}
	}
}

func equalPtr[T comparable](a, b *T) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func show[T any](p *T) string {
	if p == nil {
		return "null"
	}
	return fmt.Sprint(*p)
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
