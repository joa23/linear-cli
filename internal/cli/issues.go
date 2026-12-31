package cli

import (
	"fmt"
	"sort"
	"strings"

	"github.com/joa23/linear-cli/internal/format"
	"github.com/joa23/linear-cli/internal/service"
	"github.com/joa23/linear-cli/pkg/linear"
	"github.com/joa23/linear-cli/pkg/linear/core"
	"github.com/spf13/cobra"
)

func newIssuesCmd() *cobra.Command {
	issuesCmd := &cobra.Command{
		Use:     "issues",
		Aliases: []string{"i", "issue"},
		Short:   "Manage Linear issues",
		Long:    "Create, list, and view Linear issues.",
	}

	issuesCmd.AddCommand(
		newIssuesListCmd(),
		newIssuesGetCmd(),
		newIssuesCreateCmd(),
		newIssuesUpdateCmd(),
		newIssuesAssignCmd(),
		newIssuesDelegateCmd(),
		newIssuesCommentCmd(),
		newIssuesCommentsCmd(),
		newIssuesSlugCmd(),
		newIssuesExportCmd(),
		newIssuesReplyCmd(),
		newIssuesReactCmd(),
		newIssuesDependenciesCmd(),
		newIssuesBlockedByCmd(),
		newIssuesBlockingCmd(),
	)

	return issuesCmd
}

func newIssuesListCmd() *cobra.Command {
	var (
		flags issueFilterFlags
		out   outputFlags
	)

	cmd := &cobra.Command{
		Use:   "list",
		Short: "List all issues (not just assigned)",
		Long: `List Linear issues with filtering, sorting, and pagination.

IMPORTANT BEHAVIORS:
- Returns ALL issues by default (not just assigned to you)
- Requires team context from 'linear init' or --team flag
- Use filters to narrow results
- Returns 10 issues by default, use --limit to change

TIP: Use --format full for detailed output, --format minimal for concise output.
     Use --output json for machine-readable JSON output.
     Use --project to scope results to a specific project (name or UUID).`,
		Example: `  # Minimal - list first 10 issues (requires 'linear init')
  linear issues list

  # Filter by project (name or UUID)
  linear issues list --project "My Project"
  linear issues list -P "My Project" --state "In Progress"

  # Complete - using ALL available parameters
  linear issues list \
    --team CEN \
    --project "My Project" \
    --state "In Progress" \
    --priority 1 \
    --assignee johannes.zillmann@centrum-ai.com \
    --cycle 65 \
    --project "My Project" \
    --labels "customer,bug" \
    --limit 50 \
    --format full

  # JSON output for scripting
  linear issues list --output json | jq '.[] | select(.priority == 1)'

  # Issues you own
  linear issues list --assignee me

  # Issues an agent works on (an agent uses 'me' for its own)
  linear issues list --delegate builder

  # Filter by state with minimal JSON
  linear issues list --state Backlog --format minimal --output json`,
		Annotations: map[string]string{
			"required": "team (via init or --team flag)",
			"optional": "all filter/pagination flags",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			filters, err := flags.filters()
			if err != nil {
				return err
			}
			if filters.TeamID == "" {
				return errTeamRequired
			}
			return out.show(cmd, func(deps *Dependencies, verbosity format.Verbosity, output format.OutputType) (string, error) {
				return deps.Issues.Search(filters, verbosity, output)
			})
		},
	}

	flags.register(cmd)
	cmd.Flags().StringVarP(&flags.sortBy, "sort", "s", "", "Sort by: created, updated (newest first)")
	out.register(cmd, "compact")

	return cmd
}

func newIssuesGetCmd() *cobra.Command {
	var out outputFlags

	cmd := &cobra.Command{
		Use:   "get <issue-id>",
		Short: "Get issue details",
		Long: `Display detailed information about a specific issue.

Images in the description (uploads.linear.app/...) require auth — use:
  linear attachments download "URL"   # → /tmp/linear-img-<hash>.png
  Read /tmp/linear-img-<hash>.png     # view in Claude Code`,
		Example: `  # Get issue with default text output
  linear issues get CEN-123

  # Get issue as JSON
  linear issues get CEN-123 --output json

  # Get minimal JSON output
  linear issues get CEN-123 --format minimal --output json

  # Download a private image from the issue description
  linear attachments download "https://uploads.linear.app/..."`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return out.show(cmd, func(deps *Dependencies, verbosity format.Verbosity, output format.OutputType) (string, error) {
				return deps.Issues.Get(args[0], verbosity, output)
			})
		},
	}

	out.register(cmd, "detailed")

	return cmd
}

func newIssuesCreateCmd() *cobra.Command {
	var (
		flags      issueCreateFlags
		outputType string
	)

	cmd := &cobra.Command{
		Use:   "create <title>",
		Short: "Create a new issue",
		Long: `Create a new issue in Linear.

REQUIRED:
- Title (positional argument)
- Team context (from 'linear init' or --team flag)

OPTIONAL: All other flags (assignee, priority, labels, etc.)

OUTPUT: On success, prints the new issue's identifier on the FIRST line, then its
URL — and nothing else. The description is not echoed back. On failure it exits
non-zero. Scripts should use --output json and read .identifier.

TIP: Run 'linear init' first to set default team.`,
		Example: `  # Minimal - create with just title (requires 'linear init')
  linear issues create "Fix login bug"

  # Complete - using ALL available parameters
  linear issues create "Implement OAuth" \
    --team CEN \
    --project "Auth Revamp" \
    --parent CEN-100 \
    --state "In Progress" \
    --priority 1 \
    --assignee stefan@centrum-ai.com \
    --estimate 5 \
    --cycle 65 \
    --labels "backend,security" \
    --blocked-by CEN-99 \
    --depends-on CEN-98,CEN-97 \
    --due 2026-02-15 \
    --attach /tmp/diagram.png \
    --description "Full OAuth implementation with Google provider"

  # Common pattern - bug fix with assignee
  linear issues create "Fix null pointer" \
    --team CEN \
    --priority 0 \
    --assignee me \
    --labels bug

  # With screenshot attachment
  linear issues create "UI Bug" --team CEN --attach /tmp/screenshot.png

  # With multiple attachments
  linear issues create "Bug report" --team CEN --attach img1.png --attach img2.png

  # Pipe description from file (use - for stdin)
  cat .claude/plans/feature-plan.md | linear issues create "Implementation" --team CEN -d -

  # Pipe PRD into ticket
  cat prd.md | linear issues create "Feature: OAuth" --team CEN --description -`,
		Annotations: map[string]string{
			"required": "title, team (via init or --team flag)",
			"optional": "all other flags",
		},
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			deps, err := getDeps(cmd)
			if err != nil {
				return err
			}
			outType, err := format.ParseOutputType(outputType)
			if err != nil {
				return fmt.Errorf("invalid output type: %w", err)
			}
			input, err := flags.input(args[0], deps.Client)
			if err != nil {
				return err
			}

			output, err := deps.Issues.Create(input, outType)
			if err != nil {
				return err
			}
			fmt.Println(output)
			return nil
		},
	}

	flags.register(cmd)
	cmd.Flags().StringVarP(&outputType, "output", "o", "text", "Output format: text|json (json returns the full created issue)")

	return cmd
}

func newIssuesUpdateCmd() *cobra.Command {
	var flags issueUpdateFlags

	cmd := &cobra.Command{
		Use:   "update <issue-id>",
		Short: "Update an existing issue",
		Long: `Update an existing issue. Only provided flags are changed.

LABEL MODES:
  --labels         Replace ALL labels (removes existing, sets new ones)
  --add-labels     Add labels without removing existing ones
  --remove-labels  Remove specific labels without affecting others

  --add-labels and --remove-labels can be used together.
  --labels cannot be combined with --add-labels or --remove-labels.`,
		Example: `  # Update state and priority
  linear issues update CEN-123 --state Done --priority 0

  # Add attachment to existing issue
  linear issues update CEN-123 --attach /tmp/screenshot.png

  # Assign to yourself
  linear issues update CEN-123 --assignee me

  # Put it in a milestone of its project
  linear issues update CEN-123 --milestone Beta

  # Give the work to an agent; the owner stays the same
  linear issues update CEN-123 --delegate builder

  # Replace all labels (existing labels are removed)
  linear issues update CEN-123 --labels "backend,security"

  # Remove all labels
  linear issues update CEN-123 --labels none

  # Add labels without removing existing ones
  linear issues update CEN-123 --add-labels "bug,urgent"

  # Remove specific labels
  linear issues update CEN-123 --remove-labels "wontfix"

  # Add and remove labels in one command
  linear issues update CEN-123 --add-labels "in-progress" --remove-labels "backlog"

  # Update description from file (use - for stdin)
  cat updated-spec.md | linear issues update CEN-123 -d -`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			deps, err := getDeps(cmd)
			if err != nil {
				return err
			}
			if flags.labels == "" && cmd.Flags().Changed("labels") {
				return fmt.Errorf("--labels is empty; use '--labels none' to remove all labels")
			}
			input, err := flags.input(deps.Client)
			if err != nil {
				return err
			}

			output, err := deps.Issues.Update(args[0], input)
			if err != nil {
				return err
			}
			fmt.Println(output)
			return nil
		},
	}

	flags.register(cmd)

	return cmd
}

// commentFlags hold the text of a comment or a reply
type commentFlags struct {
	body        string
	attachFiles []string
}

func (f *commentFlags) register(cmd *cobra.Command) {
	cmd.Flags().StringVarP(&f.body, "body", "b", "", "Text (use - for stdin)")
	cmd.Flags().StringArrayVar(&f.attachFiles, "attach", nil, "Embed file as inline image in body (repeatable); for sidebar cards use: attachments create")
}

// read returns the text, after it uploads any attached files
func (f *commentFlags) read(client *linear.Client) (string, error) {
	text, err := getDescriptionFromFlagOrStdin(f.body)
	if err != nil {
		return "", fmt.Errorf("failed to read body: %w", err)
	}
	if text == "" && len(f.attachFiles) == 0 {
		return "", fmt.Errorf("a text is required: --body \"...\", or --body - to read stdin")
	}
	return uploadAndAppendAttachments(client, text, f.attachFiles)
}

func newIssuesCommentCmd() *cobra.Command {
	var text commentFlags

	cmd := &cobra.Command{
		Use:   "comment <issue-id>",
		Short: "Add a comment to an issue",
		Long:  `Add a comment to an issue. Comment body comes from --body; use --body - to read stdin.`,
		Example: `  # Add a simple comment
  linear issues comment CEN-123 --body "This is a comment"

  # Comment with screenshot attachment
  linear issues comment CEN-123 --body "Bug screenshot:" --attach /tmp/screenshot.png

  # Pipe content from file
  cat notes.md | linear issues comment CEN-123 --body -`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			deps, err := getDeps(cmd)
			if err != nil {
				return err
			}
			body, err := text.read(deps.Client)
			if err != nil {
				return err
			}
			issue, err := deps.Client.Issues.GetIssue(args[0]) // comments need the ID
			if err != nil {
				return fmt.Errorf("failed to get issue: %w", err)
			}
			comment, err := deps.Client.Comments.CreateComment(issue.ID, body)
			if err != nil {
				return fmt.Errorf("failed to create comment: %w", err)
			}
			fmt.Printf("Comment added to %s\n  ID: %s\n  By: %s\n", issue.Identifier, comment.ID, comment.User.Name)
			return nil
		},
	}

	text.register(cmd)

	return cmd
}

func newIssuesCommentsCmd() *cobra.Command {
	var (
		last int
		out  outputFlags
	)

	cmd := &cobra.Command{
		Use:   "comments <issue-id>",
		Short: "List comments on an issue",
		Long:  "Display all comments on an issue in full.",
		Example: `  # All comments
  linear issues comments CEN-123

  # Only the last 5
  linear issues comments CEN-123 --last 5

  # As JSON, with the parent of each reply
  linear issues comments CEN-123 --output json`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return out.show(cmd, func(deps *Dependencies, _ format.Verbosity, output format.OutputType) (string, error) {
				issue, err := deps.Client.Issues.GetIssue(args[0]) // comments need the ID
				if err != nil {
					return "", fmt.Errorf("failed to get issue: %w", err)
				}
				comments, err := deps.Client.Comments.GetIssueComments(issue.ID)
				if err != nil {
					return "", fmt.Errorf("failed to get comments: %w", err)
				}
				return showComments(issue.Identifier, comments, last, output), nil
			})
		},
	}

	cmd.Flags().IntVar(&last, "last", 0, "Show only this many of the newest comments")
	out.registerOutput(cmd)

	return cmd
}

// showComments writes the comments on an issue or a project; if last is above
// zero, only that many of the newest ones
func showComments(target string, comments []core.Comment, last int, output format.OutputType) string {
	shown := newestComments(comments, last)
	if output.IsJSON() {
		return format.New().RenderCommentList(shown, format.VerbosityFull, output)
	}
	return renderComments(target, shown, len(comments))
}

// newestComments sorts comments from old to new. If last is above zero, it keeps
// only that many of the newest ones.
func newestComments(comments []core.Comment, last int) []core.Comment {
	comments = append([]core.Comment(nil), comments...)
	sort.SliceStable(comments, func(i, j int) bool { return comments[i].CreatedAt < comments[j].CreatedAt })
	if last > 0 && last < len(comments) {
		comments = comments[len(comments)-last:]
	}
	return comments
}

// renderComments writes the given comments, out of total on the issue
func renderComments(issue string, comments []core.Comment, total int) string {
	if total == 0 {
		return fmt.Sprintf("No comments on %s", issue)
	}
	count := fmt.Sprint(total)
	if len(comments) < total {
		count = fmt.Sprintf("last %d of %d", len(comments), total)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "COMMENTS ON %s (%s)\n%s\n", issue, count, strings.Repeat("─", 40))
	for _, comment := range comments {
		indent := ""
		if comment.Parent != nil {
			indent = "  ↳ "
		}
		date, _, _ := strings.Cut(comment.CreatedAt, "T")
		fmt.Fprintf(&b, "%s%s (%s):\n", indent, comment.User.Name, date)
		for _, line := range strings.Split(comment.Body, "\n") {
			fmt.Fprintf(&b, "  %s\n", line)
		}
		b.WriteString("\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

func newIssuesSlugCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "slug <issue-id>",
		Short: "Print a worktree/branch slug for an issue",
		Long: `Print a filesystem-friendly slug for an issue, suitable for naming a
git worktree or branch, e.g. "cen-123_fix_the_login_bug".

The slug is lowercase, underscore-separated, and capped at 60 characters,
trimming whole trailing words so it never ends mid-word. Only the slug is
printed (no decoration) so it can be used directly in scripts.`,
		Example: `  # Name a worktree after an issue
  git worktree add "../$(linear issues slug CEN-123)"`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			deps, err := getDeps(cmd)
			if err != nil {
				return err
			}

			issue, err := deps.Client.Issues.GetIssue(args[0])
			if err != nil {
				return fmt.Errorf("failed to get issue: %w", err)
			}

			fmt.Println(service.WorktreeSlug(issue.Identifier, issue.Title, service.DefaultWorktreeSlugMaxLen))
			return nil
		},
	}
}

func newIssuesExportCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "export <issue-id> <folder>",
		Short: "Export a ticket and its attachments to an LLM-ready folder",
		Long: `Export a complete ticket into a folder for use by an LLM.

Writes <folder>/<Identifier>.md containing the full description and all comments,
and downloads every inline image and uploaded-file attachment into <folder>/assets/.
The markdown references the downloaded files by relative path. External attachment
cards (GitHub, Figma, Slack) are listed as links under a References section.`,
		Example: `  # Export CEN-123 into ./export
  linear issues export CEN-123 ./export`,
		Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			issueID := args[0]
			folder := args[1]

			deps, err := getDeps(cmd)
			if err != nil {
				return err
			}

			res, err := deps.IssueExport.Export(issueID, folder)
			if err != nil {
				return err
			}

			fmt.Printf("Exported %s -> %s (%d comments, %d assets)\n",
				res.Identifier, res.MarkdownPath, res.CommentCount, res.AssetCount)
			if len(res.FailedAssets) > 0 {
				fmt.Printf("Warning: %d attachment(s) could not be downloaded\n", len(res.FailedAssets))
			}
			return nil
		},
	}
}

func newIssuesReplyCmd() *cobra.Command {
	var text commentFlags

	cmd := &cobra.Command{
		Use:   "reply <issue-id> <comment-id>",
		Short: "Reply to a comment",
		Long:  `Reply to an existing comment on an issue. Reply body comes from --body; use --body - to read stdin.`,
		Example: `  # Reply to a comment
  linear issues reply CEN-123 abc-comment-id --body "Thanks for the feedback!"

  # Reply with attachment
  linear issues reply CEN-123 abc-comment-id --body "Here's the fix:" --attach /tmp/screenshot.png

  # Pipe content from file
  cat response.md | linear issues reply CEN-123 abc-comment-id --body -`,
		Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			deps, err := getDeps(cmd)
			if err != nil {
				return err
			}
			body, err := text.read(deps.Client)
			if err != nil {
				return err
			}
			comment, err := deps.Issues.ReplyToComment(args[0], args[1], body)
			if err != nil {
				return fmt.Errorf("failed to create reply: %w", err)
			}
			fmt.Printf("Reply added to comment on %s\n  ID: %s\n  By: %s\n", args[0], comment.ID, comment.User.Name)
			return nil
		},
	}

	text.register(cmd)

	return cmd
}

func newIssuesReactCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "react <issue-or-comment-id> <emoji>",
		Short: "Add a reaction to an issue or comment",
		Long:  `Add an emoji reaction to an issue or comment.`,
		Example: `  # React to an issue
  linear issues react CEN-123 👍

  # React to a comment
  linear issues react abc-comment-id 🎉

  # Common reactions: 👍 👎 ❤️ 🎉 😄 🚀`,
		Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			targetID := args[0]
			emoji := args[1]

			deps, err := getDeps(cmd)
			if err != nil {
				return err
			}

			err = deps.Issues.AddReaction(targetID, emoji)
			if err != nil {
				return fmt.Errorf("failed to add reaction: %w", err)
			}

			fmt.Printf("Added %s reaction\n", emoji)
			return nil
		},
	}
}

func newIssuesDependenciesCmd() *cobra.Command {
	return newIssueLinksCmd("dependencies", "List issue dependencies (what it depends on)",
		"List the issues that must be done before this one. Linear has one kind of link for this, so the result is the same as 'issues blocked-by'.", blockersOf)
}

func newIssuesBlockedByCmd() *cobra.Command {
	return newIssueLinksCmd("blocked-by", "List issues blocking this one",
		"List the issues that block this one, with their state. A finished issue does not block any more.", blockersOf)
}

func newIssuesBlockingCmd() *cobra.Command {
	return newIssueLinksCmd("blocking", "List issues blocked by this one",
		"List the issues that wait for this one, with their state.", blockedBy)
}

// newIssueLinksCmd builds a command that lists one side of an issue's links
func newIssueLinksCmd(name, short, long string, links func(*core.IssueWithRelations) []core.IssueMinimal) *cobra.Command {
	return &cobra.Command{
		Use:   name + " <issue-id>",
		Short: short,
		Long:  long,
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			deps, err := getDeps(cmd)
			if err != nil {
				return err
			}
			issue, err := deps.Client.Issues.GetIssueWithRelations(args[0])
			if err != nil {
				return fmt.Errorf("failed to get issue: %w", err)
			}
			linked := links(issue)
			if len(linked) == 0 {
				fmt.Println("none")
			}
			for _, other := range linked {
				fmt.Printf("%s [%s] %s\n", other.Identifier, other.State.Name, other.Title)
			}
			return nil
		},
	}
}

// blockersOf returns the issues that must be done before this one
func blockersOf(issue *core.IssueWithRelations) []core.IssueMinimal {
	var blockers []core.IssueMinimal
	for _, link := range issue.InverseRelations.Nodes {
		if link.Type == core.RelationBlocks && link.Issue != nil {
			blockers = append(blockers, *link.Issue)
		}
	}
	return blockers
}

// blockedBy returns the issues that wait for this one
func blockedBy(issue *core.IssueWithRelations) []core.IssueMinimal {
	var blocked []core.IssueMinimal
	for _, link := range issue.Relations.Nodes {
		if link.Type == core.RelationBlocks && link.RelatedIssue != nil {
			blocked = append(blocked, *link.RelatedIssue)
		}
	}
	return blocked
}
