// Command factbook reads one BSI state and writes its fact book
// (docs/spec/faktenbuch-v1.md).
//
//	factbook -catalog FILE -namespaces DIR [-out FILE]
//
// The fact book goes to stdout, or to FILE with -out. The fingerprint
// fb1:<hex> goes to stderr. Exit status 0 on success, 2 on any error; on an
// error no fact book is written.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/grundschutz-docs/catalog/internal/factbook"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("factbook", flag.ContinueOnError)
	fs.SetOutput(stderr)
	catalog := fs.String("catalog", "", "the resolved catalogue `FILE`")
	namespaces := fs.String("namespaces", "", "the namespace `DIR` (documentation/namespaces)")
	out := fs.String("out", "", "write the fact book to `FILE` instead of stdout")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *catalog == "" || *namespaces == "" || fs.NArg() != 0 {
		fmt.Fprintln(stderr, "usage: factbook -catalog FILE -namespaces DIR [-out FILE]")
		return 2
	}
	book, err := factbook.ReadFiles(*catalog, *namespaces)
	if err != nil {
		fmt.Fprintf(stderr, "factbook: state rejected: %v\n", err)
		return 2
	}
	data := book.JSONL()
	if *out != "" {
		err = writeAtomic(*out, data)
	} else {
		_, err = stdout.Write(data)
	}
	if err != nil {
		fmt.Fprintf(stderr, "factbook: %v\n", err)
		return 2
	}
	fmt.Fprintln(stderr, book.FB1)
	return 0
}

// writeAtomic writes data to a temporary file in the directory of path,
// syncs it and renames it over path, so that path holds either the old
// content or the whole new fact book, never a part. On an error the
// temporary file is removed.
func writeAtomic(path string, data []byte) (err error) {
	f, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer func() {
		if err != nil {
			f.Close()
			os.Remove(tmp)
		}
	}()
	if _, err = f.Write(data); err != nil {
		return err
	}
	if err = f.Chmod(0o644); err != nil {
		return err
	}
	if err = f.Sync(); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
