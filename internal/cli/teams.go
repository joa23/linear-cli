package cli

import (
	"github.com/joa23/linear-cli/internal/format"
	"github.com/spf13/cobra"
)

func newTeamsCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "teams",
		Aliases: []string{"t", "team"},
		Short:   "Manage Linear teams",
		Long:    "List teams and view team details, labels, and workflow states.",
	}

	cmd.AddCommand(
		newTeamsListCmd(),
		newTeamsGetCmd(),
		newTeamsLabelsCmd(),
		newTeamsStatesCmd(),
	)

	return cmd
}

func newTeamsListCmd() *cobra.Command {
	var out outputFlags

	cmd := &cobra.Command{
		Use:   "list",
		Short: "List all teams",
		Long:  "List all teams in your workspace.",
		Example: `  # List all teams
  linear teams list

  # Output as JSON
  linear teams list --output json`,
		RunE: func(cmd *cobra.Command, args []string) error {
			return out.show(cmd, func(deps *Dependencies, verbosity format.Verbosity, output format.OutputType) (string, error) {
				return deps.Teams.ListAll(verbosity, output)
			})
		},
	}

	out.register(cmd, "compact")

	return cmd
}

func newTeamsGetCmd() *cobra.Command {
	var out outputFlags

	cmd := &cobra.Command{
		Use:   "get <team-id>",
		Short: "Get team details",
		Long:  "Display detailed information about a specific team.",
		Example: `  # Get team details
  linear teams get CEN

  # Output as JSON
  linear teams get CEN --output json`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return out.show(cmd, func(deps *Dependencies, verbosity format.Verbosity, output format.OutputType) (string, error) {
				return deps.Teams.Get(args[0], verbosity, output)
			})
		},
	}

	out.register(cmd, "full")

	return cmd
}

func newTeamsLabelsCmd() *cobra.Command {
	var out outputFlags

	cmd := &cobra.Command{
		Use:   "labels <team-id>",
		Short: "List team labels",
		Long:  "List all labels available for a team.",
		Example: `  # List team labels
  linear teams labels CEN

  # Output as JSON
  linear teams labels CEN --output json`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return out.show(cmd, func(deps *Dependencies, verbosity format.Verbosity, output format.OutputType) (string, error) {
				return deps.Teams.GetLabels(args[0], verbosity, output)
			})
		},
	}

	out.register(cmd, "compact")

	return cmd
}

func newTeamsStatesCmd() *cobra.Command {
	var out outputFlags

	cmd := &cobra.Command{
		Use:   "states <team-id>",
		Short: "List workflow states",
		Long:  "List all workflow states for a team.",
		Example: `  # List team workflow states
  linear teams states CEN

  # Output as JSON
  linear teams states CEN --output json`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return out.show(cmd, func(deps *Dependencies, verbosity format.Verbosity, output format.OutputType) (string, error) {
				return deps.Teams.GetWorkflowStates(args[0], verbosity, output)
			})
		},
	}

	out.register(cmd, "compact")

	return cmd
}
