// Package reference holds the minimal game data needed for migration: the full game's initial
// artifact pool (with its repeated, rarity-weighted entries) and achievement IDs, plus the
// demo's artifact and achievement IDs. Versioned data files are embedded in the binary.
package reference

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/gin8-dev/clicky-islands-save-migrator/internal/save"
)

// FormatVersion is the version of the reference file format.
const FormatVersion = 1

// Achievement is an achievement ID with the status a fresh full-game save gives it.
type Achievement struct {
	ID      string `json:"id"`
	Default int64  `json:"default"`
}

// Reference is one version of the migration data.
type Reference struct {
	Format      int    `json:"format"`
	Name        string `json:"name"`
	GameVersion string `json:"game_version"`
	SaveVersion string `json:"save_version"`
	// ArtifactPool is the full game's initial pool, in the game's order, including repeats.
	ArtifactPool []string `json:"artifact_pool"`
	// Achievements are the full game's achievements in a fresh save's order.
	Achievements []Achievement `json:"achievements"`
	// DemoArtifacts and DemoAchievements are the demo's IDs, used to recognise demo content.
	DemoArtifacts    []string `json:"demo_artifacts"`
	DemoAchievements []string `json:"demo_achievements"`

	artifacts    map[string]int // ID -> copies in the initial pool
	achievements map[string]bool
	demoArt      map[string]bool
	demoAch      map[string]bool
}

//go:embed data/*.json
var dataFS embed.FS

// EmbeddedFile is the data file of the built-in reference.
const EmbeddedFile = "data/clicky-islands-1.2.0.json"

// Embedded returns the built-in reference.
func Embedded() (*Reference, error) {
	b, err := dataFS.ReadFile(EmbeddedFile)
	if err != nil {
		return nil, err
	}
	return Parse(b)
}

// Parse decodes and validates a reference data file.
func Parse(b []byte) (*Reference, error) {
	var r Reference
	dec := json.NewDecoder(strings.NewReader(string(b)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&r); err != nil {
		return nil, fmt.Errorf("reference data: %w", err)
	}
	if err := r.Validate(); err != nil {
		return nil, err
	}
	return &r, nil
}

// Validate checks internal consistency and builds the lookup indexes.
func (r *Reference) Validate() error {
	if r.Format != FormatVersion {
		return fmt.Errorf("reference data format %d is not supported", r.Format)
	}
	if r.SaveVersion == "" || r.GameVersion == "" {
		return errors.New("reference data lacks version information")
	}
	if len(r.ArtifactPool) == 0 || len(r.Achievements) == 0 {
		return errors.New("reference data has no artifacts or achievements")
	}
	r.artifacts = map[string]int{}
	for _, a := range r.ArtifactPool {
		if !strings.HasSuffix(a, "_artifact") {
			return fmt.Errorf("reference artifact %q has an unexpected name", a)
		}
		r.artifacts[a]++
	}
	r.achievements = map[string]bool{}
	for _, a := range r.Achievements {
		if !strings.HasSuffix(a.ID, "_achievement") || r.achievements[a.ID] {
			return fmt.Errorf("reference achievement %q is malformed or repeated", a.ID)
		}
		r.achievements[a.ID] = true
	}
	r.demoArt = map[string]bool{}
	for _, a := range r.DemoArtifacts {
		if r.artifacts[a] == 0 || r.demoArt[a] {
			return fmt.Errorf("demo artifact %q is repeated or not part of the full game", a)
		}
		r.demoArt[a] = true
	}
	r.demoAch = map[string]bool{}
	for _, a := range r.DemoAchievements {
		if !strings.HasSuffix(a, "_achievement") || r.achievements[a] || r.demoAch[a] {
			return fmt.Errorf("demo achievement %q is malformed, repeated or also a full-game achievement", a)
		}
		r.demoAch[a] = true
	}
	return nil
}

// KnownArtifact reports whether id is a full-game artifact.
func (r *Reference) KnownArtifact(id string) bool { return r.artifacts[id] > 0 }

// Copies returns how many entries id has in the full game's initial pool.
func (r *Reference) Copies(id string) int { return r.artifacts[id] }

// ArtifactCount returns the number of distinct full-game artifacts.
func (r *Reference) ArtifactCount() int { return len(r.artifacts) }

// DemoArtifact reports whether id is available in the demo.
func (r *Reference) DemoArtifact(id string) bool { return r.demoArt[id] }

// KnownAchievement reports whether id is a full-game achievement.
func (r *Reference) KnownAchievement(id string) bool { return r.achievements[id] }

// DemoAchievement reports whether id is a demo-only achievement.
func (r *Reference) DemoAchievement(id string) bool { return r.demoAch[id] }

// FromFreshSave builds a reference from a save the full game has just created (CLI-only advanced
// option, and the source of the embedded data). Demo ID lists are left empty.
func FromFreshSave(s *save.Save) (*Reference, error) {
	if !s.Modifiable() || s.Layout != save.LayoutFull {
		return nil, errors.New("reference save is not a full-game save this tool understands")
	}
	st := s.Stats
	if len(st.UnlockedArtifacts) != 0 {
		return nil, fmt.Errorf("reference save already owns %d artifacts; it must be fresh", len(st.UnlockedArtifacts))
	}
	if len(st.ArtifactPool) == 0 {
		return nil, errors.New("reference save has an empty artifact pool")
	}
	r := &Reference{Format: FormatVersion, Name: "external reference", GameVersion: "unknown",
		SaveVersion: "1_0_0", ArtifactPool: append([]string(nil), st.ArtifactPool...)}
	for _, a := range st.Achievements {
		if a.Status != save.NotStarted {
			return nil, fmt.Errorf("reference save has progress on %s; it must be fresh", a.ID)
		}
		r.Achievements = append(r.Achievements, Achievement{ID: a.ID, Default: int64(a.Status)})
	}
	return r, r.Validate()
}
