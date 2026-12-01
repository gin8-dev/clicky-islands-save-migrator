// Package fileio reads save files defensively, hashes them, and writes files either exclusively
// (never overwriting) or atomically.
package fileio

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// ReadSave reads a regular file of at most maxSize bytes.
func ReadSave(path string, maxSize int64) ([]byte, error) {
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", path)
	}
	if st.Size() > maxSize {
		return nil, fmt.Errorf("%s is larger than %d bytes", path, maxSize)
	}
	return os.ReadFile(path)
}

// ErrExists is returned by WriteNew when the destination already exists.
var ErrExists = errors.New("destination already exists; existing files are never overwritten")

// WriteNew creates path exclusively, writes b and syncs it. On failure it removes the partial file.
func WriteNew(path string, b []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return ErrExists
		}
		return err
	}
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(path)
	}
	return err
}

// SHA256 returns the hex SHA-256 of b.
func SHA256(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// HashFile reads a regular file of at most maxSize bytes and returns its contents and SHA-256.
func HashFile(path string, maxSize int64) ([]byte, string, error) {
	b, err := ReadSave(path, maxSize)
	if err != nil {
		return nil, "", err
	}
	return b, SHA256(b), nil
}

// AtomicReplace writes b to a temporary file in path's directory, syncs it and renames it over
// path. A reader sees either the old or the new contents, never a partial file. On failure the
// temporary file is removed and path is untouched.
func AtomicReplace(path string, b []byte) error {
	dir, base := filepath.Split(path)
	f, err := os.CreateTemp(dir, "."+base+".migrator-*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp, path) // MoveFileEx(MOVEFILE_REPLACE_EXISTING) on Windows
	}
	if err != nil {
		os.Remove(tmp)
	}
	return err
}
