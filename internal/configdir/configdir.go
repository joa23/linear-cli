// Package configdir finds the folder with the settings and logins of the CLI.
package configdir

import (
	"os"
	"path/filepath"
)

// Path returns a path inside the settings folder: $XDG_CONFIG_HOME/linear, or
// ~/.config/linear. If only ~/.config/linear exists, it is used even when
// XDG_CONFIG_HOME names another place, so that nobody loses an earlier login.
func Path(elem ...string) string {
	return filepath.Join(append([]string{dir()}, elem...)...)
}

func dir() string {
	standard := filepath.Join(".config", "linear") // without a home folder, the current folder
	if home, err := os.UserHomeDir(); err == nil {
		standard = filepath.Join(home, standard)
	}
	base := os.Getenv("XDG_CONFIG_HOME")
	if !filepath.IsAbs(base) { // the standard says to ignore relative paths
		return standard
	}
	chosen := filepath.Join(base, "linear")
	if !exists(chosen) && exists(standard) {
		return standard
	}
	return chosen
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
