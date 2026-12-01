package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin8-dev/clicky-islands-save-migrator/internal/discover"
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
