package cli

import (
	"fmt"
	"os"
	"strings"

	"github.com/joa23/linear-cli/internal/format"
	"github.com/joa23/linear-cli/internal/service"
	"github.com/spf13/cobra"
)

// dependencyFlags select issues by how they block each other
type dependencyFlags struct {
	blockedBy, blocks                 string
	hasBlockers, hasDeps, hasCircular bool
	maxDepth                          int
}

func (f *dependencyFlags) register(cmd *cobra.Command) {
	flags := cmd.Flags()
	flags.StringVar(&f.blockedBy, "blocked-by", "", "Issues blocked by this issue ID")
	flags.StringVar(&f.blocks, "blocks", "", "Issues that block this issue ID")
	flags.BoolVar(&f.hasBlockers, "has-blockers", false, "Issues with any blockers")
	flags.BoolVar(&f.hasDeps, "has-dependencies", false, "Issues with dependencies")
	flags.BoolVar(&f.hasCircular, "has-circular-deps", false, "Issues in circular deps")
	flags.IntVar(&f.maxDepth, "max-depth", 0, "Max dependency chain depth")
}

func (f *dependencyFlags) used() bool {
	return f.blockedBy != "" || f.blocks != "" || f.hasBlockers || f.hasDeps || f.hasCircular || f.maxDepth > 0
}

func newSearchCmd() *cobra.Command {
	var (
		entityType            string
		issueFlags            issueFilterFlags
		depFlags              dependencyFlags
		formatStr, outputType string
	)

	cmd := &cobra.Command{
		Use:   "search [query]",
		Short: "Search across Linear entities with dependency filtering",
		Long: `Unified search across issues, cycles, projects, and users with powerful dependency filtering.

ENTITY TYPES:
- issues (default) - Search issues with full filtering
- cycles - Search cycles by name/number
- projects - Search projects by name
- users - Search users by name/email
- all - Search across all entities

STANDARD FILTERS (issues only):
- --team <KEY> - Filter by team (uses .linear.yaml default)
- --state <name> - Filter by workflow state
- --priority <0-4> - Filter by priority (0=none, 1=urgent, 4=low)
- --assignee <person> - Filter by owner (name, email, me, none)
- --delegate <agent> - Filter by agent (name, me, none)
- --cycle <number> - Filter by cycle
- --labels <names> - Filter by labels (comma-separated)

DEPENDENCY FILTERS (issues only):
These help you discover and manage dependencies across your backlog:

- --blocked-by <ID> - Find issues blocked by a specific issue
  Example: Find all work blocked by a foundation task

- --blocks <ID> - Find issues that block a specific issue
  Example: Find all blockers preventing a feature from shipping

- --has-blockers - Find ALL issues with any blockers
  Example: Discover work that's stuck waiting on other issues

- --has-dependencies - Find issues that depend on others
  Example: Find complex work with prerequisite tasks

- --has-circular-deps - Find issues in circular dependency chains
  Example: Detect dependency cycles that prevent any work from completing

- --max-depth <n> - Filter by maximum dependency chain depth
  Example: Find simple vs complex dependency trees

USE CASES:
1. Unblock work: Find all blocked issues to prioritize unblocking
   → linear search --has-blockers --state "Todo" --team ENG

2. Discover hidden dependencies: Find issues that might be related
   → linear search "authentication" --has-dependencies

3. Clean up cycles: Find and break circular dependencies
   → linear search --has-circular-deps --team ENG

4. Prioritize foundation work: See what blocks the most issues
   → linear deps --team ENG  # then check what blocks most work

TIP: Use --format full for detailed output with descriptions.`,
		Example: `  # Search all issues
  linear search "authentication"

  # Search with filters
  linear search --state "In Progress" --priority 1

  # Find issues blocked by CEN-123
  linear search --blocked-by CEN-123

  # Find all issues with blockers
  linear search --has-blockers --team CEN

  # Find issues in circular dependencies
  linear search --has-circular-deps

  # Cross-entity search
  linear search "oauth" --type all`,
		RunE: func(cmd *cobra.Command, args []string) error {
			deps, err := getDeps(cmd)
			if err != nil {
				return err
			}

			var textQuery string
			if len(args) > 0 {
				textQuery = args[0]
			}
			team := firstNonEmpty(issueFlags.team, GetDefaultTeam())
			limit := issueFlags.limit

			switch entityType {
			case "issues", "":
				filters, err := issueFlags.filters()
				if err != nil {
					return err
				}
				filters.SearchTerm = textQuery
				return searchIssues(deps, filters, depFlags, formatStr, outputType)
			case "cycles":
				return searchCycles(deps, textQuery, team, limit, formatStr, outputType)
			case "projects":
				return searchProjects(deps, textQuery, limit, formatStr, outputType)
			case "users":
				return searchUsers(deps, textQuery, team, limit, formatStr, outputType)
			case "all":
				return searchAll(deps, textQuery, team, limit, formatStr, outputType)
			default:
				return fmt.Errorf("invalid entity type: %s (must be: issues, cycles, projects, users, all)", entityType)
			}
		},
	}

	cmd.Flags().StringVar(&entityType, "type", "issues", "Entity type: issues|cycles|projects|users|all")
	issueFlags.register(cmd)
	depFlags.register(cmd)
	cmd.Flags().StringVarP(&formatStr, "format", "f", "compact", "Verbosity: minimal|compact|detailed|full")
	cmd.Flags().StringVarP(&outputType, "output", "o", "text", "Output: text|json")

	return cmd
}

// searchIssues searches issues with optional dependency filtering
func searchIssues(deps *Dependencies, filters *service.SearchFilters, depFlags dependencyFlags, formatStr, outputType string) error {
	verbosity, outType, err := parseOutputFlags(formatStr, outputType)
	if err != nil {
		return err
	}

	var output string
	if depFlags.used() {
		output, err = deps.Search.Search(&service.SearchOptions{
			SearchFilters: *filters,
			BlockedBy:     depFlags.blockedBy,
			Blocks:        depFlags.blocks,
			HasBlockers:   depFlags.hasBlockers,
			HasDeps:       depFlags.hasDeps,
			HasCircular:   depFlags.hasCircular,
			MaxDepth:      depFlags.maxDepth,
		}, verbosity, outType)
	} else {
		output, err = deps.Issues.SearchWithOutput(filters, verbosity, outType)
	}
	if err != nil {
		return fmt.Errorf("failed to search issues: %w", err)
	}

	fmt.Println(output)
	return nil
}

// searchCycles searches cycles by name/number
func searchCycles(deps *Dependencies, textQuery, team string, limit int, formatStr, outputType string) error {
	// Validate limit
	limit, err := validateAndNormalizeLimit(limit)
	if err != nil {
		return err
	}

	// Parse format flags
	verbosity, err := format.ParseVerbosity(formatStr)
	if err != nil {
		return err
	}
	output, err := format.ParseOutputType(outputType)
	if err != nil {
		return err
	}

	// Build cycle filters
	filters := &service.CycleFilters{
		TeamID: team,
		Limit:  limit,
	}

	result, err := deps.Cycles.SearchWithOutput(filters, verbosity, output)
	if err != nil {
		return fmt.Errorf("failed to search cycles: %w", err)
	}

	fmt.Println(result)
	return nil
}

// searchProjects searches projects by name
func searchProjects(deps *Dependencies, textQuery string, limit int, formatStr, outputType string) error {
	// Validate limit
	limit, err := validateAndNormalizeLimit(limit)
	if err != nil {
		return err
	}

	// Parse format flags
	verbosity, err := format.ParseVerbosity(formatStr)
	if err != nil {
		return err
	}
	output, err := format.ParseOutputType(outputType)
	if err != nil {
		return err
	}

	result, err := deps.Projects.ListAllWithOutput(limit, verbosity, output)
	if err != nil {
		return fmt.Errorf("failed to search projects: %w", err)
	}

	fmt.Println(result)
	return nil
}

// searchUsers searches users by name/email
func searchUsers(deps *Dependencies, textQuery, team string, limit int, formatStr, outputType string) error {
	// Validate limit
	limit, err := validateAndNormalizeLimit(limit)
	if err != nil {
		return err
	}

	// Parse format flags
	verbosity, err := format.ParseVerbosity(formatStr)
	if err != nil {
		return err
	}
	output, err := format.ParseOutputType(outputType)
	if err != nil {
		return err
	}

	// Build user filters
	filters := &service.UserFilters{
		TeamID: team,
		Limit:  limit,
	}

	result, err := deps.Users.SearchWithOutput(filters, verbosity, output)
	if err != nil {
		return fmt.Errorf("failed to search users: %w", err)
	}

	fmt.Println(result)
	return nil
}

// searchAllIssues is the issue part of a search across all entity types
func searchAllIssues(deps *Dependencies, textQuery, team string, limit int, formatStr, outputType string) error {
	limit, err := validateAndNormalizeLimit(limit)
	if err != nil {
		return err
	}
	filters := &service.SearchFilters{SearchTerm: textQuery, TeamID: team, Limit: limit}
	return searchIssues(deps, filters, dependencyFlags{}, formatStr, outputType)
}

// searchAll searches across all entity types
func searchAll(deps *Dependencies, textQuery, team string, limit int, formatStr, outputType string) error {
	// Search each entity type and combine results
	fmt.Printf("SEARCH RESULTS: \"%s\"\n", textQuery)
	fmt.Println(generateSeparator("═", 50))

	var errs []error

	// Search issues
	fmt.Println("\nISSUES")
	fmt.Println(generateSeparator("─", 50))
	if err := searchAllIssues(deps, textQuery, team, limit, formatStr, outputType); err != nil {
		errs = append(errs, fmt.Errorf("issues: %w", err))
		_, _ = fmt.Fprintf(os.Stderr, "Warning: failed to search issues: %v\n", err)
	}

	// Search cycles
	fmt.Println("\nCYCLES")
	fmt.Println(generateSeparator("─", 50))
	if err := searchCycles(deps, textQuery, team, limit, formatStr, outputType); err != nil {
		errs = append(errs, fmt.Errorf("cycles: %w", err))
		_, _ = fmt.Fprintf(os.Stderr, "Warning: failed to search cycles: %v\n", err)
	}

	// Search projects
	fmt.Println("\nPROJECTS")
	fmt.Println(generateSeparator("─", 50))
	if err := searchProjects(deps, textQuery, limit, formatStr, outputType); err != nil {
		errs = append(errs, fmt.Errorf("projects: %w", err))
		_, _ = fmt.Fprintf(os.Stderr, "Warning: failed to search projects: %v\n", err)
	}

	// Search users
	fmt.Println("\nUSERS")
	fmt.Println(generateSeparator("─", 50))
	if err := searchUsers(deps, textQuery, team, limit, formatStr, outputType); err != nil {
		errs = append(errs, fmt.Errorf("users: %w", err))
		_, _ = fmt.Fprintf(os.Stderr, "Warning: failed to search users: %v\n", err)
	}

	// Return error if all searches failed
	if len(errs) == 4 {
		return fmt.Errorf("all searches failed")
	}

	// Warn if some searches failed
	if len(errs) > 0 {
		_, _ = fmt.Fprintf(os.Stderr, "\nWarning: %d search(es) failed\n", len(errs))
	}

	return nil
}

// Helper function to generate separator lines
func generateSeparator(char string, length int) string {
	return strings.Repeat(char, length)
}
