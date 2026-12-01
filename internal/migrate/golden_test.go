package migrate

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/gin8-dev/clicky-islands-save-migrator/internal/testdata/private"
)

// TestGoldenRealSaves pins the algorithm to the repairs that were verified in the real game.
// It runs only when CLICKY_PRIVATE_DATA points at the maintainer's private save collection.
func TestGoldenRealSaves(t *testing.T) {
	dir := private.Dir(t)
	read := func(rel string) []byte {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(dir, rel))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	fresh := read(private.FreshReference)

	t.Run("pool repair reproduces repaired.bin", func(t *testing.T) {
		out, r, err := Migrate(read(private.Original), fresh, false)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(out, read(private.Repaired)) {
			t.Fatalf("output differs from the verified repair (%s)", r.Summary())
		}
	})

	t.Run("achievement repair reproduces achievements_repaired.bin", func(t *testing.T) {
		out, r, err := Migrate(read(private.BeforeAchievements), fresh, true)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(out, read(private.AchievementsRepaired)) {
			t.Fatalf("output differs from the verified repair (%s)", r.Summary())
		}
	})

	for _, rel := range []string{private.AchievementsRepaired, private.Find(t, dir, private.LiveProgressedGlob)} {
		t.Run("no-op on "+filepath.Base(rel), func(t *testing.T) {
			out, _, err := Migrate(read(rel), fresh, true)
			if err != nil || out != nil {
				t.Fatalf("expected no change, got output=%v err=%v", out != nil, err)
			}
		})
	}
}
