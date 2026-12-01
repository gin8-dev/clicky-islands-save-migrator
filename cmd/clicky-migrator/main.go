// Command clicky-migrator is the command-line interface for diagnostics and automated testing.
// Normal users should use the GUI, ClickyIslandsSaveMigrator.exe.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/gin8-dev/clicky-islands-save-migrator/internal/buildinfo"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/discover"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/fileio"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/inspect"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/migrate"
)

const usage = `Usage:
  clicky-migrator scan [--root DIR] [--json]
      List and inspect all saves (default root: %APPDATA%\Karrot Games).
  clicky-migrator inspect [--fields] [--json] FILE
      Inspect one save file. Never modifies it.
  clicky-migrator repair --reference FRESH.bin --out OUTPUT.bin [--add-missing-achievements] SOURCE.bin
      Write a repaired copy using a fresh full-game save as reference (prototype algorithm).
      Never modifies SOURCE and never overwrites OUTPUT.
  clicky-migrator version
`

var errUsage = errors.New("invalid arguments")

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	commands := map[string]func([]string, io.Writer) error{
		"scan":    scanCmd,
		"inspect": inspectCmd,
		"repair":  repairCmd,
	}
	switch args[0] {
	case "version":
		fmt.Fprintln(stdout, buildinfo.AppName, buildinfo.Version)
		return 0
	case "-h", "--help", "help":
		fmt.Fprint(stdout, usage)
		return 0
	}
	cmd, ok := commands[args[0]]
	if !ok {
		fmt.Fprintf(stderr, "unknown command %q\n%s", args[0], usage)
		return 2
	}
	if err := cmd(args[1:], stdout); err != nil {
		fmt.Fprintln(stderr, "error:", err)
		if errors.Is(err, errUsage) {
			fmt.Fprint(stderr, usage)
			return 2
		}
		return 1
	}
	return 0
}

func newFlags(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	return fs
}

func parseFlags(fs *flag.FlagSet, args []string, positional int) error {
	if err := fs.Parse(args); err != nil {
		return fmt.Errorf("%w: %v", errUsage, err)
	}
	if fs.NArg() != positional {
		return fmt.Errorf("%w: expected %d argument(s), got %d", errUsage, positional, fs.NArg())
	}
	return nil
}

func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func scanCmd(args []string, stdout io.Writer) error {
	fs := newFlags("scan")
	root := fs.String("root", "", `folder containing "Clicky Islands" and "Clicky Islands Demo"`)
	asJSON := fs.Bool("json", false, "machine-readable output")
	if err := parseFlags(fs, args, 0); err != nil {
		return err
	}
	if *root == "" {
		r, err := discover.DefaultRoot()
		if err != nil {
			return err
		}
		*root = r
	}
	rep, err := inspect.Scan(*root)
	if err != nil {
		if errors.Is(err, discover.ErrNoSaveFolders) {
			return fmt.Errorf("%w (use --root to point at the folder that contains %q)", err, discover.FullGameDir)
		}
		return err
	}
	if *asJSON {
		return writeJSON(stdout, rep)
	}
	printScan(stdout, rep)
	return nil
}

func inspectCmd(args []string, stdout io.Writer) error {
	fs := newFlags("inspect")
	fields := fs.Bool("fields", false, "also list every root field")
	asJSON := fs.Bool("json", false, "machine-readable output")
	if err := parseFlags(fs, args, 1); err != nil {
		return err
	}
	rep, err := inspect.File(fs.Arg(0))
	if err != nil {
		return err
	}
	if *asJSON {
		return writeJSON(stdout, rep)
	}
	printFile(stdout, rep, *fields)
	return nil
}

func repairCmd(args []string, stdout io.Writer) error {
	fs := newFlags("repair")
	ref := fs.String("reference", "", "fresh full-game save used as reference")
	out := fs.String("out", "", "path of the new repaired file")
	ach := fs.Bool("add-missing-achievements", false, "also add missing achievement entries (no in-game effect; for tests)")
	if err := parseFlags(fs, args, 1); err != nil {
		return err
	}
	if *ref == "" || *out == "" {
		return fmt.Errorf("%w: --reference and --out are required", errUsage)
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
