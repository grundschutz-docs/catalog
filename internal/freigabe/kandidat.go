package freigabe

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Urteil is what the gate decides about the BSI's newest state (ADR 0005,
// point 6). "freigabe" goes on to the form guard, the readers and the
// mutations harness, "halt-mapping" only to the form guard, so that the issue
// names every reason; every "halt-" opens an issue for a person.
type Urteil string

const (
	Nichts       Urteil = "nichts"        // no input changed since the released state
	Warten       Urteil = "warten"        // the newest change is younger than the settle time
	HaltMapping  Urteil = "halt-mapping"  // the mapping file changed; for now every change is checked by a person (ADR 0007)
	HaltHistorie Urteil = "halt-historie" // the released commit is no longer on the BSI's main
	Freigeben    Urteil = "freigabe"      // a candidate for release
)

// Kandidat is the outcome of FindCandidate.
type Kandidat struct {
	Urteil  Urteil `json:"urteil"`
	Vorher  string `json:"vorher"`            // BSI commit of the released state
	Commit  string `json:"commit,omitempty"`  // the newest input change, if any
	Datum   string `json:"datum,omitempty"`   // its committer date
	Minuten int64  `json:"minuten,omitempty"` // its age in minutes at the time of the run
	Grund   string `json:"grund"`             // one sentence for the log and the issue
}

// FindCandidate looks at the BSI's main as ref and decides what to do with
// it, measured against the released state current.
//
// The candidate is the newest commit on the first-parent line of ref that
// changes an input: what the BSI published on its main. The BSI works on
// branches and merges them; commits on a branch were never the state of main
// on their own (the seven backfilled states with ruhefrist_erfuellt false are
// exactly those). If the candidate's inputs are byte for byte the released
// ones, there is nothing to release.
func FindCandidate(git Git, current *Freigabe, ref string, now time.Time) (Kandidat, error) {
	k := Kandidat{Vorher: current.BSICommit}
	ok, err := isAncestor(git, current.BSICommit, ref)
	if err != nil {
		return k, err
	}
	if !ok {
		k.Urteil = HaltHistorie
		k.Grund = fmt.Sprintf("the released BSI commit %s is not on the BSI's %s any more; its history was rewritten", short(current.BSICommit), ref)
		return k, nil
	}
	f, err := arrival(git, ref)
	if err != nil {
		return k, err
	}
	t, err := strconv.ParseInt(f[1], 10, 64)
	if err != nil {
		return k, err
	}
	cand := f[0]
	entries, err := tree(git, cand)
	if err != nil {
		return k, err
	}
	// The candidate's inputs must be the inputs at the tip of ref: it is the
	// newest change of them on the first-parent line.
	tip, err := tree(git, ref)
	if err != nil {
		return k, err
	}
	if !sameEntries(entries, tip) {
		return k, fmt.Errorf("the inputs of %s differ from those at %s", short(cand), ref)
	}
	released := map[string]string{}
	for _, d := range current.Dateien {
		released[d.Pfad] = d.Blob
	}
	same := len(released) == len(entries)
	for _, e := range entries {
		if released[e.pfad] != e.blob {
			same = false
		}
	}
	if same {
		k.Urteil = Nichts
		k.Grund = fmt.Sprintf("the inputs on the BSI's %s are the released ones", ref)
		return k, nil
	}
	if ok, err := isAncestor(git, current.BSICommit, cand); err != nil {
		return k, err
	} else if !ok {
		k.Urteil = HaltHistorie
		k.Grund = fmt.Sprintf("the newest change %s on the BSI's %s does not come after the released commit %s", short(cand), ref, short(current.BSICommit))
		return k, nil
	}
	k.Commit, k.Datum = cand, f[2]
	k.Minuten = (now.Unix() - t) / 60
	if k.Minuten < -60 {
		k.Urteil = HaltHistorie
		k.Grund = fmt.Sprintf("the newest change %s has a committer date %d minutes in the future", short(cand), -k.Minuten)
		return k, nil
	}
	if stunden := RuhefristFuer(time.Unix(t, 0)); now.Unix()-t < int64(stunden)*3600 {
		k.Urteil = Warten
		k.Grund = fmt.Sprintf("the newest input change %s is %d minutes old; the settle time is %d hours", short(cand), k.Minuten, stunden)
		return k, nil
	}
	if released[MappingPath] != "" {
		for _, e := range entries {
			if e.pfad == MappingPath && e.blob != released[MappingPath] {
				k.Urteil = HaltMapping
				k.Grund = fmt.Sprintf("the mapping file changed (blob %s, released %s); for now a person checks every change of it (ADR 0007)", short(e.blob), short(released[MappingPath]))
				return k, nil
			}
		}
	}
	k.Urteil = Freigeben
	k.Grund = fmt.Sprintf("the input change %s of %s has passed its settle time", short(cand), k.Datum)
	return k, nil
}

// maxWalk bounds how far arrival goes back on the first-parent line.
const maxWalk = 20000

// arrival is the commit on the first-parent line of ref since which the
// inputs are those at the tip of ref, as hash, committer time and committer
// date: the oldest commit of the unbroken run, from the tip back, with the same
// inputKey. Without a path filter, see nextMainChange.
func arrival(git Git, ref string) ([3]string, error) {
	var found [3]string
	out, err := git("log", "--first-parent", fmt.Sprintf("--max-count=%d", maxWalk), "--format=%H %ct %cI", ref)
	if err != nil {
		return found, err
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	var tip string
	for i, line := range lines {
		f := strings.Fields(line)
		if len(f) != 3 {
			return found, fmt.Errorf("unexpected git log line %q", line)
		}
		key, err := inputKey(git, f[0])
		if err != nil {
			return found, err
		}
		if i == 0 {
			if key == "" {
				return found, fmt.Errorf("%s has none of the inputs", ref)
			}
			tip = key
		} else if key != tip {
			return found, nil
		}
		found = [3]string{f[0], f[1], f[2]}
	}
	if len(lines) >= maxWalk {
		return found, fmt.Errorf("the inputs at %s are unchanged for more than %d commits; not looking further", ref, maxWalk)
	}
	return found, nil
}

func sameEntries(a, b []entry) bool {
	if len(a) != len(b) {
		return false
	}
	m := map[string]string{}
	for _, e := range a {
		m[e.pfad] = e.blob
	}
	for _, e := range b {
		if m[e.pfad] != e.blob {
			return false
		}
	}
	return true
}

func short(s string) string {
	if len(s) > 12 {
		return s[:12]
	}
	return s
}
