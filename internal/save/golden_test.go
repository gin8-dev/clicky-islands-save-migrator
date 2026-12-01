package save

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/gin8-dev/clicky-islands-save-migrator/internal/testdata/private"
)

// TestRealSaveStats checks the inspector against values established in docs/research-notes.md.
func TestRealSaveStats(t *testing.T) {
	dir := private.Dir(t)
	load := func(rel string) *Save {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(dir, rel))
		if err != nil {
			t.Fatal(err)
		}
		s, err := Parse(b)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	cases := []struct {
		rel                  string
		layout               Layout
		owned, pool, distinc int
		achievements         int
		hours                float64
	}{
		{private.FreshReference, LayoutFull, 0, 210, 45, 45, 0.036},
		{private.Original, LayoutFull, 10, 0, 0, 32, 30.899},
		{private.Repaired, LayoutFull, 10, 163, 35, 32, 30.899},
		{private.Find(t, dir, private.LiveProgressedGlob), LayoutFull, 45, 43, 22, 45, 38.559},
		{private.Find(t, dir, private.DemoSaveGlob), LayoutDemo, 5, 21, 10, 15, 8.789},
	}
	for _, c := range cases {
		s := load(c.rel)
		st := s.Stats
		hours := float64(int(st.TimePlayedSecs/3.6+0.5)) / 1000
		if s.Layout != c.layout || !s.Modifiable() || len(st.UnlockedArtifacts) != c.owned ||
			len(st.ArtifactPool) != c.pool || st.DistinctPoolIDs() != c.distinc ||
			len(st.Achievements) != c.achievements || hours != c.hours {
			t.Errorf("%s: layout %v modifiable %v owned %d pool %d/%d achievements %d hours %v; issues %v",
				filepath.Base(c.rel), s.Layout, s.Modifiable(), len(st.UnlockedArtifacts), len(st.ArtifactPool),
				st.DistinctPoolIDs(), len(st.Achievements), hours, s.Issues)
		}
	}
}
