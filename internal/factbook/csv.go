package factbook

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

// table is one namespace CSV file (section 1.2): a header and rows, every row
// with as many fields as the header.
type table struct {
	file    string
	header  map[string]int
	rows    [][]string
	indexes map[string]lookupIndex
}

// parseCSV reads RFC 4180 with "," as delimiter and '"' as quote. encoding/csv
// is not used because it silently skips empty lines and turns CRLF inside
// quoted fields into LF; both would change what the file says.
//
// Section 1.2: a row ends with LF or CRLF; an empty line is a row with one
// empty field and fails the field count. A line break inside a quoted field
// is kept byte for byte. A bare CR outside quotes is an error, as RFC 4180
// does not allow it in unquoted fields.
func parseCSV(file string, data []byte, required []string) (*table, error) {
	if !utf8.Valid(data) {
		return nil, fmt.Errorf("%s: not valid UTF-8", file)
	}
	if strings.HasPrefix(string(data), "\uFEFF") {
		return nil, fmt.Errorf("%s: starts with a byte order mark (U+FEFF), which section 1.2 does not allow", file)
	}
	records, err := csvRecords(string(data))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	if len(records) == 0 {
		return nil, fmt.Errorf("%s: no header row", file)
	}
	t := &table{file: file, header: map[string]int{}, indexes: map[string]lookupIndex{}}
	for i, h := range records[0] {
		if _, dup := t.header[h]; dup {
			return nil, fmt.Errorf("%s: duplicate header name %+q", file, clip(h))
		}
		t.header[h] = i
	}
	for _, c := range required {
		if _, ok := t.header[c]; !ok {
			return nil, fmt.Errorf("%s: missing column %+q", file, c)
		}
	}
	for n, r := range records[1:] {
		if len(r) != len(records[0]) {
			return nil, fmt.Errorf("%s: row %d has %d fields, the header has %d", file, n+2, len(r), len(records[0]))
		}
	}
	t.rows = records[1:]
	return t, nil
}

func (t *table) cell(row int, column string) string {
	return t.rows[row][t.header[column]]
}

func csvRecords(s string) ([][]string, error) {
	var records [][]string
	var record []string
	i := 0
	line := 1
	for i < len(s) {
		// Read one field starting at i.
		var field []byte
		if s[i] == '"' {
			i++
			for {
				if i >= len(s) {
					return nil, fmt.Errorf("line %d: quoted field not closed", line)
				}
				c := s[i]
				if c == '"' {
					if i+1 < len(s) && s[i+1] == '"' {
						field = append(field, '"')
						i += 2
						continue
					}
					i++
					break
				}
				if c == '\n' {
					line++
				}
				field = append(field, c)
				i++
			}
			if i < len(s) && s[i] != ',' && s[i] != '\n' && !(s[i] == '\r' && i+1 < len(s) && s[i+1] == '\n') {
				return nil, fmt.Errorf("line %d: data after the closing quote of a field", line)
			}
		} else {
			for i < len(s) && s[i] != ',' && s[i] != '\n' {
				switch s[i] {
				case '"':
					return nil, fmt.Errorf("line %d: quote inside an unquoted field", line)
				case '\r':
					if i+1 < len(s) && s[i+1] == '\n' {
						goto endField
					}
					return nil, fmt.Errorf("line %d: carriage return inside an unquoted field", line)
				}
				field = append(field, s[i])
				i++
			}
		}
	endField:
		record = append(record, string(field))
		if i >= len(s) {
			break
		}
		switch s[i] {
		case ',':
			i++
			if i >= len(s) {
				record = append(record, "") // a trailing comma ends with an empty field
			}
			continue
		case '\r':
			i += 2
		case '\n':
			i++
		default:
			return nil, errors.New("internal: csv field ended unexpectedly")
		}
		line++
		records = append(records, record)
		record = nil
	}
	if record != nil {
		records = append(records, record)
	}
	return records, nil
}

// lookupIndex maps norm(cell) of one column to the row with that value.
type lookupIndex map[string]int

// buildIndex reads every cell of a lookup column (section 4.1): each cell is
// passed through norm, and two cells with the same norm are an error, whether
// a lookup hits them or not, and so is a cell that is empty after norm. For a list lookup (list true; not Infinitiv), a
// cell that contains a comma is an error, as splitting could never match it.
func (t *table) buildIndex(column string, list bool) error {
	idx := lookupIndex{}
	for r := range t.rows {
		cell := t.cell(r, column)
		if list && strings.Contains(cell, ",") {
			return fmt.Errorf("%s, row %d, column %s: the cell %+q contains a comma", t.file, r+2, column, clip(cell))
		}
		// Cells of a namespace file belong to no element with parameters.
		c, err := norm(cell, nil)
		if err != nil {
			return fmt.Errorf("%s, row %d, column %s: %w", t.file, r+2, column, err)
		}
		if c == "" {
			return fmt.Errorf("%s, row %d, column %s: the cell is empty after norm", t.file, r+2, column)
		}
		if first, dup := idx[c]; dup {
			return fmt.Errorf("%s, column %s: rows %d and %d have the same norm %+q", t.file, column, first+2, r+2, clip(c))
		}
		idx[c] = r
	}
	t.indexes[column] = idx
	return nil
}

// lookup finds the row whose norm(cell) in column equals n (section 4.1), or
// -1 if none. The index must have been built by buildIndex.
func (t *table) lookup(column, n string) (int, error) {
	idx, ok := t.indexes[column]
	if !ok {
		return 0, fmt.Errorf("internal: %s has no index for column %s", t.file, column)
	}
	row, ok := idx[n]
	if !ok {
		return -1, nil
	}
	return row, nil
}

// uuidColumns are the CSV columns section 3 reads as UUIDs. unique: no UUID
// may occur twice in the column (section 4.1); emptyOK: an empty cell means
// no value (ChildOfUUID only). The column UUID of practices.csv is not read.
var uuidColumns = []struct {
	file, column    string
	unique, emptyOK bool
}{
	{"target_object_categories.csv", "UUID", true, false},
	{"target_object_categories.csv", "ChildOfUUID", false, true},
	{"basethreats.csv", "uuid", true, false},
	{"action_words.csv", "UUID", true, false},
}

// checkNamespaces checks every row of every namespace file, whether a lookup
// hits it or not (section 4.1): the lookup columns, the UUID columns, Kürzel
// and Nummerierung of practices.csv. It returns the row of every Kürzel.
func checkNamespaces(tables map[string]*table) (map[string]int, error) {
	for _, l := range lists {
		if err := tables[l.file].buildIndex(l.column, true); err != nil {
			return nil, err
		}
	}
	if err := tables["action_words.csv"].buildIndex("Infinitiv", false); err != nil {
		return nil, err
	}
	// Kürzel counts as a lookup column (section 4.1), although a practice
	// finds its row by bytes (section 3.1).
	if err := tables["practices.csv"].buildIndex("K\u00fcrzel", false); err != nil {
		return nil, err
	}
	for _, c := range uuidColumns {
		t := tables[c.file]
		seen := map[string]bool{}
		for r := range t.rows {
			if c.emptyOK && t.cell(r, c.column) == "" {
				continue
			}
			u, err := readUUID(t, r, c.column)
			if err != nil {
				return nil, err
			}
			if c.unique && seen[u] {
				return nil, fmt.Errorf("%s: two rows with the %s %+q", t.file, c.column, clip(u))
			}
			seen[u] = true
		}
	}
	t := tables["practices.csv"]
	for r := range t.rows {
		// Section 3.1: Nummerierung, where not empty, is decimal digits
		// without leading zeros; section 4.1 applies this to every row.
		if num := t.cell(r, "Nummerierung"); num != "" && !digitsNoLeadingZero(num) {
			return nil, fmt.Errorf("practices.csv, row %d: Nummerierung %+q is not decimal digits without leading zeros", r+2, clip(num))
		}
	}
	return kuerzelIndex(t)
}
