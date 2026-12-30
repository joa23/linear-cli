package issues

import (
	"fmt"

	"github.com/joa23/linear-cli/pkg/linear/core"
)

// maxRelations is the most relations read per issue
const maxRelations = 100

// relationFields asks for an issue and the issues it blocks or is blocked by
var relationFields = fmt.Sprintf(`
	id
	identifier
	title
	state { id name }
	project { id name }
	relations(first: %d) {
		nodes { id type relatedIssue { id identifier title state { id name } } }
	}
	inverseRelations(first: %d) {
		nodes { id type issue { id identifier title state { id name } } }
	}
`, maxRelations, maxRelations)

// GetIssueWithRelations retrieves an issue with its blocking/blocked-by relations
func (ic *Client) GetIssueWithRelations(issueID string) (*core.IssueWithRelations, error) {
	if issueID == "" {
		return nil, &core.ValidationError{Field: "issueID", Message: "issueID cannot be empty"}
	}
	query := `query GetIssueWithRelations($id: String!) { issue(id: $id) {` + relationFields + `} }`
	var response struct {
		Issue core.IssueWithRelations `json:"issue"`
	}
	if err := ic.base.ExecuteRequest(query, map[string]interface{}{"id": issueID}, &response); err != nil {
		return nil, fmt.Errorf("failed to get issue relations: %w", err)
	}
	if response.Issue.ID == "" {
		return nil, &core.NotFoundError{ResourceType: "issue", ResourceID: issueID}
	}
	return &response.Issue, nil
}

// CreateRelation creates a relation between two issues using Linear's native issueRelationCreate mutation.
// For "blocks" relations: issueID is the blocker, relatedIssueID is the issue being blocked.
// Both parameters accept Linear identifiers (e.g., "CEN-123") directly.
func (ic *Client) CreateRelation(issueID, relatedIssueID string, relationType core.IssueRelationType) error {
	if issueID == "" {
		return &core.ValidationError{Field: "issueID", Message: "issueID cannot be empty"}
	}
	if relatedIssueID == "" {
		return &core.ValidationError{Field: "relatedIssueID", Message: "relatedIssueID cannot be empty"}
	}

	const mutation = `
		mutation CreateIssueRelation($issueId: String!, $relatedIssueId: String!, $type: IssueRelationType!) {
			issueRelationCreate(input: {
				issueId: $issueId,
				relatedIssueId: $relatedIssueId,
				type: $type
			}) {
				success
			}
		}
	`

	variables := map[string]interface{}{
		"issueId":        issueID,
		"relatedIssueId": relatedIssueID,
		"type":           string(relationType),
	}

	var response struct {
		IssueRelationCreate struct {
			Success bool `json:"success"`
		} `json:"issueRelationCreate"`
	}

	err := ic.base.ExecuteRequest(mutation, variables, &response)
	if err != nil {
		return fmt.Errorf("failed to create issue relation: %w", err)
	}

	if !response.IssueRelationCreate.Success {
		return fmt.Errorf("issue relation creation was not successful")
	}

	return nil
}

// GetTeamIssuesWithRelations retrieves the first issues of a team, given by its
// key, with their relations. For a complete graph use ListLinkedIssues.
func (ic *Client) GetTeamIssuesWithRelations(teamKey string, limit int) ([]core.IssueWithRelations, error) {
	if teamKey == "" {
		return nil, &core.ValidationError{Field: "teamID", Message: "teamID cannot be empty"}
	}
	if limit <= 0 {
		limit = 100
	}
	filter := map[string]interface{}{"team": map[string]interface{}{"key": map[string]interface{}{"eq": teamKey}}}
	issues, _, err := ic.relationsPage(filter, limit, "")
	return issues, err
}

// ListLinkedIssues retrieves every issue that blocks another issue or is
// blocked by one. Empty IDs mean all teams and all projects.
func (ic *Client) ListLinkedIssues(teamID, projectID string) ([]core.IssueWithRelations, error) {
	exists := map[string]interface{}{"eq": true}
	filter := map[string]interface{}{"or": []interface{}{
		map[string]interface{}{"hasBlockingRelations": exists},
		map[string]interface{}{"hasBlockedByRelations": exists},
	}}
	if teamID != "" {
		filter["team"] = idFilter("eq", teamID)
	}
	if projectID != "" {
		filter["project"] = idFilter("eq", projectID)
	}

	const pageSize = 50
	var all []core.IssueWithRelations
	for after := ""; ; {
		issues, next, err := ic.relationsPage(filter, pageSize, after)
		if err != nil {
			return nil, err
		}
		all = append(all, issues...)
		if next == "" {
			return all, nil
		}
		after = next
	}
}

// relationsPage reads one page of issues with their relations. The second
// result starts the next page; it is empty on the last page.
func (ic *Client) relationsPage(filter map[string]interface{}, limit int, after string) ([]core.IssueWithRelations, string, error) {
	query := `query ListIssuesWithRelations($filter: IssueFilter, $first: Int, $after: String) {
		issues(filter: $filter, first: $first, after: $after) {
			nodes {` + relationFields + `}
			pageInfo { hasNextPage endCursor }
		}
	}`
	variables := map[string]interface{}{"filter": filter, "first": limit}
	if after != "" {
		variables["after"] = after
	}
	var response struct {
		Issues struct {
			Nodes    []core.IssueWithRelations `json:"nodes"`
			PageInfo pageInfo                  `json:"pageInfo"`
		} `json:"issues"`
	}
	if err := ic.base.ExecuteRequest(query, variables, &response); err != nil {
		return nil, "", fmt.Errorf("failed to list issues with relations: %w", err)
	}
	if !response.Issues.PageInfo.HasNextPage {
		return response.Issues.Nodes, "", nil
	}
	return response.Issues.Nodes, response.Issues.PageInfo.EndCursor, nil
}
