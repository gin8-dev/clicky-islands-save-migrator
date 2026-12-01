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
  Inspect (read-only):
    clicky-migrator scan [--root DIR] [--json]
        List and inspect all saves (default root: %APPDATA%\Karrot Games).
    clicky-migrator inspect [--fields] [--json] FILE
        Inspect one save file, including whether it needs the repair.
    clicky-migrator reference [--json]
        Show the built-in reference data.

  Migrate:
    clicky-migrator repair [--out NEW.bin | --install [--yes]] [options] LIVE_FULL_SAVE.bin
        Repair a demo-derived full-game save.
    clicky-migrator import-demo [--out NEW.bin | --install [--yes]] [options] LIVE_DEMO_SAVE.bin
        Convert an untouched demo save into the full game's save.
      Without --out or --install, only shows what would change. --out writes a verified copy to a
      new file. --install writes into the game's save folder: it checks the game is closed,
      takes a snapshot, re-checks fingerprints, installs atomically and verifies; it only shows
      the plan unless --yes is given.
      repair options:      --reference FRESH.bin (with --out), --allow-older-live (with --install)
      import-demo options: --replace-existing (with --install)
      --backup-dir DIR     snapshot folder (default Documents\Clicky Islands Save Migrator\Backups)

  Snapshots:
    clicky-migrator snapshot [--root DIR] [--backup-dir DIR]
    clicky-migrator snapshots [--backup-dir DIR] [--json]
    clicky-migrator verify [--backup-dir DIR] [--json] SNAPSHOT
        After installing and playing, check that the repair persisted and progress continued.
    clicky-migrator rollback [--backup-dir DIR] [--root DIR] [--yes] SNAPSHOT
        Restore the full game's save folders from a snapshot (the current state is snapshotted first).

  clicky-migrator version

Nothing is ever deleted from the snapshot folder, and --out never overwrites an existing file.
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
		"snapshot":    snapshotCmd,
		"snapshots":   snapshotsCmd,
		"rollback":    rollbackCmd,
		"verify":      verifyCmd,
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
		if errors.Is(err, errProblem) {
			return 1
		}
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
	doInstall := fs.Bool("install", false, "install into the game's save folder")
	var inst installFlags
	fs.BoolVar(&inst.yes, "yes", false, "with --install: confirm that the game is closed and Steam Cloud is off")
	fs.StringVar(&inst.backupDir, "backup-dir", "", "with --install: snapshot folder")
	refPath := ""
	ach := new(bool)
	if name == "repair" {
		fs.StringVar(&refPath, "reference", "", "use a fresh full-game save instead of the built-in reference")
		ach = fs.Bool("add-missing-achievements", false, "also add missing achievement entries (no in-game effect; for tests)")
		fs.BoolVar(&inst.allowStale, "allow-older-live", false, "with --install: proceed although a backup has more playtime")
	} else {
		fs.BoolVar(&inst.replaceExisting, "replace-existing", false, "with --install: replace an existing full-game save")
	}
	if err := parseFlags(fs, args, 1); err != nil {
		return err
	}
	if *doInstall {
		if *out != "" || refPath != "" || *ach {
			return fmt.Errorf("%w: --install cannot be combined with --out, --reference or --add-missing-achievements", errUsage)
		}
		return installFlow(stdout, fs.Arg(0), inst)
	}
	if inst.yes || inst.allowStale || inst.replaceExisting || inst.backupDir != "" {
		return fmt.Errorf("%w: --yes, --backup-dir, --allow-older-live and --replace-existing need --install", errUsage)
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
		fmt.Fprintln(stdout, "\nDry run: pass --out FILE to write a copy, or --install to install it.")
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
