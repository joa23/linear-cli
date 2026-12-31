package cli

import (
	"github.com/joa23/linear-cli/internal/format"
	"github.com/joa23/linear-cli/internal/service"
	"github.com/spf13/cobra"
)

func newUsersCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "users",
		Aliases: []string{"u", "user"},
		Short:   "Manage Linear users",
		Long:    "List users and view user details.",
	}

	cmd.AddCommand(
		newUsersListCmd(),
		newUsersGetCmd(),
		newUsersMeCmd(),
	)

	return cmd
}

func newUsersListCmd() *cobra.Command {
	var (
		team string
		page pageFlags
		out  outputFlags
	)

	cmd := &cobra.Command{
		Use:   "list",
		Short: "List users",
		Long:  "List users in the workspace or a specific team.",
		Example: `  # List all users
  linear users list

  # List users in a team
  linear users list --team CEN

  # Output as JSON
  linear users list --output json`,
		RunE: func(cmd *cobra.Command, args []string) error {
			limit, err := validateAndNormalizeLimit(page.limit)
			if err != nil {
				return err
			}
			return out.show(cmd, func(deps *Dependencies, verbosity format.Verbosity, output format.OutputType) (string, error) {
				return deps.Users.Search(&service.UserFilters{TeamID: team, Limit: limit, After: page.after}, verbosity, output)
			})
		},
	}

	cmd.Flags().StringVar(&team, "team", "", TeamFlagDescription)
	page.register(cmd, 50)
	out.register(cmd, "compact")

	return cmd
}

func newUsersGetCmd() *cobra.Command {
	var out outputFlags

	cmd := &cobra.Command{
		Use:   "get <user-id>",
		Short: "Get user details",
		Long:  "Display detailed information about a specific user.",
		Example: `  # Get user details
  linear users get john@example.com

  # Output as JSON
  linear users get john@example.com --output json`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return out.show(cmd, func(deps *Dependencies, verbosity format.Verbosity, output format.OutputType) (string, error) {
				return deps.Users.Get(args[0], verbosity, output)
			})
		},
	}

	out.register(cmd, "full")

	return cmd
}

func newUsersMeCmd() *cobra.Command {
	var out outputFlags

	cmd := &cobra.Command{
		Use:   "me",
		Short: "Show current user",
		Long:  "Display information about the currently authenticated user.",
		Example: `  # Show current user
  linear users me

  # Output as JSON
  linear users me --output json`,
		RunE: func(cmd *cobra.Command, args []string) error {
			return out.show(cmd, func(deps *Dependencies, verbosity format.Verbosity, output format.OutputType) (string, error) {
				return deps.Users.GetViewer(verbosity, output)
			})
		},
	}

	out.register(cmd, "full")

	return cmd
}
