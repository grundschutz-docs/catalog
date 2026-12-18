package factbook

import (
	"crypto/sha256"
	"encoding/hex"
)

// merkleRoot is the Merkle tree hash of RFC 6962, section 2.1:
//
//	MTH({})   = SHA-256()
//	MTH({d0}) = SHA-256(0x00 || d0)
//	MTH(D[n]) = SHA-256(0x01 || MTH(D[0:k]) || MTH(D[k:n]))
//
// where k is the largest power of two smaller than n.
func merkleRoot(leaves [][]byte) [32]byte {
	switch len(leaves) {
	case 0:
		return sha256.Sum256(nil)
	case 1:
		return sha256.Sum256(append([]byte{0x00}, leaves[0]...))
	}
	k := 1
	for k*2 < len(leaves) {
		k *= 2
	}
	left := merkleRoot(leaves[:k])
	right := merkleRoot(leaves[k:])
	buf := make([]byte, 0, 65)
	buf = append(buf, 0x01)
	buf = append(buf, left[:]...)
	buf = append(buf, right[:]...)
	return sha256.Sum256(buf)
}

// fb1Fields are the fields of a leaf of fb1, per kind (section 6). They are
// frozen: a field added to the fact book later does not enter a leaf.
var fb1Fields = map[string][]string{
	"praktik":     {"art", "form", "uuid", "kennung", "titel", "beschreibung", "schwerpunkt", "nummerierung", "widersprueche"},
	"gruppe":      {"art", "form", "praktik", "uuid", "kennung", "titel", "widersprueche"},
	"anforderung": {"art", "form", "uuid", "kennung", "praktik", "gruppe", "eltern", "pflichtgrad", "stufe", "aufwand", "zielobjekte", "voraussetzungen", "parameter", "texte", "bindung", "widersprueche"},
	"zielobjekt":  {"art", "uuid", "name", "eltern", "widersprueche"},
}

// fingerprint computes fb1 over entries in fact book order (section 6).
func fingerprint(entries []map[string]any) (string, error) {
	leaves := make([][]byte, 0, len(entries))
	for _, e := range entries {
		leaf := map[string]any{}
		for _, f := range fb1Fields[e["art"].(string)] {
			if v, ok := e[f]; ok {
				leaf[f] = v
			}
		}
		b, err := Canonical(leaf)
		if err != nil {
			return "", err
		}
		leaves = append(leaves, b)
	}
	root := merkleRoot(leaves)
	return "fb1:" + hex.EncodeToString(root[:]), nil
}
