package save

import (
	"strings"
	"testing"

	"github.com/gin8-dev/clicky-islands-save-migrator/internal/savetest"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/variant"
)

func parse(t *testing.T, o savetest.Options) *Save {
	t.Helper()
	s, err := Parse(savetest.MustBuild(o))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func hasIssue(s *Save, sev Severity, field, substr string) bool {
	for _, i := range s.Issues {
		if i.Severity == sev && i.Field == field && strings.Contains(i.Message, substr) {
			return true
		}
	}
	return false
}

func TestLayouts(t *testing.T) {
	for _, c := range []struct {
		order  savetest.Order
		layout Layout
	}{
		{savetest.DemoDerived, LayoutFull},
		{savetest.FreshFull, LayoutFull},
		{savetest.DemoOnly, LayoutDemo},
	} {
		s := parse(t, savetest.Options{Order: c.order})
		if s.Layout != c.layout || !s.Modifiable() {
			t.Errorf("order %d: layout %v, modifiable %v, issues %v", c.order, s.Layout, s.Modifiable(), s.Issues)
		}
	}
	s := parse(t, savetest.Options{Omit: []string{"backup_index"}})
	if s.Layout != LayoutPartial || !hasIssue(s, Warning, "", "only 3 of the 4") || !s.Modifiable() {
		t.Errorf("partial layout not reported: %v %v", s.Layout, s.Issues)
	}
}

func TestStats(t *testing.T) {
	s := parse(t, savetest.Options{
		TimePlayedSecs: 3600.5, IslandsPlayed: 3, Reputation: 250.5, Fossils: 4,
		Owned:        []string{"a_artifact", "b_artifact"},
		Pool:         []string{"c_artifact", "c_artifact", "d_artifact"},
		Skills:       []string{"x_skill"},
		Achievements: []savetest.Achievement{{ID: "one_achievement", Status: 3}, {ID: "two_achievement", Status: 1}, {ID: "three_achievement"}},
		BackupIndex:  7, IslandActive: true,
	})
	st := s.Stats
	if st.TimePlayedSecs != 3600.5 || st.IslandsPlayed != 3 || st.TotalReputation != 250.5 || st.Fossils != 4 {
		t.Errorf("scalars: %+v", st)
	}
	if len(st.UnlockedArtifacts) != 2 || len(st.ArtifactPool) != 3 || st.DistinctPoolIDs() != 2 || st.UnlockedSkills != 1 {
		t.Errorf("collections: %+v", st)
	}
	c := st.AchievementCounts()
	if len(st.Achievements) != 3 || st.Achievements[1].ID != "two_achievement" || c[Finished] != 1 || c[InProgress] != 1 || c[NotStarted] != 1 {
		t.Errorf("achievements: %+v", st.Achievements)
	}
	if st.BackupIndex == nil || *st.BackupIndex != 7 || !st.IslandActive || st.StatsHistoryEntries != 3 {
		t.Errorf("misc: %+v", st)
	}
	demo := parse(t, savetest.Options{Order: savetest.DemoOnly})
	if demo.Stats.BackupIndex != nil || demo.Stats.IslandActive {
		t.Errorf("demo save reports full-game fields: %+v", demo.Stats)
	}
}

func TestSchemaBlockers(t *testing.T) {
	cases := []struct {
		name  string
		opts  savetest.Options
		field string
		msg   string
	}{
		{"missing required", savetest.Options{Omit: []string{"artifacts_pool"}}, "artifacts_pool", "missing"},
		{"unknown field", savetest.Options{Override: map[string]variant.Value{"new_feature": variant.NewInt(1)}}, "new_feature", "unknown field"},
		{"untyped pool", savetest.Options{Override: map[string]variant.Value{"artifacts_pool": {Type: variant.Array}}}, "artifacts_pool", "expected Array[String]"},
		{"pool of ints", savetest.Options{Override: map[string]variant.Value{"artifacts_pool": {Type: variant.Array, Elem: variant.Of(variant.Int)}}}, "artifacts_pool", "Array[int]"},
		{"achievements wrong value type", savetest.Options{Override: map[string]variant.Value{"achievements_status": {Type: variant.Dictionary, Key: variant.Of(variant.String), Val: variant.Of(variant.Float)}}}, "achievements_status", "Dictionary[String, float]"},
		{"time as string", savetest.Options{Override: map[string]variant.Value{"time_played_in_secs": variant.NewString("1h")}}, "time_played_in_secs", "String"},
		{"snapshot as int", savetest.Options{Override: map[string]variant.Value{"island_snapshot": variant.NewInt(1)}}, "island_snapshot", "or Nil"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := parse(t, c.opts)
			if s.Modifiable() || !hasIssue(s, Blocker, c.field, c.msg) {
				t.Fatalf("expected blocker on %s containing %q, got %+v", c.field, c.msg, s.Issues)
			}
		})
	}
	// A field with the wrong type must not leak garbage into the stats.
	s := parse(t, savetest.Options{Override: map[string]variant.Value{"time_played_in_secs": variant.NewString("1h")}})
	if s.Stats.TimePlayedSecs != 0 {
		t.Fatalf("stats read a mistyped field: %v", s.Stats.TimePlayedSecs)
	}
}

func TestParseRejectsGarbage(t *testing.T) {
	for _, b := range [][]byte{nil, []byte("not a save at all, just text....."), make([]byte, 64)} {
		if _, err := Parse(b); err == nil {
			t.Errorf("accepted %q", b)
		}
	}
}

// FuzzParse checks that schema inspection never panics on any well-formed or malformed input.
func FuzzParse(f *testing.F) {
	f.Add(savetest.MustBuild(savetest.Options{Owned: []string{"a_artifact"}, Pool: []string{"b_artifact"}}))
	f.Add(savetest.MustBuild(savetest.Options{Order: savetest.DemoOnly}))
	f.Fuzz(func(t *testing.T, b []byte) {
		s, err := Parse(b)
		if err == nil {
			_ = s.Modifiable()
			_ = s.Stats.DistinctPoolIDs()
		}
	})
}
