package service

import (
	"fmt"

	"github.com/joa23/linear-cli/internal/format"
	"github.com/joa23/linear-cli/pkg/linear/core"
)

// IssueService handles issue-related operations
type IssueService struct {
	client    IssueClientOperations
	formatter *format.Formatter
}

// NewIssueService creates a new IssueService
func NewIssueService(client IssueClientOperations, formatter *format.Formatter) *IssueService {
	return &IssueService{
		client:    client,
		formatter: formatter,
	}
}

// SearchFilters represents filters for searching issues
type SearchFilters struct {
	TeamID          string
	ProjectID       string
	MilestoneID     string // Name or ID
	AssigneeID      string // Person: name, email, ID, "me" or "none"
	DelegateID      string // Agent: name, ID, "me" or "none"
	CycleID         string
	StateIDs        []string
	LabelIDs        []string
	ExcludeLabelIDs []string
	Priority        *int
	SearchTerm      string
	OrderBy         string
	// Date filters (RFC3339 timestamps). Set via CLI --created-since/--created-after/--created-before.
	CreatedAfter    string
	CreatedBefore   string
	CompletedAfter  string
	CompletedBefore string
	Limit           int
	After           string
}

// Get retrieves a single issue
func (s *IssueService) Get(identifier string, verbosity format.Verbosity, outputType format.OutputType) (string, error) {
	issue, err := s.client.GetIssue(identifier)
	if err != nil {
		return "", fmt.Errorf("failed to get issue %s: %w", identifier, err)
	}

	showsComments := verbosity == format.VerbosityDetailed || verbosity == format.VerbosityFull
	if comments := issue.Comments; showsComments && comments != nil && comments.PageInfo != nil && comments.PageInfo.HasNextPage {
		all, err := s.client.CommentClient().GetIssueComments(issue.ID)
		if err != nil {
			return "", fmt.Errorf("failed to get comments of %s: %w", identifier, err)
		}
		issue.Comments = &core.CommentConnection{Nodes: all}
	}
	return s.formatter.RenderIssue(issue, verbosity, outputType), nil
}

// Search searches for issues with the given filters
func (s *IssueService) Search(filters *SearchFilters, verbosity format.Verbosity, outputType format.OutputType) (string, error) {
	if filters == nil {
		filters = &SearchFilters{}
	}
	linearFilters, err := resolveIssueFilters(s.client, filters)
	if err != nil {
		return "", err
	}
	return searchIssues(s.client, s.formatter, linearFilters, verbosity, outputType)
}

// CreateIssueInput represents input for creating an issue
type CreateIssueInput struct {
	Title       string
	Description string
	TeamID      string
	StateID     string
	AssigneeID  string // Person who owns the issue
	DelegateID  string // Agent who works on the issue
	ProjectID   string
	MilestoneID string // Name or ID; needs a project
	ParentID    string
	CycleID     string
	Priority    *int
	Estimate    *float64
	DueDate     string
	LabelIDs    []string
	DependsOn   []string // Issue identifiers this issue depends on
	BlockedBy   []string // Issue identifiers that block this issue
}

// Create creates a new issue
func (s *IssueService) Create(input *CreateIssueInput, outputType format.OutputType) (string, error) {
	if input.Title == "" {
		return "", fmt.Errorf("title is required")
	}
	if input.TeamID == "" {
		return "", fmt.Errorf("teamId is required")
	}

	// Resolve team identifier
	teamID, err := s.client.ResolveTeamIdentifier(input.TeamID)
	if err != nil {
		return "", fmt.Errorf("failed to resolve team '%s': %w", input.TeamID, err)
	}

	// Build the atomic create input — resolve all identifiers before the API call
	// so that a failure leaves no orphaned issue.
	createInput := core.IssueCreateInput{
		Title:       input.Title,
		Description: input.Description,
		TeamID:      teamID,
		Priority:    input.Priority,
		Estimate:    input.Estimate,
	}
	if !isNoneOrEmpty(input.DueDate) {
		createInput.DueDate = input.DueDate
	}
	if !isNoneOrEmpty(input.ParentID) {
		createInput.ParentID = input.ParentID
	}

	if input.StateID != "" {
		stateID, err := resolveState(s.client.WorkflowClient(), input.StateID, teamID)
		if err != nil {
			return "", fmt.Errorf("could not resolve state '%s': %w\n\nRun 'linear onboard' to see valid states for your teams", input.StateID, err)
		}
		createInput.StateID = stateID
	}

	ownership, err := resolveOwnership(s.client, optional(input.AssigneeID), optional(input.DelegateID), false)
	if err != nil {
		return "", err
	}
	createInput.AssigneeID = valueOrEmpty(ownership.assigneeID)
	createInput.DelegateID = valueOrEmpty(ownership.delegateID)

	if !isNoneOrEmpty(input.ProjectID) {
		projectID, err := s.client.ResolveProjectIdentifier(input.ProjectID, teamID)
		if err != nil {
			return "", fmt.Errorf("failed to resolve project '%s': %w", input.ProjectID, err)
		}
		createInput.ProjectID = projectID
	}
	if !isNoneOrEmpty(input.MilestoneID) {
		if createInput.MilestoneID, err = resolveMilestone(s.client, input.MilestoneID, createInput.ProjectID); err != nil {
			return "", err
		}
	}

	if !isNoneOrEmpty(input.CycleID) {
		cycleID, err := s.client.ResolveCycleIdentifier(input.CycleID, teamID)
		if err != nil {
			return "", fmt.Errorf("failed to resolve cycle '%s': %w", input.CycleID, err)
		}
		createInput.CycleID = cycleID
	}

	if createInput.LabelIDs, err = resolveLabels(s.client, input.LabelIDs, teamID); err != nil {
		return "", err
	}

	// Single atomic API call — if this fails, no orphaned issue is created.
	issue, err := s.client.CreateIssue(&createInput)
	if err != nil {
		return "", err
	}

	if err := s.addBlockers(issue.Identifier, input.DependsOn, input.BlockedBy); err != nil {
		return "", fmt.Errorf("%s was created (%s), so do not create it again, but its links are incomplete: %w", issue.Identifier, issue.URL, err)
	}

	// Report the created issue, never the description it was created with: an
	// unambiguous `ABC-123: <title>` + URL in text mode, the full issue in JSON
	// mode for scripted callers that need to read the identifier back reliably.
	if outputType == format.OutputJSON {
		return s.formatter.RenderIssue(issue, format.VerbosityFull, outputType), nil
	}
	return s.formatter.IssueCreated(issue), nil
}

// ReplyToComment replies to an existing comment
func (s *IssueService) ReplyToComment(issueIdentifier, parentCommentID, body string) (*core.Comment, error) {
	issue, err := s.client.GetIssue(issueIdentifier)
	if err != nil {
		return nil, fmt.Errorf("failed to get issue %s: %w", issueIdentifier, err)
	}

	comment, err := s.client.CommentClient().CreateCommentReply(issue.ID, parentCommentID, body)
	if err != nil {
		return nil, fmt.Errorf("failed to create reply: %w", err)
	}

	return comment, nil
}

// AddReaction adds a reaction to an issue or comment
func (s *IssueService) AddReaction(targetID, emoji string) error {
	return s.client.CommentClient().AddReaction(targetID, emoji)
}

// GetIssueID resolves an issue identifier to its UUID
func (s *IssueService) GetIssueID(identifier string) (string, error) {
	issue, err := s.client.GetIssue(identifier)
	if err != nil {
		return "", fmt.Errorf("failed to get issue %s: %w", identifier, err)
	}
	return issue.ID, nil
}
