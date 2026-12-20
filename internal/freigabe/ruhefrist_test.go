package freigabe

import (
	"strings"
	"testing"
	"time"
)

// wechsel is RuhefristWechsel as an offset for bsiRepo.run and commit.
var wechsel = RuhefristWechsel.Unix() - t0

func TestRuhefristFuer(t *testing.T) {
	if got := RuhefristFuer(RuhefristWechsel.Add(-time.Second)); got != 12 {
		t.Fatalf("a commit one second before the change: %d hours, want 12", got)
	}
	if got := RuhefristFuer(RuhefristWechsel); got != 1 {
		t.Fatalf("a commit at the change: %d hours, want 1", got)
	}
}

// From RuhefristWechsel on, a state is superseded only by a change within one
// hour, and the newest state may be released one hour after its commit.
func TestSettleTimeOneHour(t *testing.T) {
	r := newBSI(t)
	c1 := r.commit(wechsel, "first")
	r.write(NamespaceDir+"/practices.csv", "Kürzel,UUID\nGC,2\n")
	c2 := r.commit(wechsel+30*60, "half an hour later")
	r.write(NamespaceDir+"/practices.csv", "Kürzel,UUID\nGC,3\n")
	c3 := r.commit(wechsel+5*3600, "five hours later")

	f1, _ := r.released(c1)
	if f1.RuhefristStunden != 1 || f1.RuhefristErfuellt || *f1.AbgeloestDurch != c2 || *f1.AbgeloestNachMinuten != 30 {
		t.Fatalf("first state: want 1 hour, superseded by %s after 30 minutes, got %d %v %s %s",
			c2, f1.RuhefristStunden, f1.RuhefristErfuellt, show(f1.AbgeloestDurch), show(f1.AbgeloestNachMinuten))
	}
	// Followed after four and a half hours: under the earlier 12 hours this
	// state would count as superseded.
	f2, _ := r.released(c2)
	if f2.RuhefristStunden != 1 || !f2.RuhefristErfuellt {
		t.Fatalf("second state: want 1 hour and its settle time passed, got %d %v", f2.RuhefristStunden, f2.RuhefristErfuellt)
	}
	f3, _ := r.released(c3)
	at := func(min int64) time.Time { return time.Unix(t0+wechsel+5*3600+min*60, 0) }
	if p := Compare(r.git, f3, "main", f2, true, at(59)); !strings.Contains(strings.Join(p, "\n"), "settle time of 1 hours has not passed") {
		t.Fatalf("a state 59 minutes old was accepted as newest: %v", p)
	}
	if p := Compare(r.git, f3, "main", f2, true, at(61)); p != nil {
		t.Fatalf("a state 61 minutes old was refused: %v", p)
	}
	// A recorded value that does not belong to the commit's date is found,
	// both by the history and by the folder check.
	wrong := *f3
	wrong.RuhefristStunden = 12
	if p := Compare(r.git, &wrong, "main", f2, false, at(61)); !strings.Contains(strings.Join(p, "\n"), "calls for 1") {
		t.Fatalf("12 hours for a commit after the change were accepted: %v", p)
	}
	if p := strings.Join(checkFields(&wrong), "\n"); !strings.Contains(p, "expected 1 for a BSI commit") {
		t.Fatalf("the folder check accepted 12 hours after the change: %v", p)
	}
	late := *f1
	m := 61
	late.AbgeloestNachMinuten = &m
	if p := strings.Join(checkFields(&late), "\n"); !strings.Contains(p, "outside 0 to 59") {
		t.Fatalf("superseded after 61 minutes was accepted under a settle time of 1 hour: %v", p)
	}
}

// The settle time belongs to the earlier commit: a state from before the
// change keeps its 12 hours even if the next change comes after it.
func TestSettleTimeAcrossTheChange(t *testing.T) {
	r := newBSI(t)
	c1 := r.commit(wechsel-3600, "an hour before the change")
	r.write(NamespaceDir+"/practices.csv", "Kürzel,UUID\nGC,2\n")
	c2 := r.commit(wechsel+2*3600, "two hours after it")
	f1, _ := r.released(c1)
	if f1.RuhefristStunden != 12 || f1.RuhefristErfuellt || *f1.AbgeloestDurch != c2 || *f1.AbgeloestNachMinuten != 180 {
		t.Fatalf("want 12 hours, superseded after 180 minutes, got %d %v %s %s",
			f1.RuhefristStunden, f1.RuhefristErfuellt, show(f1.AbgeloestDurch), show(f1.AbgeloestNachMinuten))
	}
}

func TestFindCandidateOneHour(t *testing.T) {
	r := newBSI(t)
	c1 := r.commit(wechsel, "first")
	cur, _ := r.released(c1)
	r.write(NamespaceDir+"/practices.csv", "Kürzel,UUID\nGC,2\n")
	c2 := r.commit(wechsel+86400, "a day later")
	at := func(min int64) time.Time { return time.Unix(t0+wechsel+86400+min*60, 0) }
	if k, _ := FindCandidate(r.git, cur, "main", at(30)); k.Urteil != Warten || !strings.Contains(k.Grund, "settle time is 1 hours") {
		t.Fatalf("a change 30 minutes old must wait for 1 hour: %+v", k)
	}
	if k, _ := FindCandidate(r.git, cur, "main", at(61)); k.Urteil != Freigeben || k.Commit != c2 {
		t.Fatalf("a change 61 minutes old is a candidate: %+v", k)
	}
}

// The settle time follows the commit's date, not the time of the run: a
// commit half an hour before the change keeps 12 hours when the gate looks at
// it two hours later.
func TestSettleTimeOfTheCommitNotOfNow(t *testing.T) {
	r := newBSI(t)
	c1 := r.commit(wechsel-86400, "first")
	cur, _ := r.released(c1)
	r.write(NamespaceDir+"/practices.csv", "Kürzel,UUID\nGC,2\n")
	c2 := r.commit(wechsel-30*60, "half an hour before the change")
	twoHoursLater := time.Unix(t0+wechsel+90*60, 0)
	if k, _ := FindCandidate(r.git, cur, "main", twoHoursLater); k.Urteil != Warten || !strings.Contains(k.Grund, "settle time is 12 hours") {
		t.Fatalf("a commit from before the change must wait 12 hours: %+v", k)
	}
	f2, _ := r.released(c2)
	if p := Compare(r.git, f2, "main", cur, true, twoHoursLater); !strings.Contains(strings.Join(p, "\n"), "settle time of 12 hours has not passed") {
		t.Fatalf("a commit from before the change was accepted after two hours: %v", p)
	}
	// The folder check reads the instant, not the date as written:
	// 00:30 at +01:00 is 23:30 UTC, before the change.
	f2.BSIDatum = "2026-12-21T00:30:00+01:00"
	f2.RuhefristStunden = 1
	if p := strings.Join(checkFields(f2), "\n"); !strings.Contains(p, "expected 12") {
		t.Fatalf("1 hour was accepted for a commit at 23:30 UTC: %v", p)
	}
	f2.BSIDatum = "2026-12-21T01:30:00+01:00"
	if p := strings.Join(checkFields(f2), "\n"); strings.Contains(p, "ruhefrist_stunden") {
		t.Fatalf("1 hour was refused for a commit at 00:30 UTC: %v", p)
	}
}

// Two merges in a row: the settle time fields do not see the second merge
// (they look at commits), so the newest state is also checked against the
// first-parent line of main. A merge that brings only the same inputs onto
// main is not a change.
func TestTwoMergesInARow(t *testing.T) {
	r := newBSI(t)
	c0 := r.commit(wechsel-86400, "first")
	prev, _ := r.released(c0)
	r.run(0, "checkout", "-q", "-b", "a")
	r.write(NamespaceDir+"/practices.csv", "Kürzel,UUID\nGC,2\n")
	r.commit(wechsel-600, "work a")
	r.run(0, "checkout", "-q", "main")
	r.run(wechsel, "merge", "-q", "--no-ff", "-m", "merge a", "a")
	m1 := r.run(0, "rev-parse", "HEAD")
	r.run(0, "checkout", "-q", "-b", "b")
	r.write(NamespaceDir+"/practices.csv", "Kürzel,UUID\nGC,3\n")
	r.commit(wechsel-300, "work b, dated before the first merge")
	r.run(0, "checkout", "-q", "main")
	r.run(wechsel+5*60, "merge", "-q", "--no-ff", "-m", "merge b", "b")

	f1, _ := r.released(m1)
	at := time.Unix(t0+wechsel+3*3600, 0)
	if p := Compare(r.git, f1, "main", prev, true, at); !strings.Contains(strings.Join(p, "\n"), "within the settle time") {
		t.Fatalf("a merge followed by another merge five minutes later was accepted as newest: %v", p)
	}
	if p := Compare(r.git, f1, "main", prev, false, at); p != nil {
		t.Fatalf("as an earlier state it is a fact of the history, not a problem: %v", p)
	}

	// A released branch commit whose merge brings the same inputs half an hour later.
	r2 := newBSI(t)
	d0 := r2.commit(wechsel-86400, "first")
	prev2, _ := r2.released(d0)
	r2.run(0, "checkout", "-q", "-b", "work")
	r2.write(NamespaceDir+"/practices.csv", "Kürzel,UUID\nGC,2\n")
	branch := r2.commit(wechsel, "on a branch")
	r2.run(0, "checkout", "-q", "main")
	r2.run(wechsel+30*60, "merge", "-q", "--no-ff", "-m", "merge work", "work")
	fb, _ := r2.released(branch)
	if p := Compare(r2.git, fb, "main", prev2, true, at); p != nil {
		t.Fatalf("the merge of the same inputs is not a change: %v", p)
	}
}

// The candidate is the commit since which main has its inputs, not the tip:
// a later commit that changes no input does not restart the settle time,
// and an earlier one with the same inputs (before a change and its revert)
// does not shorten it.
func TestCandidateIsWhereTheInputsArrived(t *testing.T) {
	r := newBSI(t)
	c1 := r.commit(wechsel, "first")
	cur, _ := r.released(c1)
	r.write(NamespaceDir+"/practices.csv", "Kürzel,UUID\nGC,2\n")
	c2 := r.commit(wechsel+3600, "change")
	r.write("README.md", "not an input")
	r.commit(wechsel+3*3600, "not an input")
	if k, _ := FindCandidate(r.git, cur, "main", time.Unix(t0+wechsel+3*3600+60, 0)); k.Urteil != Freigeben || k.Commit != c2 {
		t.Fatalf("want %s, two hours old, as candidate: %+v", c2, k)
	}
	r.write(NamespaceDir+"/practices.csv", "Kürzel,UUID\nGC,3\n")
	r.commit(wechsel+4*3600, "another change")
	r.write(NamespaceDir+"/practices.csv", "Kürzel,UUID\nGC,2\n")
	revert := r.commit(wechsel+4*3600+600, "revert to the inputs of c2")
	k, _ := FindCandidate(r.git, cur, "main", time.Unix(t0+wechsel+4*3600+900, 0))
	if k.Urteil != Warten || k.Commit != revert {
		t.Fatalf("the revert five minutes ago is where the inputs arrived, not %s: %+v", c2, k)
	}
}

// A released branch commit that is not the last commit of its branch (7 of
// the 20 recorded states are such commits): the check along the main line
// must still see a second merge (found in review: --first-parent together
// with --ancestry-path listed nothing here).
func TestTwoMergesAfterABranchCommitInTheMiddle(t *testing.T) {
	r := newBSI(t)
	c0 := r.commit(wechsel-86400, "first")
	prev, _ := r.released(c0)
	r.run(0, "checkout", "-q", "-b", "work")
	r.write(NamespaceDir+"/practices.csv", "Kürzel,UUID\nGC,2\n")
	c := r.commit(wechsel, "the released branch commit")
	r.write("README.md", "more work on the branch")
	r.commit(wechsel+60, "one more commit on the branch")
	r.run(0, "checkout", "-q", "-b", "fix", "main")
	r.write(NamespaceDir+"/tags.csv", "Tag\nneu\n")
	r.commit(wechsel+120, "a fix forked from main")
	r.run(0, "checkout", "-q", "main")
	// On main before the merge, a change and its revert: they do not descend
	// from c and must not count against it.
	r.write(CatalogPath, `{"catalog":{"x":1}}`)
	r.commit(wechsel+600, "a change on main")
	r.write(CatalogPath, `{"catalog":{}}`)
	r.commit(wechsel+900, "its revert")
	r.run(wechsel+30*60, "merge", "-q", "--no-ff", "-m", "merge work", "work")
	at := time.Unix(t0+wechsel+3*3600, 0)
	f, _ := r.released(c)
	if p := Compare(r.git, f, "main", prev, true, at); p != nil {
		t.Fatalf("the merge of the same inputs is not a change: %v", p)
	}
	r.run(wechsel+35*60, "merge", "-q", "--no-ff", "-m", "merge fix", "fix")
	f, _ = r.released(c)
	if p := Compare(r.git, f, "main", prev, true, at); !strings.Contains(strings.Join(p, "\n"), "within the settle time") {
		t.Fatalf("a second merge five minutes after the first was not seen: %v", p)
	}
}
