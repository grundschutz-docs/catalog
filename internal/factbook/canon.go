package factbook

import (
	"bytes"
	"fmt"
	"sort"
	"strconv"
	"unicode/utf8"
)

// The value model of a fact book entry (section 2.1). Only these types occur:
//
//	string          a JSON string
//	Number          an integer, kept as its decimal digits
//	[]any           a list, written in the given order
//	map[string]any  an object, written with keys sorted by their UTF-8 bytes
//
// true, false and null are not used by the specification, so there is no
// type for them.

// Number is an integer written in decimal. It is kept as text so that a
// column like Nummerierung is written exactly as its digits, whatever its size.
type Number string

// Canonical writes v as canonical JSON (section 2.1).
func Canonical(v any) ([]byte, error) {
	var b bytes.Buffer
	if err := writeCanonical(&b, v); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

func writeCanonical(b *bytes.Buffer, v any) error {
	switch t := v.(type) {
	case string:
		return writeString(b, t)
	case Number:
		if !validNumber(string(t)) {
			return fmt.Errorf("canonical json: %+q is not an integer without leading zeros", string(t))
		}
		b.WriteString(string(t))
	case []any:
		b.WriteByte('[')
		for i, e := range t {
			if i > 0 {
				b.WriteByte(',')
			}
			if err := writeCanonical(b, e); err != nil {
				return err
			}
		}
		b.WriteByte(']')
	case map[string]any:
		keys := make([]string, 0, len(t))
		for k := range t {
			keys = append(keys, k)
		}
		sort.Strings(keys) // Go compares strings by their bytes.
		b.WriteByte('{')
		for i, k := range keys {
			if i > 0 {
				b.WriteByte(',')
			}
			if err := writeString(b, k); err != nil {
				return err
			}
			b.WriteByte(':')
			if err := writeCanonical(b, t[k]); err != nil {
				return err
			}
		}
		b.WriteByte('}')
	default:
		return fmt.Errorf("canonical json: unsupported type %T", v)
	}
	return nil
}

// validNumber accepts "0", digits without a leading zero, and "-1", the only
// negative number the specification uses.
func validNumber(s string) bool {
	if s == "-1" || s == "0" {
		return true
	}
	if s == "" || s[0] == '0' {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// writeString writes s in ASCII: U+0020..U+007E as they are, except '"' and
// '\', everything else as \u with four lowercase hex digits, code points above
// U+FFFF as a surrogate pair. No other escape is used.
func writeString(b *bytes.Buffer, s string) error {
	b.WriteByte('"')
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && size <= 1 {
			return fmt.Errorf("canonical json: invalid UTF-8 in %+q", s)
		}
		i += size
		switch {
		case r >= 0x20 && r <= 0x7e && r != '"' && r != '\\':
			b.WriteByte(byte(r))
		case r > 0xffff:
			r -= 0x10000
			writeU(b, 0xd800+(r>>10))
			writeU(b, 0xdc00+(r&0x3ff))
		default:
			writeU(b, r)
		}
	}
	b.WriteByte('"')
	return nil
}

func writeU(b *bytes.Buffer, r rune) {
	h := strconv.FormatInt(int64(r), 16)
	b.WriteString(`\u`)
	for i := len(h); i < 4; i++ {
		b.WriteByte('0')
	}
	b.WriteString(h)
}
