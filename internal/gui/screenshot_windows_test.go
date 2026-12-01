//go:build windows

package gui

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"github.com/gin8-dev/clicky-islands-save-migrator/internal/discover"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/install"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/reference"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/savetest"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/texts"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/variant"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/wizard"
)

var (
	gdi32                      = syscall.NewLazyDLL("gdi32.dll")
	procGetWindowRect          = user32.NewProc("GetWindowRect")
	procGetDC                  = user32.NewProc("GetDC")
	procReleaseDC              = user32.NewProc("ReleaseDC")
	procPrintWindow            = user32.NewProc("PrintWindow")
	procCreateCompatibleDC     = gdi32.NewProc("CreateCompatibleDC")
	procCreateCompatibleBitmap = gdi32.NewProc("CreateCompatibleBitmap")
	procSelectObject           = gdi32.NewProc("SelectObject")
	procGetDIBits              = gdi32.NewProc("GetDIBits")
	procDeleteObject           = gdi32.NewProc("DeleteObject")
	procDeleteDC               = gdi32.NewProc("DeleteDC")
)

// capture renders a window into an image with PrintWindow (works on a hidden desktop).
func capture(hwnd uintptr) image.Image {
	var rc [4]int32
	procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&rc)))
	w, h := int(rc[2]-rc[0]), int(rc[3]-rc[1])
	wdc, _, _ := procGetDC.Call(hwnd)
	defer procReleaseDC.Call(hwnd, wdc)
	mdc, _, _ := procCreateCompatibleDC.Call(wdc)
	defer procDeleteDC.Call(mdc)
	bmp, _, _ := procCreateCompatibleBitmap.Call(wdc, uintptr(w), uintptr(h))
	defer procDeleteObject.Call(bmp)
	procSelectObject.Call(mdc, bmp)
	procPrintWindow.Call(hwnd, mdc, 2)                              // PW_RENDERFULLCONTENT
	hdr := [10]uint32{40, uint32(w), uint32(-int32(h)), 1 | 32<<16} // BITMAPINFOHEADER, top-down 32 bpp
	buf := make([]byte, 4*w*h)
	procGetDIBits.Call(mdc, bmp, 0, uintptr(h), uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&hdr[0])), 0)
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < w*h; i++ {
		img.SetRGBA(i%w, i/w, color.RGBA{buf[4*i+2], buf[4*i+1], buf[4*i], 255})
	}
	return img
}

// TestScreenshots writes README screenshots of the wizard with synthetic saves into the folder
// named by CLICKY_SCREENSHOTS. Run it on Windows with:
//
//	set CLICKY_SCREENSHOTS=C:\path\to\out && gui.test.exe -test.run Screenshots
func TestScreenshots(t *testing.T) {
	out := os.Getenv("CLICKY_SCREENSHOTS")
	if out == "" {
		t.Skip("CLICKY_SCREENSHOTS not set")
	}
	ref, _ := reference.Embedded()
	// A neutral location so no user name appears in the pictures.
	base := filepath.Join(os.Getenv("PUBLIC"), "Documents", "clicky-screenshots")
	os.RemoveAll(base)
	defer os.RemoveAll(base)
	root := filepath.Join(base, "Karrot Games")
	live := filepath.Join(root, discover.FullGameDir, discover.SavesDir, "76561190000000001_full_save_game_1_0_0.bin")
	demo := filepath.Join(root, discover.DemoDir, discover.SavesDir, "76561190000000001_demo_save_game_1_0_0.bin")
	for p, o := range map[string]savetest.Options{
		live: {TimePlayedSecs: 111237, IslandsPlayed: 18, Owned: ref.DemoArtifacts, Skills: make([]string, 146)},
		demo: {Order: savetest.DemoOnly, TimePlayedSecs: 31640, IslandsPlayed: 7, Owned: ref.DemoArtifacts[:5]},
	} {
		os.MkdirAll(filepath.Dir(p), 0o700)
		if err := os.WriteFile(p, savetest.MustBuild(o), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	app := &wizard.App{Root: root, Env: install.Env{
		BackupDir:     filepath.Join(base, "Documents", "Clicky Islands Save Migrator", "Backups"),
		GameProcesses: func() ([]string, error) { return nil, nil }}}

	shots := []struct {
		page, file string
		act        func(r *renderer)
	}{
		{texts.WelcomeTitle, "1-welcome.png", func(r *renderer) { r.send(tdmClickButton, wizard.IDNext, 0) }},
		{texts.ScanTitle, "2-saves.png", func(r *renderer) { r.send(tdmClickButton, wizard.IDNext, 0) }},
		{texts.RepairTitle, "3-report.png", func(r *renderer) { r.send(tdmClickButton, wizard.IDNext, 0) }},
		{texts.ReadyTitle, "4-before-installing.png", func(r *renderer) {
			// Captured before confirming: Install is still disabled. Then confirm and install.
			r.notify(r.hwnd, tdnVerificationClicked, 1, 0, 0)
			r.send(tdmClickButton, wizard.IDInstall, 0)
		}},
		{texts.DoneTitle, "5-done.png", func(r *renderer) {
			// Simulate an hour of play after the install, then check.
			b, _ := os.ReadFile(live)
			f, _ := variant.ParseFile(b)
			played, _ := f.Replace(map[string]variant.Value{"time_played_in_secs": {Type: variant.Float, Float: 111237 + 3600, Wide: true}})
			os.WriteFile(live, played, 0o600)
			r.send(tdmClickButton, wizard.IDCheck, 0)
		}},
		{texts.VerifyOKTitle, "6-check-passed.png", func(r *renderer) { r.closing = true; r.send(tdmClickButton, wizard.IDClose, 0) }},
	}
	result := make(chan error, 1)
	go func() {
		runtime.LockOSThread()
		if err := useHiddenDesktop(); err != nil {
			result <- err
			return
		}
		r := newRenderer(app)
		next, ticks, deadline := 0, 0, time.Now().Add(60*time.Second)
		r.autopilot = func(r *renderer) {
			if time.Now().After(deadline) || next >= len(shots) {
				r.closing = true
				r.send(tdmClickButton, wizard.IDClose, 0)
				return
			}
			s := shots[next]
			if r.page.Instruction != s.page {
				ticks = 0
				return
			}
			if ticks++; ticks < 3 { // let the page settle
				return
			}
			f, err := os.Create(filepath.Join(out, s.file))
			if err == nil {
				png.Encode(f, capture(r.hwnd))
				f.Close()
			}
			next++
			ticks = 0
			s.act(r)
		}
		err := r.run(app.Start())
		if err == nil && next != len(shots) {
			err = &stuck{step: next}
		}
		result <- err
	}()
	if err := <-result; err != nil {
		t.Fatal(err)
	}
}
