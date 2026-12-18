package factbook

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
)

// Independent helpers: the tree shapes below are written out by hand from
// RFC 6962, section 2.1, not computed by a split rule.
func lh(d string) []byte {
	h := sha256.Sum256(append([]byte{0}, d...))
	return h[:]
}

func nh(l, r []byte) []byte {
	b := append([]byte{1}, l...)
	h := sha256.Sum256(append(b, r...))
	return h[:]
}

func leaves(ds ...string) [][]byte {
	var out [][]byte
	for _, d := range ds {
		out = append(out, []byte(d))
	}
	return out
}

func TestMerkleShapes(t *testing.T) {
	empty := sha256.Sum256(nil)
	cases := []struct {
		n    int
		want []byte
	}{
		{0, empty[:]},
		{1, lh("a")},
		{2, nh(lh("a"), lh("b"))},
		// n=3: k=2, ((a b) c)
		{3, nh(nh(lh("a"), lh("b")), lh("c"))},
		// n=4: ((a b) (c d))
		{4, nh(nh(lh("a"), lh("b")), nh(lh("c"), lh("d")))},
		// n=5: k=4, (((a b) (c d)) e)
		{5, nh(nh(nh(lh("a"), lh("b")), nh(lh("c"), lh("d"))), lh("e"))},
		// n=7: k=4, (((a b)(c d)) ((e f) g))
		{7, nh(nh(nh(lh("a"), lh("b")), nh(lh("c"), lh("d"))), nh(nh(lh("e"), lh("f")), lh("g")))},
	}
	all := []string{"a", "b", "c", "d", "e", "f", "g"}
	for _, c := range cases {
		got := merkleRoot(leaves(all[:c.n]...))
		if hex.EncodeToString(got[:]) != hex.EncodeToString(c.want) {
			t.Errorf("n=%d: got %x, want %x", c.n, got, c.want)
		}
	}
}

func TestMerkleKnownVector(t *testing.T) {
	// One leaf of zero bytes: SHA-256(0x00), the empty-leaf hash of RFC 6962
	// test data.
	got := merkleRoot([][]byte{{}})
	if want := "6e340b9cffb37a989ca544e6bb780a2c78901d3fb33738768511a30617afa01d"; hex.EncodeToString(got[:]) != want {
		t.Errorf("got %x, want %s", got, want)
	}
}

func TestFB1LeafIsProjection(t *testing.T) {
	base := build(t, fixture(), namespaces())
	if !strings.HasPrefix(base.FB1, "fb1:") || len(base.FB1) != 4+64 {
		t.Fatalf("fb1 = %q", base.FB1)
	}
	// Recompute fb1 by hand over projected leaves.
	var ls [][]byte
	for _, e := range base.Entries {
		leaf := map[string]any{}
		for _, f := range fb1Fields[e["art"].(string)] {
			if v, ok := e[f]; ok {
				leaf[f] = v
			}
		}
		b, _ := Canonical(leaf)
		ls = append(ls, b)
	}
	root := merkleRoot(ls)
	if want := "fb1:" + hex.EncodeToString(root[:]); want != base.FB1 {
		t.Errorf("fb1 %s, want %s", base.FB1, want)
	}

	// Fields outside the leaf do not change fb1, fields inside do.
	c := fixture()
	setProp(req1(c), "tags", "Tag B")                 // tags: not in the leaf
	setProp(req1(c), "confidentiality", "0")          // schutzziele: not in the leaf
	setProp(statementOf(req1(c)), "practice", "Prak") // praktik_prop: not in the leaf, but its contradiction is
	delProp(statementOf(req1(c)), "practice")
	b2 := build(t, c, namespaces())
	if b2.FB1 != base.FB1 {
		t.Error("fb1 changed with a field outside the leaf")
	}
	if string(b2.JSONL()) == string(base.JSONL()) {
		t.Fatal("the fact book did not change")
	}
	c = fixture()
	setProp(statementOf(req1(c)), "modal_verb", "SOLLTE") // pflichtgrad: in the leaf
	if build(t, c, namespaces()).FB1 == base.FB1 {
		t.Error("fb1 did not change with pflichtgrad")
	}
}

func TestFB1FieldLists(t *testing.T) {
	want := map[string]string{
		"praktik":     "art form uuid kennung titel beschreibung schwerpunkt nummerierung widersprueche",
		"gruppe":      "art form praktik uuid kennung titel widersprueche",
		"anforderung": "art form uuid kennung praktik gruppe eltern pflichtgrad stufe aufwand zielobjekte voraussetzungen parameter texte bindung widersprueche",
		"zielobjekt":  "art uuid name eltern widersprueche",
	}
	for k, w := range want {
		if got := strings.Join(fb1Fields[k], " "); got != w {
			t.Errorf("%s: %s, want %s", k, got, w)
		}
	}
}
