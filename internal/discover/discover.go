// Package discover locates Clicky Islands save files and classifies them by name. It only lists
// directories; it never reads or changes save contents.
package discover

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
)

// Folder names below %APPDATA%\Karrot Games (the game's Godot user directories).
const (
	CompanyDir  = "Karrot Games"
	FullGameDir = "Clicky Islands"
	DemoDir     = "Clicky Islands Demo"
	SavesDir    = "saves"
	BackupsDir  = "saves_backup"
)

// SupportedVersion is the only save-file version this tool understands.
const SupportedVersion = "1_0_0"

// Kind classifies a save file by its name.
type Kind int

const (
	// Unrecognized is a .bin file whose name does not follow the game's patterns.
	Unrecognized Kind = iota
	// FullSave is the full game's live save.
	FullSave
	// DemoSave is the demo's live save.
	DemoSave
	// RotatingBackup is one of the full game's 11 rotating backups (slots 0-10).
	RotatingBackup
	// ResetBackup is written by the full game when progress is reset.
	ResetBackup
)

func (k Kind) String() string {
	return [...]string{"unrecognized", "full save", "demo save", "backup", "reset backup"}[k]
}

// MarshalText makes Kind readable in JSON.
func (k Kind) MarshalText() ([]byte, error) { return []byte(k.String()), nil }

// Entry is one discovered file.
type Entry struct {
	Path    string `json:"path"`
	Kind    Kind   `json:"kind"`
	Account string `json:"account,omitempty"` // SteamID64, or "non_steam"
	Version string `json:"version,omitempty"` // save-file version, e.g. "1_0_0"
	Slot    int    `json:"slot,omitempty"`    // rotating backup slot
	Stamp   string `json:"stamp,omitempty"`   // reset backup timestamp
	// Misplaced is set when a file sits in a folder where the game would not read or write it.
	Misplaced bool `json:"misplaced,omitempty"`
}

// Supported reports whether the file's save version is understood.
func (e Entry) Supported() bool { return e.Kind != Unrecognized && e.Version == SupportedVersion }

// Result lists everything found under a root.
type Result struct {
	Root    string  `json:"root"`
	Entries []Entry `json:"entries"`
}

var namePattern = regexp.MustCompile(`^(\d{17}|non_steam)_(full|demo)_save_game_(\d+_\d+_\d+)` +
	`(?:_backup_(\d+)|_backup_reset_(\d{4}-\d{2}-\d{2}-\d{2}-\d{2}-\d{2}))?\.bin$`)

// Classify interprets a save filename. Misplaced is left for Scan to decide.
func Classify(path string) Entry {
	e := Entry{Path: path}
	m := namePattern.FindStringSubmatch(filepath.Base(path))
	if m == nil {
		return e
	}
	e.Account, e.Version = m[1], m[3]
	switch {
	case m[2] == "demo" && m[4] == "" && m[5] == "":
		e.Kind = DemoSave
	case m[2] == "full" && m[4] != "":
		slot, err := strconv.Atoi(m[4])
		if err != nil || slot > 10 {
			return Entry{Path: path}
		}
		e.Kind, e.Slot = RotatingBackup, slot
	case m[2] == "full" && m[5] != "":
		e.Kind, e.Stamp = ResetBackup, m[5]
	case m[2] == "full":
		e.Kind = FullSave
	}
	return e
}

// DefaultRoot returns %APPDATA%\Karrot Games (os.UserConfigDir is %AppData% on Windows).
func DefaultRoot() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, CompanyDir), nil
}

// ErrNoSaveFolders is returned when neither the full game's nor the demo's folder exists.
var ErrNoSaveFolders = errors.New("no Clicky Islands save folders found")

// Scan lists the .bin files in the full game's saves and backups and the demo's saves.
func Scan(root string) (*Result, error) {
	type folder struct {
		path   string
		expect []Kind
	}
	folders := []folder{
		{filepath.Join(root, FullGameDir, SavesDir), []Kind{FullSave}},
		{filepath.Join(root, FullGameDir, BackupsDir), []Kind{RotatingBackup, ResetBackup}},
		{filepath.Join(root, DemoDir, SavesDir), []Kind{DemoSave}},
	}
	res := &Result{Root: root}
	found := false
	for _, f := range folders {
		items, err := os.ReadDir(f.path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("reading %s: %w", f.path, err)
		}
		found = true
		for _, it := range items {
			if !it.Type().IsRegular() || filepath.Ext(it.Name()) != ".bin" {
				continue
			}
			e := Classify(filepath.Join(f.path, it.Name()))
			if e.Kind != Unrecognized {
				e.Misplaced = true
				for _, k := range f.expect {
					if e.Kind == k {
						e.Misplaced = false
					}
				}
			}
			res.Entries = append(res.Entries, e)
		}
	}
	if !found {
		return nil, fmt.Errorf("%w under %s", ErrNoSaveFolders, root)
	}
	sort.SliceStable(res.Entries, func(i, j int) bool { return res.Entries[i].Path < res.Entries[j].Path })
	return res, nil
}
