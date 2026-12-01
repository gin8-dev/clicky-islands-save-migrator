// Package migrate plans and applies the save repair. It changes at most two root fields:
//
//   - artifacts_pool: reference entries (with their repeats, in reference order) are appended for
//     every full-game artifact that is neither owned nor already in the pool. Existing entries are
//     never removed, reordered or topped up, so the change is idempotent.
//   - achievements_status, only on explicit request: missing full-game achievements are appended
//     with their default status. This has no effect in the game and is kept for tests only.
//
// Everything else stays byte-identical, which Apply verifies before returning.
package migrate

import (
	"errors"
	"fmt"
	"slices"

	"github.com/gin8-dev/clicky-islands-save-migrator/internal/reference"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/save"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/variant"
)

// Options select optional changes.
type Options struct {
	// AddMissingAchievements appends missing full-game achievements with their default status.
	// It has no in-game effect (the game adds entries when an achievement starts); CLI only.
	AddMissingAchievements bool
}

// AddedArtifact is one artifact made discoverable again, with the number of pool entries added.
type AddedArtifact struct {
	ID     string `json:"id"`
	Copies int    `json:"copies"`
}

// Plan describes what a migration would change and whether it is allowed.
type Plan struct {
	Source  *save.Save           `json:"-"`
	Ref     *reference.Reference `json:"-"`
	Options Options              `json:"-"`

	FromDemoFile  bool `json:"from_demo_file"`  // the save has the demo's layout (not yet loaded by the full game)
	StartedInDemo bool `json:"started_in_demo"` // the save was first written by the demo

	Owned           int             `json:"owned"`
	PoolBefore      int             `json:"pool_before"`
	PoolAfter       int             `json:"pool_after"`
	MissingBefore   int             `json:"undiscoverable_before"` // full-game artifacts neither owned nor in the pool
	AddedArtifacts  []AddedArtifact `json:"added_artifacts"`
	addedPool       []string
	AchievementsIn  int                     `json:"achievements_listed"`
	AchievementsAdd []reference.Achievement `json:"achievements_added"`
	NotYetListed    int                     `json:"achievements_not_yet_listed"`
	DemoAchieve     int                     `json:"demo_achievements"`

	Issues []save.Issue `json:"issues"`
}

// Allowed reports whether the plan may be applied (no blocking issue).
func (p *Plan) Allowed() bool {
	for _, i := range p.Issues {
		if i.Severity == save.Blocker {
			return false
		}
	}
	return true
}

// NeedsChange reports whether applying the plan would change the save.
func (p *Plan) NeedsChange() bool { return len(p.addedPool) > 0 || len(p.AchievementsAdd) > 0 }

func (p *Plan) add(sev save.Severity, field, format string, args ...any) {
	p.Issues = append(p.Issues, save.Issue{Severity: sev, Field: field, Message: fmt.Sprintf(format, args...)})
}

// NewPlan inspects s against ref. It never fails; problems are reported as Issues.
func NewPlan(s *save.Save, ref *reference.Reference, o Options) *Plan {
	st := s.Stats
	p := &Plan{
		Source: s, Ref: ref, Options: o,
		FromDemoFile: s.Layout == save.LayoutDemo, StartedInDemo: s.StartedInDemo(),
		Owned: len(st.UnlockedArtifacts), PoolBefore: len(st.ArtifactPool), AchievementsIn: len(st.Achievements),
	}
	p.Issues = append(p.Issues, s.Issues...)
	p.checkArtifacts()
	p.planPool()
	p.checkAchievements()
	p.PoolAfter = p.PoolBefore + len(p.addedPool)
	if !p.Allowed() {
		p.addedPool, p.AddedArtifacts, p.AchievementsAdd, p.PoolAfter = nil, nil, nil, p.PoolBefore
	}
	return p
}

func (p *Plan) checkArtifacts() {
	st, ref := p.Source.Stats, p.Ref
	owned := map[string]bool{}
	for _, a := range st.UnlockedArtifacts {
		if !ref.KnownArtifact(a) {
			p.add(save.Blocker, "unlocked_artifacts", "unknown artifact %q (the save may come from a newer game version)", a)
		}
		if owned[a] {
			p.add(save.Warning, "unlocked_artifacts", "artifact %q is listed twice", a)
		}
		owned[a] = true
	}
	copies := map[string]int{}
	for _, a := range st.ArtifactPool {
		copies[a]++
	}
	for a, n := range copies {
		switch {
		case !ref.KnownArtifact(a):
			p.add(save.Blocker, "artifacts_pool", "unknown artifact %q in the pool (the save may come from a newer game version)", a)
		case n > ref.Copies(a):
			p.add(save.Blocker, "artifacts_pool", "the pool holds %d copies of %q but the game creates only %d", n, a, ref.Copies(a))
		}
	}
	for _, a := range st.SelectedArtifacts {
		if a != "" && !ref.KnownArtifact(a) {
			p.add(save.Blocker, "selected_artifacts_dict", "unknown equipped artifact %q", a)
		}
	}
}

func (p *Plan) planPool() {
	st := p.Source.Stats
	seen := map[string]bool{}
	for _, a := range st.UnlockedArtifacts {
		seen[a] = true
	}
	for _, a := range st.ArtifactPool {
		seen[a] = true
	}
	index := map[string]int{}
	for _, a := range p.Ref.ArtifactPool {
		if seen[a] {
			continue
		}
		p.addedPool = append(p.addedPool, a)
		if i, ok := index[a]; ok {
			p.AddedArtifacts[i].Copies++
		} else {
			index[a] = len(p.AddedArtifacts)
			p.AddedArtifacts = append(p.AddedArtifacts, AddedArtifact{ID: a, Copies: 1})
		}
	}
	p.MissingBefore = len(p.AddedArtifacts)
}

func (p *Plan) checkAchievements() {
	listed := map[string]bool{}
	unknown := 0
	for _, a := range p.Source.Stats.Achievements {
		listed[a.ID] = true
		switch {
		case p.Ref.KnownAchievement(a.ID):
		case p.Ref.DemoAchievement(a.ID):
			p.DemoAchieve++
		default:
			unknown++
			p.add(save.Warning, "achievements_status", "unknown achievement %q", a.ID)
		}
		if a.Status < save.NotStarted || a.Status > save.Finished {
			p.add(save.Warning, "achievements_status", "achievement %q has an unknown status %d", a.ID, int64(a.Status))
		}
	}
	var missing []reference.Achievement
	for _, a := range p.Ref.Achievements {
		if !listed[a.ID] {
			missing = append(missing, a)
		}
	}
	p.NotYetListed = len(missing)
	if p.DemoAchieve > 0 {
		p.add(save.Info, "achievements_status", "%d demo achievements are listed; the full game removes them when it loads the save", p.DemoAchieve)
	}
	if !p.Options.AddMissingAchievements {
		if len(missing) > 0 {
			p.add(save.Info, "achievements_status", "%d achievements are not listed yet; the game adds them when they are started, so no repair is needed", len(missing))
		}
		return
	}
	if unknown > 0 {
		p.add(save.Blocker, "achievements_status", "adding missing achievements is unavailable because the save lists unknown achievements")
		return
	}
	p.AchievementsAdd = missing
}

// ErrNotAllowed is returned by Apply when the plan has blocking issues.
var ErrNotAllowed = errors.New("the save cannot be migrated safely")

// ErrNothingToDo is returned by Apply when the save needs no change.
var ErrNothingToDo = errors.New("the save needs no changes")

// Apply returns the migrated save. The source is not modified. The result is fully re-parsed and
// verified: every untouched field is byte-identical, owned artifacts and existing pool entries and
// achievement statuses are unchanged, the additions are exactly as planned, and planning again
// on the result finds nothing left to do.
func (p *Plan) Apply() ([]byte, error) {
	if !p.Allowed() {
		return nil, ErrNotAllowed
	}
	if !p.NeedsChange() {
		return nil, ErrNothingToDo
	}
	f := p.Source.File
	changes := map[string]variant.Value{}
	if len(p.addedPool) > 0 {
		pool, _, err := f.Value("artifacts_pool")
		if err != nil {
			return nil, err
		}
		for _, a := range p.addedPool {
			pool.Elems = append(pool.Elems, variant.NewString(a))
		}
		changes["artifacts_pool"] = pool
	}
	if len(p.AchievementsAdd) > 0 {
		ach, _, err := f.Value("achievements_status")
		if err != nil {
			return nil, err
		}
		for _, a := range p.AchievementsAdd {
			ach.Entries = append(ach.Entries, variant.Entry{Key: variant.NewString(a.ID), Value: variant.NewInt(a.Default)})
		}
		changes["achievements_status"] = ach
	}
	out, err := f.Replace(changes)
	if err != nil {
		return nil, err
	}
	if err := p.verify(out); err != nil {
		return nil, fmt.Errorf("verification of the migrated save failed: %w", err)
	}
	return out, nil
}

func (p *Plan) verify(out []byte) error {
	s, err := save.Parse(out)
	if err != nil {
		return err
	}
	if !s.Modifiable() {
		return errors.New("result has schema problems")
	}
	before, after := p.Source.Stats, s.Stats
	if !slices.Equal(before.UnlockedArtifacts, after.UnlockedArtifacts) {
		return errors.New("owned artifacts changed")
	}
	if !slices.Equal(append(slices.Clone(before.ArtifactPool), p.addedPool...), after.ArtifactPool) {
		return errors.New("artifact pool is not as planned")
	}
	wantAch := slices.Clone(before.Achievements)
	for _, a := range p.AchievementsAdd {
		wantAch = append(wantAch, save.Achievement{ID: a.ID, Status: save.AchievementStatus(a.Default)})
	}
	if !slices.Equal(wantAch, after.Achievements) {
		return errors.New("achievements are not as planned")
	}
	if before.TimePlayedSecs != after.TimePlayedSecs || before.TotalReputation != after.TotalReputation ||
		len(before.SelectedArtifacts) != len(after.SelectedArtifacts) || before.UnlockedSkills != after.UnlockedSkills {
		return errors.New("progression values changed")
	}
	again := NewPlan(s, p.Ref, p.Options)
	if !again.Allowed() || again.NeedsChange() {
		return errors.New("migration is not idempotent")
	}
	return nil
}
