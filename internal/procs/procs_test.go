package procs

import "testing"

func TestIsGame(t *testing.T) {
	for name, want := range map[string]bool{
		"Clicky Islands.exe":            true,
		"clicky islands.EXE":            true,
		"Clicky Islands Demo.exe":       true,
		"Clicky Islands.pck":            false,
		"ClickyIslandsSaveMigrator.exe": false,
		"steam.exe":                     false,
		"":                              false,
	} {
		if IsGame(name) != want {
			t.Errorf("IsGame(%q) = %v", name, !want)
		}
	}
}

// The real process list must be readable on the test platform, and no game runs in CI.
func TestGameProcesses(t *testing.T) {
	if _, err := GameProcesses(); err != nil {
		t.Fatal(err)
	}
}
