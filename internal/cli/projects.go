package cli

import (
	"fmt"

	"github.com/joa23/linear-cli/internal/format"
	"github.com/joa23/linear-cli/internal/service"
	"github.com/spf13/cobra"
)

func newProjectsCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "projects",
		Aliases: []string{"p", "project"},
		Short:   "Manage Linear projects",
		Long:    "List, view, create, and update Linear projects.",
	}

	cmd.AddCommand(
		newProjectsListCmd(),
		newProjectsGetCmd(),
		newProjectsCreateCmd(),
		newProjectsUpdateCmd(),
	)

	return cmd
}

func newProjectsListCmd() *cobra.Command {
	var (
		mine  bool
		team  string
		limit int
		out   outputFlags
	)

	cmd := &cobra.Command{
		Use:   "list",
		Short: "List projects for a team",
		Long:  "List projects for a specific team.",
		Example: `  # List projects for team (uses .linear.yaml)
  linear projects list

  # List projects for specific team
  linear projects list --team CEN

  # List projects you're involved in
  linear projects list --mine

  # List with custom limit
  linear projects list --limit 50

  # Output as JSON
  linear projects list --output json`,
		RunE: func(cmd *cobra.Command, args []string) error {
			limit, err := validateAndNormalizeLimit(limit)
			if err != nil {
				return err
			}
			if mine {
				return out.show(cmd, func(deps *Dependencies, verbosity format.Verbosity, output format.OutputType) (string, error) {
					return deps.Projects.ListUserProjects(limit, verbosity, output)
				})
			}
			team, err := teamOrDefault(team)
			if err != nil {
				return err
			}
			return out.show(cmd, func(deps *Dependencies, verbosity format.Verbosity, output format.OutputType) (string, error) {
				return deps.Projects.ListByTeam(team, limit, verbosity, output)
			})
		},
	}

	cmd.Flags().BoolVar(&mine, "mine", false, "Only show projects you're involved in (ignores team)")
	cmd.Flags().StringVarP(&team, "team", "t", "", TeamFlagDescription)
	cmd.Flags().IntVarP(&limit, "limit", "n", 25, "Number of projects to return")
	out.register(cmd, "compact")

	return cmd
}

func newProjectsGetCmd() *cobra.Command {
	var out outputFlags

	cmd := &cobra.Command{
		Use:   "get <project-id>",
		Short: "Get project details",
		Long:  "Display detailed information about a specific project.",
		Example: `  # Get project details
  linear projects get PROJ-123

  # Output as JSON
  linear projects get PROJ-123 --output json`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return out.show(cmd, func(deps *Dependencies, verbosity format.Verbosity, output format.OutputType) (string, error) {
				return deps.Projects.Get(args[0], verbosity, output)
			})
		},
	}

	out.register(cmd, "full")

	return cmd
}

// projectFlags are the fields that `projects create` and `projects update` share
type projectFlags struct {
	description, state, lead, startDate, endDate string
}

func (f *projectFlags) register(cmd *cobra.Command) {
	flags := cmd.Flags()
	flags.StringVarP(&f.description, "description", "d", "", "Project description (use - for stdin)")
	flags.StringVarP(&f.state, "state", "s", "", "Project state: planned, started, paused, completed, canceled")
	flags.StringVarP(&f.lead, "lead", "l", "", "Project lead name (use 'me' for yourself)")
	flags.StringVar(&f.startDate, "start-date", "", "Start date YYYY-MM-DD")
	flags.StringVar(&f.endDate, "end-date", "", "Target end date YYYY-MM-DD")
}

// resolve reads the description from stdin if asked, and finds the lead's ID
func (f projectFlags) resolve(deps *Dependencies) (projectFlags, error) {
	var err error
	if f.description, err = getDescriptionFromFlagOrStdin(f.description); err != nil {
		return f, fmt.Errorf("failed to read description: %w", err)
	}
	if f.lead != "" {
		name := f.lead
		if f.lead, err = deps.Users.ResolveByName(name); err != nil {
			return f, fmt.Errorf("failed to resolve lead '%s': %w", name, err)
		}
	}
	return f, nil
}

func newProjectsCreateCmd() *cobra.Command {
	var (
		team  string
		flags projectFlags
	)

	cmd := &cobra.Command{
		Use:   "create <name>",
		Short: "Create a new project",
		Long:  `Create a new project. States: planned, started, paused, completed, canceled.`,
		Example: `  # Create a simple project
  linear projects create "Q1 Release" --team CEN

  # Create with description from stdin
  cat project-spec.md | linear projects create "Q1 Release" --team CEN -d -

  # Create with all options
  linear projects create "Q1 Release" --team CEN --state started --lead Stefan`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			deps, err := getDeps(cmd)
			if err != nil {
				return err
			}
			team, err := teamOrDefault(team)
			if err != nil {
				return err
			}
			fields, err := flags.resolve(deps)
			if err != nil {
				return err
			}

			output, err := deps.Projects.Create(&service.CreateProjectInput{
				Name:        args[0],
				TeamID:      team,
				Description: fields.description,
				State:       fields.state,
				LeadID:      fields.lead,
				StartDate:   fields.startDate,
				EndDate:     fields.endDate,
			})
			if err != nil {
				return fmt.Errorf("failed to create project: %w", err)
			}
			fmt.Println(output)
			return nil
		},
	}

	cmd.Flags().StringVarP(&team, "team", "t", "", TeamFlagDescription)
	flags.register(cmd)

	return cmd
}

func newProjectsUpdateCmd() *cobra.Command {
	var (
		name  string
		flags projectFlags
	)

	cmd := &cobra.Command{
		Use:   "update <project-id>",
		Short: "Update an existing project",
		Long:  `Update an existing project. Only provided flags are changed.`,
		Example: `  # Update project state
  linear projects update PROJ-123 --state completed

  # Update project lead
  linear projects update PROJ-123 --lead john@example.com

  # Update description from stdin
  cat updated-spec.md | linear projects update PROJ-123 -d -`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if name == "" && flags == (projectFlags{}) {
				return fmt.Errorf("no updates specified. Use flags like --state, --lead, etc")
			}
			deps, err := getDeps(cmd)
			if err != nil {
				return err
			}
			fields, err := flags.resolve(deps)
			if err != nil {
				return err
			}

			output, err := deps.Projects.Update(args[0], &service.UpdateProjectInput{
				Name:        optionalString(name),
				Description: optionalString(fields.description),
				State:       optionalString(fields.state),
				LeadID:      optionalString(fields.lead),
				StartDate:   optionalString(fields.startDate),
				EndDate:     optionalString(fields.endDate),
			})
			if err != nil {
				return fmt.Errorf("failed to update project: %w", err)
			}
			fmt.Println(output)
			return nil
		},
	}

	cmd.Flags().StringVarP(&name, "name", "n", "", "Update project name")
	flags.register(cmd)

	return cmd
}
