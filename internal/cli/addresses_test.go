package cli

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

var emailAddress = regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)*\.[A-Za-z]{2,}`)

// This repository is public. The help, the docs and the code may show only
// addresses at example.com, which is reserved and belongs to nobody.
func TestNoRealEmailAddresses(t *testing.T) {
	files := []string{"../../README.md", "../../CLAUDE.md", "../../CHANGELOG.md"}
	for _, dir := range []string{"../../cmd", "../../internal", "../../pkg"} {
		files = append(files, publishedFiles(t, dir)...)
	}
	require.Greater(t, len(files), 50, "the source files were not found")

	for _, file := range files {
		text, err := os.ReadFile(file)
		require.NoError(t, err)
		for _, address := range emailAddress.FindAllString(string(text), -1) {
			if !strings.HasSuffix(address, "@example.com") {
				t.Errorf("%s: %q: use an address at example.com", file, address)
			}
		}
	}
}

// publishedFiles returns the Go and markdown files below dir, without tests
func publishedFiles(t *testing.T, dir string) []string {
	t.Helper()
	var files []string
	require.NoError(t, filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		isText := strings.HasSuffix(path, ".go") || strings.HasSuffix(path, ".md")
		if err == nil && !entry.IsDir() && isText && !strings.HasSuffix(path, "_test.go") {
			files = append(files, path)
		}
		return err
	}))
	return files
}
