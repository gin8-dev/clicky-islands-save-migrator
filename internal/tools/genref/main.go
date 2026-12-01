// Command genref extracts the minimal migration reference from a fresh full-game save and a demo
// save. Maintainer tool: the output contains game IDs, their order and counts, and default
// statuses only, nothing else from either save.
//
//	go run ./internal/tools/genref --fresh fresh.bin --demo demo.bin --game-version 1.2.0 > internal/reference/data/<name>.json
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"

	"github.com/gin8-dev/clicky-islands-save-migrator/internal/fileio"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/reference"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/save"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "genref:", err)
		os.Exit(1)
	}
}

func load(path string) (*save.Save, error) {
	b, err := fileio.ReadSave(path, save.MaxSize)
	if err != nil {
		return nil, err
	}
	s, err := save.Parse(b)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if !s.Modifiable() {
		return nil, fmt.Errorf("%s: schema not understood: %v", path, s.Issues)
	}
	return s, nil
}

func run() error {
	freshPath := flag.String("fresh", "", "save created by the full game, before opening any fossil")
	demoPath := flag.String("demo", "", "save created by the demo")
	gameVersion := flag.String("game-version", "", "full game version the fresh save was created with")
	flag.Parse()
	if *freshPath == "" || *demoPath == "" || *gameVersion == "" {
		return errors.New("--fresh, --demo and --game-version are required")
	}
	fresh, err := load(*freshPath)
	if err != nil {
		return err
	}
	demo, err := load(*demoPath)
	if err != nil {
		return err
	}
	if demo.Layout != save.LayoutDemo {
		return errors.New("--demo is not a demo-layout save")
	}
	ref, err := reference.FromFreshSave(fresh)
	if err != nil {
		return err
	}
	ref.Name = "Clicky Islands " + *gameVersion
	ref.GameVersion = *gameVersion
	// Every demo artifact is either owned or still in the demo's pool, and the demo lists all of
	// its achievements, so the demo save holds the complete demo ID sets.
	seen := map[string]bool{}
	for _, a := range append(append([]string{}, demo.Stats.UnlockedArtifacts...), demo.Stats.ArtifactPool...) {
		if !seen[a] {
			seen[a] = true
			ref.DemoArtifacts = append(ref.DemoArtifacts, a)
		}
	}
	for _, a := range demo.Stats.Achievements {
		ref.DemoAchievements = append(ref.DemoAchievements, a.ID)
	}
	if err := ref.Validate(); err != nil {
		return err
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(ref)
}
