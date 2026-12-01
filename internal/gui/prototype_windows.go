//go:build windows

// Package gui is the Windows user interface. This file holds the v0.1 prototype's native dialogs,
// unchanged in behaviour; M4 replaces it with the TaskDialog wizard (see docs/decisions.md).
package gui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"github.com/gin8-dev/clicky-islands-save-migrator/internal/buildinfo"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/fileio"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/migrate"
)

var (
	user32 = syscall.NewLazyDLL("user32.dll")
	comdlg = syscall.NewLazyDLL("comdlg32.dll")
	mb     = user32.NewProc("MessageBoxW")
	open   = comdlg.NewProc("GetOpenFileNameW")
	save   = comdlg.NewProc("GetSaveFileNameW")
	dlgErr = comdlg.NewProc("CommDlgExtendedError")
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
	proc := open
	if saving {
		proc = save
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
	if msg("Unofficial migration utility (experimental).\n\nClose Clicky Islands and disable Steam Cloud. You need your existing imported full-game save and a separate fresh full-game reference save, with no artifacts opened or achievements earned.\n\nThis tool creates a NEW file only; it never replaces your live save.\n\nContinue?", 0x24) != 6 {
		return nil
	}
	dir := filepath.Join(os.Getenv("APPDATA"), "Karrot Games", "Clicky Islands", "saves")
	src, e := choose("1. Select your latest imported save", dir, "", false)
	if e != nil || src == "" {
		return e
	}
	don, e := choose("2. Select the fresh full-game reference save", filepath.Dir(src), "", false)
	if e != nil || don == "" {
		return e
	}
	a, e := fileio.ReadSave(src, migrate.MaxSaveSize)
	if e != nil {
		return e
	}
	b, e := fileio.ReadSave(don, migrate.MaxSaveSize)
	if e != nil {
		return e
	}
	answer := msg("Also add missing achievement definitions?\n\nYes: restore missing default entries, preserving existing statuses.\nNo: repair only the artifact pool.\nCancel: exit.\n\nAchievement repair is optional; the game may add some entries itself.", 0x23)
	if answer == 2 {
		return nil
	}
	out, r, e := migrate.Migrate(a, b, answer == 6)
	if e != nil {
		return e
	}
	if out == nil {
		msg(r.Summary()+"\n\nNo missing entries detected; no file written.", 0x40)
		return nil
	}
	if msg(r.Summary()+"\n\nCreate a migrated copy?", 0x24) != 6 {
		return nil
	}
	name := strings.TrimSuffix(filepath.Base(src), filepath.Ext(src)) + "_migrated.bin"
	dest, e := choose("3. Save migrated COPY (not your live save)", filepath.Dir(src), name, true)
	if e != nil || dest == "" {
		return e
	}
	if e = fileio.WriteNew(dest, out); e != nil {
		return fmt.Errorf("could not create new file (existing files are never overwritten): %w", e)
	}
	msg("Migrated copy created:\n"+dest+"\n\nBefore installing it, confirm your source is still your latest save. Back up your live save, then replace it with this copy using the original full-save filename. Keep Steam Cloud disabled until you test it.\n\nDo not play between generating and installing the copy.", 0x40)
	return nil
}
