package issues

import (
	"errors"
	"fmt"
	"strings"

	"github.com/joa23/linear-cli/pkg/linear/core"
	"github.com/joa23/linear-cli/pkg/linear/guidance"
	"github.com/joa23/linear-cli/pkg/linear/metadata"
	"github.com/joa23/linear-cli/pkg/linear/validation"
)

// Client reads and changes issues
type Client struct {
	base *core.BaseClient
}

// NewClient creates an issue client that sends its requests through base
func NewClient(base *core.BaseClient) *Client {
	return &Client{base: base}
}

// CreateIssue creates an issue with all its fields in one request, so a failure
// never leaves a half-filled issue behind
func (ic *Client) CreateIssue(input *core.IssueCreateInput) (*core.Issue, error) {
	if err := validateNewIssue(input); err != nil {
		return nil, err
	}
	const mutation = `
		mutation CreateIssue($input: IssueCreateInput!) {
			issueCreate(input: $input) { success issue {` + issueFields + `} }
		}
	`
	var response struct {
		IssueCreate struct {
			Success bool       `json:"success"`
			Issue   core.Issue `json:"issue"`
		} `json:"issueCreate"`
	}
	if err := ic.base.ExecuteRequest(mutation, map[string]interface{}{"input": buildCreateInput(input)}, &response); err != nil {
		return nil, fmt.Errorf("failed to create issue: %w", err)
	}
	if !response.IssueCreate.Success {
		return nil, fmt.Errorf("issue creation was not successful")
	}
	finishIssue(&response.IssueCreate.Issue)
	return &response.IssueCreate.Issue, nil
}

func validateNewIssue(input *core.IssueCreateInput) error {
	if input.Title == "" {
		return guidance.ValidationErrorWithExample("title", "cannot be empty",
			`linear_create_issue("Fix login bug", "Bug in authentication flow", "team-123")`)
	}
	if input.TeamID == "" {
		return guidance.ValidationErrorWithExample("teamID", "cannot be empty",
			`// First, get available teams
teams = linear_get_teams()
// Then use a team ID
linear_create_issue("Task title", "Description", teams[0].id)`)
	}
	if err := validation.ValidateStringLength(input.Title, "title", validation.MaxTitleLength); err != nil {
		return err
	}
	return validation.ValidateStringLength(input.Description, "description", validation.MaxDescriptionLength)
}

// buildCreateInput builds Linear's IssueCreateInput; empty fields are left out
func buildCreateInput(input *core.IssueCreateInput) map[string]interface{} {
	fields := map[string]interface{}{}
	for field, value := range map[string]string{
		"title":              input.Title,
		"teamId":             input.TeamID,
		"description":        input.Description,
		"stateId":            input.StateID,
		"assigneeId":         input.AssigneeID,
		"delegateId":         input.DelegateID,
		"projectId":          input.ProjectID,
		"projectMilestoneId": input.MilestoneID,
		"parentId":           input.ParentID,
		"cycleId":            input.CycleID,
		"dueDate":            input.DueDate,
	} {
		if value != "" {
			fields[field] = value
		}
	}
	if input.Priority != nil {
		fields["priority"] = *input.Priority
	}
	if input.Estimate != nil {
		fields["estimate"] = *input.Estimate
	}
	if len(input.LabelIDs) > 0 {
		fields["labelIds"] = input.LabelIDs
	}
	return fields
}

// readIssue loads one issue, by UUID or identifier, with the given fields
func (ic *Client) readIssue(issueID, fields string) (*core.Issue, error) {
	if issueID == "" {
		return nil, &core.ValidationError{Field: "issueID", Message: "issueID cannot be empty"}
	}
	var response struct {
		Issue core.Issue `json:"issue"`
	}
	query := `query GetIssue($id: String!) { issue(id: $id) {` + fields + `} }`
	if err := ic.base.ExecuteRequest(query, map[string]interface{}{"id": issueID}, &response); err != nil {
		return nil, fmt.Errorf("failed to get issue: %w", err)
	}
	if response.Issue.ID == "" { // Linear answers null for an unknown identifier
		return nil, &core.NotFoundError{ResourceType: "issue", ResourceID: issueID}
	}
	finishIssue(&response.Issue)
	return &response.Issue, nil
}

// readIssueOrSimplified loads an issue. If Linear cannot handle the size of the
// request, it loads the issue without children, comments and attachments.
func (ic *Client) readIssueOrSimplified(issueID, fields string) (*core.Issue, error) {
	issue, err := ic.readIssue(issueID, fields)
	var httpErr *core.HTTPError
	if errors.As(err, &httpErr) && httpErr.StatusCode >= 500 {
		return ic.GetIssueSimplified(issueID)
	}
	return issue, err
}

// GetIssue loads an issue with its children, comments and attachments
func (ic *Client) GetIssue(issueID string) (*core.Issue, error) {
	return ic.readIssue(issueID, issueFields+discussionFields)
}

// GetIssueSimplified loads an issue without children, comments and attachments.
// Linear may refuse the full request for very large issues.
func (ic *Client) GetIssueSimplified(issueID string) (*core.Issue, error) {
	issue, err := ic.readIssue(issueID, ownFields+parentFields+projectFields)
	if err != nil {
		return nil, err
	}
	issue.Children.Nodes = []core.SubIssue{}
	return issue, nil
}

// GetIssueWithFallback is GetIssue, or GetIssueSimplified if Linear fails
func (ic *Client) GetIssueWithFallback(issueID string) (*core.Issue, error) {
	return ic.readIssueOrSimplified(issueID, issueFields+discussionFields)
}

// GetIssueWithProjectContext is GetIssue with the details of the project
func (ic *Client) GetIssueWithProjectContext(issueID string) (*core.Issue, error) {
	return ic.readIssueOrSimplified(issueID, ownFields+parentFields+fullProjectFields+childrenFields+discussionFields)
}

// GetIssueWithParentContext is GetIssue with the details of the parent issue
func (ic *Client) GetIssueWithParentContext(issueID string) (*core.Issue, error) {
	return ic.readIssueOrSimplified(issueID, ownFields+fullParentFields+projectFields+childrenFields+discussionFields)
}

// GetIssueWithBestContext adds the details of the parent, or if there is no
// parent, of the project
func (ic *Client) GetIssueWithBestContext(issueID string) (*core.Issue, error) {
	issue, err := ic.GetIssue(issueID)
	if err != nil {
		return nil, err
	}
	detailed := issue
	if issue.Parent != nil && issue.Parent.ID != "" {
		detailed, err = ic.GetIssueWithParentContext(issueID)
	} else if issue.Project != nil && issue.Project.ID != "" {
		detailed, err = ic.GetIssueWithProjectContext(issueID)
	}
	if err != nil {
		return issue, nil // the details are optional
	}
	return detailed, nil
}

// GetSubIssues lists the children of an issue
func (ic *Client) GetSubIssues(parentIssueID string) ([]core.SubIssue, error) {
	if parentIssueID == "" {
		return nil, &core.ValidationError{Field: "parentIssueID", Message: "parentIssueID cannot be empty"}
	}
	const query = `query GetSubIssues($id: String!) { issue(id: $id) {` + childrenFields + `} }`
	var response struct {
		Issue struct {
			Children struct {
				Nodes []core.SubIssue `json:"nodes"`
			} `json:"children"`
		} `json:"issue"`
	}
	if err := ic.base.ExecuteRequest(query, map[string]interface{}{"id": parentIssueID}, &response); err != nil {
		return nil, fmt.Errorf("failed to get sub-issues: %w", err)
	}
	return response.Issue.Children.Nodes, nil
}

// UpdateIssue changes the given fields and leaves the others as they are.
// Metadata in the description is kept.
func (ic *Client) UpdateIssue(issueID string, input core.UpdateIssueInput) (*core.Issue, error) {
	if issueID == "" {
		return nil, &core.ValidationError{Field: "issueID", Message: "issueID cannot be empty"}
	}
	if len(buildUpdateInput(input)) == 0 {
		return nil, &core.ValidationError{Field: "input", Message: "no fields to update"}
	}
	if input.Priority != nil && (*input.Priority < 0 || *input.Priority > 4) {
		return nil, &core.ValidationError{Field: "priority", Message: fmt.Sprintf("invalid priority value: %d (must be between 0-4)", *input.Priority)}
	}
	if input.Description != nil {
		current, err := ic.GetIssue(issueID)
		if err != nil {
			return nil, fmt.Errorf("failed to get current issue for metadata preservation: %w", err)
		}
		description := metadata.Join(*input.Description, current.Metadata)
		input.Description = &description
	}

	issue, err := ic.changeIssue(issueID, buildUpdateInput(input))
	if err != nil {
		return nil, fmt.Errorf("failed to update issue: %w", err)
	}
	return issue, nil
}

// changeIssue sends an IssueUpdateInput and returns the changed issue
func (ic *Client) changeIssue(issueID string, input map[string]interface{}) (*core.Issue, error) {
	const mutation = `
		mutation UpdateIssue($issueId: String!, $input: IssueUpdateInput!) {
			issueUpdate(id: $issueId, input: $input) { success issue {` + issueFields + `} }
		}
	`
	var response struct {
		IssueUpdate struct {
			Success bool       `json:"success"`
			Issue   core.Issue `json:"issue"`
		} `json:"issueUpdate"`
	}
	if err := ic.base.ExecuteRequest(mutation, map[string]interface{}{"issueId": issueID, "input": input}, &response); err != nil {
		return nil, err
	}
	if !response.IssueUpdate.Success {
		return nil, errNotSuccessful
	}
	finishIssue(&response.IssueUpdate.Issue)
	return &response.IssueUpdate.Issue, nil
}

// errNotSuccessful means that Linear answered, but did not make the change
var errNotSuccessful = errors.New("the change was not successful")

// buildUpdateInput builds Linear's IssueUpdateInput. Fields that are nil are
// left out. An empty ID or date is sent as null, which clears the field.
func buildUpdateInput(input core.UpdateIssueInput) map[string]interface{} {
	fields := make(map[string]interface{})
	for field, value := range map[string]*string{"title": input.Title, "description": input.Description} {
		if value != nil {
			fields[field] = *value
		}
	}
	for field, value := range map[string]*string{
		"stateId":            input.StateID,
		"assigneeId":         input.AssigneeID,
		"delegateId":         input.DelegateID,
		"projectId":          input.ProjectID,
		"projectMilestoneId": input.MilestoneID,
		"parentId":           input.ParentID,
		"teamId":             input.TeamID,
		"cycleId":            input.CycleID,
		"dueDate":            input.DueDate,
	} {
		if value != nil {
			fields[field] = nullIfEmpty(*value)
		}
	}
	if input.Priority != nil {
		fields["priority"] = *input.Priority
	}
	if input.Estimate != nil {
		fields["estimate"] = *input.Estimate
	}
	if input.LabelIDs != nil { // an empty list removes all labels
		fields["labelIds"] = input.LabelIDs
	}
	return fields
}

func nullIfEmpty(value string) interface{} {
	if value == "" {
		return nil
	}
	return value
}

// UpdateIssueState moves an issue to another workflow state
func (ic *Client) UpdateIssueState(issueID, stateID string) error {
	if issueID == "" {
		return &core.ValidationError{Field: "issueID", Message: "issueID cannot be empty"}
	}
	if stateID == "" {
		return &core.ValidationError{Field: "stateID", Message: "stateID cannot be empty"}
	}

	_, err := ic.changeIssue(issueID, map[string]interface{}{"stateId": stateID})
	switch {
	case err == nil:
		return nil
	case errors.Is(err, errNotSuccessful):
		return guidance.OperationFailedError("Update issue state", "issue", []string{
			"Verify the issue ID exists using linear_get_issue",
			"Check if the state transition is allowed from current state",
			"Ensure you have permission to update this issue",
		})
	case strings.Contains(err.Error(), "Entity not found in validateAccess: stateId"),
		strings.Contains(err.Error(), "does not exist") && strings.Contains(err.Error(), "state"):
		return guidance.InvalidStateIDError(stateID, err)
	default:
		return guidance.EnhanceGenericError("update issue state", err)
	}
}

// AssignIssue sets the person who owns an issue; an empty ID removes them
func (ic *Client) AssignIssue(issueID, assigneeID string) error {
	if issueID == "" {
		return &core.ValidationError{Field: "issueID", Message: "issueID cannot be empty"}
	}
	if _, err := ic.changeIssue(issueID, map[string]interface{}{"assigneeId": nullIfEmpty(assigneeID)}); err != nil {
		return fmt.Errorf("failed to assign issue: %w", err)
	}
	return nil
}

// BatchUpdateIssues makes the same change to several issues
func (ic *Client) BatchUpdateIssues(issueIDs []string, update core.BatchIssueUpdate) (*core.BatchIssueUpdateResult, error) {
	if len(issueIDs) == 0 {
		return nil, fmt.Errorf("no issue IDs provided")
	}
	input := buildCreateInput(&core.IssueCreateInput{
		StateID:    update.StateID,
		AssigneeID: update.AssigneeID,
		LabelIDs:   update.LabelIDs,
		Priority:   update.Priority,
		ProjectID:  update.ProjectID,
	})
	if len(input) == 0 {
		return nil, fmt.Errorf("no update fields provided")
	}

	const mutation = `
		mutation BatchUpdateIssues($issueIds: [UUID!]!, $input: IssueUpdateInput!) {
			issueBatchUpdate(ids: $issueIds, input: $input) {
				success
				updatedIssues: issues {` + issueFields + `}
			}
		}
	`
	var response struct {
		IssueBatchUpdate core.BatchIssueUpdateResult `json:"issueBatchUpdate"`
	}
	if err := ic.base.ExecuteRequest(mutation, map[string]interface{}{"issueIds": issueIDs, "input": input}, &response); err != nil {
		return nil, fmt.Errorf("failed to batch update issues: %w", err)
	}
	finishIssues(response.IssueBatchUpdate.UpdatedIssues)
	return &response.IssueBatchUpdate, nil
}

// UpdateIssueDescription replaces the description and keeps the metadata in it
func (ic *Client) UpdateIssueDescription(issueID, newDescription string) error {
	_, err := ic.UpdateIssue(issueID, core.UpdateIssueInput{Description: &newDescription})
	return err
}

// UpdateIssueMetadataKey sets one metadata value and keeps the others
func (ic *Client) UpdateIssueMetadataKey(issueID, key string, value interface{}) error {
	if key == "" {
		return &core.ValidationError{Field: "key", Message: "key cannot be empty"}
	}
	if !validation.IsValidMetadataKey(key) {
		return &core.ValidationError{Field: "key", Value: key, Reason: "must be alphanumeric with underscores or hyphens, starting with letter or underscore"}
	}
	issue, err := ic.GetIssue(issueID)
	if err != nil {
		return fmt.Errorf("failed to get current issue: %w", err)
	}
	if issue.Metadata == nil {
		issue.Metadata = make(map[string]interface{})
	}
	issue.Metadata[key] = value
	return ic.saveMetadata(issueID, issue)
}

// RemoveIssueMetadataKey removes one metadata value and keeps the others
func (ic *Client) RemoveIssueMetadataKey(issueID, key string) error {
	if key == "" {
		return &core.ValidationError{Field: "key", Message: "key cannot be empty"}
	}
	issue, err := ic.GetIssue(issueID)
	if err != nil {
		return fmt.Errorf("failed to get current issue: %w", err)
	}
	if _, exists := issue.Metadata[key]; !exists {
		return nil
	}
	delete(issue.Metadata, key)
	return ic.saveMetadata(issueID, issue)
}

// saveMetadata writes the metadata of an issue back into its description
func (ic *Client) saveMetadata(issueID string, issue *core.Issue) error {
	description := metadata.Join(issue.Description, issue.Metadata)
	if _, err := ic.changeIssue(issueID, map[string]interface{}{"description": description}); err != nil {
		return fmt.Errorf("failed to update issue metadata: %w", err)
	}
	return nil
}

// ListIssueAttachments retrieves all attachments for a specific issue
// Why: Agents need to access UI specs, mockups, and screenshots attached to issues
// for implementation guidance. This method provides comprehensive attachment metadata
// including filename, size, content type, and URLs.
func (ic *Client) ListIssueAttachments(issueID string) ([]core.Attachment, error) {
	// Validate input
	if issueID == "" {
		return nil, guidance.ValidationErrorWithExample("issueID", "cannot be empty",
			`// First get an issue ID
issue = linear_get_issue("some-issue-id")
// Then list its attachments
attachments = linear_list_issue_attachments(issue.id)`)
	}

	const query = `
		query GetIssueAttachments($issueId: String!) {
			issue(id: $issueId) {
				attachments {
					nodes {
						id
						url
						title
						subtitle
						createdAt
						updatedAt
						archivedAt
						metadata
						source
						sourceType
						groupBySource
						creator {
							id
							name
							email
							displayName
						}
						externalUserCreator {
							id
							name
							displayName
							email
						}
					}
				}
			}
		}
	`

	variables := map[string]interface{}{
		"issueId": issueID,
	}

	var response struct {
		Issue struct {
			Attachments struct {
				Nodes []core.Attachment `json:"nodes"`
			} `json:"attachments"`
		} `json:"issue"`
	}

	err := ic.base.ExecuteRequest(query, variables, &response)
	if err != nil {
		return nil, fmt.Errorf("failed to list issue attachments: %w", err)
	}

	return response.Issue.Attachments.Nodes, nil
}
