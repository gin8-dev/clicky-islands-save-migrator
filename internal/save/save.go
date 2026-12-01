// Package save interprets a parsed Clicky Islands save: it checks the known schema and extracts
// progression statistics. It never modifies data.
package save

import (
	"fmt"
	"sort"

	"github.com/gin8-dev/clicky-islands-save-migrator/internal/variant"
)

// MaxSize is the largest save file the tool accepts. Real saves are up to about 2.5 MB.
const MaxSize = 64 << 20

// Severity ranks inspection findings.
type Severity int

const (
	// Info is informational only.
	Info Severity = iota
	// Warning is unusual but does not prevent changes.
	Warning
	// Blocker means the save is not understood well enough to modify. Inspection still works.
	Blocker
)

func (s Severity) String() string {
	return [...]string{"info", "warning", "blocker"}[s]
}

// MarshalText makes Severity readable in JSON.
func (s Severity) MarshalText() ([]byte, error) { return []byte(s.String()), nil }

// Issue is one inspection finding.
type Issue struct {
	Severity Severity `json:"severity"`
	Field    string   `json:"field,omitempty"`
	Message  string   `json:"message"`
}

// Layout classifies which root fields are present.
type Layout int

const (
	// LayoutFull has all 22 fields written by the full game.
	LayoutFull Layout = iota
	// LayoutDemo has the 18 fields written by the demo.
	LayoutDemo
	// LayoutPartial has the demo fields plus only some of the full-game additions.
	LayoutPartial
)

func (l Layout) String() string { return [...]string{"full", "demo", "partial"}[l] }

// MarshalText makes Layout readable in JSON.
func (l Layout) MarshalText() ([]byte, error) { return []byte(l.String()), nil }

// AchievementStatus mirrors the game's achievement status enum.
type AchievementStatus int64

// Achievement status values used by the game.
const (
	NotStarted AchievementStatus = 0
	InProgress AchievementStatus = 1
	Failed     AchievementStatus = 2
	Finished   AchievementStatus = 3
)

func (a AchievementStatus) String() string {
	switch a {
	case NotStarted:
		return "not started"
	case InProgress:
		return "in progress"
	case Failed:
		return "failed"
	case Finished:
		return "finished"
	}
	return fmt.Sprintf("unknown (%d)", int64(a))
}

// Achievement is one achievements_status entry, in save order.
type Achievement struct {
	ID     string            `json:"id"`
	Status AchievementStatus `json:"status"`
}

// Stats are the progression values shown to users and used to compare saves.
type Stats struct {
	TimePlayedSecs         float64       `json:"time_played_secs"`
	IslandsPlayed          int64         `json:"islands_played"`
	TotalReputation        float64       `json:"total_reputation"`
	Fossils                int64         `json:"fossils"`
	Slots                  int64         `json:"slots"`
	UnlockedArtifacts      []string      `json:"unlocked_artifacts"`
	SelectedArtifacts      []string      `json:"selected_artifacts"` // equipped, in save order; may contain ""
	ArtifactPool           []string      `json:"artifact_pool"`
	UnlockedSkills         int           `json:"unlocked_skills"`
	Achievements           []Achievement `json:"achievements"`
	MaxCurrentAchievements int64         `json:"max_current_achievements"`
	StatsHistoryEntries    int           `json:"stats_history_entries"`
	BackupIndex            *int64        `json:"backup_index,omitempty"`
	IslandActive           bool          `json:"island_active"`
	DemoFinished           bool          `json:"demo_finished"`
}

// DistinctPoolIDs returns the number of different artifact IDs in the pool.
func (s Stats) DistinctPoolIDs() int {
	seen := map[string]bool{}
	for _, a := range s.ArtifactPool {
		seen[a] = true
	}
	return len(seen)
}

// AchievementCounts counts achievements by status.
func (s Stats) AchievementCounts() map[AchievementStatus]int {
	m := map[AchievementStatus]int{}
	for _, a := range s.Achievements {
		m[a.Status]++
	}
	return m
}

// StartedInDemo reports whether the field order shows the save was first written by the demo: the
// demo writes 18 fields, and the full game appends its 4 extra fields after them.
func (s *Save) StartedInDemo() bool {
	if s.Layout == LayoutDemo {
		return true
	}
	hist, ok1 := s.File.Field("_stats_history")
	prog, ok2 := s.File.Field("achievements_progress")
	return ok1 && ok2 && hist.Start < prog.Start
}

// Save is an inspected save file.
type Save struct {
	File   *variant.File
	Layout Layout
	Stats  Stats
	Issues []Issue
}

// Modifiable reports whether the save is understood well enough to be changed.
func (s *Save) Modifiable() bool {
	for _, i := range s.Issues {
		if i.Severity == Blocker {
			return false
		}
	}
	return true
}

// Parse validates the whole file as Godot binary data and inspects it. It returns an error only if
// the bytes are not a well-formed save container; schema problems are reported as Issues.
func Parse(b []byte) (*Save, error) {
	if len(b) > MaxSize {
		return nil, fmt.Errorf("file is larger than %d bytes", MaxSize)
	}
	f, err := variant.ParseFile(b)
	if err != nil {
		return nil, err
	}
	s := &Save{File: f}
	s.checkSchema()
	s.readStats()
	sort.SliceStable(s.Issues, func(i, j int) bool { return s.Issues[i].Severity > s.Issues[j].Severity })
	return s, nil
}

func (s *Save) add(sev Severity, field, format string, args ...any) {
	s.Issues = append(s.Issues, Issue{Severity: sev, Field: field, Message: fmt.Sprintf(format, args...)})
}

func (s *Save) checkSchema() {
	optionalPresent := 0
	for _, spec := range schema {
		raw := s.File.Raw(spec.Name)
		if raw == nil {
			if !spec.Optional {
				s.add(Blocker, spec.Name, "required field is missing")
			}
			continue
		}
		if spec.Optional {
			optionalPresent++
		}
		sig, err := variant.SignatureOf(raw)
		if err != nil || !spec.matches(sig) {
			s.add(Blocker, spec.Name, "unexpected type %s (expected %s)", sig.TypeName(), spec.describe())
		}
	}
	for _, fd := range s.File.Fields() {
		if _, ok := schemaByName[fd.Name]; !ok {
			s.add(Blocker, fd.Name, "unknown field (the save may come from a newer game version)")
		}
	}
	switch optionalPresent {
	case len(optionalFields):
		s.Layout = LayoutFull
	case 0:
		s.Layout = LayoutDemo
		s.add(Info, "", "demo layout: the full game adds the %d missing fields itself when it saves", len(optionalFields))
	default:
		s.Layout = LayoutPartial
		s.add(Warning, "", "only %d of the %d full-game fields are present", optionalPresent, len(optionalFields))
	}
}

// readStats extracts statistics from fields whose types passed the schema check. Fields with
// unexpected types are left at zero; they already produced a Blocker.
func (s *Save) readStats() {
	st := &s.Stats
	val := func(name string) (variant.Value, bool) {
		spec, known := schemaByName[name]
		raw := s.File.Raw(name)
		if !known || raw == nil {
			return variant.Value{}, false
		}
		if sig, err := variant.SignatureOf(raw); err != nil || !spec.matches(sig) {
			return variant.Value{}, false
		}
		v, err := variant.Decode(raw)
		return v, err == nil
	}
	num := func(name string) float64 {
		v, _ := val(name)
		n, _ := v.Number()
		return n
	}
	count := func(name string) int {
		raw := s.File.Raw(name)
		if raw == nil {
			return 0
		}
		sig, _ := variant.SignatureOf(raw)
		return sig.Count
	}

	st.TimePlayedSecs = num("time_played_in_secs")
	st.IslandsPlayed = int64(num("islands_played"))
	st.TotalReputation = num("total_reputation")
	st.Fossils = int64(num("fossils"))
	st.Slots = int64(num("slots"))
	st.MaxCurrentAchievements = int64(num("max_current_achievements"))
	if v, ok := val("unlocked_artifacts"); ok {
		st.UnlockedArtifacts, _ = v.Strings()
	}
	if v, ok := val("artifacts_pool"); ok {
		st.ArtifactPool, _ = v.Strings()
	}
	if v, ok := val("selected_artifacts_dict"); ok {
		for _, e := range v.Entries {
			st.SelectedArtifacts = append(st.SelectedArtifacts, e.Value.String)
		}
	}
	st.UnlockedSkills = count("unlocked_skills")
	st.StatsHistoryEntries = count("_stats_history")
	if v, ok := val("achievements_status"); ok {
		for _, e := range v.Entries {
			st.Achievements = append(st.Achievements, Achievement{ID: e.Key.String, Status: AchievementStatus(e.Value.Int)})
		}
	}
	if v, ok := val("backup_index"); ok {
		n := v.Int
		st.BackupIndex = &n
	}
	if raw := s.File.Raw("island_snapshot"); raw != nil {
		sig, _ := variant.SignatureOf(raw)
		st.IslandActive = sig.Type == variant.Dictionary && sig.Count > 0
	}
	if v, ok := val("demo_finished"); ok {
		st.DemoFinished = v.Bool
	}
}
