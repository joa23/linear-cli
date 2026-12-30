package format

import (
	"fmt"
	"strings"

	"github.com/joa23/linear-cli/pkg/linear/core"
)

// IssueCreated formats the confirmation for a freshly created issue: the
// identifier on the first line, then the URL.
//
// It deliberately does NOT echo the description back. `create` used to render
// the new issue at Full, which re-printed the entire description the caller had
// just supplied — telling them nothing they did not already know, while burying
// the one thing they did not: the identifier. Read the tail of that output and a
// successful create is indistinguishable from a failed one, so callers retried a
// write that had already landed and filed duplicate issues.
func (f *Formatter) IssueCreated(issue *core.Issue) string {
	if issue == nil {
		return ""
	}
	return fmtSprintf("%s: %s\nURL: %s", issue.Identifier, issue.Title, issue.URL)
}

// ownershipLabels names the person who owns the issue and, if there is one,
// the agent who works on it
func ownershipLabels(issue *core.Issue) []string {
	owner := "Unassigned"
	if issue.Assignee != nil {
		owner = "@" + issue.Assignee.Name
	}
	labels := []string{owner}
	if issue.Delegate != nil {
		labels = append(labels, "Delegate:"+issue.Delegate.Name)
	}
	return labels
}

// writeIssueBody writes the shared body content (header through attachments)
// for both detailed and full issue formats.
func writeIssueBody(b *strings.Builder, issue *core.Issue) {
	// Header
	b.WriteString(fmtSprintf("%s: %s\n", issue.Identifier, issue.Title))
	b.WriteString(line(60))
	b.WriteString("\n")

	// Status section
	b.WriteString(fmtSprintf("Status: %s\n", issue.State.Name))

	if issue.Assignee != nil {
		b.WriteString(fmtSprintf("Assignee: %s <%s>\n", issue.Assignee.Name, issue.Assignee.Email))
	} else {
		b.WriteString("Assignee: Unassigned\n")
	}
	if issue.Delegate != nil {
		b.WriteString(fmtSprintf("Delegate: %s <%s>\n", issue.Delegate.Name, issue.Delegate.Email))
	}

	if pLabel := priorityLabel(issue.Priority); pLabel != "" {
		b.WriteString(fmtSprintf("Priority: %s\n", pLabel))
	}

	if issue.Estimate != nil {
		b.WriteString(fmtSprintf("Estimate: %.0f points\n", *issue.Estimate))
	}

	if issue.DueDate != nil {
		b.WriteString(fmtSprintf("Due Date: %s\n", formatDate(*issue.DueDate)))
	}

	if issue.Project != nil {
		b.WriteString(fmtSprintf("Project: %s\n", issue.Project.Name))
	}

	if issue.Cycle != nil {
		b.WriteString(fmtSprintf("Cycle: %s (#%d)\n", issue.Cycle.Name, issue.Cycle.Number))
	}

	// Labels
	if issue.Labels != nil && len(issue.Labels.Nodes) > 0 {
		var labelNames []string
		for _, label := range issue.Labels.Nodes {
			labelNames = append(labelNames, label.Name)
		}
		b.WriteString(fmtSprintf("Labels: %s\n", strings.Join(labelNames, ", ")))
	}

	// Timestamps
	b.WriteString(fmtSprintf("Created: %s\n", formatDateTime(issue.CreatedAt)))
	b.WriteString(fmtSprintf("Updated: %s\n", formatDateTime(issue.UpdatedAt)))
	b.WriteString(fmtSprintf("URL: %s\n", issue.URL))

	// Description
	if issue.Description != "" {
		b.WriteString("\nDESCRIPTION\n")
		b.WriteString(line(60))
		b.WriteString("\n")
		b.WriteString(cleanDescription(issue.Description))
		b.WriteString("\n")
	}

	// Parent/Children
	if issue.Parent != nil {
		b.WriteString(fmtSprintf("\nParent: %s - %s\n", issue.Parent.Identifier, issue.Parent.Title))
	}

	if issue.Children.Nodes != nil && len(issue.Children.Nodes) > 0 {
		b.WriteString(fmtSprintf("\nSUB-ISSUES (%d)\n", len(issue.Children.Nodes)))
		b.WriteString(line(40))
		b.WriteString("\n")
		for _, child := range issue.Children.Nodes {
			b.WriteString(fmtSprintf("  %s [%s] %s\n", child.Identifier, child.State.Name, child.Title))
		}
	}

	// Attachments
	if issue.Attachments != nil && len(issue.Attachments.Nodes) > 0 {
		b.WriteString(fmtSprintf("\nATTACHMENTS (%d)\n", len(issue.Attachments.Nodes)))
		b.WriteString(line(40))
		b.WriteString("\n")
		for _, att := range issue.Attachments.Nodes {
			b.WriteString(fmtSprintf("  [%s] %s\n", att.SourceType, att.Title))
			b.WriteString(fmtSprintf("    URL: %s\n", att.URL))
		}
	}
}

// writeCommentsDetailed writes truncated comments with a hint to use the comments command.
func writeCommentsDetailed(b *strings.Builder, issue *core.Issue) {
	if issue.Comments != nil && len(issue.Comments.Nodes) > 0 {
		b.WriteString(fmtSprintf("\nCOMMENTS (%d) — run 'linear issues comments %s' for full text\n", len(issue.Comments.Nodes), issue.Identifier))
		b.WriteString(line(40))
		b.WriteString("\n")
		for _, comment := range issue.Comments.Nodes {
			b.WriteString(fmtSprintf("@%s (%s):\n", comment.User.Name, formatDate(comment.CreatedAt)))
			body := Truncate(cleanDescription(comment.Body), 200)
			for _, line := range strings.Split(body, "\n") {
				b.WriteString(fmtSprintf("  %s\n", line))
			}
			b.WriteString("\n")
		}
	}
}

// maxCommentsPerIssue is how many comments come with an issue
const maxCommentsPerIssue = 50

// writeCommentsFull writes untruncated comments with line-by-line indentation.
func writeCommentsFull(b *strings.Builder, issue *core.Issue) {
	if issue.Comments != nil && len(issue.Comments.Nodes) > 0 {
		b.WriteString(fmtSprintf("\nCOMMENTS (%d)", len(issue.Comments.Nodes)))
		if len(issue.Comments.Nodes) >= maxCommentsPerIssue {
			b.WriteString(fmtSprintf(" — there may be more: linear issues comments %s", issue.Identifier))
		}
		b.WriteString("\n")
		b.WriteString(line(40))
		b.WriteString("\n")
		for _, comment := range issue.Comments.Nodes {
			b.WriteString(fmtSprintf("@%s (%s):\n", comment.User.Name, formatDate(comment.CreatedAt)))
			body := cleanDescription(comment.Body)
			for _, bodyLine := range strings.Split(body, "\n") {
				b.WriteString(fmtSprintf("  %s\n", bodyLine))
			}
			b.WriteString("\n")
		}
	}
}

// fmtSprintf is an alias for fmt.Sprintf
func fmtSprintf(format string, a ...interface{}) string {
	return fmt.Sprintf(format, a...)
}
