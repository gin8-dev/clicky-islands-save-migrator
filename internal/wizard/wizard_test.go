package wizard

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gin8-dev/clicky-islands-save-migrator/internal/discover"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/install"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/reference"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/savetest"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/texts"
)

const acct = "76561190000000001" // synthetic SteamID64

// driver behaves like a renderer: it shows pages, keeps control state and refuses disabled clicks.
type driver struct {
	t      *testing.T
	p      *Page
	in     Input
	closed bool
}

func (d *driver) show(p *Page) {
	d.t.Helper()
	if p == nil {
		d.closed = true
		return
	}
	if p == Stay {
		return
	}
	d.p, d.in = p, p.InitialInput()
	if p.Busy {
		for i := 0; i < 500; i++ {
			if next := p.Poll(); next != nil {
				d.show(next)
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		d.t.Fatal("busy page never finished")
	}
}

func (d *driver) has(id int) bool {
	for _, b := range d.p.Buttons {
		if b.ID == id {
			return true
		}
	}
	return false
}

func (d *driver) click(id int) {
	d.t.Helper()
	if !d.has(id) {
		d.t.Fatalf("page %q has no button %d", d.p.Instruction, id)
	}
	if !d.p.IsEnabled(id, d.in) {
		d.t.Fatalf("button %d on %q is disabled", id, d.p.Instruction)
	}
	d.show(d.p.OnButton(id, d.in))
}

func (d *driver) radio(id int) {
	d.t.Helper()
	for _, r := range d.p.Radios {
		if r.ID == id {
			d.in.Radio = id
			return
		}
	}
	d.t.Fatalf("page %q has no radio %d (radios %v)", d.p.Instruction, id, d.p.Radios)
}

func (d *driver) expect(instruction string) {
	d.t.Helper()
	if d.p.Instruction != instruction {
		d.t.Fatalf("on page %q (%s), want %q\ndetails: %s", d.p.Instruction, d.p.Content, instruction, d.p.Details)
	}
}

type world struct {
	app             *App
	live, demo      string
	running         []string
	liveData, demo0 []byte
}

func newWorld(t *testing.T, withLive, withDemo bool) *world {
	t.Helper()
	ref, err := reference.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	w := &world{
		live: filepath.Join(root, discover.FullGameDir, discover.SavesDir, acct+"_full_save_game_1_0_0.bin"),
		demo: filepath.Join(root, discover.DemoDir, discover.SavesDir, acct+"_demo_save_game_1_0_0.bin"),
	}
	if withLive {
		w.liveData = savetest.MustBuild(savetest.Options{TimePlayedSecs: 7200, Owned: ref.DemoArtifacts})
		write(t, w.live, w.liveData)
	}
	if withDemo {
		w.demo0 = savetest.MustBuild(savetest.Options{Order: savetest.DemoOnly, TimePlayedSecs: 3600, Owned: ref.DemoArtifacts[:4]})
		write(t, w.demo, w.demo0)
	}
	w.app = &App{Root: root, Env: install.Env{
		BackupDir:     filepath.Join(t.TempDir(), "Backups"),
		GameProcesses: func() ([]string, error) { return w.running, nil },
	}}
	return w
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

func read(t *testing.T, p string) []byte {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func start(t *testing.T, w *world) *driver {
	d := &driver{t: t}
	d.show(w.app.Start())
	d.expect(texts.WelcomeTitle)
	d.click(IDNext)
	return d
}

func TestRepairInstallVerifyRollback(t *testing.T) {
	w := newWorld(t, true, true)
	d := start(t, w)
	d.expect(texts.ScanTitle)
	if !strings.Contains(d.p.Content, "It needs the repair: 35 artifacts") {
		t.Fatalf("scan content: %s", d.p.Content)
	}
	d.radio(radioRepair)
	d.click(IDNext)
	d.expect(texts.RepairTitle)
	if !strings.Contains(d.p.Content, "(0 → 163 entries)") || !strings.Contains(d.p.Details, "tax_book ×10") {
		t.Fatalf("report: %s\n%s", d.p.Content, d.p.Details)
	}
	d.click(IDNext)
	d.expect(texts.ReadyTitle)

	// Install stays disabled until confirmed and while the game runs.
	if d.p.IsEnabled(IDInstall, d.in) {
		t.Fatal("install enabled without confirmation")
	}
	d.in.Checked = true
	w.running = []string{"Clicky Islands.exe"}
	w.app.gameKnown = false
	if d.p.IsEnabled(IDInstall, d.in) || !strings.Contains(d.p.Live(), texts.GameRunning) {
		t.Fatal("install enabled while the game runs")
	}
	w.running = nil
	w.app.gameKnown = false
	if !strings.Contains(d.p.Live(), texts.GameClosed) {
		t.Fatal("status not refreshed")
	}
	d.click(IDInstall)
	d.expect(texts.DoneTitle)
	installed := read(t, w.live)
	if bytes.Equal(installed, w.liveData) {
		t.Fatal("nothing installed")
	}

	d.click(IDCheck)
	d.expect(texts.VerifyNotPlayedTitle)

	// The player starts the game, which writes the save back unchanged except for playtime:
	// simulate a lost repair instead (Steam Cloud put the old save back).
	write(t, w.live, w.liveData)
	d.click(IDCheckAgain)
	d.expect(texts.VerifyProblemTitle)
	d.click(IDRollback)
	d.expect(texts.RestoreTitle)
	if d.p.IsEnabled(IDRestore, d.in) {
		t.Fatal("restore enabled without confirmation")
	}
	d.in.Checked = true
	d.click(IDRestore)
	d.expect(texts.RestoreDoneTitle)
	if !bytes.Equal(read(t, w.live), w.liveData) {
		t.Fatal("restore did not bring back the snapshot state")
	}
	d.click(IDStartOver)
	d.expect(texts.ScanTitle)
	if !strings.Contains(d.p.Content, "Snapshots made by this tool: 2.") {
		t.Fatalf("snapshots not listed: %s", d.p.Content)
	}
}

func TestImportDemoWithoutFullSave(t *testing.T) {
	w := newWorld(t, false, true)
	d := start(t, w)
	if !strings.Contains(d.p.Content, texts.NoLiveSave) {
		t.Fatalf("content: %s", d.p.Content)
	}
	d.radio(radioImport)
	d.click(IDNext)
	d.expect(texts.ImportTitle)
	if d.p.Check != "" {
		t.Fatal("replace confirmation shown although there is no full save")
	}
	d.click(IDNext)
	d.in.Checked = true
	d.click(IDInstall)
	d.expect(texts.DoneTitle)
	if !bytes.Equal(read(t, w.demo), w.demo0) {
		t.Fatal("demo save changed")
	}
	if _, err := os.Stat(w.live); err != nil {
		t.Fatal("full-game save not created")
	}
}

func TestImportOverExistingNeedsConfirmation(t *testing.T) {
	w := newWorld(t, true, true)
	d := start(t, w)
	d.radio(radioImport)
	d.click(IDNext)
	d.expect(texts.ImportTitle)
	if d.p.Check != texts.ImportReplaceCheck || d.p.IsEnabled(IDNext, d.in) {
		t.Fatal("replacing the full save is possible without confirmation")
	}
	if next := d.p.OnButton(IDNext, d.in); next != Stay {
		t.Fatal("handler ignores the missing confirmation")
	}
	d.in.Checked = true
	d.click(IDNext)
	d.in.Checked = true
	d.click(IDInstall)
	d.expect(texts.DoneTitle)
}

func TestNothingToDoAndBlocked(t *testing.T) {
	ref, _ := reference.Embedded()
	w := newWorld(t, true, false)
	ids := map[string]bool{}
	var all []string
	for _, a := range ref.ArtifactPool {
		if !ids[a] {
			ids[a] = true
			all = append(all, a)
		}
	}
	write(t, w.live, savetest.MustBuild(savetest.Options{TimePlayedSecs: 9000, Owned: all}))
	d := start(t, w)
	if len(d.p.Radios) != 0 || !strings.Contains(d.p.Content, texts.NothingToDo) {
		t.Fatalf("expected nothing to do: %s %v", d.p.Content, d.p.Radios)
	}

	write(t, w.live, savetest.MustBuild(savetest.Options{TimePlayedSecs: 9000, Owned: []string{"laser_artifact"}}))
	d = start(t, w)
	d.radio(radioRepair)
	d.click(IDNext)
	d.expect(texts.BlockedTitle)
	if !strings.Contains(d.p.Details, "laser_artifact") || d.has(IDNext) {
		t.Fatalf("blocked page: %s / %v", d.p.Details, d.p.Buttons)
	}
	d.click(IDBack)
	d.expect(texts.ScanTitle)
}

func TestStaleLiveSave(t *testing.T) {
	ref, _ := reference.Embedded()
	w := newWorld(t, true, false)
	write(t, filepath.Join(filepath.Dir(filepath.Dir(w.live)), discover.BackupsDir, acct+"_full_save_game_1_0_0_backup_3.bin"),
		savetest.MustBuild(savetest.Options{TimePlayedSecs: 99999, Owned: ref.DemoArtifacts}))
	d := start(t, w)
	if !strings.Contains(d.p.Content, "more playtime than your full-game save") {
		t.Fatalf("no stale warning: %s", d.p.Content)
	}
	d.radio(radioRepair)
	d.click(IDNext)
	d.expect(texts.StaleTitle)
	if d.has(IDNext) {
		t.Fatal("stale save can still be repaired from the GUI")
	}
}

func TestGameStartedDuringInstallShowsError(t *testing.T) {
	w := newWorld(t, true, false)
	d := start(t, w)
	d.radio(radioRepair)
	d.click(IDNext)
	d.click(IDNext)
	d.in.Checked = true
	if !d.p.IsEnabled(IDInstall, d.in) {
		t.Fatal("install disabled")
	}
	w.running = []string{"Clicky Islands.exe"} // starts between the last poll and the click
	d.click(IDInstall)
	d.expect(texts.ErrorTitle)
	if d.p.Content != texts.ErrorGameRunning || !bytes.Equal(read(t, w.live), w.liveData) {
		t.Fatalf("error page: %s", d.p.Content)
	}
	d.click(IDBack)
	d.expect(texts.ScanTitle)
}

func TestNoSavesAndAccounts(t *testing.T) {
	w := newWorld(t, false, false)
	d := start(t, w)
	d.expect(texts.NoSavesTitle)
	d.click(IDCheckAgain)
	d.expect(texts.NoSavesTitle)

	w = newWorld(t, true, false)
	other := filepath.Join(filepath.Dir(w.live), "76561190000000002_full_save_game_1_0_0.bin")
	write(t, other, w.liveData)
	d = start(t, w)
	d.expect(texts.AccountTitle)
	if len(d.p.Radios) != 2 {
		t.Fatalf("radios %v", d.p.Radios)
	}
	d.radio(radioAccount + 1)
	d.click(IDNext)
	d.expect(texts.ScanTitle)
}

func TestHelpLinkAndOpenFolder(t *testing.T) {
	w := newWorld(t, true, false)
	var opened []string
	w.app.Open = func(s string) error { opened = append(opened, s); return nil }
	w.app.OnLink("help")
	w.app.OnLink("unknown")
	d := start(t, w)
	d.radio(radioRepair)
	d.click(IDNext)
	d.click(IDNext)
	d.in.Checked = true
	d.click(IDInstall)
	d.click(IDOpenFolder)
	d.expect(texts.DoneTitle)
	if len(opened) != 2 || opened[0] != HelpURL || !strings.HasPrefix(opened[1], w.app.Env.BackupDir) {
		t.Fatalf("opened %v", opened)
	}
}
