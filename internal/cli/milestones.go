package cli

import (
	"fmt"

	"github.com/joa23/linear-cli/internal/format"
	"github.com/joa23/linear-cli/internal/service"
	"github.com/joa23/linear-cli/pkg/linear/milestones"
	"github.com/spf13/cobra"
)

func newMilestonesCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "milestones",
		Aliases: []string{"milestone", "m"},
		Short:   "Manage the milestones of a project",
		Long: `List, view, create, update and delete the milestones of a project.

A milestone is given by name or ID. Names are looked up in --project, else in the
project of .linear.yaml, else in the whole workspace.

To put an issue in a milestone, use --milestone on 'issues create' or 'issues update'.`,
	}
	cmd.AddCommand(
		newMilestonesListCmd(),
		newMilestonesGetCmd(),
		newMilestonesCreateCmd(),
		newMilestonesUpdateCmd(),
		newMilestonesDeleteCmd(),
	)
	return cmd
}

// projectRefFlags are the --project and --team flags that name one project
type projectRefFlags struct {
	project, team string
}

func (f *projectRefFlags) register(cmd *cobra.Command) {
	cmd.Flags().StringVarP(&f.project, "project", "P", "", ProjectFlagDescription)
	cmd.Flags().StringVarP(&f.team, "team", "t", "", TeamFlagDescription)
}

func (f *projectRefFlags) ref() service.ProjectRef {
	return service.ProjectRef{
		Project: firstNonEmpty(f.project, GetDefaultProject()),
		Team:    firstNonEmpty(f.team, GetDefaultTeam()),
	}
}

func newMilestonesListCmd() *cobra.Command {
	var (
		in  projectRefFlags
		out outputFlags
	)
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List the milestones of a project",
		Example: `  linear milestones list --project "Q3 Launch"
  linear milestones list --project "Q3 Launch" --output json`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return out.show(cmd, func(deps *Dependencies, _ format.Verbosity, output format.OutputType) (string, error) {
				return deps.Milestones.List(in.ref(), output)
			})
		},
	}
	in.register(cmd)
	out.registerOutput(cmd)
	return cmd
}

func newMilestonesGetCmd() *cobra.Command {
	var (
		in  projectRefFlags
		out outputFlags
	)
	cmd := &cobra.Command{
		Use:     "get <milestone>",
		Short:   "Show a milestone",
		Example: `  linear milestones get "Beta" --project "Q3 Launch"`,
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return out.show(cmd, func(deps *Dependencies, _ format.Verbosity, output format.OutputType) (string, error) {
				return deps.Milestones.Get(args[0], in.ref(), output)
			})
		},
	}
	in.register(cmd)
	out.registerOutput(cmd)
	return cmd
}

func newMilestonesCreateCmd() *cobra.Command {
	var (
		in                      projectRefFlags
		description, targetDate string
		out                     outputFlags
	)
	cmd := &cobra.Command{
		Use:     "create <name>",
		Short:   "Add a milestone to a project",
		Example: `  linear milestones create "Beta" --project "Q3 Launch" --target-date 2026-08-01`,
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return out.show(cmd, func(deps *Dependencies, _ format.Verbosity, output format.OutputType) (string, error) {
				text, err := getDescriptionFromFlagOrStdin(description)
				if err != nil {
					return "", fmt.Errorf("failed to read description: %w", err)
				}
				fields := milestones.Fields{Name: &args[0], Description: optionalString(text), TargetDate: optionalString(targetDate)}
				return deps.Milestones.Create(in.ref(), fields, output)
			})
		},
	}
	in.register(cmd)
	cmd.Flags().StringVarP(&description, "description", "d", "", "Description (use - for stdin)")
	cmd.Flags().StringVar(&targetDate, "target-date", "", "Target date YYYY-MM-DD")
	out.registerOutput(cmd)
	return cmd
}

func newMilestonesUpdateCmd() *cobra.Command {
	var (
		in                            projectRefFlags
		name, description, targetDate string
		out                           outputFlags
	)
	cmd := &cobra.Command{
		Use:   "update <milestone>",
		Short: "Change a milestone",
		Long: `Change a milestone. Only provided flags are changed.

--project says where to find the milestone; it does not move it.`,
		Example: `  linear milestones update "Beta" --project "Q3 Launch" --name "Private beta"
  linear milestones update "Beta" --project "Q3 Launch" --target-date none`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if firstNonEmpty(name, description, targetDate) == "" {
				return fmt.Errorf("no updates specified. Use --name, --description or --target-date")
			}
			return out.show(cmd, func(deps *Dependencies, _ format.Verbosity, output format.OutputType) (string, error) {
				text, err := getDescriptionFromFlagOrStdin(description)
				if err != nil {
					return "", fmt.Errorf("failed to read description: %w", err)
				}
				fields := milestones.Fields{Name: optionalString(name), Description: optionalString(text), TargetDate: optionalString(targetDate)}
				return deps.Milestones.Update(args[0], in.ref(), fields, output)
			})
		},
	}
	in.register(cmd)
	cmd.Flags().StringVarP(&name, "name", "n", "", "New name")
	cmd.Flags().StringVarP(&description, "description", "d", "", "New description (use - for stdin)")
	cmd.Flags().StringVar(&targetDate, "target-date", "", "New target date YYYY-MM-DD, or 'none'")
	out.registerOutput(cmd)
	return cmd
}

func newMilestonesDeleteCmd() *cobra.Command {
	var in projectRefFlags
	cmd := &cobra.Command{
		Use:     "delete <milestone>",
		Short:   "Delete a milestone",
		Long:    "Delete a milestone. Its issues stay in the project.",
		Example: `  linear milestones delete "Beta" --project "Q3 Launch"`,
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			deps, err := getDeps(cmd)
			if err != nil {
				return err
			}
			if err := deps.Milestones.Delete(args[0], in.ref()); err != nil {
				return err
			}
			fmt.Printf("Deleted milestone %s\n", args[0])
			return nil
		},
	}
	in.register(cmd)
	return cmd
}
