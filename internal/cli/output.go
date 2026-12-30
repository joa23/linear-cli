package cli

import (
	"fmt"

	"github.com/joa23/linear-cli/internal/format"
	"github.com/spf13/cobra"
)

// outputFlags are the --format and --output flags
type outputFlags struct {
	format, output string
}

func (f *outputFlags) register(cmd *cobra.Command, defaultFormat string) {
	cmd.Flags().StringVarP(&f.format, "format", "f", defaultFormat, "Verbosity: minimal|compact|detailed|full")
	f.registerOutput(cmd)
}

// registerOutput adds only --output, for commands with one level of detail
func (f *outputFlags) registerOutput(cmd *cobra.Command) {
	cmd.Flags().StringVarP(&f.output, "output", "o", "text", "Output: text|json")
}

func (f *outputFlags) parse() (format.Verbosity, format.OutputType, error) {
	verbosity, err := format.ParseVerbosity(f.format)
	if err != nil {
		return verbosity, format.OutputText, fmt.Errorf("invalid format: %w", err)
	}
	output, err := format.ParseOutputType(f.output)
	if err != nil {
		return verbosity, output, fmt.Errorf("invalid output type: %w", err)
	}
	return verbosity, output, nil
}

// show checks the flags, then prints what load returns
func (f *outputFlags) show(cmd *cobra.Command, load func(*Dependencies, format.Verbosity, format.OutputType) (string, error)) error {
	verbosity, output, err := f.parse()
	if err != nil {
		return err
	}
	deps, err := getDeps(cmd)
	if err != nil {
		return err
	}
	result, err := load(deps, verbosity, output)
	if err != nil {
		return err
	}
	fmt.Println(result)
	return nil
}

// pageFlags are the --limit and --after flags of a list
type pageFlags struct {
	limit int
	after string
}

func (f *pageFlags) register(cmd *cobra.Command, defaultLimit int) {
	cmd.Flags().IntVarP(&f.limit, "limit", "n", defaultLimit, "Number of items (max 250)")
	cmd.Flags().StringVar(&f.after, "after", "", "Start after this position; a list with more results shows it")
}

// teamOrDefault returns the given team or the folder's default team
func teamOrDefault(team string) (string, error) {
	if team = firstNonEmpty(team, GetDefaultTeam()); team == "" {
		return "", errTeamRequired
	}
	return team, nil
}
