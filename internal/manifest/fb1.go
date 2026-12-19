// Package manifest writes and verifies a release: the compressed fact books of all
// BSI states and MANIFEST.json (ADR 0003).
//
// The fingerprint fb1 is recomputed here from the fact book file alone, with code of
// its own: canonical JSON and the Merkle tree of RFC 6962 as docs/spec/faktenbuch-v1.md
// (section 2.1, section 6) defines them. It does not use the fact book readers. A
// release is accepted only if this third implementation reaches the same fb1 as the
// readers did, and anyone can check a downloaded fact book without the BSI repository.
package manifest

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strings"
)

// leafFields are the fields of each kind that enter a leaf of fb1 (spec, section 6).
var leafFields = map[string][]string{
	"praktik":     {"art", "form", "uuid", "kennung", "titel", "beschreibung", "schwerpunkt", "nummerierung", "widersprueche"},
	"gruppe":      {"art", "form", "praktik", "uuid", "kennung", "titel", "widersprueche"},
	"anforderung": {"art", "form", "uuid", "kennung", "praktik", "gruppe", "eltern", "pflichtgrad", "stufe", "aufwand", "zielobjekte", "voraussetzungen", "parameter", "texte", "bindung", "widersprueche"},
	"zielobjekt":  {"art", "uuid", "name", "eltern", "widersprueche"},
}

// FB1 reads a fact book and returns its fingerprint "fb1:<hex>". It fails if a line is
// not canonical JSON (spec, section 2.1), if a line has an unknown kind, or if the file
// does not end with a line end.
func FB1(r io.Reader) (string, error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 1<<20), 64<<20)
	sc.Split(scanLines)
	var leaves [][]byte
	n := 0
	for sc.Scan() {
		n++
		line := sc.Bytes()
		entry, err := decode(line)
		if err != nil {
			return "", fmt.Errorf("line %d: %w", n, err)
		}
		canon, err := canonical(entry)
		if err != nil {
			return "", fmt.Errorf("line %d: %w", n, err)
		}
		if !bytes.Equal(canon, line) {
			return "", fmt.Errorf("line %d is not canonical JSON", n)
		}
		art, _ := entry["art"].(string)
		fields, ok := leafFields[art]
		if !ok {
			return "", fmt.Errorf("line %d: unknown kind %q", n, art)
		}
		leaf := map[string]any{}
		for _, f := range fields {
			if v, present := entry[f]; present {
				leaf[f] = v
			}
		}
		b, err := canonical(leaf)
		if err != nil {
			return "", fmt.Errorf("line %d: %w", n, err)
		}
		leaves = append(leaves, b)
	}
	if err := sc.Err(); err != nil {
		return "", err
	}
	return "fb1:" + hex.EncodeToString(merkle(leaves)), nil
}

var errNoLineEnd = errors.New("the last line has no line end")

// scanLines splits at "\n" and requires the file to end with one.
func scanLines(data []byte, atEOF bool) (int, []byte, error) {
	if i := bytes.IndexByte(data, '\n'); i >= 0 {
		return i + 1, data[:i], nil
	}
	if atEOF && len(data) > 0 {
		return 0, nil, errNoLineEnd
	}
	return 0, nil, nil
}

func decode(line []byte) (map[string]any, error) {
	dec := json.NewDecoder(bytes.NewReader(line))
	dec.UseNumber()
	var v map[string]any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	if dec.More() {
		return nil, errors.New("data after the object")
	}
	return v, nil
}

var integer = regexp.MustCompile(`^(0|-1|[1-9][0-9]*)$`)

// canonical writes v as canonical JSON (spec, section 2.1).
func canonical(v any) ([]byte, error) {
	var b bytes.Buffer
	if err := writeCanonical(&b, v); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

func writeCanonical(b *bytes.Buffer, v any) error {
	switch t := v.(type) {
	case map[string]any:
		keys := make([]string, 0, len(t))
		for k := range t {
			keys = append(keys, k)
		}
		sort.Strings(keys) // Go compares strings byte by byte
		b.WriteByte('{')
		for i, k := range keys {
			if i > 0 {
				b.WriteByte(',')
			}
			writeString(b, k)
			b.WriteByte(':')
			if err := writeCanonical(b, t[k]); err != nil {
				return err
			}
		}
		b.WriteByte('}')
	case []any:
		b.WriteByte('[')
		for i, x := range t {
			if i > 0 {
				b.WriteByte(',')
			}
			if err := writeCanonical(b, x); err != nil {
				return err
			}
		}
		b.WriteByte(']')
	case string:
		writeString(b, t)
	case json.Number:
		if !integer.MatchString(string(t)) {
			return fmt.Errorf("number %s is not allowed", t)
		}
		b.WriteString(string(t))
	default:
		return fmt.Errorf("value of type %T is not allowed", v)
	}
	return nil
}

// writeString escapes every code point outside U+0020..U+007E, and '"' and '\', as
// \uXXXX with lowercase hex; above U+FFFF as a surrogate pair.
func writeString(b *bytes.Buffer, s string) {
	b.WriteByte('"')
	for _, r := range s {
		switch {
		case r == '"' || r == '\\' || r < 0x20 || r > 0x7e && r <= 0xffff:
			fmt.Fprintf(b, `\u%04x`, r)
		case r > 0xffff:
			r -= 0x10000
			fmt.Fprintf(b, `\u%04x\u%04x`, 0xd800+(r>>10), 0xdc00+(r&0x3ff))
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
}

// merkle is the Merkle tree hash of RFC 6962, section 2.1.
func merkle(leaves [][]byte) []byte {
	if len(leaves) == 0 {
		h := sha256.Sum256(nil)
		return h[:]
	}
	if len(leaves) == 1 {
		h := sha256.Sum256(append([]byte{0}, leaves[0]...))
		return h[:]
	}
	k := 1
	for k*2 < len(leaves) {
		k *= 2
	}
	l, r := merkle(leaves[:k]), merkle(leaves[k:])
	h := sha256.Sum256(append(append([]byte{1}, l...), r...))
	return h[:]
}

// trimFB1 is a helper for messages.
func trimFB1(s string) string { return strings.TrimPrefix(s, "fb1:") }
