package backup

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gin8-dev/clicky-islands-save-migrator/internal/savetest"
)

const acct = "76561190000000001" // synthetic SteamID64

var t0 = time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

func put(t *testing.T, data []byte, parts ...string) string {
	t.Helper()
	p := filepath.Join(parts...)
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func read(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// gameRoot builds a save folder tree like %APPDATA%\Karrot Games.
func gameRoot(t *testing.T) string {
	root := t.TempDir()
	put(t, savetest.MustBuild(savetest.Options{TimePlayedSecs: 100}), root, FullSaves, acct+"_full_save_game_1_0_0.bin")
	put(t, []byte(`"accountid" "1"`), root, FullSaves, "steam_autocloud.vdf")
	put(t, savetest.MustBuild(savetest.Options{TimePlayedSecs: 90}), root, FullBackups, acct+"_full_save_game_1_0_0_backup_0.bin")
	put(t, savetest.MustBuild(savetest.Options{Order: savetest.DemoOnly, TimePlayedSecs: 50}), root, DemoSaves, acct+"_demo_save_game_1_0_0.bin")
	if err := os.MkdirAll(filepath.Join(root, FullSaves, "subdir"), 0o700); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestCreateAndVerify(t *testing.T) {
	root := gameRoot(t)
	dir := filepath.Join(t.TempDir(), "Backups")
	s, err := Create(root, dir, ReasonManual, t0)
	if err != nil {
		t.Fatal(err)
	}
	if s.Name != "2026-12-01_100000_manual" || len(s.Manifest.Files) != 4 || s.Manifest.Root != root {
		t.Fatalf("%+v", s)
	}
	rec, ok := s.Find(FullSaves + "/" + acct + "_full_save_game_1_0_0.bin")
	if !ok || rec.TimePlayedSecs == nil || *rec.TimePlayedSecs != 100 || rec.Kind != "full save" {
		t.Fatalf("record %+v", rec)
	}
	if vdf, _ := s.Find(FullSaves + "/steam_autocloud.vdf"); vdf.TimePlayedSecs != nil || vdf.Size == 0 {
		t.Fatalf("vdf record %+v", vdf)
	}
	// Same second: a suffix keeps both.
	s2, err := Create(root, dir, ReasonManual, t0)
	if err != nil || s2.Name != "2026-12-01_100000_manual-2" {
		t.Fatalf("%v %v", s2, err)
	}
	// Damage is detected.
	put(t, []byte("tampered"), s.Dir, filepath.FromSlash(rec.Path))
	if err := s.Verify(); err == nil || !strings.Contains(err.Error(), "damaged") {
		t.Fatalf("damage not detected: %v", err)
	}
}

func TestCreateRejects(t *testing.T) {
	dir := t.TempDir()
	if _, err := Create(t.TempDir(), dir, ReasonManual, t0); !errors.Is(err, ErrNothingToBackUp) {
		t.Fatalf("empty root: %v", err)
	}
	if _, err := Create(gameRoot(t), dir, "../evil", t0); err == nil {
		t.Fatal("accepted a path in the reason")
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Fatalf("left files behind: %v", entries)
	}
}

func TestListAndOpen(t *testing.T) {
	root := gameRoot(t)
	dir := t.TempDir()
	a, _ := Create(root, dir, ReasonManual, t0)
	b, _ := Create(root, dir, ReasonBeforeRepair, t0.Add(time.Hour))
	if err := os.Mkdir(filepath.Join(dir, incomplete+"x"), 0o700); err != nil {
		t.Fatal(err)
	}
	put(t, []byte(`{"format":1,"files":[{"path":"../../etc/passwd"}]}`), dir, "evil", manifestName)
	snaps, problems, err := List(dir)
	if err != nil || len(snaps) != 2 || snaps[0].Name != b.Name || snaps[1].Name != a.Name || len(problems) != 2 {
		t.Fatalf("snaps %v problems %v err %v", snaps, problems, err)
	}
	for _, bad := range []string{"", "..", "../x", incomplete + "x", "evil", "missing"} {
		if _, err := Open(dir, bad); err == nil {
			t.Errorf("opened %q", bad)
		}
	}
	if snaps, _, err := List(filepath.Join(dir, "none")); err != nil || snaps != nil {
		t.Fatalf("missing dir: %v %v", snaps, err)
	}
}

func TestRestoreTo(t *testing.T) {
	root := gameRoot(t)
	dir := t.TempDir()
	s, err := Create(root, dir, ReasonManual, t0)
	if err != nil {
		t.Fatal(err)
	}
	live := filepath.Join(root, FullSaves, acct+"_full_save_game_1_0_0.bin")
	orig := read(t, live)
	put(t, []byte("newer progress"), live)
	extra := put(t, []byte("new backup"), root, FullBackups, acct+"_full_save_game_1_0_0_backup_1.bin")
	demo := filepath.Join(root, DemoSaves, acct+"_demo_save_game_1_0_0.bin")
	put(t, []byte("demo played meanwhile"), demo)

	if err := s.RestoreTo(root); err != nil {
		t.Fatal(err)
	}
	if read(t, live) != orig {
		t.Fatal("live save not restored")
	}
	if _, err := os.Stat(extra); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("file absent from the snapshot was kept")
	}
	if read(t, demo) != "demo played meanwhile" {
		t.Fatal("rollback must never write the demo folder")
	}
	if _, err := os.Stat(filepath.Join(root, FullSaves, "subdir")); err != nil {
		t.Fatal("subdirectories must be left alone")
	}
}

func TestInstallRecord(t *testing.T) {
	s, _ := Create(gameRoot(t), t.TempDir(), ReasonBeforeRepair, t0)
	if r, err := s.InstallRecord(); r != nil || err != nil {
		t.Fatalf("%v %v", r, err)
	}
	if err := s.WriteInstallRecord(InstallRecord{Kind: "repair", InstalledSHA: "abc"}); err != nil {
		t.Fatal(err)
	}
	if r, err := s.InstallRecord(); err != nil || r.InstalledSHA != "abc" {
		t.Fatalf("%v %v", r, err)
	}
	if err := s.WriteInstallRecord(InstallRecord{}); err == nil {
		t.Fatal("install record overwritten")
	}
}

func TestDefaultDir(t *testing.T) {
	d, err := DefaultDir()
	if err != nil || !strings.HasSuffix(d, filepath.Join("Documents", AppDir, BackupsDir)) {
		t.Fatalf("%q %v", d, err)
	}
}
