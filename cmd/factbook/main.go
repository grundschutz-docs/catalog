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
		err = os.WriteFile(*out, data, 0o644)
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
