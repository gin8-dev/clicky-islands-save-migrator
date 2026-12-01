package fileio

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestWriteNewNeverOverwrites(t *testing.T) {
	p := filepath.Join(t.TempDir(), "out.bin")
	if err := WriteNew(p, []byte("first")); err != nil {
		t.Fatal(err)
	}
	if err := WriteNew(p, []byte("second")); !errors.Is(err, ErrExists) {
		t.Fatalf("expected ErrExists, got %v", err)
	}
	got, _ := os.ReadFile(p)
	if !bytes.Equal(got, []byte("first")) {
		t.Fatalf("file changed: %q", got)
	}
}

func TestReadSaveLimits(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "save.bin")
	if err := os.WriteFile(p, make([]byte, 100), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadSave(p, 99); err == nil {
		t.Fatal("accepted oversized file")
	}
	if b, err := ReadSave(p, 100); err != nil || len(b) != 100 {
		t.Fatalf("got %d bytes, err %v", len(b), err)
	}
	if _, err := ReadSave(dir, 1<<20); err == nil {
		t.Fatal("accepted a directory")
	}
}

func TestAtomicReplace(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "live.bin")
	if err := os.WriteFile(p, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := AtomicReplace(p, []byte("new contents")); err != nil {
		t.Fatal(err)
	}
	b, sum, err := HashFile(p, 1<<20)
	if err != nil || string(b) != "new contents" || sum != SHA256([]byte("new contents")) {
		t.Fatalf("%q %s %v", b, sum, err)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Fatalf("temporary files left behind: %v", entries)
	}
	if err := AtomicReplace(filepath.Join(dir, "missing-dir", "x.bin"), []byte("x")); err == nil {
		t.Fatal("wrote into a missing directory")
	}
}
