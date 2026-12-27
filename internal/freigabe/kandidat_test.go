package freigabe

import (
	"strings"
	"testing"
	"time"
)

func TestFindCandidate(t *testing.T) {
	r := newBSI(t)
	c1 := r.commit(0, "first")
	cur, _ := r.released(c1)
	at := func(hours int64) time.Time { return time.Unix(t0+hours*3600, 0) }

	if k, err := FindCandidate(r.git, cur, "main", at(48)); err != nil || k.Urteil != Nichts {
		t.Fatalf("no change: %+v %v", k, err)
	}
	r.write("README.md", "not an input")
	r.commit(3600, "not an input")
	if k, _ := FindCandidate(r.git, cur, "main", at(48)); k.Urteil != Nichts {
		t.Fatalf("a commit that changes no input is not a candidate: %+v", k)
	}

	r.write(NamespaceDir+"/practices.csv", "Kürzel,UUID\nGC,2\n")
	c2 := r.commit(2*3600, "namespaces")
	r.write(NamespaceDir+"/practices.csv", "Kürzel,UUID\nGC,3\n")
	c3 := r.commit(2*3600+300, "namespaces again")
	if k, _ := FindCandidate(r.git, cur, "main", at(5)); k.Urteil != Warten || k.Commit != c3 {
		t.Fatalf("a change three hours old must wait, and only the newest counts: %+v (c2 %s)", k, c2)
	}
	if k, _ := FindCandidate(r.git, cur, "main", at(20)); k.Urteil != Freigeben || k.Commit != c3 {
		t.Fatalf("after the settle time the newest change is a candidate: %+v", k)
	}

	r.write(MappingPath, `{"mapping":2}`)
	r.commit(30*3600, "mapping")
	if k, _ := FindCandidate(r.git, cur, "main", at(60)); k.Urteil != Freigeben {
		t.Fatalf("a changed mapping file is a candidate; the form guard decides (ADR 0007, point 4): %+v", k)
	}

	// The BSI rewrites its history: the released commit is no longer on main.
	r.run(0, "checkout", "-q", "--orphan", "rewritten")
	r.write(CatalogPath, `{"catalog":{"new":1}}`)
	r.commit(70*3600, "rewritten")
	r.run(0, "branch", "-f", "main", "rewritten")
	k, err := FindCandidate(r.git, cur, "main", at(90))
	if err != nil || k.Urteil != HaltHistorie || !strings.Contains(k.Grund, "rewritten") {
		t.Fatalf("a rewritten history must stop: %+v %v", k, err)
	}
}

// The BSI works on branches and merges them. A change on a branch together
// with one on main reaches main only through the merge, which is the
// candidate; a released branch commit whose merge brings nothing new is
// nothing to release.
func TestFindCandidateFollowsMerges(t *testing.T) {
	r := newBSI(t)
	c1 := r.commit(0, "first")
	cur, _ := r.released(c1)
	r.run(0, "checkout", "-q", "-b", "work")
	r.write(NamespaceDir+"/practices.csv", "Kürzel,UUID\nGC,2\n")
	onBranch := r.commit(3600, "on a branch")
	r.run(0, "checkout", "-q", "main")
	r.write(CatalogPath, `{"catalog":{"x":1}}`)
	r.commit(7200, "on main")
	r.run(10800, "merge", "-q", "--no-ff", "-m", "merge work", "work")
	merge := r.run(0, "rev-parse", "HEAD")
	k, err := FindCandidate(r.git, cur, "main", time.Unix(t0+100*3600, 0))
	if err != nil || k.Urteil != Freigeben || k.Commit != merge {
		t.Fatalf("want the merge %s as candidate, got %+v %v", merge, k, err)
	}
	f, files, err := Build(r.git, k.Commit, "main", fakeFB1)
	if err != nil {
		t.Fatal(err)
	}
	if string(files[NamespaceDir+"/practices.csv"]) != "Kürzel,UUID\nGC,2\n" || string(files[CatalogPath]) != `{"catalog":{"x":1}}` {
		t.Fatalf("the merge must carry both changes: %v", f.Dateien)
	}

	// Released the branch commit; main merges a branch with nothing new on main.
	r2 := newBSI(t)
	r2.commit(0, "first")
	r2.run(0, "checkout", "-q", "-b", "work")
	r2.write(NamespaceDir+"/practices.csv", "Kürzel,UUID\nGC,2\n")
	branch := r2.commit(3600, "on a branch")
	r2.run(0, "checkout", "-q", "main")
	r2.run(7200, "merge", "-q", "--no-ff", "-m", "merge work", "work")
	rel, _ := r2.released(branch)
	if k, _ := FindCandidate(r2.git, rel, "main", time.Unix(t0+100*3600, 0)); k.Urteil != Nichts {
		t.Fatalf("the merge of the released branch commit brings nothing new: %+v", k)
	}
	_ = onBranch
}
