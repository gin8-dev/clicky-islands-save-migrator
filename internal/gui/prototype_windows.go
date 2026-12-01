//go:build windows

// Package gui is the Windows user interface. This file holds the interim message-box flow from the
// v0.1 prototype, now using the structural engine and the built-in reference; M4 replaces it with
// the TaskDialog wizard (see docs/decisions.md).
package gui

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"github.com/gin8-dev/clicky-islands-save-migrator/internal/buildinfo"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/fileio"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/inspect"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/migrate"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/save"
)

var (
	user32  = syscall.NewLazyDLL("user32.dll")
	comdlg  = syscall.NewLazyDLL("comdlg32.dll")
	mb      = user32.NewProc("MessageBoxW")
	openDlg = comdlg.NewProc("GetOpenFileNameW")
	saveDlg = comdlg.NewProc("GetSaveFileNameW")
	dlgErr  = comdlg.NewProc("CommDlgExtendedError")
)

func ptr(s string) *uint16 { p, _ := syscall.UTF16PtrFromString(s); return p }

func msg(s string, flags uintptr) uintptr {
	r, _, _ := mb.Call(0, uintptr(unsafe.Pointer(ptr(s))), uintptr(unsafe.Pointer(ptr(buildinfo.AppName))), flags)
	return r
}

type ofn struct {
	Size                         uint32
	Owner, Instance              uintptr
	Filter, CustomFilter         *uint16
	MaxCustomFilter, FilterIndex uint32
	File                         *uint16
	MaxFile                      uint32
	FileTitle                    *uint16
	MaxFileTitle                 uint32
	InitialDir, Title            *uint16
	Flags                        uint32
	FileOffset, FileExtension    uint16
	DefExt                       *uint16
	CustData, Hook               uintptr
	Template                     *uint16
	Reserved                     uintptr
	Reserved2, FlagsEx           uint32
}

func choose(title, dir, name string, saving bool) (string, error) {
	buf := make([]uint16, 32768)
	if name != "" {
		v, _ := syscall.UTF16FromString(name)
		copy(buf, v)
	}
	filter := []uint16{}
	for _, s := range []string{"Clicky Islands saves (*.bin)", "*.bin", "All files (*.*)", "*.*", ""} {
		v, _ := syscall.UTF16FromString(s)
		filter = append(filter, v...)
	}
	o := ofn{Filter: &filter[0], FilterIndex: 1, File: &buf[0], MaxFile: uint32(len(buf)), InitialDir: ptr(dir), Title: ptr(title), Flags: 0x800 | 0x8 | 0x4, DefExt: ptr("bin")}
	o.Size = uint32(unsafe.Sizeof(o))
	proc := openDlg
	if saving {
		proc = saveDlg
		o.Flags |= 0x2
	} else {
		o.Flags |= 0x1000
	}
	r, _, _ := proc.Call(uintptr(unsafe.Pointer(&o)))
	if r == 0 {
		v, _, _ := dlgErr.Call()
		if v != 0 {
			return "", fmt.Errorf("file dialog error %#x", v)
		}
		return "", nil
	}
	return syscall.UTF16ToString(buf), nil
}

// Run shows the wizard and reports any error in a message box.
func Run() {
	if e := wizard(); e != nil {
		msg("Migration stopped. No input save was changed.\n\n"+e.Error(), 0x10)
	}
}

func wizard() error {
	if msg("Unofficial migration utility (experimental, interim version).\n\nClose Clicky Islands and disable Steam Cloud.\n\nThis tool creates a NEW repaired copy only; it never replaces your live save.\n\nContinue?", 0x24) != 6 {
		return nil
	}
	dir := filepath.Join(os.Getenv("APPDATA"), "Karrot Games", "Clicky Islands", "saves")
	src, e := choose("Select your latest imported full-game save", dir, "", false)
	if e != nil || src == "" {
		return e
	}
	rep, e := inspect.File(src)
	if e != nil {
		return e
	}
	if rep.Layout == save.LayoutDemo {
		return errors.New("this is an untouched demo save; demo import arrives with the new wizard")
	}
	plan := rep.Migration
	out, e := plan.Apply()
	summary := fmt.Sprintf("Owned artifacts: %d (unchanged)\nArtifact pool entries: %d -> %d\nArtifacts made discoverable: %d",
		plan.Owned, plan.PoolBefore, plan.PoolAfter, len(plan.AddedArtifacts))
	switch {
	case errors.Is(e, migrate.ErrNothingToDo):
		msg(summary+"\n\nNo repair needed; no file written.", 0x40)
		return nil
	case e != nil:
		var notes []string
		for _, i := range plan.Issues {
			if i.Severity == save.Blocker {
				notes = append(notes, i.Field+": "+i.Message)
			}
		}
		return fmt.Errorf("%w\n\n%s", e, strings.Join(notes, "\n"))
	}
	if msg(summary+"\n\nCreate a repaired copy?", 0x24) != 6 {
		return nil
	}
	name := strings.TrimSuffix(filepath.Base(src), filepath.Ext(src)) + "_migrated.bin"
	docs := filepath.Join(os.Getenv("USERPROFILE"), "Documents")
	dest, e := choose("Save repaired COPY (not your live save)", docs, name, true)
	if e != nil || dest == "" {
		return e
	}
	if e = fileio.WriteNew(dest, out); e != nil {
		return fmt.Errorf("could not create new file (existing files are never overwritten): %w", e)
	}
	msg("Repaired copy created:\n"+dest+"\n\nBefore installing it, confirm your source is still your latest save. Back up your live save, then replace it with this copy using the original full-save filename. Keep Steam Cloud disabled until you test it.\n\nDo not play between generating and installing the copy.", 0x40)
	return nil
}
