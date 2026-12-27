// Command formguard derives the shape of a BSI catalog state and compares it
// with the accepted shape. See internal/form for what a shape is.
//
//	formguard derive -catalog FILE [-namespaces DIR] [-accepted FILE]
//	formguard check  -catalog FILE [-namespaces DIR]  -accepted FILE
//	formguard accept -catalog FILE [-namespaces DIR]  -accepted FILE
//
// With -mapping FILE instead of -namespaces, the same commands look at the
// BSI's mapping file (ADR 0007), which has an accepted shape of its own. The
// catalog of the same state is then only used to resolve its references.
//
// check exits with 0 when nothing new was found, 1 when the state has to stop
// until a person has accepted its shape, and 2 on any error.
package main

import (
	"encoding/csv"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/grundschutz-docs/catalog/internal/form"
	"github.com/grundschutz-docs/catalog/internal/strictjson"
)

const (
	maxCatalog = 64 << 20 // bytes; the catalog of 2026-12-18 has about 6 MB
	maxCSV     = 16 << 20
	maxMapping = 16 << 20 // as in docs/spec/freigabe-v1.md; the file of 2026-12-18 has about 1.4 MB
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "usage: formguard derive|check|accept -catalog FILE [-namespaces DIR] [-accepted FILE]")
		return 2
	}
	cmd := args[0]
	if cmd != "derive" && cmd != "check" && cmd != "accept" {
		fmt.Fprintf(stderr, "formguard: unknown command %s\n", safe(cmd))
		return 2
	}
	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	fs.SetOutput(stderr)
	catalog := fs.String("catalog", "", "resolved catalog JSON of the BSI state")
	namespaces := fs.String("namespaces", "", "directory with the namespace CSV files of the same state")
	mapping := fs.String("mapping", "", "mapping file of the same state: look at its shape instead of the catalog's")
	acceptedPath := fs.String("accepted", "", "accepted shape (JSON)")
	if err := fs.Parse(args[1:]); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "formguard: unexpected argument %s\n", safe(fs.Arg(0)))
		return 2
	}
	if *catalog == "" {
		fmt.Fprintln(stderr, "formguard: -catalog is required")
		return 2
	}
	if *mapping != "" && *namespaces != "" {
		fmt.Fprintln(stderr, "formguard: -mapping and -namespaces have different accepted shapes; use one of them")
		return 2
	}
	// Without the namespace files the CSV statements would only show up as gone.
	if cmd != "derive" && *namespaces == "" && *mapping == "" {
		fmt.Fprintf(stderr, "formguard: %s needs -namespaces\n", cmd)
		return 2
	}

	var accepted *form.Form
	if *acceptedPath != "" {
		data, err := os.ReadFile(*acceptedPath)
		switch {
		case err == nil:
			if accepted, err = form.Parse(data); err != nil {
				fmt.Fprintf(stderr, "formguard: %v\n", err)
				return 2
			}
		case errors.Is(err, os.ErrNotExist) && cmd == "accept":
			accepted = &form.Form{Format: form.FormatVersion} // first state ever accepted
		default:
			fmt.Fprintf(stderr, "formguard: %v\n", err)
			return 2
		}
	}

	var knownEnums []string
	if accepted != nil {
		knownEnums = accepted.Enums
	}
	var current *form.Form
	var err error
	if *mapping != "" {
		current, err = deriveMapping(*mapping, *catalog, knownEnums)
	} else {
		current, err = deriveFiles(*catalog, *namespaces, knownEnums)
	}
	if err != nil {
		fmt.Fprintf(stderr, "formguard: %v\n", err)
		return 2
	}

	switch cmd {
	case "derive":
		return write(stdout, stderr, current)
	case "check":
		if accepted == nil {
			fmt.Fprintln(stderr, "formguard: check needs -accepted")
			return 2
		}
		r := form.Compare(accepted, current)
		report(stdout, r)
		if r.Stopped() {
			return 1
		}
		return 0
	case "accept":
		if accepted == nil {
			fmt.Fprintln(stderr, "formguard: accept needs -accepted")
			return 2
		}
		if err := writeFile(*acceptedPath, form.Accept(accepted, current)); err != nil {
			fmt.Fprintf(stderr, "formguard: %v\n", err)
			return 2
		}
		return 0
	}
	return 2 // not reached: the command was checked above
}

func readJSON(path string, limit int64) (any, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	doc, err := strictjson.Decode(f, limit)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	return doc, nil
}

func deriveMapping(mappingPath, catalogPath string, knownEnums []string) (*form.Form, error) {
	doc, err := readJSON(mappingPath, maxMapping)
	if err != nil {
		return nil, err
	}
	catalog, err := readJSON(catalogPath, maxCatalog)
	if err != nil {
		return nil, err
	}
	return form.DeriveMapping(doc, catalog, knownEnums)
}

func deriveFiles(catalogPath, nsDir string, knownEnums []string) (*form.Form, error) {
	doc, err := readJSON(catalogPath, maxCatalog)
	if err != nil {
		return nil, err
	}
	var ns form.Namespace
	if nsDir != "" {
		if ns, err = readNamespace(nsDir); err != nil {
			return nil, err
		}
	}
	return form.Derive(doc, ns, knownEnums)
}

// readNamespace lists every entry of the namespace directory and reads each CSV
// file completely: every row must have as many fields as the header.
func readNamespace(dir string) (form.Namespace, error) {
	ns := form.Namespace{Headers: map[string][]string{}, Rows: map[string]int{}, Cells: map[string][][]string{}}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ns, err
	}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() {
			ns.Dirs = append(ns.Dirs, name)
			continue
		}
		ns.Files = append(ns.Files, name)
		if !strings.EqualFold(filepath.Ext(name), ".csv") {
			continue
		}
		data, err := readLimited(filepath.Join(dir, name), maxCSV)
		if err != nil {
			return ns, err
		}
		if !utf8.Valid(data) {
			return ns, fmt.Errorf("%s: not valid UTF-8", name)
		}
		records, err := csv.NewReader(strings.NewReader(string(data))).ReadAll() // FieldsPerRecord 0: all rows as long as the header
		if err != nil {
			return ns, fmt.Errorf("%s: %w", name, err)
		}
		if len(records) == 0 {
			return ns, fmt.Errorf("%s: no header", name)
		}
		ns.Headers[name] = records[0]
		ns.Rows[name] = len(records) - 1
		ns.Cells[name] = records[1:]
	}
	if len(ns.Files) == 0 {
		return ns, fmt.Errorf("%s: no files", dir)
	}
	return ns, nil
}

func readLimited(path string, limit int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("%s: larger than %d bytes", filepath.Base(path), limit)
	}
	return data, nil
}

func report(w io.Writer, r form.Report) {
	if r.Stopped() {
		fmt.Fprintf(w, "STOP: %d reason(s). A person has to look at this state before it is used.\n", len(r.Stop))
		for _, s := range r.Stop {
			fmt.Fprintf(w, "  ! %s\n", safe(s))
		}
	} else {
		fmt.Fprintln(w, "quiet: no new shape.")
	}
	if len(r.Info) > 0 {
		fmt.Fprintf(w, "info: %d change(s) in metadata or back matter (do not stop):\n", len(r.Info))
		for _, s := range r.Info {
			fmt.Fprintf(w, "  + %s\n", safe(s))
		}
	}
	if len(r.Note) > 0 {
		fmt.Fprintln(w, "note (do not stop):")
		for _, s := range r.Note {
			fmt.Fprintf(w, "  * %s\n", safe(s))
		}
	}
	if len(r.Gone) > 0 {
		fmt.Fprintf(w, "info: %d accepted statement(s) not seen in this state (do not stop):\n", len(r.Gone))
		for _, s := range r.Gone {
			fmt.Fprintf(w, "  - %s\n", safe(s))
		}
	}
}

func write(stdout, stderr io.Writer, f *form.Form) int {
	b, err := form.Marshal(f)
	if err != nil {
		fmt.Fprintf(stderr, "formguard: %v\n", err)
		return 2
	}
	if _, err := stdout.Write(b); err != nil {
		return 2
	}
	return 0
}

// writeFile replaces path atomically: a failed write leaves the old file.
func writeFile(path string, f *form.Form) error {
	b, err := form.Marshal(f)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".accepted-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// safe makes text from the BSI data harmless to print: control characters,
// format characters (bidirectional controls, zero-width characters, the byte
// order mark) and line or paragraph separators are shown as \uXXXX, so that two
// different statements cannot look the same.
func safe(s string) string {
	var b strings.Builder
	for _, r := range s {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || r == '\u2028' || r == '\u2029' {
			fmt.Fprintf(&b, `\u%04x`, r)
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}
