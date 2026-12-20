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
