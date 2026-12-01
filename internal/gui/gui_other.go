//go:build !windows

// Package gui is the Windows user interface. On other platforms it only points to the CLI.
package gui

import (
	"fmt"
	"os"
)

// Run reports that the GUI is Windows-only.
func Run() {
	fmt.Fprintln(os.Stderr, "The graphical wizard is only available on Windows. Use clicky-migrator instead.")
	os.Exit(2)
}
