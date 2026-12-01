package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin8-dev/clicky-islands-save-migrator/internal/backup"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/discover"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/reference"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/savetest"
)

func TestRunUsageAndErrors(t *testing.T) {
	cases := []struct {
		args []string
		code int
		want string
	}{
		{nil, 2, "Usage:"},
		{[]string{"bogus"}, 2, `unknown command "bogus"`},
		{[]string{"repair"}, 2, "invalid arguments"},
		{[]string{"repair", "--reference", "x"}, 2, "invalid arguments"},
		{[]string{"repair", "--reference", "/nonexistent/ref.bin", "--out", "o.bin", "/nonexistent/src.bin"}, 1, "error:"},
		{[]string{"version"}, 0, "Clicky Islands Save Migrator"},
	}
	for _, c := range cases {
		var out, errOut bytes.Buffer
		code := run(c.args, &out, &errOut)
		if code != c.code || !strings.Contains(out.String()+errOut.String(), c.want) {
			t.Errorf("run(%q) = %d, output %q; want %d containing %q", c.args, code, out.String()+errOut.String(), c.code, c.want)
		}
	}
}

func TestInspectAndScan(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, discover.FullGameDir, discover.SavesDir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "76561190000000001_full_save_game_1_0_0.bin")
	data := savetest.MustBuild(savetest.Options{TimePlayedSecs: 7200, Owned: []string{"a_artifact"}, Pool: []string{"b_artifact", "b_artifact"}})
	if err := os.WriteFile(p, data, 0o600); err != nil {
		t.Fatal(err)
	}

	var out, errOut bytes.Buffer
	if code := run([]string{"inspect", "--fields", p}, &out, &errOut); code != 0 {
		t.Fatalf("inspect: %d %s", code, errOut.String())
	}
	for _, want := range []string{"Playtime:        2.00 h", "Artifact pool:   2 entries, 1 distinct", "artifacts_pool", "Array[String]"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("inspect output lacks %q:\n%s", want, out.String())
		}
	}

	out.Reset()
	if code := run([]string{"inspect", "--json", p}, &out, &errOut); code != 0 {
		t.Fatalf("inspect --json: %d %s", code, errOut.String())
	}
	var rep struct {
		Layout string
		Stats  struct {
			TimePlayedSecs float64 `json:"time_played_secs"`
		}
	}
	if err := json.Unmarshal(out.Bytes(), &rep); err != nil || rep.Layout != "full" || rep.Stats.TimePlayedSecs != 7200 {
		t.Fatalf("json: %v %+v", err, rep)
	}

	out.Reset()
	if code := run([]string{"scan", "--root", root}, &out, &errOut); code != 0 || !strings.Contains(out.String(), "full save  2.00 h") {
		t.Fatalf("scan: %d %s %s", code, out.String(), errOut.String())
	}
	if code := run([]string{"scan", "--root", filepath.Join(root, "missing")}, &out, &errOut); code != 1 || !strings.Contains(errOut.String(), "--root") {
		t.Fatalf("scan of missing root: %d %s", code, errOut.String())
	}
}

func TestMigrateCommands(t *testing.T) {
	ref, err := reference.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	write := func(name string, o savetest.Options) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, savetest.MustBuild(o), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	full := write("full.bin", savetest.Options{Owned: ref.DemoArtifacts})
	demo := write("demo.bin", savetest.Options{Order: savetest.DemoOnly, Owned: ref.DemoArtifacts[:5]})
	exec := func(args ...string) (int, string) {
		var out, errOut bytes.Buffer
		code := run(args, &out, &errOut)
		return code, out.String() + errOut.String()
	}

	if code, out := exec("repair", full); code != 0 || !strings.Contains(out, "0 -> 163 entries") || !strings.Contains(out, "Dry run") {
		t.Fatalf("dry run: %d\n%s", code, out)
	}
	if _, err := os.Stat(filepath.Join(dir, "out.bin")); err == nil {
		t.Fatal("dry run wrote a file")
	}
	outPath := filepath.Join(dir, "out.bin")
	if code, out := exec("repair", "--out", outPath, full); code != 0 || !strings.Contains(out, "Verified result written") {
		t.Fatalf("repair: %d\n%s", code, out)
	}
	if code, out := exec("repair", outPath); code != 0 || !strings.Contains(out, "Nothing to do") {
		t.Fatalf("second repair: %d\n%s", code, out)
	}
	if code, out := exec("repair", "--out", outPath, full); code != 1 || !strings.Contains(out, "never overwritten") {
		t.Fatalf("overwrite: %d\n%s", code, out)
	}
	if code, out := exec("repair", demo); code != 1 || !strings.Contains(out, "use import-demo") {
		t.Fatalf("repair on demo: %d\n%s", code, out)
	}
	if code, out := exec("import-demo", full); code != 1 || !strings.Contains(out, "use repair") {
		t.Fatalf("import-demo on full: %d\n%s", code, out)
	}
	if code, out := exec("import-demo", "--out", filepath.Join(dir, "imported.bin"), demo); code != 0 || !strings.Contains(out, "untouched demo save") {
		t.Fatalf("import-demo: %d\n%s", code, out)
	}
	if code, out := exec("reference"); code != 0 || !strings.Contains(out, "initial pool 210 entries") {
		t.Fatalf("reference: %d\n%s", code, out)
	}
	if code, out := exec("scan", "--root", dir); code != 1 || !strings.Contains(out, "no Clicky Islands save folders") {
		t.Fatalf("scan: %d\n%s", code, out)
	}
}

func TestInstallLifecycle(t *testing.T) {
	ref, err := reference.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	root, backups := t.TempDir(), t.TempDir()
	live := filepath.Join(root, discover.FullGameDir, discover.SavesDir, "76561190000000001_full_save_game_1_0_0.bin")
	if err := os.MkdirAll(filepath.Dir(live), 0o700); err != nil {
		t.Fatal(err)
	}
	orig := savetest.MustBuild(savetest.Options{TimePlayedSecs: 3600, Owned: ref.DemoArtifacts})
	if err := os.WriteFile(live, orig, 0o600); err != nil {
		t.Fatal(err)
	}
	exec := func(args ...string) (int, string) {
		var out, errOut bytes.Buffer
		code := run(args, &out, &errOut)
		return code, out.String() + errOut.String()
	}
	if code, out := exec("repair", "--install", "--backup-dir", backups, live); code != 0 || !strings.Contains(out, "Nothing was written") || !strings.Contains(out, "Steam Cloud") {
		t.Fatalf("plan: %d\n%s", code, out)
	}
	if b, _ := os.ReadFile(live); !bytes.Equal(b, orig) {
		t.Fatal("written without --yes")
	}
	if code, out := exec("repair", "--yes", live); code != 2 || !strings.Contains(out, "need --install") {
		t.Fatalf("--yes without --install: %d\n%s", code, out)
	}
	if code, out := exec("repair", "--install", "--out", "x.bin", live); code != 2 {
		t.Fatalf("--install with --out: %d\n%s", code, out)
	}

	code, out := exec("repair", "--install", "--yes", "--backup-dir", backups, live)
	if code != 0 || !strings.Contains(out, "Installed and verified") {
		t.Fatalf("install: %d\n%s", code, out)
	}
	snaps, _, _ := backup.List(backups)
	if len(snaps) != 1 {
		t.Fatalf("snapshots: %v", snaps)
	}
	name := snaps[0].Name
	if code, out := exec("snapshots", "--backup-dir", backups); code != 0 || !strings.Contains(out, name) || !strings.Contains(out, "followed by a repair install") {
		t.Fatalf("snapshots: %d\n%s", code, out)
	}
	if code, out := exec("verify", "--backup-dir", backups, name); code != 0 || !strings.Contains(out, "Not played yet") {
		t.Fatalf("verify: %d\n%s", code, out)
	}
	if code, out := exec("repair", "--install", "--yes", "--backup-dir", backups, live); code != 0 || !strings.Contains(out, "Nothing to do") {
		t.Fatalf("second install: %d\n%s", code, out)
	}
	if code, out := exec("rollback", "--backup-dir", backups, name); code != 0 || !strings.Contains(out, "Nothing was changed") {
		t.Fatalf("rollback plan: %d\n%s", code, out)
	}
	if code, out := exec("rollback", "--yes", "--backup-dir", backups, name); code != 0 || !strings.Contains(out, "Rolled back and verified") {
		t.Fatalf("rollback: %d\n%s", code, out)
	}
	if b, _ := os.ReadFile(live); !bytes.Equal(b, orig) {
		t.Fatal("rollback did not restore the original")
	}
	if code, out := exec("verify", "--backup-dir", backups, name); code != 1 || !strings.Contains(out, "PROBLEM") {
		t.Fatalf("verify after rollback should report the lost repair: %d\n%s", code, out)
	}
}
