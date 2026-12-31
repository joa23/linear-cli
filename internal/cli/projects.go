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
		Long:    "List, view, create and update Linear projects, their links, comments and status updates.",
	}

	cmd.AddCommand(
		newProjectsListCmd(),
		newProjectsGetCmd(),
		newProjectsCreateCmd(),
		newProjectsUpdateCmd(),
		newProjectsCommentCmd(),
		newProjectsCommentsCmd(),
		newProjectsUpdatesCmd(),
		newProjectsLinkCmd(),
		newProjectsLinksCmd(),
		newProjectsUnlinkCmd(),
	)

	return cmd
}

func newProjectsListCmd() *cobra.Command {
	var (
		mine   bool
		team   string
		status string
		page   pageFlags
		out    outputFlags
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

  # Only projects with these statuses
  linear projects list --status "In Progress,Paused"

  # List with custom limit
  linear projects list --limit 50

  # Output as JSON
  linear projects list --output json`,
		RunE: func(cmd *cobra.Command, args []string) error {
			limit, err := validateAndNormalizeLimit(page.limit)
			if err != nil {
				return err
			}
			statuses := parseCommaSeparated(status)
			if len(statuses) == 0 && cmd.Flags().Changed("status") {
				return fmt.Errorf("--status is empty; leave it out to list all projects")
			}
			filters := &service.ProjectFilters{Mine: mine, Statuses: statuses, Limit: limit, After: page.after}
			if !mine {
				if filters.TeamID, err = teamOrDefault(team); err != nil {
					return err
				}
			}
			return out.show(cmd, func(deps *Dependencies, verbosity format.Verbosity, output format.OutputType) (string, error) {
				return deps.Projects.Search(filters, verbosity, output)
			})
		},
	}

	cmd.Flags().BoolVar(&mine, "mine", false, "Only show projects you're involved in (ignores team)")
	cmd.Flags().StringVarP(&team, "team", "t", "", TeamFlagDescription)
	cmd.Flags().StringVar(&status, "status", "", "Only these statuses, by name or type (comma-separated)")
	page.register(cmd, 25)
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
	description, content, state, lead, startDate, endDate string
}

func (f *projectFlags) register(cmd *cobra.Command) {
	flags := cmd.Flags()
	flags.StringVarP(&f.description, "description", "d", "", "Short text below the title, at most 255 characters (use - for stdin)")
	flags.StringVar(&f.content, "content", "", "The project's document, any length (use - for stdin)")
	flags.StringVarP(&f.state, "state", "s", "", "Project status name, such as 'In Progress', or type, such as completed")
	flags.StringVarP(&f.lead, "lead", "l", "", "Project lead name (use 'me' for yourself)")
	flags.StringVar(&f.startDate, "start-date", "", "Start date YYYY-MM-DD")
	flags.StringVar(&f.endDate, "end-date", "", "Target end date YYYY-MM-DD")
}

// resolve reads a text from stdin if asked, and finds the lead's ID
func (f projectFlags) resolve(deps *Dependencies) (projectFlags, error) {
	if f.description == "-" && f.content == "-" {
		return f, fmt.Errorf("only one of --description and --content can read stdin")
	}
	var err error
	if f.content, err = getDescriptionFromFlagOrStdin(f.content); err != nil {
		return f, fmt.Errorf("failed to read content: %w", err)
	}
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
		Long:  `Create a new project.`,
		Example: `  # Create a simple project
  linear projects create "Q1 Release" --team CEN

  # Create with a document from stdin
  cat project-spec.md | linear projects create "Q1 Release" --team CEN --content -

  # Create with all options
  linear projects create "Q1 Release" --team CEN --state "In Progress" --lead Stefan`,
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
				Content:     fields.content,
				State:       fields.state,
				LeadID:      fields.lead,
				StartDate:   fields.startDate,
				EndDate:     fields.endDate,
			})
			if err != nil {
				return err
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

  # Replace the document from stdin
  cat updated-spec.md | linear projects update PROJ-123 --content -`,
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
				Content:     optionalString(fields.content),
				State:       optionalString(fields.state),
				LeadID:      optionalString(fields.lead),
				StartDate:   optionalString(fields.startDate),
				EndDate:     optionalString(fields.endDate),
			})
			if err != nil {
				return err
			}
			fmt.Println(output)
			return nil
		},
	}

	cmd.Flags().StringVarP(&name, "name", "n", "", "Update project name")
	flags.register(cmd)

	return cmd
}
