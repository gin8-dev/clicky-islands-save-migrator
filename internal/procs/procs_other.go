//go:build !windows

package procs

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
)

// processNames lists executable names from /proc, which also shows Windows games running under
// Proton/Wine (their command line contains the .exe path).
func processNames() ([]string, error) {
	if runtime.GOOS != "linux" {
		return nil, errors.New("cannot check for running processes on this platform")
	}
	dirs, err := filepath.Glob("/proc/[0-9]*/cmdline")
	if err != nil {
		return nil, err
	}
	var names []string
	for _, p := range dirs {
		b, err := os.ReadFile(p)
		if err != nil || len(b) == 0 {
			continue // process exited or not readable
		}
		for _, arg := range bytes.Split(b, []byte{0}) {
			if len(arg) == 0 {
				continue
			}
			// Wine paths use backslashes.
			a := string(bytes.ReplaceAll(arg, []byte{'\\'}, []byte{'/'}))
			names = append(names, filepath.Base(a))
		}
	}
	return names, nil
}
