// Package backup creates and restores permanent snapshots of the game's save folders. Snapshots
// live outside the game's directories and are never deleted by the tool.
//
// A snapshot is a folder named "<date>_<time>_<reason>" holding copies of the full game's saves
// and saves_backup folders and the demo's saves folder, plus manifest.json with each file's size,
// SHA-256 and playtime. It is assembled in a hidden ".incomplete-" folder and only renamed into
// place after every copy has been read back and verified.
package backup

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/gin8-dev/clicky-islands-save-migrator/internal/buildinfo"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/discover"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/fileio"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/save"
)

// Folder names below Documents.
const (
	AppDir     = "Clicky Islands Save Migrator"
	BackupsDir = "Backups"
)

const (
	manifestName  = "manifest.json"
	installName   = "install.json"
	incomplete    = ".incomplete-"
	maxFileSize   = save.MaxSize
	formatVersion = 1
)

// Captured folders, relative to the root (%APPDATA%\Karrot Games), with forward slashes.
var (
	FullSaves   = path.Join(discover.FullGameDir, discover.SavesDir)
	FullBackups = path.Join(discover.FullGameDir, discover.BackupsDir)
	DemoSaves   = path.Join(discover.DemoDir, discover.SavesDir)
	// Captured lists every folder a snapshot copies.
	Captured = []string{FullSaves, FullBackups, DemoSaves}
	// Restored lists the folders a rollback restores. The demo folder is never written.
	Restored = []string{FullSaves, FullBackups}
)

// DefaultDir returns Documents\Clicky Islands Save Migrator\Backups.
func DefaultDir() (string, error) {
	docs, err := documentsDir()
	if err != nil {
		return "", fmt.Errorf("cannot locate the Documents folder: %w", err)
	}
	return filepath.Join(docs, AppDir, BackupsDir), nil
}

// FileRecord describes one captured file.
type FileRecord struct {
	Path           string   `json:"path"` // relative to the root, forward slashes
	Size           int      `json:"size"`
	SHA256         string   `json:"sha256"`
	Kind           string   `json:"kind,omitempty"`
	TimePlayedSecs *float64 `json:"time_played_secs,omitempty"`
}

// Manifest is a snapshot's manifest.json.
type Manifest struct {
	Format      int          `json:"format"`
	Created     time.Time    `json:"created"`
	ToolVersion string       `json:"tool_version"`
	Reason      string       `json:"reason"`
	Root        string       `json:"root"`
	Files       []FileRecord `json:"files"`
}

// Snapshot is a completed snapshot on disk.
type Snapshot struct {
	Name     string   `json:"name"`
	Dir      string   `json:"dir"`
	Manifest Manifest `json:"manifest"`
}

// Find returns the record of a file by its root-relative path.
func (s *Snapshot) Find(rel string) (FileRecord, bool) {
	for _, f := range s.Manifest.Files {
		if f.Path == rel {
			return f, true
		}
	}
	return FileRecord{}, false
}

// ReadFile returns a captured file's contents after checking them against the manifest.
func (s *Snapshot) ReadFile(rel string) ([]byte, error) {
	rec, ok := s.Find(rel)
	if !ok {
		return nil, fmt.Errorf("%s is not in snapshot %s", rel, s.Name)
	}
	b, sum, err := fileio.HashFile(filepath.Join(s.Dir, filepath.FromSlash(rel)), maxFileSize)
	if err != nil {
		return nil, err
	}
	if sum != rec.SHA256 || len(b) != rec.Size {
		return nil, fmt.Errorf("snapshot %s: %s is damaged (checksum mismatch)", s.Name, rel)
	}
	return b, nil
}

// Verify checks every captured file against the manifest.
func (s *Snapshot) Verify() error {
	for _, f := range s.Manifest.Files {
		if _, err := s.ReadFile(f.Path); err != nil {
			return err
		}
	}
	return nil
}

// ErrNothingToBackUp is returned by Create when the save folders hold no files.
var ErrNothingToBackUp = errors.New("nothing to back up: the save folders are empty or missing")

// Reason values used by the tool.
const (
	ReasonManual         = "manual"
	ReasonBeforeRepair   = "before-repair"
	ReasonBeforeImport   = "before-demo-import"
	ReasonBeforeRollback = "before-rollback"
)

func validReason(r string) bool {
	if r == "" {
		return false
	}
	for _, c := range r {
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-') {
			return false
		}
	}
	return true
}

// Create snapshots every regular file in the captured folders under root into backupDir.
func Create(root, backupDir, reason string, now time.Time) (*Snapshot, error) {
	if !validReason(reason) {
		return nil, fmt.Errorf("invalid snapshot reason %q", reason)
	}
	if err := os.MkdirAll(backupDir, 0o700); err != nil {
		return nil, err
	}
	base := now.Format("2006-01-02_150405") + "_" + reason
	name := base
	for i := 2; exists(filepath.Join(backupDir, name)) || exists(filepath.Join(backupDir, incomplete+name)); i++ {
		name = fmt.Sprintf("%s-%d", base, i)
	}
	tmp := filepath.Join(backupDir, incomplete+name)
	if err := os.Mkdir(tmp, 0o700); err != nil {
		return nil, err
	}
	m := Manifest{Format: formatVersion, Created: now.UTC(), ToolVersion: buildinfo.Version, Reason: reason, Root: root}
	for _, folder := range Captured {
		recs, err := copyFolder(root, tmp, folder)
		if err != nil {
			return nil, fmt.Errorf("snapshot incomplete (left in %s): %w", tmp, err)
		}
		m.Files = append(m.Files, recs...)
	}
	if len(m.Files) == 0 {
		os.RemoveAll(tmp)
		return nil, fmt.Errorf("%w under %s", ErrNothingToBackUp, root)
	}
	mb, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := fileio.WriteNew(filepath.Join(tmp, manifestName), mb); err != nil {
		return nil, err
	}
	final := filepath.Join(backupDir, name)
	if err := os.Rename(tmp, final); err != nil {
		return nil, err
	}
	s := &Snapshot{Name: name, Dir: final, Manifest: m}
	if err := s.Verify(); err != nil {
		return nil, err
	}
	return s, nil
}

func exists(p string) bool {
	_, err := os.Lstat(p)
	return err == nil
}

// copyFolder copies the regular files of root/folder into dst/folder, verifying each copy.
func copyFolder(root, dst, folder string) ([]FileRecord, error) {
	src := filepath.Join(root, filepath.FromSlash(folder))
	items, err := os.ReadDir(src)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Join(dst, filepath.FromSlash(folder)), 0o700); err != nil {
		return nil, err
	}
	var recs []FileRecord
	for _, it := range items {
		if !it.Type().IsRegular() {
			continue
		}
		rel := path.Join(folder, it.Name())
		b, sum, err := fileio.HashFile(filepath.Join(src, it.Name()), maxFileSize)
		if err != nil {
			return nil, err
		}
		out := filepath.Join(dst, filepath.FromSlash(rel))
		if err := fileio.WriteNew(out, b); err != nil {
			return nil, err
		}
		if _, copySum, err := fileio.HashFile(out, maxFileSize); err != nil || copySum != sum {
			return nil, fmt.Errorf("copy of %s could not be verified", rel)
		}
		rec := FileRecord{Path: rel, Size: len(b), SHA256: sum}
		if strings.HasSuffix(it.Name(), ".bin") {
			rec.Kind = discover.Classify(it.Name()).Kind.String()
			if s, err := save.Parse(b); err == nil {
				t := s.Stats.TimePlayedSecs
				rec.TimePlayedSecs = &t
			}
		}
		recs = append(recs, rec)
	}
	return recs, nil
}

// Open loads a completed snapshot by name.
func Open(backupDir, name string) (*Snapshot, error) {
	if name == "" || name != filepath.Base(name) || strings.HasPrefix(name, ".") {
		return nil, fmt.Errorf("invalid snapshot name %q", name)
	}
	dir := filepath.Join(backupDir, name)
	b, err := fileio.ReadSave(filepath.Join(dir, manifestName), 16<<20)
	if err != nil {
		return nil, fmt.Errorf("snapshot %s: %w", name, err)
	}
	var m Manifest
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, fmt.Errorf("snapshot %s: bad manifest: %w", name, err)
	}
	if m.Format != formatVersion {
		return nil, fmt.Errorf("snapshot %s: unsupported manifest format %d", name, m.Format)
	}
	for _, f := range m.Files {
		clean := path.Clean(f.Path)
		if clean != f.Path || path.IsAbs(clean) || strings.HasPrefix(clean, "../") || !inCaptured(clean) {
			return nil, fmt.Errorf("snapshot %s: unexpected path %q in manifest", name, f.Path)
		}
	}
	return &Snapshot{Name: name, Dir: dir, Manifest: m}, nil
}

func inCaptured(rel string) bool {
	for _, f := range Captured {
		if path.Dir(rel) == f {
			return true
		}
	}
	return false
}

// List returns all completed snapshots, newest first. Unreadable ones are reported in problems.
func List(backupDir string) (snaps []Snapshot, problems []string, err error) {
	items, err := os.ReadDir(backupDir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	for _, it := range items {
		if !it.IsDir() {
			continue
		}
		if strings.HasPrefix(it.Name(), incomplete) {
			problems = append(problems, fmt.Sprintf("%s was not completed and is ignored", it.Name()))
			continue
		}
		s, err := Open(backupDir, it.Name())
		if err != nil {
			problems = append(problems, err.Error())
			continue
		}
		snaps = append(snaps, *s)
	}
	sort.Slice(snaps, func(i, j int) bool { return snaps[i].Manifest.Created.After(snaps[j].Manifest.Created) })
	return snaps, problems, nil
}

// RestoreTo makes the full game's folders under root identical to the snapshot: every captured
// file is written back atomically and files the snapshot does not contain are removed. The
// result is verified. The caller must take a fresh snapshot of the current state first.
func (s *Snapshot) RestoreTo(root string) error {
	if err := s.Verify(); err != nil {
		return err
	}
	for _, folder := range Restored {
		dir := filepath.Join(root, filepath.FromSlash(folder))
		want := map[string]FileRecord{}
		for _, f := range s.Manifest.Files {
			if path.Dir(f.Path) == folder {
				want[path.Base(f.Path)] = f
			}
		}
		if len(want) > 0 {
			if err := os.MkdirAll(dir, 0o700); err != nil {
				return err
			}
		}
		for name, rec := range want {
			b, err := s.ReadFile(rec.Path)
			if err != nil {
				return err
			}
			if err := fileio.AtomicReplace(filepath.Join(dir, name), b); err != nil {
				return err
			}
		}
		items, err := os.ReadDir(dir)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		for _, it := range items {
			if _, keep := want[it.Name()]; it.Type().IsRegular() && !keep {
				if err := os.Remove(filepath.Join(dir, it.Name())); err != nil {
					return err
				}
			}
		}
		for name, rec := range want {
			if _, sum, err := fileio.HashFile(filepath.Join(dir, name), maxFileSize); err != nil || sum != rec.SHA256 {
				return fmt.Errorf("restored %s could not be verified", rec.Path)
			}
		}
	}
	return nil
}

// InstallRecord documents a completed install, stored next to the snapshot taken before it.
type InstallRecord struct {
	Installed      time.Time `json:"installed"`
	Kind           string    `json:"kind"`   // "repair" or "demo-import"
	Target         string    `json:"target"` // root-relative path of the installed save
	SourceSHA256   string    `json:"source_sha256"`
	InstalledSHA   string    `json:"installed_sha256"`
	TimePlayedSecs float64   `json:"time_played_secs"`
	Owned          []string  `json:"owned"`
	PoolAfter      int       `json:"pool_after"`
}

// WriteInstallRecord stores the install record in the snapshot folder.
func (s *Snapshot) WriteInstallRecord(r InstallRecord) error {
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	return fileio.WriteNew(filepath.Join(s.Dir, installName), b)
}

// InstallRecord returns the install record, if the snapshot was taken before an install.
func (s *Snapshot) InstallRecord() (*InstallRecord, error) {
	b, err := fileio.ReadSave(filepath.Join(s.Dir, installName), 1<<20)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var r InstallRecord
	if err := json.Unmarshal(b, &r); err != nil {
		return nil, err
	}
	return &r, nil
}
