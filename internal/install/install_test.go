package install

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gin8-dev/clicky-islands-save-migrator/internal/backup"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/discover"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/migrate"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/reference"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/savetest"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/variant"
)

const acct = "76561190000000001" // synthetic SteamID64

type fixture struct {
	root, live, demo, backups string
	liveData, demoData        []byte
	env                       Env
	running                   []string
}

func newFixture(t *testing.T, withFullSave bool) *fixture {
	t.Helper()
	ref, err := reference.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{root: t.TempDir()}
	f.live = filepath.Join(f.root, discover.FullGameDir, discover.SavesDir, acct+"_full_save_game_1_0_0.bin")
	f.demo = filepath.Join(f.root, discover.DemoDir, discover.SavesDir, acct+"_demo_save_game_1_0_0.bin")
	f.backups = filepath.Join(f.root, discover.FullGameDir, discover.BackupsDir)
	f.demoData = savetest.MustBuild(savetest.Options{Order: savetest.DemoOnly, TimePlayedSecs: 500, Owned: ref.DemoArtifacts[:5]})
	write(t, f.demo, f.demoData)
	if withFullSave {
		f.liveData = savetest.MustBuild(savetest.Options{TimePlayedSecs: 1000, Owned: ref.DemoArtifacts, BackupIndex: 2})
		write(t, f.live, f.liveData)
		write(t, filepath.Join(f.backups, acct+"_full_save_game_1_0_0_backup_1.bin"),
			savetest.MustBuild(savetest.Options{TimePlayedSecs: 990, Owned: ref.DemoArtifacts, BackupIndex: 1}))
	}
	f.env = Env{
		BackupDir:     filepath.Join(t.TempDir(), "Backups"),
		GameProcesses: func() ([]string, error) { return f.running, nil },
		Now:           func() time.Time { return time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC) },
	}
	return f
}

func write(t *testing.T, p string, b []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, b, 0o600); err != nil {
		t.Fatal(err)
	}
}

func content(t *testing.T, p string) []byte {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func snapshotCount(t *testing.T, f *fixture) int {
	t.Helper()
	s, _, err := backup.List(f.env.BackupDir)
	if err != nil {
		t.Fatal(err)
	}
	return len(s)
}

func TestRepairInstall(t *testing.T) {
	f := newFixture(t, true)
	job, err := Prepare(f.live, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if job.Kind != Repair || job.Target != f.live || job.NeedsReplaceConfirmation {
		t.Fatalf("%+v", job)
	}
	res, err := Install(job, f.env, false)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(content(t, f.live), job.Output) {
		t.Fatal("live save is not the verified output")
	}
	snapOrig, err := res.Snapshot.ReadFile("Clicky Islands/saves/" + acct + "_full_save_game_1_0_0.bin")
	if err != nil || !bytes.Equal(snapOrig, f.liveData) || res.Snapshot.Manifest.Reason != backup.ReasonBeforeRepair {
		t.Fatalf("snapshot does not hold the original: %v", err)
	}
	if rec, err := res.Snapshot.InstallRecord(); err != nil || rec.InstalledSHA != job.OutputSHA || rec.Kind != "repair" {
		t.Fatalf("install record %+v %v", rec, err)
	}
	if _, err := Prepare(f.live, Options{}); !errors.Is(err, migrate.ErrNothingToDo) {
		t.Fatalf("second run: %v", err)
	}
	if !bytes.Equal(content(t, f.demo), f.demoData) {
		t.Fatal("demo save changed")
	}
}

func TestGameRunningBlocksWithoutSnapshot(t *testing.T) {
	f := newFixture(t, true)
	job, _ := Prepare(f.live, Options{})
	f.running = []string{"Clicky Islands.exe"}
	if _, err := Install(job, f.env, false); !errors.Is(err, ErrGameRunning) {
		t.Fatalf("got %v", err)
	}
	if snapshotCount(t, f) != 0 || !bytes.Equal(content(t, f.live), f.liveData) {
		t.Fatal("something was written while the game runs")
	}
}

func TestGameStartedDuringSnapshot(t *testing.T) {
	f := newFixture(t, true)
	job, _ := Prepare(f.live, Options{})
	f.env.afterSnapshot = func() { f.running = []string{"Clicky Islands.exe"} }
	if _, err := Install(job, f.env, false); !errors.Is(err, ErrGameRunning) {
		t.Fatalf("got %v", err)
	}
	if !bytes.Equal(content(t, f.live), f.liveData) {
		t.Fatal("live save written")
	}
}

func TestSourceChangedBeforeInstall(t *testing.T) {
	f := newFixture(t, true)
	job, _ := Prepare(f.live, Options{})
	played := savetest.MustBuild(savetest.Options{TimePlayedSecs: 2000})
	write(t, f.live, played) // the player continued after inspection
	if _, err := Install(job, f.env, false); !errors.Is(err, ErrSourceChanged) {
		t.Fatalf("got %v", err)
	}
	if !bytes.Equal(content(t, f.live), played) || snapshotCount(t, f) != 0 {
		t.Fatal("newer save was touched")
	}
}

func TestSourceChangedAfterSnapshot(t *testing.T) {
	f := newFixture(t, true)
	job, _ := Prepare(f.live, Options{})
	played := savetest.MustBuild(savetest.Options{TimePlayedSecs: 2000})
	f.env.afterSnapshot = func() { write(t, f.live, played) }
	if _, err := Install(job, f.env, false); !errors.Is(err, ErrSourceChanged) {
		t.Fatalf("got %v", err)
	}
	if !bytes.Equal(content(t, f.live), played) {
		t.Fatal("newer save was replaced by an older result")
	}
}

func TestStaleLiveSave(t *testing.T) {
	f := newFixture(t, true)
	write(t, filepath.Join(f.backups, acct+"_full_save_game_1_0_0_backup_0.bin"),
		savetest.MustBuild(savetest.Options{TimePlayedSecs: 5000}))
	if _, err := Prepare(f.live, Options{}); !errors.Is(err, ErrStale) {
		t.Fatalf("got %v", err)
	}
	if _, err := Prepare(f.live, Options{AllowStale: true}); err != nil {
		t.Fatalf("advanced override: %v", err)
	}
}

func TestFailedVerificationRestoresOriginal(t *testing.T) {
	f := newFixture(t, true)
	job, _ := Prepare(f.live, Options{})
	f.env.afterReplace = func(p string) { write(t, p, []byte("corrupted by a failing disk")) }
	if _, err := Install(job, f.env, false); !errors.Is(err, ErrInstallReverted) {
		t.Fatalf("got %v", err)
	}
	if !bytes.Equal(content(t, f.live), f.liveData) {
		t.Fatal("original not restored")
	}
}

func TestDemoImportWithoutFullSave(t *testing.T) {
	f := newFixture(t, false)
	job, err := Prepare(f.demo, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if job.Kind != DemoImport || job.Target != f.live || job.NeedsReplaceConfirmation || job.TargetSHA != "" {
		t.Fatalf("%+v", job)
	}
	res, err := Install(job, f.env, false)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(content(t, f.live), job.Output) || !bytes.Equal(content(t, f.demo), f.demoData) {
		t.Fatal("import result wrong or demo save modified")
	}
	if res.Snapshot.Manifest.Reason != backup.ReasonBeforeImport {
		t.Fatal(res.Snapshot.Manifest.Reason)
	}
}

func TestDemoImportOverExistingSave(t *testing.T) {
	f := newFixture(t, true)
	job, err := Prepare(f.demo, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !job.NeedsReplaceConfirmation || job.Existing == nil || job.Existing.Stats.TimePlayedSecs != 1000 {
		t.Fatalf("existing save not reported: %+v", job)
	}
	if _, err := Install(job, f.env, false); !errors.Is(err, ErrConfirmReplace) {
		t.Fatalf("got %v", err)
	}
	if snapshotCount(t, f) != 0 {
		t.Fatal("snapshot taken without confirmation")
	}
	// The full save changes after inspection: refuse even with confirmation.
	write(t, f.live, savetest.MustBuild(savetest.Options{TimePlayedSecs: 1100}))
	if _, err := Install(job, f.env, true); !errors.Is(err, ErrTargetChanged) {
		t.Fatalf("got %v", err)
	}
	job, _ = Prepare(f.demo, Options{})
	res, err := Install(job, f.env, true)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(content(t, f.live), job.Output) {
		t.Fatal("not installed")
	}
	if old, err := res.Snapshot.ReadFile("Clicky Islands/saves/" + acct + "_full_save_game_1_0_0.bin"); err != nil || bytes.Equal(old, job.Output) {
		t.Fatal("replaced full save not in the snapshot")
	}
}

func TestPrepareRejects(t *testing.T) {
	f := newFixture(t, true)
	elsewhere := filepath.Join(t.TempDir(), "x", "y", acct+"_full_save_game_1_0_0.bin")
	write(t, elsewhere, f.liveData)
	if _, err := Prepare(elsewhere, Options{}); !errors.Is(err, ErrWrongFolder) {
		t.Fatalf("copy outside the save folder: %v", err)
	}
	backupFile := filepath.Join(f.backups, acct+"_full_save_game_1_0_0_backup_1.bin")
	if _, err := Prepare(backupFile, Options{}); err == nil {
		t.Fatal("prepared a backup as the source")
	}
	if _, err := Prepare(filepath.Join(f.root, "nope.bin"), Options{}); err == nil {
		t.Fatal("prepared an unrecognised file")
	}
	ref, _ := reference.Embedded()
	write(t, f.live, savetest.MustBuild(savetest.Options{TimePlayedSecs: 2000, Owned: []string{"laser_artifact"}}))
	if _, err := Prepare(f.live, Options{}); !errors.Is(err, migrate.ErrNotAllowed) {
		t.Fatalf("unknown content: %v", err)
	}
	write(t, f.live, savetest.MustBuild(savetest.Options{Order: savetest.DemoOnly, TimePlayedSecs: 2000, Owned: ref.DemoArtifacts}))
	if _, err := Prepare(f.live, Options{}); err == nil {
		t.Fatal("repair of a demo-layout full save")
	}
}

func TestRollbackRoundTrip(t *testing.T) {
	f := newFixture(t, true)
	job, _ := Prepare(f.live, Options{})
	res, err := Install(job, f.env, false)
	if err != nil {
		t.Fatal(err)
	}
	newBackup := filepath.Join(f.backups, acct+"_full_save_game_1_0_0_backup_2.bin")
	write(t, newBackup, job.Output) // the game wrote a backup after the install

	f.env.Now = func() time.Time { return time.Date(2026, 12, 1, 13, 0, 0, 0, time.UTC) }
	f.running = []string{"Clicky Islands.exe"}
	if _, err := Rollback(f.env, res.Snapshot.Name, ""); !errors.Is(err, ErrGameRunning) {
		t.Fatalf("rollback while running: %v", err)
	}
	f.running = nil
	safety, err := Rollback(f.env, res.Snapshot.Name, "")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(content(t, f.live), f.liveData) {
		t.Fatal("live save not rolled back")
	}
	if _, err := os.Stat(newBackup); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("backup written after the snapshot was kept")
	}
	// The rollback itself can be undone.
	f.env.Now = func() time.Time { return time.Date(2026, 12, 1, 14, 0, 0, 0, time.UTC) }
	if _, err := Rollback(f.env, safety.Name, ""); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(content(t, f.live), job.Output) || !bytes.Equal(content(t, newBackup), job.Output) {
		t.Fatal("undoing the rollback did not restore the repaired state")
	}
	if _, err := Rollback(f.env, "no-such-snapshot", ""); err == nil {
		t.Fatal("rolled back to a missing snapshot")
	}
}

// played simulates the game loading the save and saving it again later.
func played(t *testing.T, b []byte, secs float64) []byte {
	t.Helper()
	file, err := variant.ParseFile(b)
	if err != nil {
		t.Fatal(err)
	}
	out, err := file.Replace(map[string]variant.Value{"time_played_in_secs": {Type: variant.Float, Float: secs, Wide: true}})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestVerifyAfterPlaying(t *testing.T) {
	f := newFixture(t, true)
	job, _ := Prepare(f.live, Options{})
	res, err := Install(job, f.env, false)
	if err != nil {
		t.Fatal(err)
	}
	check := func(want Status) *Verification {
		t.Helper()
		v, err := VerifyAfterPlaying(f.env, res.Snapshot.Name)
		if err != nil || v.Status != want {
			t.Fatalf("want %s, got %+v %v", want, v, err)
		}
		return v
	}
	check(StatusNotPlayed)
	write(t, f.live, played(t, job.Output, 1060))
	if v := check(StatusOK); v.PlaytimeGainSecs != 60 {
		t.Fatalf("gain %v", v.PlaytimeGainSecs)
	}
	write(t, f.live, played(t, f.liveData, 1060)) // Steam Cloud put back an unrepaired save
	check(StatusProblem)
	write(t, f.live, played(t, job.Output, 900)) // an older save came back
	check(StatusProblem)
	os.Remove(f.live)
	check(StatusProblem)

	plain, err := backup.Create(f.root, f.env.BackupDir, backup.ReasonManual, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := VerifyAfterPlaying(f.env, plain.Name); !errors.Is(err, ErrNotInstalled) {
		t.Fatalf("got %v", err)
	}
}
