package migrate

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/gin8-dev/clicky-islands-save-migrator/internal/reference"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/save"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/testdata/private"
)

// TestGoldenRealSaves pins the engine to the repairs that were verified in the real game, using
// the embedded reference instead of the fresh save. Runs only with CLICKY_PRIVATE_DATA set.
func TestGoldenRealSaves(t *testing.T) {
	dir := private.Dir(t)
	ref, err := reference.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	read := func(rel string) []byte {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(dir, rel))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	plan := func(rel string, o Options) *Plan {
		t.Helper()
		s, err := save.Parse(read(rel))
		if err != nil {
			t.Fatal(err)
		}
		return NewPlan(s, ref, o)
	}

	t.Run("pool repair reproduces repaired.bin", func(t *testing.T) {
		p := plan(private.Original, Options{})
		out, err := p.Apply()
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(out, read(private.Repaired)) || p.PoolAfter != 163 || len(p.AddedArtifacts) != 35 || !p.StartedInDemo {
			t.Fatalf("differs from the verified repair: %+v", p)
		}
	})

	t.Run("achievement option reproduces achievements_repaired.bin", func(t *testing.T) {
		out, err := plan(private.BeforeAchievements, Options{AddMissingAchievements: true}).Apply()
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(out, read(private.AchievementsRepaired)) {
			t.Fatal("differs from the verified repair")
		}
	})

	for _, rel := range []string{private.FreshReference, private.Repaired, private.AchievementsRepaired, private.Find(t, dir, private.LiveProgressedGlob)} {
		t.Run("nothing to do on "+filepath.Base(rel), func(t *testing.T) {
			p := plan(rel, Options{})
			if _, err := p.Apply(); !errors.Is(err, ErrNothingToDo) || !p.Allowed() {
				t.Fatalf("expected nothing to do, got %v; issues %v", err, p.Issues)
			}
		})
	}

	t.Run("raw demo save", func(t *testing.T) {
		p := plan(private.Find(t, dir, private.DemoSaveGlob), Options{})
		if !p.FromDemoFile || p.Owned != 5 || p.PoolBefore != 21 || p.DemoAchieve != 15 || !p.Allowed() {
			t.Fatalf("unexpected plan: %+v", p)
		}
		out, err := p.Apply()
		if err != nil {
			t.Fatal(err)
		}
		s, _ := save.Parse(out)
		if len(s.Stats.ArtifactPool) != 184 || s.Stats.DistinctPoolIDs() != 45 || s.Layout != save.LayoutDemo {
			t.Fatalf("pool %d/%d layout %v", len(s.Stats.ArtifactPool), s.Stats.DistinctPoolIDs(), s.Layout)
		}
	})
}
