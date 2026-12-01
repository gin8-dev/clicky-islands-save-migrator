//go:build windows

package procs

import (
	"errors"
	"syscall"
	"unsafe"
)

// processNames lists the executable names of all processes (Toolhelp32 snapshot).
func processNames() ([]string, error) {
	snap, err := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, err
	}
	defer syscall.CloseHandle(snap)
	var e syscall.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	var names []string
	for err = syscall.Process32First(snap, &e); err == nil; err = syscall.Process32Next(snap, &e) {
		names = append(names, syscall.UTF16ToString(e.ExeFile[:]))
	}
	if !errors.Is(err, syscall.ERROR_NO_MORE_FILES) {
		return nil, err
	}
	return names, nil
}
