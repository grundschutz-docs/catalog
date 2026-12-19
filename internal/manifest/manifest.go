package manifest

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// FormatVersion is the version of MANIFEST.json.
const FormatVersion = 1

// Name is the file name of the manifest in a release.
const Name = "MANIFEST.json"

// maxFactBook bounds a decompressed fact book; the largest one of 2026 has about 1.4 MB.
const maxFactBook = 256 << 20

// maxManifest bounds MANIFEST.json; the one of 20 states has about 10 kB.
const maxManifest = 1 << 20

// Specification is the version of the fact book specification a release follows.
const Specification = "faktenbuch-v1"

// BSIRepository is the source of every state.
const BSIRepository = "https://github.com/BSI-Bund/Stand-der-Technik-Bibliothek"

// RequiredFiles must be in every release besides the fact books (ADR 0003, point 2).
var RequiredFiles = []string{"NOTICE", "CC-BY-SA-4.0.txt"}

// Manifest describes a release (ADR 0003).
type Manifest struct {
	Format           int     `json:"format"`
	Version          string  `json:"version"`
	Specification    string  `json:"specification"`
	RepositoryCommit string  `json:"repository_commit"`
	Readers          Readers `json:"readers"`
	BSI              BSI     `json:"bsi"`
	States           []State `json:"states"`
	Files            []File  `json:"files"`
}

// Readers names the two independent fact book readers that agreed on every state, by
// the git tree id of their source directory.
type Readers struct {
	Go     string `json:"go"`
	Python string `json:"python"`
	Agreed bool   `json:"agreed"`
}

// BSI names the source repository and the commit up to which states were read.
type BSI struct {
	Repository string `json:"repository"`
	Head       string `json:"head"`
}

// State is one BSI state and its fact book.
type State struct {
	Commit       string `json:"commit"`
	Date         string `json:"date"`
	FB1          string `json:"fb1"`
	File         string `json:"file"`
	Uncompressed Sum    `json:"uncompressed"`
	Compressed   Sum    `json:"compressed"`
}

// File is any other file of the release.
type File struct {
	Name string `json:"name"`
	Sum
}

// Sum is a SHA-256 and a size in bytes.
type Sum struct {
	SHA256 string `json:"sha256"`
	Bytes  int64  `json:"bytes"`
}

// Input is what Build needs besides the fact books.
type Input struct {
	Version          string
	Specification    string
	RepositoryCommit string
	Readers          Readers
	BSIHead          string
	ExtraFiles       []string // copied into the release as they are (NOTICE, licence text)
}

var (
	versionRE = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)
	commitRE  = regexp.MustCompile(`^[0-9a-f]{40}$`)
	dateRE    = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}$`)
	fb1RE     = regexp.MustCompile(`^fb1:[0-9a-f]{64}$`)
	fileRE    = regexp.MustCompile(`^faktenbuch-[0-9a-f]{12}\.jsonl\.gz$`)
)

// Build reads the states listed in states.tsv in inDir (one line per state:
// "<commit> <date> <fb1>", the fact book in "<commit>.jsonl"), compresses every fact
// book into outDir, copies the extra files and writes MANIFEST.json. For each state the
// fb1 the reader reported must equal the fb1 recomputed here.
func Build(inDir, outDir string, in Input) (*Manifest, error) {
	if !versionRE.MatchString(in.Version) {
		return nil, fmt.Errorf("version %q is not vX.Y.Z", in.Version)
	}
	if !commitRE.MatchString(in.RepositoryCommit) || !commitRE.MatchString(in.BSIHead) {
		return nil, errors.New("repository commit and BSI head must be full commit ids")
	}
	if !in.Readers.Agreed || in.Readers.Go == "" || in.Readers.Python == "" {
		return nil, errors.New("a release needs both readers and their agreement")
	}
	list, err := os.ReadFile(filepath.Join(inDir, "states.tsv"))
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return nil, err
	}
	m := &Manifest{
		Format: FormatVersion, Version: in.Version, Specification: in.Specification,
		RepositoryCommit: in.RepositoryCommit, Readers: in.Readers,
		BSI: BSI{Repository: BSIRepository, Head: in.BSIHead},
	}
	sc := bufio.NewScanner(bytes.NewReader(list))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) != 3 || !commitRE.MatchString(f[0]) || !dateRE.MatchString(f[1]) || !fb1RE.MatchString(f[2]) {
			return nil, fmt.Errorf("states.tsv: bad line %q", sc.Text())
		}
		st, err := buildState(inDir, outDir, f[0], f[1], f[2])
		if err != nil {
			return nil, err
		}
		m.States = append(m.States, st)
	}
	if len(m.States) == 0 {
		return nil, errors.New("states.tsv lists no state")
	}
	for _, p := range in.ExtraFiles {
		data, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		name := filepath.Base(p)
		if err := os.WriteFile(filepath.Join(outDir, name), data, 0o644); err != nil {
			return nil, err
		}
		m.Files = append(m.Files, File{Name: name, Sum: sum(data)})
	}
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return nil, err
	}
	return m, os.WriteFile(filepath.Join(outDir, Name), append(b, '\n'), 0o644)
}

func buildState(inDir, outDir, commit, date, fb1 string) (State, error) {
	raw, err := os.ReadFile(filepath.Join(inDir, commit+".jsonl"))
	if err != nil {
		return State{}, err
	}
	got, err := FB1(bytes.NewReader(raw))
	if err != nil {
		return State{}, fmt.Errorf("%s: %w", commit[:12], err)
	}
	if got != fb1 {
		return State{}, fmt.Errorf("%s: the reader reported %s, recomputed %s", commit[:12], fb1, got)
	}
	var gz bytes.Buffer
	w, err := gzip.NewWriterLevel(&gz, gzip.BestCompression) // no name, no modification time in the header
	if err != nil {
		return State{}, err
	}
	if _, err := w.Write(raw); err != nil {
		return State{}, err
	}
	if err := w.Close(); err != nil {
		return State{}, err
	}
	name := "faktenbuch-" + commit[:12] + ".jsonl.gz"
	if err := os.WriteFile(filepath.Join(outDir, name), gz.Bytes(), 0o644); err != nil {
		return State{}, err
	}
	return State{Commit: commit, Date: date, FB1: fb1, File: name, Uncompressed: sum(raw), Compressed: sum(gz.Bytes())}, nil
}

// Expect holds values the manifest must have; empty fields are not checked.
type Expect struct {
	Version          string
	RepositoryCommit string
	BSIHead          string
}

// Verify checks a release directory: the manifest and its metadata, every file listed in
// it and nothing else, only regular files, every checksum and size, and fb1 recomputed
// from each decompressed fact book. With vectors (conformance/states/factbook-vectors),
// the states must be exactly those of the vectors, in the same order, with the same fb1
// and uncompressed checksum. Verify returns every problem it finds.
func Verify(dir string, vectors io.Reader, want Expect) ([]string, error) {
	mp := filepath.Join(dir, Name)
	if err := regular(mp); err != nil {
		return nil, err
	}
	data, err := readLimited(mp, maxManifest)
	if err != nil {
		return nil, err
	}
	var m Manifest
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&m); err != nil {
		return nil, fmt.Errorf("%s: %w", Name, err)
	}
	var problems []string
	bad := func(format string, a ...any) { problems = append(problems, fmt.Sprintf(format, a...)) }

	if m.Format != FormatVersion {
		bad("manifest format %d, expected %d", m.Format, FormatVersion)
	}
	if !versionRE.MatchString(m.Version) {
		bad("version %q is not vX.Y.Z", m.Version)
	}
	if !m.Readers.Agreed || m.Readers.Go == "" || m.Readers.Python == "" {
		bad("the manifest does not name both readers and their agreement")
	}
	if m.Specification != Specification {
		bad("specification %q, expected %q", m.Specification, Specification)
	}
	if !commitRE.MatchString(m.RepositoryCommit) || !commitRE.MatchString(m.BSI.Head) {
		bad("repository commit and BSI head must be full commit ids")
	}
	if m.BSI.Repository != BSIRepository {
		bad("BSI repository %q, expected %q", m.BSI.Repository, BSIRepository)
	}
	if want.Version != "" && m.Version != want.Version {
		bad("version %q, expected %q", m.Version, want.Version)
	}
	if want.RepositoryCommit != "" && m.RepositoryCommit != want.RepositoryCommit {
		bad("repository commit %q, expected %q", m.RepositoryCommit, want.RepositoryCommit)
	}
	if want.BSIHead != "" && m.BSI.Head != want.BSIHead {
		bad("BSI head %q, expected %q", m.BSI.Head, want.BSIHead)
	}
	if len(m.States) == 0 {
		bad("the manifest lists no state")
	}
	listed := map[string]bool{Name: true}
	for _, st := range m.States {
		if !commitRE.MatchString(st.Commit) || !dateRE.MatchString(st.Date) || !fb1RE.MatchString(st.FB1) || !fileRE.MatchString(st.File) || st.File != "faktenbuch-"+st.Commit[:min(12, len(st.Commit))]+".jsonl.gz" {
			bad("state %q: malformed entry", st.Commit)
			continue
		}
		if listed[st.File] {
			bad("%s is listed twice", st.File)
			continue
		}
		listed[st.File] = true
		verifyState(dir, st, bad)
	}
	for _, f := range m.Files {
		if f.Name != filepath.Base(f.Name) || listed[f.Name] {
			bad("file %q: bad or duplicate name", f.Name)
			continue
		}
		listed[f.Name] = true
		data, err := readRegular(filepath.Join(dir, f.Name), maxFactBook)
		if err != nil {
			bad("%s: %v", f.Name, err)
		} else if sum(data) != f.Sum {
			bad("%s: checksum or size differs from the manifest", f.Name)
		}
	}
	for _, r := range RequiredFiles {
		if !listed[r] {
			bad("%s is missing from the manifest", r)
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if !listed[e.Name()] {
			bad("%s is in the release but not in the manifest", e.Name())
		}
	}
	if vectors != nil {
		var want [][3]string
		seen := map[string]bool{}
		sc := bufio.NewScanner(vectors)
		for n := 1; sc.Scan(); n++ {
			f := strings.Fields(sc.Text())
			if len(f) != 3 || !commitRE.MatchString(f[0]) || !fb1RE.MatchString(f[1]) || seen[f[0]] {
				return nil, fmt.Errorf("test vectors, line %d: expected one new \"<commit> <fb1> <sha256>\"", n)
			}
			seen[f[0]] = true
			want = append(want, [3]string{f[0], f[1], f[2]})
		}
		if err := sc.Err(); err != nil {
			return nil, err
		}
		if len(want) != len(m.States) {
			bad("the test vectors list %d states, the manifest %d", len(want), len(m.States))
		}
		for i := 0; i < len(want) && i < len(m.States); i++ {
			st, w := m.States[i], want[i]
			if st.Commit != w[0] {
				bad("state %d is %s, the test vectors have %s there", i+1, short(st.Commit), short(w[0]))
			} else if w[1] != st.FB1 || w[2] != st.Uncompressed.SHA256 {
				bad("state %s: fb1 or checksum differs from the test vectors", short(st.Commit))
			}
		}
	}
	return problems, nil
}

func verifyState(dir string, st State, bad func(string, ...any)) {
	gz, err := readRegular(filepath.Join(dir, st.File), maxFactBook)
	if err != nil {
		bad("%s: %v", st.File, err)
		return
	}
	if sum(gz) != st.Compressed {
		bad("%s: compressed checksum or size differs from the manifest", st.File)
	}
	r, err := gzip.NewReader(bytes.NewReader(gz))
	if err != nil {
		bad("%s: %v", st.File, err)
		return
	}
	raw, err := io.ReadAll(io.LimitReader(r, maxFactBook+1))
	if err == nil {
		err = r.Close()
	}
	if err != nil {
		bad("%s: %v", st.File, err)
		return
	}
	if len(raw) > maxFactBook {
		bad("%s: larger than %d bytes when decompressed", st.File, maxFactBook)
		return
	}
	if sum(raw) != st.Uncompressed {
		bad("%s: checksum or size of the fact book differs from the manifest", st.File)
	}
	got, err := FB1(bytes.NewReader(raw))
	if err != nil {
		bad("%s: %v", st.File, err)
	} else if got != st.FB1 {
		bad("%s: recomputed %s, the manifest says %s", st.File, short(got), short(st.FB1))
	}
}

// regular fails unless path is a regular file (no symbolic link, no directory, no device).
func regular(path string) error {
	fi, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !fi.Mode().IsRegular() {
		return fmt.Errorf("%s is not a regular file", filepath.Base(path))
	}
	return nil
}

func readRegular(path string, limit int64) ([]byte, error) {
	if err := regular(path); err != nil {
		return nil, err
	}
	return readLimited(path, limit)
}

func readLimited(path string, limit int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > limit {
		return nil, fmt.Errorf("%s is larger than %d bytes", filepath.Base(path), limit)
	}
	return b, nil
}

func sum(b []byte) Sum {
	h := sha256.Sum256(b)
	return Sum{SHA256: hex.EncodeToString(h[:]), Bytes: int64(len(b))}
}

func short(s string) string {
	s = trimFB1(s)
	if len(s) > 12 {
		return s[:12]
	}
	return s
}

// LastVersion returns the largest vX.Y.Z among tags, or "" if there is none.
func LastVersion(tags []string) string {
	var vs [][3]int
	names := map[[3]int]string{}
	for _, t := range tags {
		m := versionRE.FindStringSubmatch(strings.TrimSpace(t))
		if m == nil {
			continue
		}
		var v [3]int
		for i := 0; i < 3; i++ {
			v[i], _ = strconv.Atoi(m[i+1])
		}
		vs = append(vs, v)
		names[v] = strings.TrimSpace(t)
	}
	if len(vs) == 0 {
		return ""
	}
	sort.Slice(vs, func(i, j int) bool {
		for k := 0; k < 3; k++ {
			if vs[i][k] != vs[j][k] {
				return vs[i][k] < vs[j][k]
			}
		}
		return false
	})
	return names[vs[len(vs)-1]]
}

// Greater tells whether version a is greater than b ("" counts as smallest).
func Greater(a, b string) bool {
	if b == "" {
		return versionRE.MatchString(a)
	}
	return LastVersion([]string{a, b}) == a && a != b
}
