package cli

import (
	"errors"
	"fmt"

	"github.com/joa23/linear-cli/internal/format"
	"github.com/joa23/linear-cli/internal/service"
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
		flags                 issueFilterFlags
		formatStr, outputType string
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
				return errors.New(ErrTeamRequired)
			}
			verbosity, output, err := parseOutputFlags(formatStr, outputType)
			if err != nil {
				return err
			}
			deps, err := getDeps(cmd)
			if err != nil {
				return err
			}

			result, err := deps.Issues.SearchWithOutput(filters, verbosity, output)
			if err != nil {
				return fmt.Errorf("failed to list issues: %w", err)
			}
			fmt.Println(result)
			return nil
		},
	}

	flags.register(cmd)
	cmd.Flags().StringVarP(&flags.sortBy, "sort", "s", "", "Sort by: created, updated")
	cmd.Flags().StringVarP(&formatStr, "format", "f", "compact", "Verbosity level: minimal|compact|detailed|full")
	cmd.Flags().StringVarP(&outputType, "output", "o", "text", "Output format: text|json")

	return cmd
}

func newIssuesGetCmd() *cobra.Command {
	var (
		formatStr  string
		outputType string
	)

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
			issueID := args[0]

			deps, err := getDeps(cmd)
			if err != nil {
				return err
			}

			// Parse format and output type
			verbosity, err := format.ParseVerbosity(formatStr)
			if err != nil {
				return fmt.Errorf("invalid format: %w", err)
			}

			output, err := format.ParseOutputType(outputType)
			if err != nil {
				return fmt.Errorf("invalid output type: %w", err)
			}

			result, err := deps.Issues.GetWithOutput(issueID, verbosity, output)
			if err != nil {
				return fmt.Errorf("failed to get issue: %w", err)
			}

			fmt.Println(result)
			return nil
		},
	}

	cmd.Flags().StringVarP(&formatStr, "format", "f", "detailed", "Verbosity level: minimal|compact|detailed|full")
	cmd.Flags().StringVarP(&outputType, "output", "o", "text", "Output format: text|json")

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
				return fmt.Errorf("failed to create issue: %w", err)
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

  # Give the work to an agent; the owner stays the same
  linear issues update CEN-123 --delegate builder

  # Replace all labels (existing labels are removed)
  linear issues update CEN-123 --labels "backend,security"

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
			input, err := flags.input(deps.Client)
			if err != nil {
				return err
			}

			output, err := deps.Issues.Update(args[0], input)
			if err != nil {
				return fmt.Errorf("failed to update issue: %w", err)
			}
			fmt.Println(output)
			return nil
		},
	}

	flags.register(cmd)

	return cmd
}

func newIssuesCommentCmd() *cobra.Command {
	var (
		body        string
		attachFiles []string
	)

	cmd := &cobra.Command{
		Use:   "comment <issue-id>",
		Short: "Add a comment to an issue",
		Long:  `Add a comment to an issue. Comment body can be provided via --body flag or piped from stdin.`,
		Example: `  # Add a simple comment
  linear issues comment CEN-123 --body "This is a comment"

  # Comment with screenshot attachment
  linear issues comment CEN-123 --body "Bug screenshot:" --attach /tmp/screenshot.png

  # Pipe content from file
  cat notes.md | linear issues comment CEN-123`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			issueID := args[0]

			// Get Linear client
			deps, err := getDeps(cmd)
			if err != nil {
				return err
			}

			// Get body from flag or stdin
			commentBody, err := getDescriptionFromFlagOrStdin(body)
			if err != nil {
				return fmt.Errorf("failed to read comment body: %w", err)
			}

			// Upload attachments and append to body
			if len(attachFiles) > 0 {
				commentBody, err = uploadAndAppendAttachments(deps.Client, commentBody, attachFiles)
				if err != nil {
					return err
				}
			}

			if commentBody == "" {
				return fmt.Errorf("comment body is required. Use --body flag or pipe content to stdin")
			}

			// Get the issue first to get its ID (comments need issue ID, not identifier)

			issue, err := deps.Client.Issues.GetIssue(issueID)
			if err != nil {
				return fmt.Errorf("failed to get issue: %w", err)
			}

			// Create the comment
			comment, err := deps.Client.Comments.CreateComment(issue.ID, commentBody)
			if err != nil {
				return fmt.Errorf("failed to create comment: %w", err)
			}

			fmt.Printf("Comment added to %s\n", issue.Identifier)
			fmt.Printf("  ID: %s\n", comment.ID)
			fmt.Printf("  By: %s\n", comment.User.Name)
			return nil
		},
	}

	cmd.Flags().StringVarP(&body, "body", "b", "", "Comment body (or pipe to stdin)")
	cmd.Flags().StringArrayVar(&attachFiles, "attach", nil, "Embed file as inline image in body (repeatable); for sidebar cards use: attachments create")

	return cmd
}

func newIssuesCommentsCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "comments <issue-id>",
		Short: "List comments on an issue",
		Long:  "Display all comments on a specific issue.",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			issueID := args[0]

			deps, err := getDeps(cmd)
			if err != nil {
				return err
			}

			// Resolve issue identifier to get the UUID
			issue, err := deps.Client.Issues.GetIssue(issueID)
			if err != nil {
				return fmt.Errorf("failed to get issue: %w", err)
			}

			comments, err := deps.Client.Comments.GetIssueComments(issue.ID)
			if err != nil {
				return fmt.Errorf("failed to get comments: %w", err)
			}

			if len(comments) == 0 {
				fmt.Printf("No comments on %s\n", issue.Identifier)
				return nil
			}

			fmt.Printf("COMMENTS ON %s (%d)\n", issue.Identifier, len(comments))
			fmt.Println("────────────────────────────────────────")
			for _, c := range comments {
				prefix := ""
				if c.Parent != nil {
					prefix = "  ↳ "
				}
				fmt.Printf("%s%s (%s):\n", prefix, c.User.Name, c.CreatedAt[:10])
				// Truncate long comments
				body := c.Body
				if len(body) > 200 {
					body = body[:200] + "..."
				}
				fmt.Printf("%s  %s\n\n", prefix, body)
			}
			return nil
		},
	}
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
	var (
		body        string
		attachFiles []string
	)

	cmd := &cobra.Command{
		Use:   "reply <issue-id> <comment-id>",
		Short: "Reply to a comment",
		Long:  `Reply to an existing comment on an issue. Reply body can be provided via --body flag or piped from stdin.`,
		Example: `  # Reply to a comment
  linear issues reply CEN-123 abc-comment-id --body "Thanks for the feedback!"

  # Reply with attachment
  linear issues reply CEN-123 abc-comment-id --body "Here's the fix:" --attach /tmp/screenshot.png

  # Pipe content from file
  cat response.md | linear issues reply CEN-123 abc-comment-id`,
		Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			issueID := args[0]
			commentID := args[1]
			deps, err := getDeps(cmd)
			if err != nil {
				return err
			}

			// Get body from flag or stdin
			replyBody, err := getDescriptionFromFlagOrStdin(body)
			if err != nil {
				return fmt.Errorf("failed to read reply body: %w", err)
			}

			// Upload attachments and append to body
			if len(attachFiles) > 0 {
				replyBody, err = uploadAndAppendAttachments(deps.Client, replyBody, attachFiles)
				if err != nil {
					return err
				}
			}

			if replyBody == "" {
				return fmt.Errorf("reply body is required. Use --body flag or pipe content to stdin")
			}

			comment, err := deps.Issues.ReplyToComment(issueID, commentID, replyBody)
			if err != nil {
				return fmt.Errorf("failed to create reply: %w", err)
			}

			fmt.Printf("Reply added to comment on %s\n", issueID)
			fmt.Printf("  ID: %s\n", comment.ID)
			fmt.Printf("  By: %s\n", comment.User.Name)
			return nil
		},
	}

	cmd.Flags().StringVarP(&body, "body", "b", "", "Reply body (or pipe to stdin)")
	cmd.Flags().StringArrayVar(&attachFiles, "attach", nil, "Embed file as inline image in body (repeatable); for sidebar cards use: attachments create")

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

			// If targetID looks like an issue identifier (e.g., CEN-123), resolve it first
			if len(targetID) > 0 && targetID[0] >= 'A' && targetID[0] <= 'Z' {
				resolvedID, err := deps.Issues.GetIssueID(targetID)
				if err != nil {
					return fmt.Errorf("failed to resolve issue: %w", err)
				}
				targetID = resolvedID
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
	return &cobra.Command{
		Use:   "dependencies <issue-id>",
		Short: "List issue dependencies (what it depends on)",
		Long:  "Show compressed list of issues this ticket depends on. Uses metadata or URL references.",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			issueID := args[0]
			deps, err := getDeps(cmd)
			if err != nil {
				return err
			}

			issue, err := deps.Client.Issues.GetIssue(issueID)
			if err != nil {
				return fmt.Errorf("failed to get issue: %w", err)
			}

			// Check metadata for dependency info
			depIssues := []string{}
			if metadata, ok := issue.Metadata["dependencies"].([]interface{}); ok {
				for _, dep := range metadata {
					if depStr, ok := dep.(string); ok {
						depIssues = append(depIssues, depStr)
					}
				}
			}

			if len(depIssues) == 0 {
				fmt.Println("none")
				return nil
			}

			fmt.Printf("%v\n", depIssues)
			return nil
		},
	}
}

func newIssuesBlockedByCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "blocked-by <issue-id>",
		Short: "List issues blocking this one",
		Long:  "Show compressed list of issues that are blocking this ticket.",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			issueID := args[0]
			deps, err := getDeps(cmd)
			if err != nil {
				return err
			}

			issue, err := deps.Client.Issues.GetIssue(issueID)
			if err != nil {
				return fmt.Errorf("failed to get issue: %w", err)
			}

			// Check if blocked in metadata or description
			blockedIssues := []string{}
			if blockList, ok := issue.Metadata["blocked_by"].([]interface{}); ok {
				for _, blocker := range blockList {
					if blockerStr, ok := blocker.(string); ok {
						blockedIssues = append(blockedIssues, blockerStr)
					}
				}
			}

			// Check description for "Blocked by:" mentions
			if len(blockedIssues) == 0 && issue.Description != "" {
				// Simple extraction - in practice would be more sophisticated
				fmt.Println("check description or Linear UI for blocking issues")
				return nil
			}

			if len(blockedIssues) == 0 {
				fmt.Println("none")
				return nil
			}

			fmt.Printf("%v\n", blockedIssues)
			return nil
		},
	}
}

func newIssuesBlockingCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "blocking <issue-id>",
		Short: "List issues blocked by this one",
		Long:  "Show compressed list of issues that are blocked by this ticket.",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			issueID := args[0]
			deps, err := getDeps(cmd)
			if err != nil {
				return err
			}

			issue, err := deps.Client.Issues.GetIssue(issueID)
			if err != nil {
				return fmt.Errorf("failed to get issue: %w", err)
			}

			// Check metadata for blocked issues
			blockingIssues := []string{}
			if blockList, ok := issue.Metadata["blocking"].([]interface{}); ok {
				for _, blocked := range blockList {
					if blockedStr, ok := blocked.(string); ok {
						blockingIssues = append(blockingIssues, blockedStr)
					}
				}
			}

			if len(blockingIssues) == 0 {
				fmt.Println("none")
				return nil
			}

			fmt.Printf("%v\n", blockingIssues)
			return nil
		},
	}
}
