package variant

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin8-dev/clicky-islands-save-migrator/internal/testdata/private"
)

// TestRealSavesRoundTrip parses every real save in the private collection and checks that the
// whole root value decodes and re-encodes byte for byte.
func TestRealSavesRoundTrip(t *testing.T) {
	dir := private.Dir(t)
	var files []string
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(p, ".bin") {
			files = append(files, p)
		}
		return nil
	})
	if len(files) < 40 {
		t.Fatalf("expected the full private collection, found %d .bin files", len(files))
	}
	for _, p := range files {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		name, _ := filepath.Rel(dir, p)
		f, err := ParseFile(b)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if len(f.Fields()) != 18 && len(f.Fields()) != 22 {
			t.Errorf("%s: unexpected field count %d", name, len(f.Fields()))
		}
		root, err := Decode(b[4:])
		if err != nil {
			t.Errorf("%s: decode: %v", name, err)
			continue
		}
		enc, err := Encode(root)
		if err != nil {
			t.Errorf("%s: encode: %v", name, err)
			continue
		}
		if !bytes.Equal(enc, b[4:]) {
			t.Errorf("%s: round trip differs", name)
		}
	}
	t.Logf("%d real saves parsed and round-tripped", len(files))
}

func BenchmarkParseFileReal(b *testing.B) {
	dir := private.Dir(b)
	data, err := os.ReadFile(filepath.Join(dir, private.Find(b, dir, private.LiveProgressedGlob)))
	if err != nil {
		b.Fatal(err)
	}
	b.SetBytes(int64(len(data)))
	for b.Loop() {
		if _, err := ParseFile(data); err != nil {
			b.Fatal(err)
		}
	}
}
