// Package inspect builds read-only reports about save files and save folders. Both the CLI and
// the GUI render these reports.
package inspect

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"sync"

	"github.com/gin8-dev/clicky-islands-save-migrator/internal/discover"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/fileio"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/migrate"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/reference"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/save"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/variant"
)

// FieldInfo describes one root field.
type FieldInfo struct {
	Name  string `json:"name"`
	Type  string `json:"type"`
	Count int    `json:"count,omitempty"`
	Bytes int    `json:"bytes"`
}

// FileReport is the inspection result for one file.
type FileReport struct {
	Path       string       `json:"path"`
	Size       int          `json:"size"`
	SHA256     string       `json:"sha256"`
	Layout     save.Layout  `json:"layout"`
	Modifiable bool         `json:"modifiable"`
	Stats      save.Stats   `json:"stats"`
	Issues     []save.Issue `json:"issues"`
	Fields     []FieldInfo  `json:"fields"`
	// Migration is the repair plan against the embedded reference.
	Migration *migrate.Plan `json:"migration"`
	Save      *save.Save    `json:"-"`
}

// embeddedRef loads the built-in reference once.
var embeddedRef = sync.OnceValues(reference.Embedded)

// File reads and inspects one save file.
func File(path string) (*FileReport, error) {
	b, err := fileio.ReadSave(path, save.MaxSize)
	if err != nil {
		return nil, err
	}
	return Bytes(path, b)
}

// Bytes inspects save data that has already been read.
func Bytes(path string, b []byte) (*FileReport, error) {
	sum := sha256.Sum256(b)
	s, err := save.Parse(b)
	if err != nil {
		return nil, err
	}
	r := &FileReport{
		Path: path, Size: len(b), SHA256: hex.EncodeToString(sum[:]),
		Layout: s.Layout, Modifiable: s.Modifiable(), Stats: s.Stats, Issues: s.Issues, Save: s,
	}
	ref, err := embeddedRef()
	if err != nil {
		return nil, fmt.Errorf("built-in reference data: %w", err)
	}
	r.Migration = migrate.NewPlan(s, ref, migrate.Options{})
	for _, fd := range s.File.Fields() {
		raw := b[fd.Start:fd.End]
		info := FieldInfo{Name: fd.Name, Bytes: len(raw)}
		if sig, err := variant.SignatureOf(raw); err == nil {
			info.Type = sig.TypeName()
			switch sig.Type {
			case variant.Array, variant.Dictionary:
				info.Count = sig.Count
			}
		}
		r.Fields = append(r.Fields, info)
	}
	return r, nil
}

// EntryReport is one discovered file with its inspection result or error.
type EntryReport struct {
	discover.Entry
	Report *FileReport `json:"report,omitempty"`
	Error  string      `json:"error,omitempty"`
}

// AccountReport groups the files of one Steam account, most progressed first.
type AccountReport struct {
	Account  string        `json:"account"`
	Files    []EntryReport `json:"files"`
	Warnings []string      `json:"warnings,omitempty"`
}

// ScanReport is the inspection of a whole save folder.
type ScanReport struct {
	Root         string           `json:"root"`
	Accounts     []AccountReport  `json:"accounts"`
	Unrecognized []discover.Entry `json:"unrecognized,omitempty"`
}

// Scan discovers and inspects every save under root.
func Scan(root string) (*ScanReport, error) {
	found, err := discover.Scan(root)
	if err != nil {
		return nil, err
	}
	rep := &ScanReport{Root: root}
	byAccount := map[string]*AccountReport{}
	for _, e := range found.Entries {
		if e.Kind == discover.Unrecognized {
			rep.Unrecognized = append(rep.Unrecognized, e)
			continue
		}
		er := EntryReport{Entry: e}
		if !e.Supported() {
			er.Error = fmt.Sprintf("unsupported save version %s (this tool understands %s)", e.Version, discover.SupportedVersion)
		} else if fr, err := File(e.Path); err != nil {
			er.Error = err.Error()
		} else {
			er.Report = fr
		}
		a := byAccount[e.Account]
		if a == nil {
			a = &AccountReport{Account: e.Account}
			byAccount[e.Account] = a
		}
		a.Files = append(a.Files, er)
	}
	for _, a := range byAccount {
		sort.SliceStable(a.Files, func(i, j int) bool { return playtime(a.Files[i]) > playtime(a.Files[j]) })
		a.Warnings = accountWarnings(a)
		rep.Accounts = append(rep.Accounts, *a)
	}
	sort.Slice(rep.Accounts, func(i, j int) bool { return rep.Accounts[i].Account < rep.Accounts[j].Account })
	return rep, nil
}

func playtime(e EntryReport) float64 {
	if e.Report == nil {
		return -1
	}
	return e.Report.Stats.TimePlayedSecs
}

func accountWarnings(a *AccountReport) []string {
	var w []string
	var live *EntryReport
	for i := range a.Files {
		f := &a.Files[i]
		if f.Kind == discover.FullSave && !f.Misplaced {
			live = f
		}
		if f.Misplaced {
			w = append(w, fmt.Sprintf("%s is in a folder the game does not use for that kind of file", f.Path))
		}
	}
	if live == nil || live.Report == nil {
		return w
	}
	for _, f := range a.Files {
		if f.Report == nil || f.Kind == discover.DemoSave || f.Path == live.Path {
			continue
		}
		if f.Report.Stats.TimePlayedSecs > live.Report.Stats.TimePlayedSecs {
			w = append(w, fmt.Sprintf("%s has more playtime than the live save; the live save may have been rolled back", f.Path))
		}
	}
	return w
}
