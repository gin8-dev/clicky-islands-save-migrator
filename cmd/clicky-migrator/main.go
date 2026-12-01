// Command clicky-migrator is the command-line interface for diagnostics and automated testing.
// Normal users should use the GUI, ClickyIslandsSaveMigrator.exe.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/gin8-dev/clicky-islands-save-migrator/internal/buildinfo"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/fileio"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/migrate"
)

const usage = `Usage:
  clicky-migrator repair --reference FRESH.bin --out OUTPUT.bin [--add-missing-achievements] SOURCE.bin
  clicky-migrator version

repair writes a new file and never modifies SOURCE or overwrites OUTPUT.
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	switch args[0] {
	case "version":
		fmt.Fprintln(stdout, buildinfo.AppName, buildinfo.Version)
		return 0
	case "repair":
		if err := repair(args[1:], stdout); err != nil {
			fmt.Fprintln(stderr, "error:", err)
			if errors.Is(err, errUsage) {
				fmt.Fprint(stderr, usage)
				return 2
			}
			return 1
		}
		return 0
	case "-h", "--help", "help":
		fmt.Fprint(stdout, usage)
		return 0
	default:
		fmt.Fprintf(stderr, "unknown command %q\n%s", args[0], usage)
		return 2
	}
}

var errUsage = errors.New("invalid arguments")

func repair(args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("repair", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	ref := fs.String("reference", "", "fresh full-game save used as reference")
	out := fs.String("out", "", "path of the new repaired file")
	ach := fs.Bool("add-missing-achievements", false, "also add missing achievement entries (no in-game effect; for tests)")
	if err := fs.Parse(args); err != nil {
		return fmt.Errorf("%w: %v", errUsage, err)
	}
	if fs.NArg() != 1 || *ref == "" || *out == "" {
		return errUsage
	}
	src, err := fileio.ReadSave(fs.Arg(0), migrate.MaxSaveSize)
	if err != nil {
		return err
	}
	fresh, err := fileio.ReadSave(*ref, migrate.MaxSaveSize)
	if err != nil {
		return err
	}
	result, r, err := migrate.Migrate(src, fresh, *ach)
	if err != nil {
		return err
	}
	fmt.Fprintln(stdout, r.Summary())
	if result == nil {
		fmt.Fprintln(stdout, "Nothing to repair; no file written.")
		return nil
	}
	if err := fileio.WriteNew(*out, result); err != nil {
		return err
	}
	fmt.Fprintln(stdout, "Repaired copy written to", *out)
	return nil
}
