package cli

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/require"
)

var (
	quotedText  = regexp.MustCompile(`"[^"]*"|'[^']*'`)
	exampleLine = regexp.MustCompile(`(?:^|[|;(]\s*|\$\(|&&\s*|=\w+ )linear ((?:[a-z][a-z-]*|--?[a-z]).*)`)
)

// Every example in the docs and in the help must name a command and flags that
// exist. An agent copies them as they are.
func TestExamplesUseRealCommandsAndFlags(t *testing.T) {
	root := NewRootCmd()
	examples := map[string]string{}
	files, err := filepath.Glob("../skills/*/*.md")
	require.NoError(t, err)
	require.NotEmpty(t, files)
	for _, file := range append(files, "../../README.md", "../../CLAUDE.md") {
		text, err := os.ReadFile(file)
		require.NoError(t, err)
		examples[file] = codeBlocks(string(text))
	}
	collectHelp(root, examples)

	checked := 0
	for source, text := range examples {
		for _, line := range strings.Split(strings.ReplaceAll(text, "\\\n", " "), "\n") {
			match := exampleLine.FindStringSubmatch(strings.TrimSpace(line))
			if match == nil {
				continue
			}
			checked++
			if problem := checkExample(root, match[1]); problem != "" {
				t.Errorf("%s: %q: %s", source, strings.TrimSpace(line), problem)
			}
		}
	}
	require.Greater(t, checked, 200, "the examples were not found")
}

func collectHelp(cmd *cobra.Command, examples map[string]string) {
	examples["help of "+cmd.CommandPath()] = cmd.Long + "\n" + cmd.Example
	for _, sub := range cmd.Commands() {
		collectHelp(sub, examples)
	}
}

// codeBlocks returns only the fenced code of a markdown text
func codeBlocks(markdown string) string {
	var code []string
	inside := false
	for _, line := range strings.Split(markdown, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			inside = !inside
		} else if inside {
			code = append(code, line)
		}
	}
	return strings.Join(code, "\n")
}

// checkExample returns what is wrong with an example, or ""
func checkExample(root *cobra.Command, example string) string {
	example = quotedText.ReplaceAllString(example, "text")
	for _, end := range []string{" #", " |", " >", " &&", ")", ";", "→"} {
		example, _, _ = strings.Cut(example, end)
	}
	words := strings.Fields(example)
	cmd, rest, err := root.Find(words)
	if err != nil {
		return err.Error()
	}
	if cmd.HasSubCommands() && len(rest) > 0 && !strings.HasPrefix(rest[0], "-") {
		return "unknown command " + rest[0]
	}
	for i, word := range rest {
		if !strings.HasPrefix(word, "-") || word == "-" || word == "--help" || word == "-h" || word == "--version" {
			continue
		}
		name, _, _ := strings.Cut(strings.TrimLeft(word, "-"), "=")
		if i > 0 && isNumber(name) {
			continue
		}
		if strings.HasPrefix(word, "--") {
			if cmd.Flag(name) == nil {
				return "unknown flag " + word
			}
		} else if cmd.Flags().ShorthandLookup(name[:1]) == nil && cmd.InheritedFlags().ShorthandLookup(name[:1]) == nil {
			return "unknown flag " + word
		}
	}
	return ""
}

func isNumber(text string) bool {
	return strings.Trim(text, "0123456789") == ""
}
