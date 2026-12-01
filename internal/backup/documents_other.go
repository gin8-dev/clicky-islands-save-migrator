//go:build !windows

package backup

import (
	"os"
	"path/filepath"
)

// documentsDir returns ~/Documents.
func documentsDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Documents"), nil
}
