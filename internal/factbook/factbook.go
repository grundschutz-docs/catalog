// Package factbook reads one BSI state (the resolved Grundschutz++ catalogue
// and the namespace directory) and produces its fact book and the content
// fingerprint fb1, as docs/spec/faktenbuch-v1.md defines them.
//
// Every error rejects the whole state: Build returns no fact book then.
// Contradictions in the BSI data are facts and are written into the entries.
package factbook

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"unicode"
)

// UnicodeVersion is the version whose character properties (general
// category, simple lowercase mapping) the specification prescribes. White
// space is a fixed list (section 4.3) and does not depend on the tables.
const UnicodeVersion = "17.0.0"

// MaxCatalogBytes is the size limit of the catalogue (section 1.1).
const MaxCatalogBytes = 64 << 20

// Namespace files and the columns the specification names in them
// (sections 1 and 3). A missing column is an error even if no row is used.
var namespaceFiles = map[string][]string{
	"practices.csv":                {"Kürzel", "Schwerpunkt", "Nummerierung"},
	"target_object_categories.csv": {"Zielobjekt", "UUID", "ChildOfUUID", "Typ", "Kategorie"},
	"basethreats.csv":              {"ID", "uuid"},
	"tags.csv":                     {"Tag"},
	"documentation_guidelines.csv": {"Begriff"},
	"action_words.csv":             {"Infinitiv", "UUID"},
}

// NamespaceFiles lists the file names Build expects in its namespaces map.
func NamespaceFiles() []string {
	names := make([]string, 0, len(namespaceFiles))
	for n := range namespaceFiles {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// Book is the fact book of one state.
type Book struct {
	// Entries in the order of section 2.2.
	Entries []map[string]any
	// Lines holds the canonical JSON of every entry, without the line end.
	Lines [][]byte
	// FB1 is the content fingerprint, "fb1:" followed by lowercase hex.
	FB1 string
}

// JSONL returns the file faktenbuch.jsonl: one line per entry, each ended by
// U+000A.
func (b *Book) JSONL() []byte {
	var buf bytes.Buffer
	for _, l := range b.Lines {
		buf.Write(l)
		buf.WriteByte('\n')
	}
	return buf.Bytes()
}

// ReadFiles reads the catalogue file and the namespace directory and builds
// the fact book.
func ReadFiles(catalogPath, namespaceDir string) (*Book, error) {
	f, err := os.Open(catalogPath)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := readLimited(f, MaxCatalogBytes)
	if err != nil {
		return nil, fmt.Errorf("catalogue: %w", err)
	}
	ns := map[string][]byte{}
	for _, n := range NamespaceFiles() {
		b, err := os.ReadFile(filepath.Join(namespaceDir, n))
		if err != nil {
			return nil, fmt.Errorf("namespace file: %w", err)
		}
		ns[n] = b
	}
	return Build(data, ns)
}

// Build makes the fact book from the catalogue bytes and the namespace files,
// keyed by file name (see NamespaceFiles).
func Build(catalog []byte, namespaces map[string][]byte) (*Book, error) {
	if unicode.Version != UnicodeVersion {
		return nil, fmt.Errorf("built with Unicode %s tables, the specification requires %s", unicode.Version, UnicodeVersion)
	}
	if len(catalog) > MaxCatalogBytes {
		return nil, fmt.Errorf("catalogue: larger than %d bytes", MaxCatalogBytes)
	}
	tables := map[string]*table{}
	for _, n := range NamespaceFiles() {
		data, ok := namespaces[n]
		if !ok {
			return nil, fmt.Errorf("namespace file %s is missing", n)
		}
		t, err := parseCSV(n, data, namespaceFiles[n])
		if err != nil {
			return nil, err
		}
		tables[n] = t
	}
	if err := uniqueKuerzel(tables["practices.csv"]); err != nil {
		return nil, err
	}
	root, err := decodeCatalog(catalog)
	if err != nil {
		return nil, fmt.Errorf("catalogue: %w", err)
	}
	r := &reader{tables: tables, byID: map[string]*element{}}
	if err := r.walk(root); err != nil {
		return nil, err
	}
	entries, err := r.entries()
	if err != nil {
		return nil, err
	}
	if err := sortEntries(entries); err != nil {
		return nil, err
	}
	book := &Book{Entries: entries}
	for _, e := range entries {
		line, err := Canonical(e)
		if err != nil {
			return nil, err
		}
		book.Lines = append(book.Lines, line)
	}
	book.FB1, err = fingerprint(entries)
	if err != nil {
		return nil, err
	}
	return book, nil
}

// artOrder is the order of kinds (section 2.2).
var artOrder = map[string]int{"anforderung": 0, "gruppe": 1, "praktik": 2, "zielobjekt": 3}

// entryKey is the key of an entry within its kind (section 3): the UUID, for
// gruppe the pair of practice and group UUID.
func entryKey(e map[string]any) []string {
	if e["art"] == "gruppe" {
		return []string{e["praktik"].(string), e["uuid"].(string)}
	}
	return []string{e["uuid"].(string)}
}

// sortEntries sorts by kind, then key (section 2.2). Two entries with the same
// kind and key are an error.
func sortEntries(entries []map[string]any) error {
	less := func(a, b map[string]any) int {
		if d := artOrder[a["art"].(string)] - artOrder[b["art"].(string)]; d != 0 {
			return d
		}
		ka, kb := entryKey(a), entryKey(b)
		for i := range ka {
			if ka[i] != kb[i] {
				if ka[i] < kb[i] {
					return -1
				}
				return 1
			}
		}
		return 0
	}
	sort.SliceStable(entries, func(i, j int) bool { return less(entries[i], entries[j]) < 0 })
	for i := 1; i < len(entries); i++ {
		if less(entries[i-1], entries[i]) == 0 {
			// Section 1.3: two entries of one kind with the same key.
			return fmt.Errorf("two %s entries with the key %v", entries[i]["art"], entryKey(entries[i]))
		}
	}
	return nil
}
