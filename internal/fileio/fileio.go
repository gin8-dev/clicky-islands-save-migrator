// Package fileio reads save files defensively and writes new files without ever overwriting.
package fileio

import (
	"errors"
	"fmt"
	"os"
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
