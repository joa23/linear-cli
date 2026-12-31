package cli

import (
	"context"
	"fmt"
	"os"

	"github.com/joa23/linear-cli/internal/update"
	"github.com/joa23/linear-cli/pkg/linear"
	"github.com/spf13/cobra"
)

var (
	verbose bool // global flag for verbose output

	// agentFlag is the global --agent flag: the stored agent login to use
	agentFlag string

	// workspaceFlag is the global --workspace flag: the stored workspace to use
	workspaceFlag string

	// Version is set via ldflags at build time
	Version = "dev"
)

// customHelpTemplate puts Flags before Examples (industry standard)
const customHelpTemplate = `{{with (or .Long .Short)}}{{. | trimTrailingWhitespaces}}

{{end}}{{if or .Runnable .HasSubCommands}}{{.UsageString}}{{end}}`

// customUsageTemplate defines the usage format with Flags before Examples
const customUsageTemplate = `Usage:{{if .Runnable}}
  {{.UseLine}}{{end}}{{if .HasAvailableSubCommands}}
  {{.CommandPath}} [command]{{end}}{{if gt (len .Aliases) 0}}

Aliases:
  {{.NameAndAliases}}{{end}}{{if .HasAvailableSubCommands}}{{$cmds := .Commands}}{{if eq (len .Groups) 0}}

Available Commands:{{range $cmds}}{{if (or .IsAvailableCommand (eq .Name "help"))}}
  {{rpad .Name .NamePadding }} {{.Short}}{{end}}{{end}}{{else}}{{range $group := .Groups}}

{{.Title}}{{range $cmds}}{{if (and (eq .GroupID $group.ID) (or .IsAvailableCommand (eq .Name "help")))}}
  {{rpad .Name .NamePadding }} {{.Short}}{{end}}{{end}}{{end}}{{if not .AllChildCommandsHaveGroup}}

Additional Commands:{{range $cmds}}{{if (and (eq .GroupID "") (or .IsAvailableCommand (eq .Name "help")))}}
  {{rpad .Name .NamePadding }} {{.Short}}{{end}}{{end}}{{end}}{{end}}{{end}}{{if .HasAvailableLocalFlags}}

Flags:
{{.LocalFlags.FlagUsages | trimTrailingWhitespaces}}{{end}}{{if .HasAvailableInheritedFlags}}

Global Flags:
{{.InheritedFlags.FlagUsages | trimTrailingWhitespaces}}{{end}}{{if .HasExample}}

Examples:
{{.Example}}{{end}}{{if .HasAvailableSubCommands}}

Use "{{.CommandPath}} [command] --help" for more information about a command.{{end}}
`

// NewRootCmd creates the root command for the 'linear' CLI
func NewRootCmd() *cobra.Command {
	rootCmd := &cobra.Command{
		Use:     "linear",
		Short:   "Light Linear - Token-efficient Linear CLI",
		Version: Version,
		Long: `Light Linear - Token-efficient Linear CLI

A lightweight CLI for Linear. Run 'linear onboard' to get started.

Setup:
  init                         Initialize Linear for this project
  onboard                      Show setup status and quick reference
  auth login|logout|status     Manage authentication
  auth login --agent <name>    Store a login for an agent
  auth login --workspace <n>   Store a login for another workspace
  auth list                    List stored agents and workspaces

Issues (alias: i):
  i list                       List issues in your team
  i get <ID>                   Get issue details (e.g., CEN-123)
  i create <title> [flags]     Create issue
  i update <ID> [flags]        Update issue
  i assign <ID> <person>       Set the person who owns the issue (or none)
  i delegate <ID> <agent>      Set the agent who works on the issue (or none)
  i comment <ID> [flags]       Add comment to issue
  i comments <ID>              List comments on issue
  i reply <ID> <COMMENT> [fl]  Reply to a comment
  i react <ID> <emoji>         Add reaction (👍 ❤️ 🎉 etc)
  i dependencies <ID>          Show dependencies
  i blocked-by <ID>            Show blockers
  i blocking <ID>              Show what this blocks

  Issue flags: -t team, -d description, -s state, -p priority (0-4),
               -e estimate, -l labels, -c cycle, -P project, -m milestone, -a assignee,
               --delegate agent, --parent, --blocked-by, --depends-on, --attach, --due, --title
  Comment/Reply flags: -b body, --attach <file> (inline image embed)

Projects (alias: p):
  p list [--mine]              List projects
  p get <ID>                   Get project details
  p create <name> [flags]      Create project
  p update <ID> [flags]        Update project
  p comment <project> -b text  Add a comment; with --update, a status update
  p comments|updates <project> List comments or status updates
  p link <project> <url>       Add a link (also: links, unlink)

  Project flags: -t team, -d description, -s state, -l lead, -n name

Milestones (alias: m) — steps of a project:
  m list -P <project>          List milestones
  m get|delete <name>          Show or delete a milestone
  m create|update <name>       Flags: -d description, --target-date, -n name (update)

Cycles (alias: c):
  c list [--team <KEY>]        List cycles
  c get <ID>                   Get cycle details
  c analyze                    Analyze velocity

Teams (alias: t):
  t list                       List all teams
  t get <ID>                   Get team details
  t labels <ID>                List team labels
  t states <ID>                List workflow states

Labels:
  labels list --team <KEY>     List labels
  labels create <name> [flags] Create label
  labels update <id> [flags]   Update label
  labels delete <id>           Delete label

Attachments (alias: att) — sidebar cards (GitHub PRs, Slack threads, files, URLs):
  att list <ID>                List attachment cards on issue
  att create <ID> [flags]      Create attachment card (URL or file upload)
  att update <ID> [flags]      Update attachment title/subtitle
  att delete <ID>              Delete attachment card

  Create flags: --url, --file, --title, --subtitle
  NOTE: --attach on issues/comments embeds inline images; att create makes sidebar cards

Documents (alias: docs) — long-form markdown on a project, issue, or team:
  docs list [flags]            List documents (-P project, -i issue, -t team, -q query)
  docs get <ID|slug|URL>       Get document with content
  docs create --title <t>      Create document (--project | --issue | --team)
  docs update <ID> [flags]     Update title, content, or parent
  docs delete <ID>             Move document to trash

  Content flags: --content "text" | --content - (stdin) | --content-file <path>

Users (alias: u):
  u list [--team <ID>]         List users
  u get <ID>                   Get user details
  u me                         Show current user

Analysis:
  deps <ID>                    Show dependency graph for issue
  deps --team <KEY>            Show all dependencies for team
  search [query] [flags]       Unified search with dependency filters

Skills:
  skills list                  List available Claude Code skills
  skills install [--all]       Install skills to .claude/skills/

Configuration:
  Run 'linear init' to set a default team. Creates .linear.yaml.
  Use --agent <name> or LINEAR_AGENT=<name> to act as a stored agent.
  Use --workspace <name> or LINEAR_WORKSPACE=<name> for another workspace.`,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			// Show help if no subcommand provided
			return cmd.Help()
		},
	}

	// Apply custom help template (Flags before Examples)
	rootCmd.SetHelpTemplate(customHelpTemplate)
	rootCmd.SetUsageTemplate(customUsageTemplate)

	// Global flags
	rootCmd.PersistentFlags().BoolVar(&verbose, "verbose", false, "Enable verbose output")
	agentFlag = ""
	rootCmd.PersistentFlags().Var((*loginName)(&agentFlag), "agent", "Act as this stored agent; 'none' for your own login (default: $LINEAR_AGENT, then .linear.yaml)")

	workspaceFlag = ""
	rootCmd.PersistentFlags().Var((*loginName)(&workspaceFlag), "workspace", "Use your login in this stored workspace; 'none' for the default one (default: $LINEAR_WORKSPACE, then .linear.yaml)")

	// Log in after flags are parsed, so that --agent is known
	rootCmd.PersistentPreRunE = func(cmd *cobra.Command, args []string) error {
		if !needsLogin(cmd) {
			return nil
		}
		client, err := initializeClient()
		if err != nil {
			return err
		}
		cmd.SetContext(context.WithValue(cmd.Context(), dependenciesKey, NewDependencies(client)))
		return nil
	}

	// Add subcommands - grouped logically
	rootCmd.AddCommand(
		// Setup
		newInitCmd(),
		newOnboardCmd(),

		// Authentication
		newAuthCmd(),

		// Resources
		newIssuesCmd(),
		newProjectsCmd(),
		newMilestonesCmd(),
		newCyclesCmd(),
		newTeamsCmd(),
		newUsersCmd(),
		newLabelsCmd(),
		newNotificationsCmd(),
		newAttachmentsCmd(),
		newDocumentsCmd(),

		// Analysis
		newDepsCmd(),
		newSearchCmd(),

		// Export
		newTasksCmd(),

		// Skills
		newSkillsCmd(),
	)

	return rootCmd
}

// Execute runs the CLI
func Execute() {
	err := NewRootCmd().Execute()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
	}
	// On stderr and after the result, so that JSON output stays clean
	if notice := update.NewChecker(Version).Notice(); notice != "" {
		fmt.Fprintf(os.Stderr, "\n%s\n", notice)
	}
	if err != nil {
		os.Exit(1)
	}
}

// needsLogin reports whether a command talks to Linear. The auth commands
// handle their own login; bare `linear`, help and completion only print text.
// Cobra handles --help and --version before this question comes up.
func needsLogin(cmd *cobra.Command) bool {
	if !cmd.HasParent() {
		return false
	}
	top := cmd
	for top.Parent().HasParent() {
		top = top.Parent()
	}
	switch top.Name() {
	case "auth", "help", "completion", cobra.ShellCompRequestCmd, cobra.ShellCompNoDescRequestCmd:
		return false
	}
	return true
}

// initializeClient creates the Linear client for the selected login
func initializeClient() (*linear.Client, error) {
	selected, err := selectedLogin()
	if err != nil {
		return nil, err
	}
	return selected.newClient()
}

// initializeClientWithTokenPath creates a Linear client from the given token path.
func initializeClientWithTokenPath(tokenPath string) (*linear.Client, error) {
	// Use the refresh-capable provider which automatically selects between
	// static and refreshing token providers based on available credentials
	client := linear.NewClientWithTokenPath(tokenPath)
	if client == nil {
		return nil, fmt.Errorf("not authenticated. Run 'linear auth login' or set LINEAR_API_KEY")
	}

	return client, nil
}
