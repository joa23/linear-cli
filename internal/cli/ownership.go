package cli

import (
	"fmt"

	"github.com/joa23/linear-cli/internal/format"
	"github.com/spf13/cobra"
)

func newIssuesAssignCmd() *cobra.Command {
	return newOwnershipCmd(&cobra.Command{
		Use:   "assign <issue-id> <person|me|none>",
		Short: "Set the person who owns an issue",
		Long: `Set the person who owns an issue. Use 'none' to remove the owner.

The agent who works on the issue does not change. To set the agent, use
'linear issues delegate'.`,
		Example: `  linear issues assign CEN-123 anna@example.com
  linear issues assign CEN-123 me
  linear issues assign CEN-123 none`,
	}, func(name string) (assignee, delegate *string) { return &name, nil })
}

func newIssuesDelegateCmd() *cobra.Command {
	return newOwnershipCmd(&cobra.Command{
		Use:   "delegate <issue-id> <agent|me|none>",
		Short: "Set the agent who works on an issue",
		Long: `Set the agent who works on an issue. Use 'none' to remove the agent.

An existing owner does not change. If the issue has no owner, you become the
owner. If an agent runs this command, the owner configured for that agent does.`,
		Example: `  linear issues delegate CEN-123 builder
  linear issues delegate CEN-123 none

  # When logged in as an agent: take the issue
  linear issues delegate CEN-123 me`,
	}, func(name string) (assignee, delegate *string) { return nil, &name })
}

// newOwnershipCmd completes a command that sets one role on an issue.
// role says which of the two roles the name on the command line is for.
func newOwnershipCmd(cmd *cobra.Command, role func(name string) (assignee, delegate *string)) *cobra.Command {
	var outputType string

	cmd.Args = cobra.ExactArgs(2)
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		deps, err := getDeps(cmd)
		if err != nil {
			return err
		}
		output, err := format.ParseOutputType(outputType)
		if err != nil {
			return fmt.Errorf("invalid output type: %w", err)
		}
		assignee, delegate := role(args[1])
		result, err := deps.Issues.SetOwnership(args[0], assignee, delegate, output)
		if err != nil {
			return fmt.Errorf("failed to %s issue: %w", cmd.Name(), err)
		}
		fmt.Println(result)
		return nil
	}
	cmd.Flags().StringVarP(&outputType, "output", "o", "text", "Output format: text|json")
	return cmd
}
