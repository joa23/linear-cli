package cli

import (
	"fmt"

	"github.com/joa23/linear-cli/internal/format"
	"github.com/joa23/linear-cli/internal/service"
	"github.com/spf13/cobra"
)

func newCyclesCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "cycles",
		Aliases: []string{"c", "cycle"},
		Short:   "Manage Linear cycles",
		Long:    "List, view, and analyze Linear cycles (sprints).",
	}

	cmd.AddCommand(
		newCyclesListCmd(),
		newCyclesGetCmd(),
		newCyclesAnalyzeCmd(),
	)

	return cmd
}

func newCyclesListCmd() *cobra.Command {
	var (
		team       string
		activeOnly bool
		page       pageFlags
		out        outputFlags
	)

	cmd := &cobra.Command{
		Use:   "list",
		Short: "List cycles for a team",
		Long: `List cycles (sprints) for a team.

REQUIRED:
- Team (via 'linear init' or --team flag)

OPTIONAL:
- --active: Filter to only active cycles
- --limit: Number of cycles to return (default: 25)
- --format: Verbosity level (minimal|compact|detailed|full)
- --output: Output format (text|json)

TIP: Run 'linear init' to set default team.`,
		Example: `  # Minimal - list all cycles (requires 'linear init')
  linear cycles list

  # With explicit team
  linear cycles list --team CEN

  # Only active cycles
  linear cycles list --active

  # Specific team, active only, with limit
  linear cycles list --team CEN --active --limit 10

  # List more cycles
  linear cycles list --limit 50

  # Output as JSON
  linear cycles list --output json`,
		Annotations: map[string]string{
			"required": "team (via init or --team flag)",
			"optional": "--active, --limit, --format, --output flags",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			team, err := teamOrDefault(team)
			if err != nil {
				return err
			}
			limit, err := validateAndNormalizeLimit(page.limit)
			if err != nil {
				return err
			}
			filters := &service.CycleFilters{TeamID: team, Limit: limit, After: page.after}
			if activeOnly {
				filters.IsActive = &activeOnly
			}
			return out.show(cmd, func(deps *Dependencies, verbosity format.Verbosity, output format.OutputType) (string, error) {
				return deps.Cycles.Search(filters, verbosity, output)
			})
		},
	}

	cmd.Flags().StringVar(&team, "team", "", TeamFlagDescription)
	cmd.Flags().BoolVar(&activeOnly, "active", false, "Only show active cycles")
	page.register(cmd, 25)
	out.register(cmd, "compact")

	return cmd
}

func newCyclesGetCmd() *cobra.Command {
	var (
		team string
		out  outputFlags
	)

	cmd := &cobra.Command{
		Use:   "get <cycle-id>",
		Short: "Get cycle details by number or UUID",
		Long: `Get details for a specific cycle.

CYCLE ID FORMATS:
- Number: 65 (requires team context from 'linear init')
- UUID: cycle-abc123-def456 (works without team)
- Name: "Sprint 2024-01" (requires team context)

REQUIRED:
- Cycle ID/number (positional argument)
- Team context (from 'linear init' or --team flag) if using numbers/names

OPTIONAL:
- --format: Verbosity level (minimal|compact|detailed|full)
- --output: Output format (text|json)

TIP: Run 'linear init' once to set default team, then use cycle numbers directly.`,
		Example: `  # Minimal - get by number (requires 'linear init')
  linear cycles get 65

  # With explicit team
  linear cycles get 65 --team CEN

  # Get by UUID (no team needed)
  linear cycles get cycle-abc123-def456-789

  # Get by name
  linear cycles get "Sprint 2024-01" --team CEN

  # Output as JSON
  linear cycles get 65 --output json`,
		Annotations: map[string]string{
			"required": "cycle-id, team (via init or --team flag for numbers/names)",
			"optional": "--team, --format, --output flags",
		},
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			team := firstNonEmpty(team, GetDefaultTeam())
			if team == "" && looksLikeCycleNumber(args[0]) {
				return fmt.Errorf("team context required for cycle number %s. "+
					"Run 'linear init' to set default team, use --team flag, or use cycle UUID instead of number", args[0])
			}
			return out.show(cmd, func(deps *Dependencies, verbosity format.Verbosity, output format.OutputType) (string, error) {
				return deps.Cycles.Get(args[0], team, verbosity, output)
			})
		},
	}

	cmd.Flags().StringVar(&team, "team", "", TeamFlagDescription)
	out.register(cmd, "full")

	return cmd
}

func newCyclesAnalyzeCmd() *cobra.Command {
	var (
		team     string
		count    int
		assignee string
		out      outputFlags
	)

	cmd := &cobra.Command{
		Use:   "analyze",
		Short: "Analyze team velocity and cycle completion rates",
		Long: `Analyze historical cycle performance to inform planning.

Calculates:
- Average velocity (points/cycle)
- Completion rate (% of scoped work completed)
- Scope creep (% of work added mid-cycle)
- Recommended capacity for next cycles (conservative, target, optimistic)

REQUIRED:
- Team (via 'linear init' or --team flag)

OPTIONAL:
- --count: Number of past cycles to analyze (default: 10)
- --assignee: Filter by specific assignee
- --format: Verbosity level (minimal|compact|detailed|full)
- --output: Output format (text|json)

USE THIS BEFORE PLANNING: Always run analyze before planning cycles to understand capacity.`,
		Example: `  # Minimal - analyze last 10 cycles (requires 'linear init')
  linear cycles analyze

  # Complete - with all parameters
  linear cycles analyze --team CEN --count 15 --assignee stefan@centrum-ai.com

  # Common pattern - analyze for planning
  linear cycles analyze --team CEN --count 10

  # Analyze specific team member
  linear cycles analyze --assignee me --count 5

  # Output as JSON
  linear cycles analyze --output json`,
		Annotations: map[string]string{
			"required": "team (via init or --team flag)",
			"optional": "--count, --assignee, --format, --output flags",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			team, err := teamOrDefault(team)
			if err != nil {
				return err
			}
			return out.show(cmd, func(deps *Dependencies, verbosity format.Verbosity, output format.OutputType) (string, error) {
				return deps.Cycles.Analyze(&service.AnalyzeInput{
					TeamID:                team,
					CycleCount:            count,
					AssigneeID:            assignee,
					IncludeRecommendation: true,
				}, verbosity, output)
			})
		},
	}

	cmd.Flags().StringVar(&team, "team", "", TeamFlagDescription)
	cmd.Flags().IntVar(&count, "count", 10, "Number of cycles to analyze")
	cmd.Flags().StringVar(&assignee, "assignee", "", "Analyze one person: name, email or 'me'")
	out.register(cmd, "compact")

	return cmd
}
