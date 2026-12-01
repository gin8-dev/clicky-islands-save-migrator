package main

import (
	"bytes"
	"strings"
	"testing"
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
