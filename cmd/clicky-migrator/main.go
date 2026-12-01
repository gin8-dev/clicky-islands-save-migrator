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
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/reference"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/save"
)

const usage = `Usage:
  clicky-migrator scan [--root DIR] [--json]
      List and inspect all saves (default root: %APPDATA%\Karrot Games).
  clicky-migrator inspect [--fields] [--json] FILE
      Inspect one save file, including whether it needs the repair.
  clicky-migrator repair [--out OUTPUT.bin] [--reference FRESH.bin] SOURCE.bin
      Repair a demo-derived full-game save. Without --out, only shows what would change.
  clicky-migrator import-demo [--out OUTPUT.bin] DEMO.bin
      Convert an untouched demo save. Without --out, only shows what would change.
  clicky-migrator reference [--json]
      Show the built-in reference data.
  clicky-migrator version

These commands never modify their input and never overwrite an existing OUTPUT.
Installing a result into the game's save folder is done by the GUI.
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
		"scan":        scanCmd,
		"inspect":     inspectCmd,
		"repair":      func(a []string, w io.Writer) error { return migrateCmd("repair", a, w) },
		"import-demo": func(a []string, w io.Writer) error { return migrateCmd("import-demo", a, w) },
		"reference":   referenceCmd,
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

func loadReference(path string) (*reference.Reference, error) {
	if path == "" {
		return reference.Embedded()
	}
	b, err := fileio.ReadSave(path, save.MaxSize)
	if err != nil {
		return nil, err
	}
	s, err := save.Parse(b)
	if err != nil {
		return nil, fmt.Errorf("reference %s: %w", path, err)
	}
	ref, err := reference.FromFreshSave(s)
	if err != nil {
		return nil, fmt.Errorf("reference %s: %w", path, err)
	}
	// Demo IDs cannot be derived from a fresh full-game save; take them from the built-in data.
	if emb, err := reference.Embedded(); err == nil {
		ref.DemoArtifacts, ref.DemoAchievements = emb.DemoArtifacts, emb.DemoAchievements
		if err := ref.Validate(); err != nil {
			return nil, fmt.Errorf("reference %s does not match the known demo content: %w", path, err)
		}
	}
	return ref, nil
}

func migrateCmd(name string, args []string, stdout io.Writer) error {
	fs := newFlags(name)
	out := fs.String("out", "", "write the result to this new file")
	refPath := ""
	ach := new(bool)
	if name == "repair" {
		fs.StringVar(&refPath, "reference", "", "use a fresh full-game save instead of the built-in reference")
		ach = fs.Bool("add-missing-achievements", false, "also add missing achievement entries (no in-game effect; for tests)")
	}
	if err := parseFlags(fs, args, 1); err != nil {
		return err
	}
	ref, err := loadReference(refPath)
	if err != nil {
		return err
	}
	rep, err := inspect.File(fs.Arg(0))
	if err != nil {
		return err
	}
	isDemo := rep.Layout == save.LayoutDemo
	if name == "repair" && isDemo {
		return errors.New("this is an untouched demo save; use import-demo")
	}
	if name == "import-demo" && !isDemo {
		return errors.New("this is not an untouched demo save; use repair")
	}
	plan := migrate.NewPlan(rep.Save, ref, migrate.Options{AddMissingAchievements: *ach})
	printPlan(stdout, plan, ref)
	result, err := plan.Apply()
	switch {
	case errors.Is(err, migrate.ErrNothingToDo):
		fmt.Fprintln(stdout, "\nNothing to do; no file written.")
		return nil
	case err != nil:
		return err
	case *out == "":
		fmt.Fprintln(stdout, "\nDry run: pass --out FILE to write the result.")
		return nil
	}
	if err := fileio.WriteNew(*out, result); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "\nVerified result written to %s\n", *out)
	if name == "import-demo" {
		fmt.Fprintln(stdout, "To use it, it must become the full game's save (<account>_full_save_game_1_0_0.bin).")
	}
	return nil
}

func referenceCmd(args []string, stdout io.Writer) error {
	fs := newFlags("reference")
	asJSON := fs.Bool("json", false, "print the complete data")
	if err := parseFlags(fs, args, 0); err != nil {
		return err
	}
	ref, err := reference.Embedded()
	if err != nil {
		return err
	}
	if *asJSON {
		return writeJSON(stdout, ref)
	}
	fmt.Fprintf(stdout, "%s (save version %s)\n", ref.Name, ref.SaveVersion)
	fmt.Fprintf(stdout, "Artifacts: %d, initial pool %d entries\n", ref.ArtifactCount(), len(ref.ArtifactPool))
	fmt.Fprintf(stdout, "Achievements: %d\n", len(ref.Achievements))
	fmt.Fprintf(stdout, "Demo: %d artifacts, %d achievements\n", len(ref.DemoArtifacts), len(ref.DemoAchievements))
	return nil
}
