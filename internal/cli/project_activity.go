package cli

import (
	"fmt"

	"github.com/joa23/linear-cli/internal/format"
	"github.com/joa23/linear-cli/internal/service"
	"github.com/spf13/cobra"
)

// This file has the links, status updates and comments of a project.

// projectArg names the project given as an argument, by name or ID
func projectArg(project string) service.ProjectRef {
	return service.ProjectRef{Project: project, Team: GetDefaultTeam()}
}

func newProjectsLinksCmd() *cobra.Command {
	var out outputFlags
	cmd := &cobra.Command{
		Use:     "links <project>",
		Short:   "List the links in a project's resources",
		Long:    "List the links in a project's resources. For its documents, use 'documents list --project'.",
		Example: `  linear projects links "Q1 Release"`,
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return out.show(cmd, func(deps *Dependencies, _ format.Verbosity, output format.OutputType) (string, error) {
				return deps.Projects.ListLinks(projectArg(args[0]), output)
			})
		},
	}
	out.registerOutput(cmd)
	return cmd
}

func newProjectsLinkCmd() *cobra.Command {
	var title string
	cmd := &cobra.Command{
		Use:     "link <project> <url>",
		Short:   "Add a link to a project's resources",
		Example: `  linear projects link "Q1 Release" https://example.com/design --title "Design"`,
		Args:    cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			deps, err := getDeps(cmd)
			if err != nil {
				return err
			}
			link, err := deps.Projects.AddLink(projectArg(args[0]), args[1], title)
			if err != nil {
				return err
			}
			fmt.Printf("Link added: %s\n  ID: %s\n", link.Label, link.ID)
			return nil
		},
	}
	cmd.Flags().StringVar(&title, "title", "", "Text of the link (default: the URL)")
	return cmd
}

func newProjectsUnlinkCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "unlink <link-id>",
		Short: "Remove a link from a project's resources",
		Long:  "Remove a link from a project's resources. 'projects links' shows the IDs.",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			deps, err := getDeps(cmd)
			if err != nil {
				return err
			}
			if err := deps.Projects.DeleteLink(args[0]); err != nil {
				return err
			}
			fmt.Printf("Link %s removed\n", args[0])
			return nil
		},
	}
}

func newProjectsUpdatesCmd() *cobra.Command {
	var (
		page pageFlags
		out  outputFlags
	)
	cmd := &cobra.Command{
		Use:   "updates <project>",
		Short: "List the status updates of a project",
		Long:  "List the status updates of a project, newest first. To post one, use 'projects comment --update'.",
		Example: `  # The latest update
  linear projects updates "Q1 Release" --limit 1`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			limit, err := validateAndNormalizeLimit(page.limit)
			if err != nil {
				return err
			}
			return out.show(cmd, func(deps *Dependencies, _ format.Verbosity, output format.OutputType) (string, error) {
				return deps.Projects.ListUpdates(projectArg(args[0]), limit, page.after, output)
			})
		},
	}
	page.register(cmd, 10)
	out.registerOutput(cmd)
	return cmd
}

func newProjectsCommentCmd() *cobra.Command {
	var (
		text     commentFlags
		isUpdate bool
		health   string
	)
	cmd := &cobra.Command{
		Use:   "comment <project>",
		Short: "Add a comment or a status update to a project",
		Long: `Add a comment to a project. With --update, post a status update instead, which
Linear shows at the top of the project with its health.`,
		Example: `  # A comment
  linear projects comment "Q1 Release" --body "Design is ready for review"

  # A status update
  linear projects comment "Q1 Release" --update --health at-risk --body "Waiting for the API"

  # Text from a file
  cat status.md | linear projects comment "Q1 Release" --update --body -`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if health != "" && !isUpdate {
				return fmt.Errorf("--health needs --update: a comment has no health")
			}
			deps, err := getDeps(cmd)
			if err != nil {
				return err
			}
			body, err := text.read(deps.Client)
			if err != nil {
				return err
			}
			if isUpdate {
				update, err := deps.Projects.PostUpdate(projectArg(args[0]), body, health)
				if err != nil {
					return err
				}
				fmt.Printf("Update posted [%s]\n  ID: %s\n  URL: %s\n", update.Health, update.ID, update.URL)
				return nil
			}
			comment, err := deps.Projects.AddComment(projectArg(args[0]), body)
			if err != nil {
				return err
			}
			fmt.Printf("Comment added\n  ID: %s\n  By: %s\n", comment.ID, comment.User.Name)
			return nil
		},
	}
	text.register(cmd)
	cmd.Flags().BoolVar(&isUpdate, "update", false, "Post a status update instead of a comment")
	cmd.Flags().StringVar(&health, "health", "", "Health of the update: on-track|at-risk|off-track")
	return cmd
}

func newProjectsCommentsCmd() *cobra.Command {
	var (
		last int
		out  outputFlags
	)
	cmd := &cobra.Command{
		Use:     "comments <project>",
		Short:   "List the comments on a project",
		Long:    "List the comments on a project. For its status updates, use 'projects updates'.",
		Example: `  linear projects comments "Q1 Release" --last 5`,
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return out.show(cmd, func(deps *Dependencies, _ format.Verbosity, output format.OutputType) (string, error) {
				comments, err := deps.Projects.ListComments(projectArg(args[0]))
				if err != nil {
					return "", err
				}
				return showComments(args[0], comments, last, output), nil
			})
		},
	}
	cmd.Flags().IntVar(&last, "last", 0, "Show only this many of the newest comments")
	out.registerOutput(cmd)
	return cmd
}
