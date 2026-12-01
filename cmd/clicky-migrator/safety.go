package main

import (
	"errors"
	"fmt"
	"io"
	"text/tabwriter"
	"time"

	"github.com/gin8-dev/clicky-islands-save-migrator/internal/backup"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/discover"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/inspect"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/install"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/migrate"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/reference"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/texts"
)

// errProblem marks a completed check that found problems (exit code 1 without a usage message).
var errProblem = errors.New("problems found")

func backupDir(flagValue string) (string, error) {
	if flagValue != "" {
		return flagValue, nil
	}
	return backup.DefaultDir()
}

func defaultRoot(flagValue string) (string, error) {
	if flagValue != "" {
		return flagValue, nil
	}
	return discover.DefaultRoot()
}

type installFlags struct {
	yes, allowStale, replaceExisting bool
	backupDir                        string
}

// installFlow prepares, explains and (with --yes) performs an install into the game folder.
func installFlow(w io.Writer, source string, f installFlags) error {
	job, err := install.Prepare(source, install.Options{AllowStale: f.allowStale})
	if errors.Is(err, migrate.ErrNothingToDo) {
		fmt.Fprintln(w, "Nothing to do: every artifact is already owned or can still be found.")
		return nil
	}
	if errors.Is(err, migrate.ErrNotAllowed) {
		if rep, ierr := inspect.File(source); ierr == nil {
			if ref, rerr := reference.Embedded(); rerr == nil {
				printPlan(w, rep.Migration, ref)
			}
		}
	}
	if err != nil {
		return err
	}
	ref, err := reference.Embedded()
	if err != nil {
		return err
	}
	printPlan(w, job.SourceReport.Migration, ref)
	fmt.Fprintf(w, "\nWill write: %s\n", job.Target)
	if job.NeedsReplaceConfirmation {
		fmt.Fprintln(w, "\nA full-game save already exists and would be REPLACED by the imported demo save:")
		tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
		fmt.Fprintln(tw, "  \tPLAYTIME\tISLANDS\tOWNED\tSKILLS")
		row := func(label string, r *inspect.FileReport) {
			if r == nil {
				fmt.Fprintf(tw, "  %s\t(unreadable)\n", label)
				return
			}
			st := r.Stats
			fmt.Fprintf(tw, "  %s\t%s\t%d\t%d\t%d\n", label, hours(st.TimePlayedSecs), st.IslandsPlayed, len(st.UnlockedArtifacts), st.UnlockedSkills)
		}
		row("existing full save", job.Existing)
		row("demo save", job.SourceReport)
		tw.Flush()
		if !f.replaceExisting {
			fmt.Fprintln(w, "Pass --replace-existing to confirm. The existing save goes into the snapshot first.")
		}
	}
	fmt.Fprintf(w, "\n%s\n%s\n", texts.CloseGame, texts.SteamCloudDisable)
	if !f.yes {
		fmt.Fprintln(w, "\nNothing was written. Re-run with --yes to take a snapshot and install.")
		return nil
	}
	dir, err := backupDir(f.backupDir)
	if err != nil {
		return err
	}
	res, err := install.Install(job, install.Env{BackupDir: dir}, f.replaceExisting)
	if err != nil {
		return err
	}
	fmt.Fprintf(w, "\nInstalled and verified: %s\n", res.Target)
	fmt.Fprintf(w, "Snapshot of the previous state: %s\n  in %s\n", res.Snapshot.Name, res.Snapshot.Dir)
	fmt.Fprintf(w, "\nNext steps:\n  1. %s\n  2. Quit the game, then run: clicky-migrator verify %s\n  3. %s\n", texts.InGameCheck, res.Snapshot.Name, texts.SteamCloudReenable)
	fmt.Fprintf(w, "To undo: clicky-migrator rollback --yes %s\n", res.Snapshot.Name)
	return nil
}

func snapshotCmd(args []string, w io.Writer) error {
	fs := newFlags("snapshot")
	root := fs.String("root", "", "save root (default %APPDATA%\\Karrot Games)")
	dirFlag := fs.String("backup-dir", "", "snapshot folder (default Documents\\Clicky Islands Save Migrator\\Backups)")
	if err := parseFlags(fs, args, 0); err != nil {
		return err
	}
	r, err := defaultRoot(*root)
	if err != nil {
		return err
	}
	dir, err := backupDir(*dirFlag)
	if err != nil {
		return err
	}
	if err := (install.Env{}).CheckGameClosed(); err != nil {
		return err
	}
	s, err := backup.Create(r, dir, backup.ReasonManual, time.Now())
	if err != nil {
		return err
	}
	fmt.Fprintf(w, "Snapshot %s created with %d files in\n  %s\n", s.Name, len(s.Manifest.Files), s.Dir)
	return nil
}

func snapshotsCmd(args []string, w io.Writer) error {
	fs := newFlags("snapshots")
	dirFlag := fs.String("backup-dir", "", "snapshot folder")
	asJSON := fs.Bool("json", false, "machine-readable output")
	if err := parseFlags(fs, args, 0); err != nil {
		return err
	}
	dir, err := backupDir(*dirFlag)
	if err != nil {
		return err
	}
	snaps, problems, err := backup.List(dir)
	if err != nil {
		return err
	}
	if *asJSON {
		return writeJSON(w, map[string]any{"dir": dir, "snapshots": snaps, "problems": problems})
	}
	fmt.Fprintf(w, "Snapshots in %s (newest first):\n", dir)
	if len(snaps) == 0 {
		fmt.Fprintln(w, "  none")
	}
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	for _, s := range snaps {
		live := "-"
		for _, f := range s.Manifest.Files {
			if f.Kind == discover.FullSave.String() && f.TimePlayedSecs != nil {
				live = hours(*f.TimePlayedSecs)
			}
		}
		note := ""
		if rec, err := s.InstallRecord(); err == nil && rec != nil {
			note = "followed by a " + rec.Kind + " install"
		}
		fmt.Fprintf(tw, "  %s\t%d files\tlive save %s\t%s\n", s.Name, len(s.Manifest.Files), live, note)
	}
	tw.Flush()
	for _, p := range problems {
		fmt.Fprintf(w, "  WARNING: %s\n", p)
	}
	return nil
}

func rollbackCmd(args []string, w io.Writer) error {
	fs := newFlags("rollback")
	dirFlag := fs.String("backup-dir", "", "snapshot folder")
	root := fs.String("root", "", "restore into this save root instead of the one recorded in the snapshot")
	yes := fs.Bool("yes", false, "confirm: the game is closed and the current state may be replaced")
	if err := parseFlags(fs, args, 1); err != nil {
		return err
	}
	dir, err := backupDir(*dirFlag)
	if err != nil {
		return err
	}
	s, err := backup.Open(dir, fs.Arg(0))
	if err != nil {
		return err
	}
	target := s.Manifest.Root
	if *root != "" {
		target = *root
	}
	fmt.Fprintf(w, "Rollback to snapshot %s (%d files, taken %s).\n", s.Name, len(s.Manifest.Files), s.Manifest.Created.Local().Format(time.DateTime))
	fmt.Fprintf(w, "The full game's saves and saves_backup folders under\n  %s\nwill be made identical to the snapshot. The current state is snapshotted first.\n", target)
	fmt.Fprintf(w, "%s\n", texts.CloseGame)
	if !*yes {
		fmt.Fprintln(w, "\nNothing was changed. Re-run with --yes to roll back.")
		return nil
	}
	safety, err := install.Rollback(install.Env{BackupDir: dir}, s.Name, *root)
	if err != nil {
		return err
	}
	fmt.Fprintln(w, "\nRolled back and verified.")
	if safety != nil {
		fmt.Fprintf(w, "The state before the rollback is in snapshot %s; roll back to it to undo.\n", safety.Name)
	}
	return nil
}

func verifyCmd(args []string, w io.Writer) error {
	fs := newFlags("verify")
	dirFlag := fs.String("backup-dir", "", "snapshot folder")
	asJSON := fs.Bool("json", false, "machine-readable output")
	if err := parseFlags(fs, args, 1); err != nil {
		return err
	}
	dir, err := backupDir(*dirFlag)
	if err != nil {
		return err
	}
	v, err := install.VerifyAfterPlaying(install.Env{BackupDir: dir}, fs.Arg(0))
	if err != nil {
		return err
	}
	if *asJSON {
		if err := writeJSON(w, v); err != nil {
			return err
		}
	} else {
		switch v.Status {
		case install.StatusOK:
			fmt.Fprintf(w, "OK: %d artifacts owned, %.1f minutes played since the install.\n", v.Owned, v.PlaytimeGainSecs/60)
		case install.StatusNotPlayed:
			fmt.Fprintln(w, "Not played yet.")
		default:
			fmt.Fprintln(w, "PROBLEM:")
		}
		for _, m := range v.Messages {
			fmt.Fprintf(w, "  %s\n", m)
		}
		switch v.Status {
		case install.StatusOK:
			fmt.Fprintln(w, texts.SteamCloudReenable)
		case install.StatusProblem:
			fmt.Fprintf(w, "Keep Steam Cloud off. To undo the install: clicky-migrator rollback --yes %s\n", fs.Arg(0))
		}
	}
	if v.Status == install.StatusProblem {
		return errProblem
	}
	return nil
}
