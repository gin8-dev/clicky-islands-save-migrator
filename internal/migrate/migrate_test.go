package migrate

import (
	"bytes"
	"errors"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/gin8-dev/clicky-islands-save-migrator/internal/reference"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/save"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/savetest"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/variant"
)

func embedded(t testing.TB) *reference.Reference {
	t.Helper()
	ref, err := reference.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	return ref
}

func planFor(t testing.TB, o savetest.Options, opts Options) *Plan {
	t.Helper()
	s, err := save.Parse(savetest.MustBuild(o))
	if err != nil {
		t.Fatal(err)
	}
	return NewPlan(s, embedded(t), opts)
}

// demoPool returns the reference entries of the given artifacts, as the demo bag would hold them.
func refEntries(ref *reference.Reference, ids ...string) []string {
	var out []string
	for _, a := range ref.ArtifactPool {
		if slices.Contains(ids, a) {
			out = append(out, a)
		}
	}
	return out
}

func hasIssue(p *Plan, sev save.Severity, substr string) bool {
	for _, i := range p.Issues {
		if i.Severity == sev && strings.Contains(i.Message, substr) {
			return true
		}
	}
	return false
}

func mustApply(t *testing.T, p *Plan) *save.Save {
	t.Helper()
	out, err := p.Apply()
	if err != nil {
		t.Fatalf("apply: %v; issues %v", err, p.Issues)
	}
	s, err := save.Parse(out)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestEmptyPoolDemoDerived(t *testing.T) {
	ref := embedded(t)
	p := planFor(t, savetest.Options{Owned: ref.DemoArtifacts}, Options{})
	if !p.Allowed() || !p.NeedsChange() || p.MissingBefore != 35 || p.PoolAfter != 163 || !p.StartedInDemo || p.FromDemoFile {
		t.Fatalf("%+v", p)
	}
	s := mustApply(t, p)
	for _, a := range s.Stats.ArtifactPool {
		if ref.DemoArtifact(a) {
			t.Fatalf("owned demo artifact %s was re-added", a)
		}
	}
	if s.Stats.DistinctPoolIDs() != 35 || !slices.Equal(s.Stats.UnlockedArtifacts, ref.DemoArtifacts) {
		t.Fatalf("pool %d distinct, owned %v", s.Stats.DistinctPoolIDs(), s.Stats.UnlockedArtifacts)
	}
	// Repeats follow the reference exactly.
	for _, aa := range p.AddedArtifacts {
		if aa.Copies != ref.Copies(aa.ID) {
			t.Errorf("%s: %d copies, reference has %d", aa.ID, aa.Copies, ref.Copies(aa.ID))
		}
	}
}

func TestPartialDemoPoolIsPreserved(t *testing.T) {
	ref := embedded(t)
	owned := ref.DemoArtifacts[:5]
	// Some copies of the unowned demo artifacts are still in the bag, in a shuffled order.
	pool := []string{ref.DemoArtifacts[7], ref.DemoArtifacts[5], ref.DemoArtifacts[5], ref.DemoArtifacts[9], ref.DemoArtifacts[6], ref.DemoArtifacts[8]}
	p := planFor(t, savetest.Options{Order: savetest.DemoOnly, Owned: owned, Pool: pool}, Options{})
	if !p.Allowed() || !p.FromDemoFile || p.MissingBefore != 35 {
		t.Fatalf("%+v %v", p, p.Issues)
	}
	s := mustApply(t, p)
	got := s.Stats.ArtifactPool
	if !slices.Equal(got[:len(pool)], pool) {
		t.Fatalf("existing entries changed: %v", got[:len(pool)])
	}
	for _, a := range got[len(pool):] {
		if ref.DemoArtifact(a) {
			t.Fatalf("demo artifact %s was topped up", a)
		}
	}
	if s.Layout != save.LayoutDemo {
		t.Fatal("import must not add the full-game fields; the game does that")
	}
}

func TestFullOnlyArtifactPartlyDrawnIsNotToppedUp(t *testing.T) {
	ref := embedded(t)
	// A previously repaired save: one copy of every full-only artifact left, some owned.
	var owned, pool []string
	for i, a := range ref.ArtifactPool {
		if i > 0 && ref.ArtifactPool[i-1] == a {
			continue
		}
		if ref.DemoArtifact(a) || len(owned) < 12 {
			owned = append(owned, a)
		} else {
			pool = append(pool, a)
		}
	}
	p := planFor(t, savetest.Options{Owned: owned, Pool: pool}, Options{})
	if !p.Allowed() || p.NeedsChange() {
		t.Fatalf("expected no change, got %+v", p.AddedArtifacts)
	}
	if _, err := p.Apply(); !errors.Is(err, ErrNothingToDo) {
		t.Fatal(err)
	}
}

func TestIdempotentAndPreservesUnrelatedBytes(t *testing.T) {
	ref := embedded(t)
	src := savetest.MustBuild(savetest.Options{Owned: ref.DemoArtifacts, TimePlayedSecs: 1234, IslandActive: true,
		Achievements: []savetest.Achievement{{ID: ref.Achievements[0].ID, Status: 3}}})
	orig := slices.Clone(src)
	s, _ := save.Parse(src)
	out, err := NewPlan(s, ref, Options{AddMissingAchievements: true}).Apply()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(src, orig) {
		t.Fatal("source modified")
	}
	before, _ := variant.ParseFile(src)
	after, _ := variant.ParseFile(out)
	for _, fd := range before.Fields() {
		if fd.Name == "artifacts_pool" || fd.Name == "achievements_status" {
			continue
		}
		if !bytes.Equal(before.Raw(fd.Name), after.Raw(fd.Name)) {
			t.Errorf("%s changed", fd.Name)
		}
	}
	s2, _ := save.Parse(out)
	if s2.Stats.Achievements[0].Status != 3 || len(s2.Stats.Achievements) != 45 {
		t.Fatalf("achievements: %v", s2.Stats.Achievements[:2])
	}
	again := NewPlan(s2, ref, Options{AddMissingAchievements: true})
	if _, err := again.Apply(); !errors.Is(err, ErrNothingToDo) {
		t.Fatalf("second run: %v", err)
	}
}

func TestBlockers(t *testing.T) {
	ref := embedded(t)
	cases := []struct {
		name string
		opts savetest.Options
		mopt Options
		msg  string
	}{
		{"unknown owned artifact", savetest.Options{Owned: []string{"laser_artifact"}}, Options{}, `unknown artifact "laser_artifact"`},
		{"unknown pool artifact", savetest.Options{Pool: []string{"laser_artifact"}}, Options{}, "unknown artifact \"laser_artifact\" in the pool"},
		{"too many copies", savetest.Options{Pool: slices.Repeat([]string{ref.ArtifactPool[0]}, ref.Copies(ref.ArtifactPool[0])+1)}, Options{}, "copies"},
		{"unknown equipped", savetest.Options{Override: map[string]variant.Value{"selected_artifacts_dict": {Type: variant.Dictionary,
			Key: variant.Of(variant.Int), Val: variant.Of(variant.String),
			Entries: []variant.Entry{{Key: variant.NewInt(0), Value: variant.NewString("laser_artifact")}}}}}, Options{}, "equipped"},
		{"schema problem", savetest.Options{Override: map[string]variant.Value{"new_feature": variant.NewInt(1)}}, Options{}, "unknown field"},
		{"achievement option with unknown achievement", savetest.Options{Achievements: []savetest.Achievement{{ID: "future_achievement"}}},
			Options{AddMissingAchievements: true}, "unavailable"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := planFor(t, c.opts, c.mopt)
			if p.Allowed() || !hasIssue(p, save.Blocker, c.msg) {
				t.Fatalf("expected blocker %q, got %v", c.msg, p.Issues)
			}
			if p.NeedsChange() || p.PoolAfter != p.PoolBefore {
				t.Fatal("blocked plan still proposes changes")
			}
			if _, err := p.Apply(); !errors.Is(err, ErrNotAllowed) {
				t.Fatalf("Apply: %v", err)
			}
		})
	}
}

func TestAchievementNotes(t *testing.T) {
	ref := embedded(t)
	p := planFor(t, savetest.Options{Owned: ref.DemoArtifacts, Achievements: []savetest.Achievement{
		{ID: ref.DemoAchievements[0], Status: 3}, {ID: "future_achievement", Status: 1}, {ID: ref.Achievements[1].ID, Status: 7}}}, Options{})
	if !p.Allowed() || p.DemoAchieve != 1 || p.NotYetListed != 44 || len(p.AchievementsAdd) != 0 {
		t.Fatalf("%+v %v", p, p.Issues)
	}
	for _, want := range []string{"removes them", "not listed yet", "unknown achievement", "unknown status 7"} {
		found := false
		for _, i := range p.Issues {
			found = found || strings.Contains(i.Message, want)
		}
		if !found {
			t.Errorf("missing note %q in %v", want, p.Issues)
		}
	}
}

// TestMatchesPrototype compares the engine with the v0.1 prototype on random saves wherever the
// prototype applies (all IDs known). Both must produce byte-identical output.
func TestMatchesPrototype(t *testing.T) {
	ref := embedded(t)
	var freshAch []savetest.Achievement
	for _, a := range ref.Achievements {
		freshAch = append(freshAch, savetest.Achievement{ID: a.ID})
	}
	fresh := savetest.MustBuild(savetest.Options{Order: savetest.FreshFull, Pool: ref.ArtifactPool, Achievements: freshAch})
	ids := slices.Compact(slices.Clone(ref.ArtifactPool))
	rng := rand.New(rand.NewPCG(1, 2))
	for i := 0; i < 300; i++ {
		var owned, pool []string
		for _, a := range ids {
			switch rng.IntN(3) {
			case 0:
				owned = append(owned, a)
			case 1:
				pool = append(pool, slices.Repeat([]string{a}, 1+rng.IntN(ref.Copies(a)))...)
			}
		}
		if rng.IntN(4) == 0 {
			pool = nil
		}
		rng.Shuffle(len(pool), func(i, j int) { pool[i], pool[j] = pool[j], pool[i] })
		var ach []savetest.Achievement
		for _, a := range ref.Achievements {
			if rng.IntN(2) == 0 {
				ach = append(ach, savetest.Achievement{ID: a.ID, Status: int64(rng.IntN(4))})
			}
		}
		order := []savetest.Order{savetest.DemoDerived, savetest.FreshFull}[rng.IntN(2)]
		src := savetest.MustBuild(savetest.Options{Order: order, Owned: owned, Pool: pool, Achievements: ach})
		withAch := rng.IntN(2) == 0

		want, _, oerr := oracleMigrate(src, fresh, withAch)
		s, err := save.Parse(src)
		if err != nil {
			t.Fatal(err)
		}
		got, err := NewPlan(s, ref, Options{AddMissingAchievements: withAch}).Apply()
		if oerr != nil {
			t.Fatalf("case %d: prototype failed: %v", i, oerr)
		}
		if want == nil {
			if !errors.Is(err, ErrNothingToDo) {
				t.Fatalf("case %d: prototype found nothing to do, engine: %v", i, err)
			}
			continue
		}
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("case %d: outputs differ (err %v)", i, err)
		}
	}
}
