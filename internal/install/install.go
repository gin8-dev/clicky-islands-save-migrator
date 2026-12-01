// Package install performs the only operations that write into the game's save folders:
// installing a migrated save, rolling back to a snapshot, and checking the result after playing.
//
// Safety rules (docs/decisions.md):
//   - nothing is written while the game runs; this is checked again right before writing;
//   - the source and the target are fingerprinted (SHA-256) when inspected and re-checked before
//     the snapshot and again right before writing, so a save that changed meanwhile is never
//     replaced by an older result;
//   - a permanent snapshot of the full game's save folders is taken first, and must contain
//     exactly the fingerprinted files;
//   - the new save is written atomically and read back; if that fails, the original is restored;
//   - a repair is refused when a backup has more playtime than the live save (likely rollback).
package install

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/gin8-dev/clicky-islands-save-migrator/internal/backup"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/discover"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/fileio"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/inspect"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/procs"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/save"
)

// Errors callers can test for.
var (
	ErrGameRunning     = errors.New("Clicky Islands is running; close the game first")
	ErrSourceChanged   = errors.New("the save changed since it was inspected; inspect it again")
	ErrTargetChanged   = errors.New("the full-game save changed since it was inspected; inspect it again")
	ErrStale           = errors.New("a backup has more playtime than the live save; the live save may have been rolled back")
	ErrConfirmReplace  = errors.New("a full-game save already exists and would be replaced; explicit confirmation is required")
	ErrWrongFolder     = errors.New("the file is not in the game's save folder")
	ErrNotInstalled    = errors.New("this snapshot was not taken before an install")
	ErrInstallReverted = errors.New("the new save could not be verified after writing; your previous save was restored")
)

// Env holds the environment of an operation. Tests replace parts of it.
type Env struct {
	BackupDir     string
	GameProcesses procs.Checker    // nil: procs.GameProcesses
	Now           func() time.Time // nil: time.Now

	// Test hooks, nil in production.
	afterSnapshot func()
	afterReplace  func(target string)
}

func (e Env) now() time.Time {
	if e.Now != nil {
		return e.Now()
	}
	return time.Now()
}

// CheckGameClosed returns ErrGameRunning if Clicky Islands is running.
func (e Env) CheckGameClosed() error {
	check := e.GameProcesses
	if check == nil {
		check = procs.GameProcesses
	}
	running, err := check()
	if err != nil {
		return fmt.Errorf("cannot check whether the game is running: %w", err)
	}
	if len(running) > 0 {
		return fmt.Errorf("%w (%s)", ErrGameRunning, strings.Join(running, ", "))
	}
	return nil
}

// Kind is the kind of install.
type Kind string

// Install kinds.
const (
	Repair     Kind = "repair"
	DemoImport Kind = "demo-import"
)

// Job is a prepared install: everything inspected, fingerprinted and computed, nothing written.
type Job struct {
	Kind    Kind
	Root    string
	Account string
	Source  string // file read
	Target  string // file written (the full game's live save)

	SourceSHA string
	TargetSHA string // "" if the target did not exist

	SourceReport *inspect.FileReport
	Existing     *inspect.FileReport // the full-game save an import would replace, if any
	Output       []byte
	OutputSHA    string

	// NeedsReplaceConfirmation is set when an import would replace an existing full-game save.
	NeedsReplaceConfirmation bool
}

// Options adjust Prepare.
type Options struct {
	// AllowStale permits a repair although a backup has more playtime than the live save
	// ("Advanced" only).
	AllowStale bool
}

// Prepare inspects the source, computes and verifies the migrated save, and records fingerprints.
// For a repair, source is the full game's live save; for a demo import, the demo's live save.
func Prepare(source string, o Options) (*Job, error) {
	abs, err := filepath.Abs(source)
	if err != nil {
		return nil, err
	}
	entry := discover.Classify(abs)
	if !entry.Supported() {
		return nil, fmt.Errorf("%s is not a supported Clicky Islands save file name", filepath.Base(abs))
	}
	dir := filepath.Dir(abs)
	root := filepath.Dir(filepath.Dir(dir))
	job := &Job{Root: root, Account: entry.Account, Source: abs}
	switch entry.Kind {
	case discover.FullSave:
		if dir != filepath.Join(root, discover.FullGameDir, discover.SavesDir) {
			return nil, ErrWrongFolder
		}
		job.Kind, job.Target = Repair, abs
	case discover.DemoSave:
		if dir != filepath.Join(root, discover.DemoDir, discover.SavesDir) {
			return nil, ErrWrongFolder
		}
		job.Kind = DemoImport
		job.Target = filepath.Join(root, discover.FullGameDir, discover.SavesDir,
			entry.Account+"_full_save_game_"+discover.SupportedVersion+".bin")
	default:
		return nil, fmt.Errorf("%s is a %s, not a live save", filepath.Base(abs), entry.Kind)
	}

	b, sum, err := fileio.HashFile(abs, save.MaxSize)
	if err != nil {
		return nil, err
	}
	job.SourceSHA = sum
	if job.SourceReport, err = inspect.Bytes(abs, b); err != nil {
		return nil, err
	}
	if job.Kind == DemoImport && job.SourceReport.Layout != save.LayoutDemo {
		return nil, errors.New("the demo save has already been changed by the full game; it cannot be imported")
	}
	if job.Kind == Repair && job.SourceReport.Layout == save.LayoutDemo {
		return nil, errors.New("the full-game save still has the demo's layout; launch the full game once, or import the demo save")
	}

	if job.Kind == DemoImport {
		tb, tsum, err := fileio.HashFile(job.Target, save.MaxSize)
		switch {
		case errors.Is(err, os.ErrNotExist):
		case err != nil:
			return nil, err
		default:
			job.TargetSHA = tsum
			job.NeedsReplaceConfirmation = true
			if job.Existing, err = inspect.Bytes(job.Target, tb); err != nil {
				job.Existing = nil // unreadable existing save: still replaced only with confirmation
			}
		}
	} else {
		job.TargetSHA = job.SourceSHA
		if !o.AllowStale {
			if err := checkStale(root, job.Account, job.SourceReport); err != nil {
				return nil, err
			}
		}
	}

	if job.Output, err = job.SourceReport.Migration.Apply(); err != nil {
		return nil, err
	}
	job.OutputSHA = fileio.SHA256(job.Output)
	return job, nil
}

// checkStale refuses when any backup of the account has more playtime than the live save.
func checkStale(root, account string, live *inspect.FileReport) error {
	rep, err := inspect.Scan(root)
	if err != nil {
		return err
	}
	for _, a := range rep.Accounts {
		if a.Account != account {
			continue
		}
		for _, f := range a.Files {
			isBackup := f.Kind == discover.RotatingBackup || f.Kind == discover.ResetBackup
			if isBackup && f.Report != nil && f.Report.Stats.TimePlayedSecs > live.Stats.TimePlayedSecs {
				return fmt.Errorf("%w: %s", ErrStale, filepath.Base(f.Path))
			}
		}
	}
	return nil
}

// fingerprint returns a file's SHA-256, or "" if it does not exist.
func fingerprint(p string) (string, error) {
	_, sum, err := fileio.HashFile(p, save.MaxSize)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	return sum, err
}

func (j *Job) checkUnchanged() error {
	if sum, err := fingerprint(j.Source); err != nil || sum != j.SourceSHA {
		return ErrSourceChanged
	}
	if sum, err := fingerprint(j.Target); err != nil || sum != j.TargetSHA {
		return ErrTargetChanged
	}
	return nil
}

func (j *Job) rel(p string) string {
	r, err := filepath.Rel(j.Root, p)
	if err != nil {
		return p
	}
	return filepath.ToSlash(r)
}

// Result describes a completed install.
type Result struct {
	Snapshot *backup.Snapshot
	Target   string
}

// Install writes the job's output to the target. confirmReplace must be true when
// NeedsReplaceConfirmation is set.
func Install(j *Job, env Env, confirmReplace bool) (*Result, error) {
	if j.NeedsReplaceConfirmation && !confirmReplace {
		return nil, ErrConfirmReplace
	}
	if err := env.CheckGameClosed(); err != nil {
		return nil, err
	}
	if err := j.checkUnchanged(); err != nil {
		return nil, err
	}
	reason := backup.ReasonBeforeRepair
	if j.Kind == DemoImport {
		reason = backup.ReasonBeforeImport
	}
	snap, err := backup.Create(j.Root, env.BackupDir, reason, env.now())
	if err != nil {
		return nil, fmt.Errorf("could not create the backup snapshot, nothing was changed: %w", err)
	}
	// The snapshot must hold exactly the fingerprinted files.
	if rec, ok := snap.Find(j.rel(j.Source)); !ok || rec.SHA256 != j.SourceSHA {
		return nil, ErrSourceChanged
	}
	if rec, ok := snap.Find(j.rel(j.Target)); ok != (j.TargetSHA != "") || (ok && rec.SHA256 != j.TargetSHA) {
		return nil, ErrTargetChanged
	}
	if env.afterSnapshot != nil {
		env.afterSnapshot()
	}

	// Last checks, immediately before writing.
	if err := env.CheckGameClosed(); err != nil {
		return nil, err
	}
	if err := j.checkUnchanged(); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(j.Target), 0o700); err != nil {
		return nil, err
	}
	if err := fileio.AtomicReplace(j.Target, j.Output); err != nil {
		return nil, fmt.Errorf("writing the new save failed, nothing was changed: %w", err)
	}
	if env.afterReplace != nil {
		env.afterReplace(j.Target)
	}
	if err := verifyInstalled(j); err != nil {
		if rerr := j.revert(snap); rerr != nil {
			return nil, fmt.Errorf("the new save could not be verified (%v) and restoring the previous save failed (%v); restore snapshot %s", err, rerr, snap.Name)
		}
		return nil, fmt.Errorf("%w (%v)", ErrInstallReverted, err)
	}

	st := j.SourceReport.Stats
	rec := backup.InstallRecord{
		Installed: env.now().UTC(), Kind: string(j.Kind), Target: j.rel(j.Target),
		SourceSHA256: j.SourceSHA, InstalledSHA: j.OutputSHA,
		TimePlayedSecs: st.TimePlayedSecs, Owned: st.UnlockedArtifacts, PoolAfter: j.SourceReport.Migration.PoolAfter,
	}
	if err := snap.WriteInstallRecord(rec); err != nil {
		return nil, fmt.Errorf("installed and verified, but the install record could not be written: %w", err)
	}
	return &Result{Snapshot: snap, Target: j.Target}, nil
}

func verifyInstalled(j *Job) error {
	b, sum, err := fileio.HashFile(j.Target, save.MaxSize)
	if err != nil {
		return err
	}
	if sum != j.OutputSHA {
		return errors.New("installed file differs from the verified result")
	}
	_, err = save.Parse(b)
	return err
}

// revert puts the target back as it was before the install.
func (j *Job) revert(snap *backup.Snapshot) error {
	if j.TargetSHA == "" {
		return os.Remove(j.Target)
	}
	b, err := snap.ReadFile(j.rel(j.Target))
	if err != nil {
		return err
	}
	if err := fileio.AtomicReplace(j.Target, b); err != nil {
		return err
	}
	if sum, err := fingerprint(j.Target); err != nil || sum != j.TargetSHA {
		return errors.New("restored file could not be verified")
	}
	return nil
}

// Rollback restores the full game's save folders from the named snapshot, after taking a new
// snapshot of the current state (so the rollback itself can be undone). root defaults to the
// root recorded in the snapshot. It returns the safety snapshot, or nil if there was nothing to
// back up.
func Rollback(env Env, name, root string) (*backup.Snapshot, error) {
	snap, err := backup.Open(env.BackupDir, name)
	if err != nil {
		return nil, err
	}
	if err := snap.Verify(); err != nil {
		return nil, err
	}
	if root == "" {
		root = snap.Manifest.Root
	}
	if err := env.CheckGameClosed(); err != nil {
		return nil, err
	}
	safety, err := backup.Create(root, env.BackupDir, backup.ReasonBeforeRollback, env.now())
	if err != nil && !errors.Is(err, backup.ErrNothingToBackUp) {
		return nil, fmt.Errorf("could not snapshot the current state, nothing was changed: %w", err)
	}
	if err := env.CheckGameClosed(); err != nil {
		return safety, err
	}
	if err := snap.RestoreTo(root); err != nil {
		if safety == nil {
			return nil, fmt.Errorf("rollback failed: %w", err)
		}
		return safety, fmt.Errorf("rollback failed; the state before the rollback is in snapshot %s: %w", safety.Name, err)
	}
	return safety, nil
}

// Status is the outcome of VerifyAfterPlaying.
type Status string

// Verification outcomes.
const (
	StatusOK        Status = "ok"
	StatusNotPlayed Status = "not-played-yet"
	StatusProblem   Status = "problem"
)

// Verification is the result of checking the live save after playing.
type Verification struct {
	Status           Status   `json:"status"`
	Messages         []string `json:"messages"`
	PlaytimeGainSecs float64  `json:"playtime_gain_secs"`
	Owned            int      `json:"owned"`
}

// VerifyAfterPlaying checks that the save installed before the named snapshot's install is still
// in place and that the game has kept the repair and moved forward.
func VerifyAfterPlaying(env Env, name string) (*Verification, error) {
	snap, err := backup.Open(env.BackupDir, name)
	if err != nil {
		return nil, err
	}
	rec, err := snap.InstallRecord()
	if err != nil {
		return nil, err
	}
	if rec == nil {
		return nil, ErrNotInstalled
	}
	target := filepath.Join(snap.Manifest.Root, filepath.FromSlash(path.Clean(rec.Target)))
	v := &Verification{}
	problem := func(format string, args ...any) {
		v.Status = StatusProblem
		v.Messages = append(v.Messages, fmt.Sprintf(format, args...))
	}
	b, sum, err := fileio.HashFile(target, save.MaxSize)
	if err != nil {
		problem("the live save cannot be read: %v", err)
		return v, nil
	}
	if sum == rec.InstalledSHA {
		v.Status = StatusNotPlayed
		v.Messages = append(v.Messages, "the game has not saved since the install: launch it, play a minute, quit, then verify again")
		return v, nil
	}
	rep, err := inspect.Bytes(target, b)
	if err != nil {
		problem("the live save cannot be parsed: %v", err)
		return v, nil
	}
	st := rep.Stats
	v.PlaytimeGainSecs = st.TimePlayedSecs - rec.TimePlayedSecs
	v.Owned = len(st.UnlockedArtifacts)
	if v.PlaytimeGainSecs < 0 {
		problem("the live save has %.0f s less playtime than the installed one: it was replaced by an older save (Steam Cloud?)", -v.PlaytimeGainSecs)
	}
	for _, a := range rec.Owned {
		if !slices.Contains(st.UnlockedArtifacts, a) {
			problem("artifact %s owned at install time is missing", a)
		}
	}
	if p := rep.Migration; p.NeedsChange() {
		problem("%d full-game artifacts can no longer be found: the repair was lost", len(p.AddedArtifacts))
	} else if !p.Allowed() {
		problem("the live save is no longer understood by this tool")
	}
	if v.Status == "" {
		v.Status = StatusOK
		v.Messages = append(v.Messages, "the repair is in place and the game has continued from it")
	}
	return v, nil
}
