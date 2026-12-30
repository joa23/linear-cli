package cli

import (
	"encoding/json"
	"errors"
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
	flags.BoolVar(&f.hasBlockers, "has-blockers", false, "Open issues that another open issue blocks")
	flags.BoolVar(&f.hasDeps, "has-dependencies", false, "Same as --has-blockers")
	flags.BoolVar(&f.hasCircular, "has-circular-deps", false, "Issues that block each other in a circle")
	flags.IntVar(&f.maxDepth, "max-depth", 0, "Leave out issues that start a chain of more than this many blocked issues")
}

func (f *dependencyFlags) used() bool {
	return f.blockedBy != "" || f.blocks != "" || f.hasBlockers || f.hasDeps || f.hasCircular || f.maxDepth > 0
}

func newSearchCmd() *cobra.Command {
	var (
		entityType string
		issueFlags issueFilterFlags
		depFlags   dependencyFlags
		out        outputFlags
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

- --max-depth <n> - Leave out issues that start a chain of more than n blocked issues

--has-blockers, --has-dependencies, --has-circular-deps and --max-depth look at open
work only: a finished issue does not block anything. --blocked-by and --blocks list
all linked issues, with their state.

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
			filters, err := issueFlags.filters()
			if err != nil {
				return err
			}
			if len(args) > 0 {
				filters.SearchTerm = args[0]
			}

			var search searchFunc
			switch entityType {
			case "issues", "":
				search = searchIssues(filters, depFlags)
			case "cycles":
				search = searchCycles(filters)
			case "projects":
				search = searchProjects(filters)
			case "users":
				search = searchUsers(filters)
			case "all":
				if filters.After != "" {
					return fmt.Errorf("--after works with one kind of result: add --type issues, cycles, projects or users")
				}
				search = searchAll(filters)
			default:
				return fmt.Errorf("invalid entity type: %s (must be: issues, cycles, projects, users, all)", entityType)
			}
			return out.show(cmd, search)
		},
	}

	cmd.Flags().StringVar(&entityType, "type", "issues", "Entity type: issues|cycles|projects|users|all")
	issueFlags.register(cmd)
	depFlags.register(cmd)
	out.register(cmd, "compact")

	return cmd
}

// searchFunc finds one kind of thing and returns it as text or JSON
type searchFunc = func(*Dependencies, format.Verbosity, format.OutputType) (string, error)

// searchIssues applies all filters
func searchIssues(filters *service.SearchFilters, depFlags dependencyFlags) searchFunc {
	return func(deps *Dependencies, verbosity format.Verbosity, output format.OutputType) (string, error) {
		if !depFlags.used() {
			return deps.Issues.Search(filters, verbosity, output)
		}
		return deps.Search.Search(&service.SearchOptions{
			SearchFilters: *filters,
			BlockedBy:     depFlags.blockedBy,
			Blocks:        depFlags.blocks,
			HasBlockers:   depFlags.hasBlockers,
			HasDeps:       depFlags.hasDeps,
			HasCircular:   depFlags.hasCircular,
			MaxDepth:      depFlags.maxDepth,
		}, verbosity, output)
	}
}

// searchCycles matches the text with the name or number of a cycle
func searchCycles(filters *service.SearchFilters) searchFunc {
	return func(deps *Dependencies, verbosity format.Verbosity, output format.OutputType) (string, error) {
		return deps.Cycles.Search(&service.CycleFilters{
			Name: filters.SearchTerm, TeamID: filters.TeamID, Limit: filters.Limit, After: filters.After,
		}, verbosity, output)
	}
}

// searchProjects matches the text with the name of a project, in all teams
func searchProjects(filters *service.SearchFilters) searchFunc {
	return func(deps *Dependencies, verbosity format.Verbosity, output format.OutputType) (string, error) {
		return deps.Projects.Search(&service.ProjectFilters{
			Name: filters.SearchTerm, Limit: filters.Limit, After: filters.After,
		}, verbosity, output)
	}
}

// searchUsers matches the text with the name or email of a user
func searchUsers(filters *service.SearchFilters) searchFunc {
	return func(deps *Dependencies, verbosity format.Verbosity, output format.OutputType) (string, error) {
		return deps.Users.Search(&service.UserFilters{
			Name: filters.SearchTerm, TeamID: filters.TeamID, Limit: filters.Limit, After: filters.After,
		}, verbosity, output)
	}
}

// searchAll looks for the text, in the team, among all kinds. It fails only if
// every kind fails. JSON output is one object with a list per kind.
func searchAll(filters *service.SearchFilters) searchFunc {
	common := &service.SearchFilters{SearchTerm: filters.SearchTerm, TeamID: filters.TeamID, Limit: filters.Limit}
	kinds := []struct {
		name   string
		search searchFunc
	}{
		{"issues", searchIssues(common, dependencyFlags{})},
		{"cycles", searchCycles(common)},
		{"projects", searchProjects(common)},
		{"users", searchUsers(common)},
	}
	return func(deps *Dependencies, verbosity format.Verbosity, output format.OutputType) (string, error) {
		found := make(map[string]json.RawMessage)
		text := fmt.Sprintf("SEARCH RESULTS: \"%s\"\n%s\n", common.SearchTerm, strings.Repeat("═", 50))
		var failures []error
		for _, kind := range kinds {
			result, err := kind.search(deps, verbosity, output)
			if err != nil {
				failures = append(failures, fmt.Errorf("%s: %w", kind.name, err))
				_, _ = fmt.Fprintf(os.Stderr, "Warning: failed to search %s: %v\n", kind.name, err)
				continue
			}
			found[kind.name] = json.RawMessage(result)
			text += "\n" + result + "\n"
		}
		if len(failures) == len(kinds) {
			return "", fmt.Errorf("all searches failed: %w", errors.Join(failures...))
		}
		if !output.IsJSON() {
			return strings.TrimRight(text, "\n"), nil
		}
		data, err := json.MarshalIndent(found, "", "  ")
		return string(data), err
	}
}
