// Package fileutil holds small helpers for files that several CLI processes
// may read and write at the same time.
package fileutil

import (
	"os"
	"path/filepath"
)

// WritePrivate writes a file that only the user can read, and creates its
// folder if needed. It writes a temporary file and renames it, so another
// process never sees a half-written file.
func WritePrivate(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	// Write through a symlink instead of replacing it
	if target, err := filepath.EvalSymlinks(path); err == nil {
		path = target
		dir = filepath.Dir(path)
	}
	tmp, err := os.CreateTemp(dir, ".tmp-*") // created with mode 0600
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }() // does nothing after a successful rename

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
