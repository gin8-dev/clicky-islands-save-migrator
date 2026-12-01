package discover

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

const acct = "76561190000000001" // synthetic SteamID64

func TestClassify(t *testing.T) {
	cases := []struct {
		name  string
		kind  Kind
		slot  int
		stamp string
		ok    bool
	}{
		{acct + "_full_save_game_1_0_0.bin", FullSave, 0, "", true},
		{acct + "_demo_save_game_1_0_0.bin", DemoSave, 0, "", true},
		{acct + "_full_save_game_1_0_0_backup_0.bin", RotatingBackup, 0, "", true},
		{acct + "_full_save_game_1_0_0_backup_10.bin", RotatingBackup, 10, "", true},
		{acct + "_full_save_game_1_0_0_backup_reset_2026-11-30-13-04-06.bin", ResetBackup, 0, "2026-11-30-13-04-06", true},
		{"non_steam_full_save_game_1_0_0.bin", FullSave, 0, "", true},
		{acct + "_full_save_game_1_1_0.bin", FullSave, 0, "", false},
		{acct + "_full_save_game_1_0_0_backup_11.bin", Unrecognized, 0, "", false},
		{acct + "_demo_save_game_1_0_0_backup_1.bin", Unrecognized, 0, "", false},
		{"1234_full_save_game_1_0_0.bin", Unrecognized, 0, "", false},
		{"repaired.bin", Unrecognized, 0, "", false},
	}
	for _, c := range cases {
		e := Classify(filepath.Join("x", c.name))
		if e.Kind != c.kind || e.Slot != c.slot || e.Stamp != c.stamp || e.Supported() != c.ok {
			t.Errorf("%s: got %+v supported=%v", c.name, e, e.Supported())
		}
	}
}

func touch(t *testing.T, parts ...string) {
	t.Helper()
	p := filepath.Join(parts...)
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestScan(t *testing.T) {
	root := t.TempDir()
	touch(t, root, FullGameDir, SavesDir, acct+"_full_save_game_1_0_0.bin")
	touch(t, root, FullGameDir, SavesDir, "steam_autocloud.vdf")
	touch(t, root, FullGameDir, SavesDir, acct+"_demo_save_game_1_0_0.bin") // copied by hand: misplaced
	touch(t, root, FullGameDir, BackupsDir, acct+"_full_save_game_1_0_0_backup_3.bin")
	touch(t, root, FullGameDir, BackupsDir, acct+"_full_save_game_1_0_0_backup_reset_2026-11-30-13-04-06.bin")
	touch(t, root, DemoDir, SavesDir, acct+"_demo_save_game_1_0_0.bin")
	touch(t, root, DemoDir, SavesDir, "notes.bin")
	if err := os.MkdirAll(filepath.Join(root, FullGameDir, SavesDir, "sub.bin"), 0o700); err != nil {
		t.Fatal(err)
	}

	res, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]Entry{}
	for _, e := range res.Entries {
		rel, _ := filepath.Rel(root, e.Path)
		got[rel] = e
	}
	if len(got) != 6 {
		t.Fatalf("found %d entries: %v", len(got), got)
	}
	check := func(rel string, kind Kind, misplaced bool) {
		t.Helper()
		e, ok := got[rel]
		if !ok || e.Kind != kind || e.Misplaced != misplaced {
			t.Errorf("%s: %+v (present %v)", rel, e, ok)
		}
	}
	check(filepath.Join(FullGameDir, SavesDir, acct+"_full_save_game_1_0_0.bin"), FullSave, false)
	check(filepath.Join(FullGameDir, SavesDir, acct+"_demo_save_game_1_0_0.bin"), DemoSave, true)
	check(filepath.Join(FullGameDir, BackupsDir, acct+"_full_save_game_1_0_0_backup_3.bin"), RotatingBackup, false)
	check(filepath.Join(DemoDir, SavesDir, acct+"_demo_save_game_1_0_0.bin"), DemoSave, false)
	check(filepath.Join(DemoDir, SavesDir, "notes.bin"), Unrecognized, false)
}

func TestScanMissingRoot(t *testing.T) {
	if _, err := Scan(filepath.Join(t.TempDir(), "nope")); !errors.Is(err, ErrNoSaveFolders) {
		t.Fatalf("got %v", err)
	}
}
