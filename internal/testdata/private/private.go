// Package private locates the maintainer's private, real save collection for golden tests.
//
// Real saves contain a Steam ID and are never committed. Tests that need them call Dir, which
// skips the test unless the CLICKY_PRIVATE_DATA environment variable points at the collection
// (the git-ignored temp-data/ folder in a maintainer checkout).
package private

import (
	"os"
	"path/filepath"
	"testing"
)

// EnvVar names the environment variable that points at the private save collection.
const EnvVar = "CLICKY_PRIVATE_DATA"

// Paths relative to the collection root.
const (
	FreshReference       = "clicky-islands-backup/fresh.bin"
	Original             = "clicky-islands-backup/original.bin"
	Repaired             = "clicky-islands-backup/repaired.bin"
	BeforeAchievements   = "clicky-islands-backup/before_achievements_20261130_154755.bin"
	AchievementsRepaired = "clicky-islands-backup/achievements_repaired.bin"
)

// Glob patterns relative to the collection root. Real filenames start with the player's Steam ID,
// which must not appear in the repository, so these files are located by pattern.
const (
	LiveProgressedGlob = "game-data/saves/*_full_save_game_1_0_0.bin"
	DemoSaveGlob       = "game-data/saves/*_demo_save_game_1_0_0.bin"
)

// Find returns the single file in dir matching pattern, relative to dir.
func Find(t testing.TB, dir, pattern string) string {
	t.Helper()
	m, err := filepath.Glob(filepath.Join(dir, pattern))
	if err != nil || len(m) != 1 {
		t.Fatalf("expected exactly one file matching %q, found %d (err %v)", pattern, len(m), err)
	}
	rel, err := filepath.Rel(dir, m[0])
	if err != nil {
		t.Fatal(err)
	}
	return rel
}

// Dir returns the collection root, or skips the test if it is not configured.
func Dir(t testing.TB) string {
	t.Helper()
	dir := os.Getenv(EnvVar)
	if dir == "" {
		t.Skipf("%s not set; skipping test against private real saves", EnvVar)
	}
	if _, err := os.Stat(filepath.Join(dir, FreshReference)); err != nil {
		t.Fatalf("%s=%q does not look like the private save collection: %v", EnvVar, dir, err)
	}
	return dir
}
