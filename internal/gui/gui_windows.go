//go:build windows

// Package gui is the Windows user interface: the wizard pages of internal/wizard shown in a
// native TaskDialog (comctl32 v6, enabled by the application manifest).
package gui

import (
	"errors"
	"os"
	"runtime"
	"syscall"
	"unsafe"

	"github.com/gin8-dev/clicky-islands-save-migrator/internal/backup"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/discover"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/install"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/texts"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/wizard"
)

var (
	user32           = syscall.NewLazyDLL("user32.dll")
	kernel32         = syscall.NewLazyDLL("kernel32.dll")
	shell32          = syscall.NewLazyDLL("shell32.dll")
	procMessageBox   = user32.NewProc("MessageBoxW")
	procCreateMutex  = kernel32.NewProc("CreateMutexW")
	procShellExecute = shell32.NewProc("ShellExecuteW")
	procCreateDesk   = user32.NewProc("CreateDesktopW")
	procSetThreadDsk = user32.NewProc("SetThreadDesktop")
)

// useHiddenDesktop moves this thread to a new, never-shown desktop so the UI self-test can run
// without showing windows or taking focus (e.g. from a running game, or in CI).
func useHiddenDesktop() error {
	const genericAll = 0x10000000
	name := u16("ClickyIslandsSaveMigratorSelftest")
	h, _, err := procCreateDesk.Call(uintptr(unsafe.Pointer(&name[0])), 0, 0, 0, genericAll, 0)
	if h == 0 {
		return err
	}
	if ok, _, err := procSetThreadDsk.Call(h); ok == 0 {
		return err
	}
	return nil
}

const (
	mbIconError         = 0x10
	mbIconInformation   = 0x40
	errorAlreadyExists  = 183
	swShowNormal        = 1
	singleInstanceMutex = `Local\gin8dev.ClickyIslandsSaveMigrator`
)

func messageBox(text string, flags uintptr) {
	t, c := u16(text), u16(texts.WindowTitle)
	procMessageBox.Call(0, uintptr(unsafe.Pointer(&t[0])), uintptr(unsafe.Pointer(&c[0])), flags)
}

// open shows a folder in Explorer or a URL in the browser.
func open(target string) error {
	verb, t := u16("open"), u16(target)
	r, _, _ := procShellExecute.Call(0, uintptr(unsafe.Pointer(&verb[0])), uintptr(unsafe.Pointer(&t[0])), 0, 0, swShowNormal)
	if r <= 32 {
		return errors.New("could not open " + target)
	}
	return nil
}

// Run shows the wizard.
func Run() {
	// The dialog and its callbacks must stay on one OS thread.
	runtime.LockOSThread()
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "--selftest":
			os.Exit(selftest(false))
		case "--selftest-ui":
			os.Exit(selftest(true))
		case "--selftest-ui-hidden":
			if err := useHiddenDesktop(); err != nil {
				os.Exit(5)
			}
			os.Exit(selftest(true))
		}
	}
	name := u16(singleInstanceMutex)
	if _, _, err := procCreateMutex.Call(0, 0, uintptr(unsafe.Pointer(&name[0]))); err == syscall.Errno(errorAlreadyExists) {
		messageBox("The Save Migrator is already running.", mbIconInformation)
		return
	}
	root, err := discover.DefaultRoot()
	if err != nil {
		messageBox(err.Error(), mbIconError)
		return
	}
	dir, err := backup.DefaultDir()
	if err != nil {
		messageBox(err.Error(), mbIconError)
		return
	}
	app := &wizard.App{Root: root, Env: install.Env{BackupDir: dir}, Open: open}
	if err := newRenderer(app).run(app.Start()); err != nil {
		messageBox(err.Error(), mbIconError)
	}
}

// selftest checks that comctl32 v6 is active (the manifest works). With ui, it also shows one page
// of every kind for a moment and closes itself, which validates the dialog structures.
// Exit codes: 0 ok, 3 TaskDialog unavailable, 4 dialog failed.
func selftest(ui bool) int {
	if procTaskDialogIndirect.Find() != nil {
		return 3
	}
	if !ui {
		return 0
	}
	pages := selftestPages()
	app := &wizard.App{}
	r := newRenderer(app)
	if err := r.run(pages); err != nil {
		return 4
	}
	return 0
}

// selftestPages chains pages that each navigate to the next on the first timer tick.
func selftestPages() *wizard.Page {
	all := []*wizard.Page{
		{Icon: wizard.InfoIcon, Instruction: "Self-test 1", Content: "Buttons and details", Details: "Details",
			Buttons: []wizard.Button{{ID: wizard.IDNext, Text: texts.BtnNext}, {ID: wizard.IDClose, Text: texts.BtnClose}}, Default: wizard.IDNext},
		{Icon: wizard.WarningIcon, Instruction: "Self-test 2", Content: "Radios and checkbox", Check: "Check",
			Radios: []wizard.Button{{ID: 300, Text: "One"}, {ID: 301, Text: "Two"}}, DefaultRadio: 301,
			Buttons: []wizard.Button{{ID: wizard.IDClose, Text: texts.BtnClose}}},
		{Instruction: "Self-test 3", Content: "Progress", Busy: true, Buttons: []wizard.Button{{ID: wizard.IDClose, Text: texts.BtnClose}}},
		{Icon: wizard.ShieldIcon, Instruction: "Self-test 4", Content: "Live", Live: func() string { return "Live text" },
			Buttons: []wizard.Button{{ID: wizard.IDClose, Text: texts.BtnClose}}},
	}
	for i := range all {
		i := i
		all[i].Poll = func() *wizard.Page {
			if i+1 < len(all) {
				return all[i+1]
			}
			return nil
		}
	}
	last := all[len(all)-1]
	ticks := 0
	last.Poll = func() *wizard.Page {
		ticks++
		if ticks > 2 {
			return &wizard.Page{Instruction: "done", Buttons: []wizard.Button{{ID: wizard.IDClose, Text: texts.BtnClose}},
				Poll: func() *wizard.Page { selftestClose = true; return nil }}
		}
		return nil
	}
	return all[0]
}

// selftestClose makes the renderer close the dialog on the next timer tick (self-test only).
var selftestClose bool
