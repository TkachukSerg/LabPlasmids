// Command lab-plasmids is the thin executable entry point for the Lab
// Plasmids desktop application. It parses command-line arguments and hands
// control to the root UI package; it contains no business logic.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	labplasmids "lab-plasmids"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr, labplasmids.RunApp))
}

// run parses args and starts the application, returning the process exit
// code. An empty --db value selects the default database location inside the
// application. Usage and error messages go to the supplied writers so tests
// can verify argument handling without touching the database or GUI.
func run(args []string, stdout, stderr io.Writer, runApp func(dbPath string) error) int {
	fs := flag.NewFlagSet("lab-plasmids", flag.ContinueOnError)
	// Parse diagnostics are re-emitted below with a program prefix so that
	// --help output can go to stdout instead.
	fs.SetOutput(io.Discard)
	fs.Usage = func() {}
	dbPath := fs.String("db", "", "path to the SQLite database file (default: <user config dir>/lab-plasmids/plasmids.db)")

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			writeUsage(stdout, fs)
			return 0
		}
		fmt.Fprintf(stderr, "lab-plasmids: %v\n", err)
		writeUsage(stderr, fs)
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "lab-plasmids: unexpected argument %q\n", fs.Arg(0))
		writeUsage(stderr, fs)
		return 2
	}
	if err := runApp(*dbPath); err != nil {
		fmt.Fprintf(stderr, "lab-plasmids: %v\n", err)
		return 1
	}
	return 0
}

// writeUsage prints the command usage line and flag defaults to w.
func writeUsage(w io.Writer, fs *flag.FlagSet) {
	fmt.Fprintln(w, "Usage: lab-plasmids [--db PATH]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Flags:")
	fs.SetOutput(w)
	fs.PrintDefaults()
}
