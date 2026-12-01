package inspect

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin8-dev/clicky-islands-save-migrator/internal/discover"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/savetest"
)

const acct = "76561190000000001" // synthetic SteamID64

func write(t *testing.T, data []byte, parts ...string) string {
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

func TestFileReport(t *testing.T) {
	p := write(t, savetest.MustBuild(savetest.Options{TimePlayedSecs: 10, Owned: []string{"a_artifact"}}), t.TempDir(), "s.bin")
	r, err := File(p)
	if err != nil {
		t.Fatal(err)
	}
	if !r.Modifiable || r.Layout.String() != "full" || len(r.Fields) != 22 || len(r.SHA256) != 64 || r.Stats.TimePlayedSecs != 10 {
		t.Fatalf("%+v", r)
	}
	if r.Fields[10].Name != "unlocked_artifacts" || r.Fields[10].Type != "Array[String]" || r.Fields[10].Count != 1 {
		t.Fatalf("field info: %+v", r.Fields[10])
	}
	bad := write(t, []byte("garbage garbage garbage"), t.TempDir(), "bad.bin")
	if _, err := File(bad); err == nil {
		t.Fatal("inspected garbage")
	}
}

func TestScanOrdersAndWarns(t *testing.T) {
	root := t.TempDir()
	full := filepath.Join(root, discover.FullGameDir)
	write(t, savetest.MustBuild(savetest.Options{TimePlayedSecs: 100, BackupIndex: 3}), full, discover.SavesDir, acct+"_full_save_game_1_0_0.bin")
	write(t, savetest.MustBuild(savetest.Options{TimePlayedSecs: 99, BackupIndex: 2}), full, discover.BackupsDir, acct+"_full_save_game_1_0_0_backup_2.bin")
	// A backup ahead of the live save: the live save looks rolled back.
	write(t, savetest.MustBuild(savetest.Options{TimePlayedSecs: 150, BackupIndex: 1}), full, discover.BackupsDir, acct+"_full_save_game_1_0_0_backup_1.bin")
	write(t, []byte("corrupt"), full, discover.BackupsDir, acct+"_full_save_game_1_0_0_backup_0.bin")
	write(t, savetest.MustBuild(savetest.Options{}), full, discover.BackupsDir, acct+"_full_save_game_2_0_0_backup_4.bin")
	write(t, savetest.MustBuild(savetest.Options{Order: savetest.DemoOnly, TimePlayedSecs: 500}), root, discover.DemoDir, discover.SavesDir, acct+"_demo_save_game_1_0_0.bin")
	write(t, []byte("x"), root, discover.DemoDir, discover.SavesDir, "other.bin")

	rep, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Accounts) != 1 || len(rep.Unrecognized) != 1 {
		t.Fatalf("accounts %d unrecognized %d", len(rep.Accounts), len(rep.Unrecognized))
	}
	a := rep.Accounts[0]
	var order []string
	for _, f := range a.Files {
		order = append(order, f.Kind.String())
	}
	// Sorted by playtime: demo 500, backup 150, live 100, backup 99, then unreadable files.
	if got := strings.Join(order[:4], ","); got != "demo save,backup,full save,backup" {
		t.Fatalf("order = %v", order)
	}
	errs := 0
	for _, f := range a.Files {
		if f.Error != "" {
			errs++
		}
	}
	if errs != 2 {
		t.Fatalf("expected corrupt and unsupported-version errors, got %d", errs)
	}
	if len(a.Warnings) != 1 || !strings.Contains(a.Warnings[0], "more playtime than the live save") {
		t.Fatalf("warnings = %v", a.Warnings)
	}
}
