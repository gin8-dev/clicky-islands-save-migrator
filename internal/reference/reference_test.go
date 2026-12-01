package reference

import (
	"encoding/json"
	"testing"

	"github.com/gin8-dev/clicky-islands-save-migrator/internal/save"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/savetest"
)

func TestEmbedded(t *testing.T) {
	r, err := Embedded()
	if err != nil {
		t.Fatal(err)
	}
	if r.GameVersion != "1.2.0" || r.SaveVersion != "1_0_0" || len(r.ArtifactPool) != 210 || r.ArtifactCount() != 45 ||
		len(r.Achievements) != 45 || len(r.DemoArtifacts) != 10 || len(r.DemoAchievements) != 15 {
		t.Fatalf("unexpected embedded reference: %d pool, %d artifacts, %d achievements", len(r.ArtifactPool), r.ArtifactCount(), len(r.Achievements))
	}
	// Repeats follow the game's rarity weights: 10 Common, 5 Rare, 2 Epic, 1 Legendary.
	byCopies := map[int]int{}
	seen := map[string]bool{}
	for _, a := range r.ArtifactPool {
		if !seen[a] {
			seen[a] = true
			byCopies[r.Copies(a)]++
		}
	}
	if byCopies[10] != 10 || byCopies[5] != 15 || byCopies[2] != 15 || byCopies[1] != 5 {
		t.Fatalf("copies distribution %v", byCopies)
	}
	for _, a := range r.Achievements {
		if a.Default != 0 {
			t.Fatalf("%s default %d", a.ID, a.Default)
		}
	}
}

func TestParseRejects(t *testing.T) {
	r, _ := Embedded()
	good, _ := json.Marshal(r)
	mutate := func(f func(m map[string]any)) []byte {
		var m map[string]any
		json.Unmarshal(good, &m)
		f(m)
		b, _ := json.Marshal(m)
		return b
	}
	cases := map[string][]byte{
		"not json":                  []byte("nope"),
		"unknown field":             mutate(func(m map[string]any) { m["extra"] = 1 }),
		"wrong format":              mutate(func(m map[string]any) { m["format"] = 2 }),
		"no pool":                   mutate(func(m map[string]any) { m["artifact_pool"] = []string{} }),
		"bad artifact name":         mutate(func(m map[string]any) { m["artifact_pool"] = []string{"x"} }),
		"demo artifact not in pool": mutate(func(m map[string]any) { m["demo_artifacts"] = []string{"laser_artifact"} }),
		"repeated achievement": mutate(func(m map[string]any) {
			a := m["achievements"].([]any)
			m["achievements"] = append(a, a[0])
		}),
		"demo achievement also full": mutate(func(m map[string]any) {
			m["demo_achievements"] = []any{m["achievements"].([]any)[0].(map[string]any)["id"]}
		}),
	}
	for name, b := range cases {
		if _, err := Parse(b); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := Parse(good); err != nil {
		t.Fatalf("round-tripped reference rejected: %v", err)
	}
}

func TestFromFreshSave(t *testing.T) {
	r, _ := Embedded()
	var ach []savetest.Achievement
	for _, a := range r.Achievements {
		ach = append(ach, savetest.Achievement{ID: a.ID})
	}
	parse := func(o savetest.Options) *save.Save {
		s, err := save.Parse(savetest.MustBuild(o))
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	got, err := FromFreshSave(parse(savetest.Options{Order: savetest.FreshFull, Pool: r.ArtifactPool, Achievements: ach}))
	if err != nil || len(got.ArtifactPool) != 210 || len(got.Achievements) != 45 {
		t.Fatalf("%v %v", err, got)
	}
	bad := map[string]savetest.Options{
		"owns artifacts": {Owned: []string{"x_artifact"}, Pool: r.ArtifactPool, Achievements: ach},
		"empty pool":     {Achievements: ach},
		"progress":       {Pool: r.ArtifactPool, Achievements: []savetest.Achievement{{ID: "a_achievement", Status: 3}}},
		"demo layout":    {Order: savetest.DemoOnly, Pool: r.ArtifactPool, Achievements: ach},
	}
	for name, o := range bad {
		if _, err := FromFreshSave(parse(o)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
