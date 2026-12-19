package factbook

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// isSpace reports whether r is white space as section 4.3 defines it: exactly
// the code points listed there (the Unicode property White_Space).
func isSpace(r rune) bool {
	switch {
	case r >= 0x09 && r <= 0x0d, r == 0x20, r == 0x85, r == 0xa0, r == 0x1680,
		r >= 0x2000 && r <= 0x200a, r == 0x2028, r == 0x2029, r == 0x202f,
		r == 0x205f, r == 0x3000:
		return true
	}
	return false
}

// trimSpace removes white space (section 4.3) at both ends.
func trimSpace(s string) string {
	return strings.TrimFunc(s, isSpace)
}

// collapseSpace replaces every maximal run of white space by one U+0020 and
// removes white space at both ends (section 4.3, step 2).
func collapseSpace(s string) string {
	var b strings.Builder
	pending := false
	for _, r := range s {
		if isSpace(r) {
			pending = true
			continue
		}
		if pending && b.Len() > 0 {
			b.WriteByte(' ')
		}
		pending = false
		b.WriteRune(r)
	}
	return b.String()
}

// sha256hex is sha256(x) of section 2.3.
func sha256hex(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

// placeholder kinds (section 4.2).
const (
	kindInsert = iota
	kindLabel
)

// placeholder is one placeholder found in a text: the byte range [start, end)
// and either the captured parameter id (insert) or the captured text (label).
type placeholder struct {
	start, end int
	kind       int
	value      string
}

// paramIDs maps the parameter ids an insert placeholder may name to their
// positions. A nil value means the text belongs to no element with
// parameters.
type paramIDs map[string]int

// scanPlaceholders scans text from left to right (section 4.2). At every "{{"
// that is not part of a placeholder already found, the insert or the label
// form must match, else the text is an error. The captured id of an insert
// placeholder must name a parameter in ids.
func scanPlaceholders(text string, ids paramIDs) ([]placeholder, error) {
	var out []placeholder
	for i := 0; i < len(text); {
		j := strings.Index(text[i:], "{{")
		if j < 0 {
			break
		}
		at := i + j
		if p, ok := matchInsert(text, at); ok {
			// Parameter ids are unique (section 1.3, checked when the
			// parameters are read).
			if _, ok := ids[p.value]; !ok {
				return nil, fmt.Errorf("insert placeholder %+q names no parameter of the element", clip(text[p.start:p.end]))
			}
			out = append(out, p)
			i = p.end
			continue
		}
		if p, ok := matchLabel(text, at); ok {
			out = append(out, p)
			i = p.end
			continue
		}
		return nil, fmt.Errorf("%+q at byte %d starts no placeholder", excerpt(text, at), at)
	}
	return out, nil
}

func excerpt(s string, at int) string {
	return clip(s[at:])
}

// maxQuoted is the number of code points of input text a message shows.
const maxQuoted = 80

// clip shortens input text for an error message. Messages quote input with
// %+q, which escapes control characters and everything outside ASCII, so no
// escape sequence from the data reaches a terminal or a CI log.
func clip(s string) string {
	n := 0
	for i := range s {
		if n == maxQuoted {
			return s[:i] + "..."
		}
		n++
	}
	return s
}

// skipSpace returns the position after a run of white space starting at i.
func skipSpace(s string, i int) int {
	for i < len(s) {
		r, size := decodeRune(s, i)
		if !isSpace(r) {
			break
		}
		i += size
	}
	return i
}

// matchInsert matches \{\{\s*insert:\s*param,\s*([^}\s]+)\s*\}\} at position at.
// The expression has no ambiguity: the id class excludes both "}" and white
// space, so a left-to-right scan finds the same match as a backtracking one.
func matchInsert(s string, at int) (placeholder, bool) {
	i := at + 2
	i = skipSpace(s, i)
	if !strings.HasPrefix(s[i:], "insert:") {
		return placeholder{}, false
	}
	i = skipSpace(s, i+len("insert:"))
	if !strings.HasPrefix(s[i:], "param,") {
		return placeholder{}, false
	}
	i = skipSpace(s, i+len("param,"))
	idStart := i
	for i < len(s) {
		r, size := decodeRune(s, i)
		if r == '}' || isSpace(r) {
			break
		}
		i += size
	}
	if i == idStart {
		return placeholder{}, false
	}
	id := s[idStart:i]
	i = skipSpace(s, i)
	if !strings.HasPrefix(s[i:], "}}") {
		return placeholder{}, false
	}
	return placeholder{start: at, end: i + 2, kind: kindInsert, value: id}, true
}

// matchLabel matches \{\{([^{}]*)\}\} at position at, where the captured text,
// after removing leading white space, does not start with "insert:".
func matchLabel(s string, at int) (placeholder, bool) {
	i := at + 2
	k := strings.IndexAny(s[i:], "{}")
	if k < 0 {
		return placeholder{}, false
	}
	end := i + k
	if !strings.HasPrefix(s[end:], "}}") {
		return placeholder{}, false
	}
	text := s[i:end]
	if strings.HasPrefix(strings.TrimLeftFunc(text, isSpace), "insert:") {
		return placeholder{}, false
	}
	return placeholder{start: at, end: end + 2, kind: kindLabel, value: text}, true
}

func decodeRune(s string, i int) (rune, int) {
	return utf8.DecodeRuneInString(s[i:])
}

// checkMarks rejects a text with a code point of the general category Mn
// (section 4.3): texts must be NFC, decomposed German text shows up as Mn.
//
// Section 4.3: every string passed through norm, CSV cells used for a lookup
// included. The tables are those of Unicode 17.0.0 (see UnicodeVersion).
func checkMarks(text string) error {
	for _, r := range text {
		if unicode.Is(unicode.Mn, r) {
			return fmt.Errorf("text contains the non-spacing mark U+%04X: %+q", r, clip(text))
		}
	}
	return nil
}

// norm is norm(text) of section 4.3: every placeholder becomes "{{param}}",
// white space is collapsed. ids are the parameter ids of the element the text
// belongs to (nil if none). A text with a code point of category Mn, or with
// "{{" that starts no valid placeholder, is an error.
//
// Section 4.2: an insert placeholder in a text that does not belong to a
// requirement (ids nil) is an error. List items of a requirement are checked
// against the parameters of that requirement.
func norm(text string, ids paramIDs) (string, error) {
	if err := checkMarks(text); err != nil {
		return "", err
	}
	ps, err := scanPlaceholders(text, ids)
	if err != nil {
		return "", err
	}
	return collapseSpace(replacePlaceholders(text, ps, func(placeholder) string { return "{{param}}" })), nil
}

func replacePlaceholders(text string, ps []placeholder, with func(placeholder) string) string {
	var b strings.Builder
	last := 0
	for _, p := range ps {
		b.WriteString(text[last:p.start])
		b.WriteString(with(p))
		last = p.end
	}
	b.WriteString(text[last:])
	return b.String()
}

// name returns a name as the fact book writes it: sha256(norm(name)).
func name(text string, ids paramIDs) (string, error) {
	n, err := norm(text, ids)
	if err != nil {
		return "", err
	}
	return sha256hex(n), nil
}

// simpleLower maps every code point on its own to its simple lowercase
// mapping (section 4.4, step 3). unicode.ToLower uses the simple case
// mappings of UnicodeData.txt and no context or special casing.
func simpleLower(s string) string {
	var b strings.Builder
	for _, r := range s {
		b.WriteRune(unicode.ToLower(r))
	}
	return b.String()
}
