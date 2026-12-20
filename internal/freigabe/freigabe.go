// Package freigabe reads, writes and checks a released BSI state: the folder
// conformance/states/freigabe/ with freigabe.json and the BSI's input files
// (docs/spec/freigabe-v1.md, ADR 0005).
package freigabe

import (
	"bytes"
	"crypto/sha1" //nolint:gosec // Git's blob IDs are SHA-1; used to compare with Git, not for security
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Constants of format 1 (specification, section 3).
const (
	Format           = 1
	Dir              = "conformance/states/freigabe"
	FileName         = "freigabe.json"
	Repository       = "https://github.com/BSI-Bund/Stand-der-Technik-Bibliothek"
	CatalogPath      = "control_layer/Grundschutz++/Grundschutz++-resolved_catalog.json"
	MappingPath      = "control_layer/Mappings/IT-GS2023-zu-GSpp/ITGS-to-GS++-mapping_collection.json"
	NamespaceDir     = "documentation/namespaces"
	Urheber          = "Bundesamt für Sicherheit in der Informationstechnik (BSI)"
	Lizenz           = "CC-BY-SA-4.0"
	LizenzURL        = "https://creativecommons.org/licenses/by-sa/4.0/"
	RuhefristStunden = 1 // for BSI commits from RuhefristWechsel on; see RuhefristFuer
	// FruehereRuhefristStunden is the settle time of BSI commits before
	// RuhefristWechsel, kept so that every recorded state stays as it was.
	FruehereRuhefristStunden = 12
	MaxFiles                 = 64
	MaxCatalogBytes          = 64 << 20
	MaxOtherBytes            = 16 << 20
	maxFreigabeBytes         = 1 << 20
)

// RuhefristWechsel is when the settle time went from 12 hours to 1 (ADR 0005,
// Nachtrag 2026-12-20): the gate follows the BSI's merges, and on the BSI's
// main no two input changes came less than 64 hours apart.
var RuhefristWechsel = time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC)

// RuhefristFuer is the settle time in hours for a BSI commit with committer
// time t. It depends only on the commit, so a recorded state keeps its value.
func RuhefristFuer(t time.Time) int {
	if t.Before(RuhefristWechsel) {
		return FruehereRuhefristStunden
	}
	return RuhefristStunden
}

// Inputs are the paths given to git log and git ls-tree; the namespace
// directory stands for every entry in it.
var Inputs = []string{CatalogPath, MappingPath, NamespaceDir}

// Datei is one input file.
type Datei struct {
	Pfad    string `json:"pfad"`
	Groesse int64  `json:"groesse"`
	Blob    string `json:"blob"`
	SHA256  string `json:"sha256"`
}

// Freigabe is freigabe.json. The field order is the order of the
// specification and of the canonical form.
type Freigabe struct {
	Format               int     `json:"format"`
	BSIRepository        string  `json:"bsi_repository"`
	BSICommit            string  `json:"bsi_commit"`
	BSIDatum             string  `json:"bsi_datum"`
	FB1                  string  `json:"fb1"`
	RuhefristStunden     int     `json:"ruhefrist_stunden"`
	RuhefristErfuellt    bool    `json:"ruhefrist_erfuellt"`
	AbgeloestDurch       *string `json:"abgeloest_durch"`
	AbgeloestNachMinuten *int    `json:"abgeloest_nach_minuten"`
	Urheber              string  `json:"urheber"`
	Lizenz               string  `json:"lizenz"`
	LizenzURL            string  `json:"lizenz_url"`
	Veraendert           bool    `json:"veraendert"`
	Dateien              []Datei `json:"dateien"`
}

var (
	hex40    = regexp.MustCompile(`^[0-9a-f]{40}$`)
	hex64    = regexp.MustCompile(`^[0-9a-f]{64}$`)
	fb1RE    = regexp.MustCompile(`^fb1:[0-9a-f]{64}$`)
	nsNameRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
)

// Encode returns the canonical bytes of f: indented by two spaces, no HTML
// escaping, one line feed at the end.
func Encode(f *Freigabe) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(f); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Parse reads freigabe.json and requires its canonical form: unknown, missing,
// repeated or reordered fields all change the bytes and are rejected.
func Parse(data []byte) (*Freigabe, error) {
	if len(data) > maxFreigabeBytes {
		return nil, fmt.Errorf("%s: larger than %d bytes", FileName, maxFreigabeBytes)
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var f Freigabe
	if err := dec.Decode(&f); err != nil {
		return nil, fmt.Errorf("%s: %w", FileName, err)
	}
	if dec.More() {
		return nil, fmt.Errorf("%s: more than one JSON value", FileName)
	}
	again, err := Encode(&f)
	if err != nil {
		return nil, err
	}
	if !bytes.Equal(again, data) {
		return nil, fmt.Errorf("%s: not in the canonical form of the specification (field missing, repeated, reordered or differently written)", FileName)
	}
	return &f, nil
}

// BlobID is Git's object ID of a blob with this content.
func BlobID(data []byte) string {
	h := sha1.New() //nolint:gosec // see import
	fmt.Fprintf(h, "blob %d\x00", len(data))
	h.Write(data)
	return hex.EncodeToString(h.Sum(nil))
}

// SHA256 is the lowercase hex SHA-256 of data.
func SHA256(data []byte) string {
	s := sha256.Sum256(data)
	return hex.EncodeToString(s[:])
}

// ValidPath tells whether p is the path of an input (specification, section 1).
func ValidPath(p string) bool {
	if p == CatalogPath || p == MappingPath {
		return true
	}
	name, ok := strings.CutPrefix(p, NamespaceDir+"/")
	return ok && nsNameRE.MatchString(name) && name != "." && name != ".."
}

func limit(p string) int64 {
	if p == CatalogPath {
		return MaxCatalogBytes
	}
	return MaxOtherBytes
}

// FB1Func computes the fact book fingerprint of a state from its catalog and
// namespace files (keyed by file name).
type FB1Func func(catalog []byte, namespaces map[string][]byte) (string, error)

// Check checks a released state in dir (the folder) without the BSI
// repository (specification, section 5, first part). It returns every
// problem found; nil means the folder is as the specification requires.
func Check(dir string, fb1 FB1Func) []string {
	var problems []string
	add := func(format string, a ...any) { problems = append(problems, fmt.Sprintf(format, a...)) }

	data, err := readRegular(filepath.Join(dir, FileName), maxFreigabeBytes)
	if err != nil {
		return []string{err.Error()}
	}
	f, err := Parse(data)
	if err != nil {
		return []string{err.Error()}
	}
	problems = append(problems, checkFields(f)...)

	listed := map[string]bool{FileName: true}
	contents := map[string][]byte{}
	for _, d := range f.Dateien {
		listed[d.Pfad] = true
		if !ValidPath(d.Pfad) {
			continue // reported by checkFields
		}
		b, err := readRegular(filepath.Join(dir, filepath.FromSlash(d.Pfad)), limit(d.Pfad))
		if err != nil {
			add("%s: %v", d.Pfad, err)
			continue
		}
		if int64(len(b)) != d.Groesse {
			add("%s: %d bytes, freigabe.json says %d", d.Pfad, len(b), d.Groesse)
		}
		if id := BlobID(b); id != d.Blob {
			add("%s: blob %s, freigabe.json says %s", d.Pfad, id, d.Blob)
		}
		if s := SHA256(b); s != d.SHA256 {
			add("%s: SHA-256 %s, freigabe.json says %s", d.Pfad, s, d.SHA256)
		}
		contents[d.Pfad] = b
	}

	// Nothing else in the folder: no unlisted file, no link, nothing but
	// regular files and directories.
	err = filepath.WalkDir(dir, func(p string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		rel = filepath.ToSlash(rel)
		switch {
		case e.Type()&fs.ModeSymlink != 0:
			add("%s: a link, not a file", rel)
		case e.IsDir():
		case !e.Type().IsRegular():
			add("%s: not a regular file", rel)
		case !listed[rel]:
			add("%s: in the folder but not in freigabe.json", rel)
		}
		return nil
	})
	if err != nil {
		add("reading the folder: %v", err)
	}

	if len(problems) == 0 && fb1 != nil {
		ns := map[string][]byte{}
		for p, b := range contents {
			if name, ok := strings.CutPrefix(p, NamespaceDir+"/"); ok {
				ns[name] = b
			}
		}
		got, err := fb1(contents[CatalogPath], ns)
		switch {
		case err != nil:
			add("fact book of this state: %v", err)
		case got != f.FB1:
			add("fact book of this state has %s, freigabe.json says %s", got, f.FB1)
		}
	}
	return problems
}

// checkFields checks the fields of freigabe.json on their own.
func checkFields(f *Freigabe) []string {
	var problems []string
	add := func(format string, a ...any) { problems = append(problems, fmt.Sprintf(format, a...)) }
	if f.Format != Format {
		add("format %d, expected %d", f.Format, Format)
	}
	for _, c := range []struct{ name, got, want string }{
		{"bsi_repository", f.BSIRepository, Repository},
		{"urheber", f.Urheber, Urheber},
		{"lizenz", f.Lizenz, Lizenz},
		{"lizenz_url", f.LizenzURL, LizenzURL},
	} {
		if c.got != c.want {
			add("%s is %q, expected %q", c.name, c.got, c.want)
		}
	}
	if f.Veraendert {
		add("veraendert is true: format 1 only holds unchanged copies")
	}
	if !hex40.MatchString(f.BSICommit) {
		add("bsi_commit %q is not 40 lowercase hex digits", f.BSICommit)
	}
	if t, err := time.Parse(time.RFC3339, f.BSIDatum); err != nil {
		add("bsi_datum %q is not an RFC 3339 date", f.BSIDatum)
	} else if want := RuhefristFuer(t); f.RuhefristStunden != want {
		add("ruhefrist_stunden is %d, expected %d for a BSI commit of %s", f.RuhefristStunden, want, f.BSIDatum)
	}
	// The range of abgeloest_nach_minuten below follows the recorded value if it is a known one; any other is
	// reported above, and the range then uses the longer settle time.
	stunden := f.RuhefristStunden
	if stunden != RuhefristStunden {
		stunden = FruehereRuhefristStunden
	}
	if !fb1RE.MatchString(f.FB1) {
		add("fb1 %q is not fb1: followed by 64 lowercase hex digits", f.FB1)
	}
	switch {
	case f.RuhefristErfuellt && (f.AbgeloestDurch != nil || f.AbgeloestNachMinuten != nil):
		add("ruhefrist_erfuellt is true, so abgeloest_durch and abgeloest_nach_minuten must be null")
	case !f.RuhefristErfuellt && (f.AbgeloestDurch == nil || f.AbgeloestNachMinuten == nil):
		add("ruhefrist_erfuellt is false, so abgeloest_durch and abgeloest_nach_minuten must be set")
	case !f.RuhefristErfuellt:
		if !hex40.MatchString(*f.AbgeloestDurch) {
			add("abgeloest_durch %q is not 40 lowercase hex digits", *f.AbgeloestDurch)
		}
		if m := *f.AbgeloestNachMinuten; m < 0 || m >= stunden*60 {
			add("abgeloest_nach_minuten %d is outside 0 to %d", m, stunden*60-1)
		}
	}

	n := len(f.Dateien)
	if n == 0 || n > MaxFiles {
		add("%d files, expected 1 to %d", n, MaxFiles)
	}
	catalogs, mappings := 0, 0
	for i, d := range f.Dateien {
		if !ValidPath(d.Pfad) {
			add("%q is not an input path", d.Pfad)
		}
		if i > 0 && d.Pfad <= f.Dateien[i-1].Pfad {
			add("%q: files not sorted by path or listed twice", d.Pfad)
		}
		switch d.Pfad {
		case CatalogPath:
			catalogs++
		case MappingPath:
			mappings++
		}
		if !hex40.MatchString(d.Blob) {
			add("%s: blob %q is not 40 lowercase hex digits", d.Pfad, d.Blob)
		}
		if !hex64.MatchString(d.SHA256) {
			add("%s: sha256 %q is not 64 lowercase hex digits", d.Pfad, d.SHA256)
		}
		if d.Groesse < 0 || d.Groesse > limit(d.Pfad) {
			add("%s: size %d outside 0 to %d", d.Pfad, d.Groesse, limit(d.Pfad))
		}
	}
	if catalogs != 1 || mappings != 1 {
		add("%d catalog and %d mapping files, expected one each", catalogs, mappings)
	}
	return problems
}

// CheckModes checks the output of `git ls-files -s -- <dir>`: every file
// in the folder must be stored with mode 100644.
func CheckModes(lsFiles []byte) []string {
	var problems []string
	for _, line := range strings.Split(strings.TrimRight(string(lsFiles), "\n"), "\n") {
		if line == "" {
			continue
		}
		mode, rest, _ := strings.Cut(line, " ")
		if mode != "100644" {
			_, name, _ := strings.Cut(rest, "\t")
			problems = append(problems, fmt.Sprintf("%s: Git mode %s, expected 100644", name, mode))
		}
	}
	return problems
}

// CheckCase checks the output of `git ls-tree -r -z --name-only <commit>`: no
// path may lie under a directory that a case-insensitive file system (macOS,
// Windows) takes for the folder or one of its parents, unless it is exactly
// that directory, and no two paths in the folder may differ only in case.
// Unicode simple case folding is used (strings.EqualFold), so that for
// example the long s "ſ" counts as "s", as it does on APFS.
func CheckCase(lsTree []byte) []string {
	var problems []string
	dirSegs := strings.Split(Dir, "/")
	var inside []string
	for _, p := range strings.Split(strings.TrimSuffix(string(lsTree), "\x00"), "\x00") {
		if p == "" {
			continue
		}
		segs := strings.Split(p, "/")
		folds, exact := 0, true
		for i := 0; i < len(dirSegs) && i < len(segs)-1; i++ {
			if !strings.EqualFold(segs[i], dirSegs[i]) {
				break
			}
			folds++
			if segs[i] != dirSegs[i] {
				exact = false
			}
		}
		if folds > 0 && !exact {
			problems = append(problems, fmt.Sprintf("%q: a directory in it differs from %s only in case", p, strings.Join(dirSegs[:folds], "/")))
			continue
		}
		if folds == len(dirSegs) {
			inside = append(inside, p)
		}
	}
	for i := range inside {
		for j := i + 1; j < len(inside); j++ {
			if strings.EqualFold(inside[i], inside[j]) {
				problems = append(problems, fmt.Sprintf("%q and %q differ only in case", inside[i], inside[j]))
			}
		}
	}
	return problems
}

// CheckAttributes checks the output of `git check-attr -z text eol filter
// working-tree-encoding ident export-subst export-ignore -- <files>`: no
// attribute may let Git change the bytes of a released file on checkout,
// commit or archive download. text must be unset (the "-text" in
// .gitattributes), the others unspecified.
func CheckAttributes(out []byte) []string {
	var problems []string
	f := strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00")
	if len(f)%3 != 0 {
		return []string{"unexpected output of git check-attr"}
	}
	for i := 0; i+2 < len(f); i += 3 {
		file, attr, value := f[i], f[i+1], f[i+2]
		want := "unspecified"
		if attr == "text" {
			want = "unset"
		}
		if value != want {
			problems = append(problems, fmt.Sprintf("%s: attribute %s is %q, expected %s (it could change the bytes)", file, attr, value, want))
		}
	}
	return problems
}

// readRegular reads a regular file (not a link) of at most limit bytes.
func readRegular(p string, limit int64) ([]byte, error) {
	before, err := os.Lstat(p)
	if err != nil {
		return nil, err
	}
	if !before.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file (%s)", filepath.Base(p), before.Mode().Type())
	}
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	after, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !os.SameFile(before, after) {
		return nil, fmt.Errorf("%s changed while it was opened", filepath.Base(p))
	}
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > limit {
		return nil, fmt.Errorf("%s is larger than %d bytes", filepath.Base(p), limit)
	}
	return b, nil
}

// Write replaces the folder dir with the files and freigabe.json of f. Only
// regular files listed in the old freigabe.json, the old freigabe.json and
// then empty directories are removed; anything else in the folder stops it.
func Write(dir string, f *Freigabe, files map[string][]byte) error {
	if err := clearFolder(dir); err != nil {
		return err
	}
	paths := make([]string, 0, len(files))
	for p := range files {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	for _, p := range paths {
		if !ValidPath(p) {
			return fmt.Errorf("%q is not an input path", p)
		}
		full := filepath.Join(dir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(full, files[p], 0o644); err != nil {
			return err
		}
	}
	data, err := Encode(f)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, FileName), data, 0o644)
}

// clearFolder removes the previous released state from dir, refusing to touch
// anything the previous freigabe.json does not list.
func clearFolder(dir string) error {
	data, err := os.ReadFile(filepath.Join(dir, FileName))
	if errors.Is(err, fs.ErrNotExist) {
		entries, err := os.ReadDir(dir)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if len(entries) > 0 {
			return fmt.Errorf("%s has files but no %s; not touching it", dir, FileName)
		}
		return nil
	}
	if err != nil {
		return err
	}
	old, err := Parse(data)
	if err != nil {
		return fmt.Errorf("previous %v; not touching the folder", err)
	}
	listed := map[string]bool{FileName: true}
	for _, d := range old.Dateien {
		if !ValidPath(d.Pfad) {
			return fmt.Errorf("previous %s lists %q; not touching the folder", FileName, d.Pfad)
		}
		listed[d.Pfad] = true
	}
	var stray []string
	err = filepath.WalkDir(dir, func(p string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		rel = filepath.ToSlash(rel)
		if !e.IsDir() && (!e.Type().IsRegular() || !listed[rel]) {
			stray = append(stray, rel)
		}
		return nil
	})
	if err != nil {
		return err
	}
	if len(stray) > 0 {
		return fmt.Errorf("%s holds files the previous %s does not list (%s); not touching it", dir, FileName, strings.Join(stray, ", "))
	}
	for p := range listed {
		if err := os.Remove(filepath.Join(dir, filepath.FromSlash(p))); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	// Remove the directories that are now empty, deepest first.
	var dirs []string
	_ = filepath.WalkDir(dir, func(p string, e fs.DirEntry, err error) error {
		if err == nil && e.IsDir() && p != dir {
			dirs = append(dirs, p)
		}
		return nil
	})
	sort.Slice(dirs, func(i, j int) bool { return len(dirs[i]) > len(dirs[j]) })
	for _, d := range dirs {
		_ = os.Remove(d) // fails, and stays, if not empty
	}
	return nil
}
