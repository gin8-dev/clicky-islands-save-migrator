//go:build windows

package gui

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/gin8-dev/clicky-islands-save-migrator/internal/backup"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/discover"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/install"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/reference"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/savetest"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/texts"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/wizard"
)

// TestWizardOnHiddenDesktop drives the real TaskDialog through a complete repair, using real
// TaskDialog messages, on an invisible desktop.
func TestWizardOnHiddenDesktop(t *testing.T) {
	ref, err := reference.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	live := filepath.Join(root, discover.FullGameDir, discover.SavesDir, "76561190000000001_full_save_game_1_0_0.bin")
	orig := savetest.MustBuild(savetest.Options{TimePlayedSecs: 7200, Owned: ref.DemoArtifacts})
	if err := os.MkdirAll(filepath.Dir(live), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(live, orig, 0o600); err != nil {
		t.Fatal(err)
	}
	backups := filepath.Join(t.TempDir(), "Backups")
	app := &wizard.App{Root: root, Env: install.Env{BackupDir: backups,
		GameProcesses: func() ([]string, error) { return nil, nil }}}

	type step struct {
		page string
		act  func(r *renderer) bool // returns true when the step is complete
	}
	click := func(id int) func(r *renderer) bool {
		return func(r *renderer) bool { r.send(tdmClickButton, uintptr(id), 0); return true }
	}
	var visited []string
	steps := []step{
		{texts.WelcomeTitle, click(wizard.IDNext)},
		{texts.ScanTitle, func(r *renderer) bool { r.send(tdmClickRadioButton, wizard.RadioRepair, 0); return true }},
		{texts.ScanTitle, func(r *renderer) bool {
			return r.in.Radio == wizard.RadioRepair && click(wizard.IDNext)(r)
		}},
		{texts.RepairTitle, click(wizard.IDNext)},
		{texts.ReadyTitle, click(wizard.IDInstall)}, // disabled: must not leave the page
		{texts.ReadyTitle, func(r *renderer) bool {
			// TDM_CLICK_VERIFICATION is ignored on a desktop that never receives input, so deliver
			// the notification a user's click produces.
			r.notify(r.hwnd, tdnVerificationClicked, 1, 0, 0)
			return true
		}},
		{texts.ReadyTitle, func(r *renderer) bool {
			return r.in.Checked && click(wizard.IDInstall)(r)
		}},
		{texts.DoneTitle, click(wizard.IDCheck)},
		{texts.VerifyNotPlayedTitle, click(wizard.IDClose)},
	}
	result := make(chan error, 1)
	go func() {
		runtime.LockOSThread() // the thread ends with the goroutine and is never reused
		if err := useHiddenDesktop(); err != nil {
			result <- err
			return
		}
		r := newRenderer(app)
		next, deadline := 0, time.Now().Add(30*time.Second)
		r.autopilot = func(r *renderer) {
			if len(visited) == 0 || visited[len(visited)-1] != r.page.Instruction {
				visited = append(visited, r.page.Instruction)
			}
			if time.Now().After(deadline) {
				r.closing = true
				r.send(tdmClickButton, wizard.IDClose, 0)
				return
			}
			if next < len(steps) && r.page.Instruction == steps[next].page && steps[next].act(r) {
				next++
			}
		}
		err := r.run(app.Start())
		if err == nil && next != len(steps) {
			err = &stuck{step: next}
		}
		result <- err
	}()
	if err := <-result; err != nil {
		t.Fatalf("%v; pages visited: %q", err, visited)
	}
	installed, _ := os.ReadFile(live)
	if bytes.Equal(installed, orig) {
		t.Fatal("the wizard did not install the repaired save")
	}
	snaps, _, _ := backup.List(backups)
	if len(snaps) != 1 {
		t.Fatalf("snapshots: %d", len(snaps))
	}
	want := []string{texts.WelcomeTitle, texts.ScanTitle, texts.RepairTitle, texts.ReadyTitle, texts.WorkingTitle, texts.DoneTitle, texts.VerifyNotPlayedTitle}
	if len(visited) != len(want) {
		t.Fatalf("visited %q, want %q", visited, want)
	}
	for i := range want {
		if visited[i] != want[i] {
			t.Fatalf("visited %q, want %q", visited, want)
		}
	}
}

type stuck struct{ step int }

func (s *stuck) Error() string { return "the wizard got stuck before step " + string(rune('0'+s.step)) }
