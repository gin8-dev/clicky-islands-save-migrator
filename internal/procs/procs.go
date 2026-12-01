// Package procs detects whether Clicky Islands (full game or demo) is running. The game rewrites
// its save on exit and periodically, so no save may be changed while it runs.
package procs

import "strings"

// IsGame reports whether an executable name belongs to Clicky Islands ("Clicky Islands.exe", and
// any variant such as a demo build whose name starts the same way).
func IsGame(exe string) bool {
	n := strings.ToLower(exe)
	return strings.HasPrefix(n, "clicky islands") && strings.HasSuffix(n, ".exe")
}

// Checker returns the names of running game processes. It is a variable so tests can replace it.
type Checker func() ([]string, error)

// GameProcesses lists running Clicky Islands processes.
func GameProcesses() ([]string, error) {
	names, err := processNames()
	if err != nil {
		return nil, err
	}
	var game []string
	for _, n := range names {
		if IsGame(n) {
			game = append(game, n)
		}
	}
	return game, nil
}
