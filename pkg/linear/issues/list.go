package issues

import (
	"fmt"

	"github.com/joa23/linear-cli/pkg/linear/core"
	"github.com/joa23/linear-cli/pkg/linear/metadata"
)

// SearchIssuesEnhanced lists issues that match all given filters
func (ic *Client) SearchIssuesEnhanced(filters *core.IssueSearchFilters) (*core.IssueSearchResult, error) {
	if filters == nil {
		filters = &core.IssueSearchFilters{}
	}
	if filters.Limit <= 0 {
		filters.Limit = 10 // a small default saves tokens
	}

	const query = `
		query SearchIssuesEnhanced($filter: IssueFilter, $first: Int, $after: String, $includeArchived: Boolean, $orderBy: PaginationOrderBy) {
			issues(filter: $filter, first: $first, after: $after, includeArchived: $includeArchived, orderBy: $orderBy) {
				nodes {` + issueFields + `}
				pageInfo { hasNextPage endCursor }
			}
		}
	`
	variables := map[string]interface{}{"first": filters.Limit, "includeArchived": filters.IncludeArchived}
	if filter := buildIssueFilter(filters); len(filter) > 0 {
		variables["filter"] = filter
	}
	if filters.After != "" {
		variables["after"] = filters.After
	}
	if filters.OrderBy != "" {
		variables["orderBy"] = filters.OrderBy
	}

	var response struct {
		Issues struct {
			Nodes    []core.Issue `json:"nodes"`
			PageInfo pageInfo     `json:"pageInfo"`
		} `json:"issues"`
	}
	if err := ic.base.ExecuteRequest(query, variables, &response); err != nil {
		return nil, fmt.Errorf("failed to search issues: %w", err)
	}
	return &core.IssueSearchResult{
		Issues:      finishIssues(response.Issues.Nodes),
		HasNextPage: response.Issues.PageInfo.HasNextPage,
		EndCursor:   response.Issues.PageInfo.EndCursor,
	}, nil
}

// ListAssignedIssues lists issues that the logged-in user owns
func (ic *Client) ListAssignedIssues(limit int) ([]core.Issue, error) {
	if limit <= 0 {
		limit = 50
	}
	const query = `
		query ListAssignedIssues($filter: IssueFilter, $first: Int) {
			issues(filter: $filter, first: $first) { nodes {` + issueFields + `} }
		}
	`
	isMe := map[string]interface{}{"isMe": map[string]interface{}{"eq": true}}
	variables := map[string]interface{}{"filter": map[string]interface{}{"assignee": isMe}, "first": limit}
	var response struct {
		Issues struct {
			Nodes []core.Issue `json:"nodes"`
		} `json:"issues"`
	}
	if err := ic.base.ExecuteRequest(query, variables, &response); err != nil {
		return nil, fmt.Errorf("failed to list assigned issues: %w", err)
	}
	return finishIssues(response.Issues.Nodes), nil
}

// ListAllIssues lists issues with details of their state, project and team.
// Linear sorts by "createdAt" or "updatedAt", newest first.
func (ic *Client) ListAllIssues(filter *core.IssueFilter) (*core.ListAllIssuesResult, error) {
	if filter == nil {
		return nil, &core.ValidationError{Field: "filter", Message: "filter cannot be nil"}
	}
	if filter.First <= 0 {
		filter.First = 10
	}
	filter.First = min(filter.First, 250) // Linear's maximum

	const query = `
		query ListAllIssues($first: Int!, $after: String, $filter: IssueFilter, $orderBy: PaginationOrderBy) {
			issues(first: $first, after: $after, filter: $filter, orderBy: $orderBy) {
				nodes {
					id identifier title description priority estimate dueDate createdAt updatedAt
					state { id name type color position description team { id name key } }
					assignee { id name displayName email avatarUrl active createdAt isMe }
					delegate { id name displayName email }
					labels { nodes { id name color parent { id name } } }
					team { id name key description }` + fullProjectFields + `
				}
				pageInfo { hasNextPage endCursor }
			}
		}
	`
	variables := map[string]interface{}{"first": filter.First}
	if filter.After != "" {
		variables["after"] = filter.After
	}
	if filter.OrderBy == "createdAt" || filter.OrderBy == "updatedAt" {
		variables["orderBy"] = filter.OrderBy
	}
	if conditions := buildIssueFilter(&core.IssueSearchFilters{
		TeamID:          filter.TeamID,
		ProjectID:       filter.ProjectID,
		AssigneeID:      filter.AssigneeID,
		StateIDs:        filter.StateIDs,
		LabelIDs:        filter.LabelIDs,
		ExcludeLabelIDs: filter.ExcludeLabelIDs,
		CreatedAfter:    filter.CreatedAfter,
		CreatedBefore:   filter.CreatedBefore,
	}); len(conditions) > 0 {
		variables["filter"] = conditions
	}

	var response struct {
		Issues struct {
			Nodes []struct {
				core.IssueWithDetails
				Labels struct { // Linear nests the labels, our result does not
					Nodes []core.Label `json:"nodes"`
				} `json:"labels"`
			} `json:"nodes"`
			PageInfo pageInfo `json:"pageInfo"`
		} `json:"issues"`
	}
	if err := ic.base.ExecuteRequest(query, variables, &response); err != nil {
		return nil, fmt.Errorf("failed to list all issues: %w", err)
	}

	result := &core.ListAllIssuesResult{
		Issues:      make([]core.IssueWithDetails, 0, len(response.Issues.Nodes)),
		HasNextPage: response.Issues.PageInfo.HasNextPage,
		EndCursor:   response.Issues.PageInfo.EndCursor,
		TotalCount:  len(response.Issues.Nodes), // Linear does not return a total
	}
	for _, node := range response.Issues.Nodes {
		issue := node.IssueWithDetails
		issue.Labels = node.Labels.Nodes
		if found := metadata.Split(&issue.Description); len(found) > 0 {
			issue.Metadata = &found
		}
		if issue.Project != nil {
			issue.Project.Metadata = metadata.Split(&issue.Project.Description)
		}
		result.Issues = append(result.Issues, issue)
	}
	return result, nil
}

// userFilter matches a role held by the given user, or an empty role for NoUser
func userFilter(userID string) map[string]interface{} {
	if userID == core.NoUser {
		return map[string]interface{}{"null": true}
	}
	return idFilter("eq", userID)
}

// buildIssueFilter converts our filters to Linear's IssueFilter
func buildIssueFilter(filters *core.IssueSearchFilters) map[string]interface{} {
	filter := make(map[string]interface{})

	for field, id := range map[string]string{"team": filters.TeamID, "project": filters.ProjectID, "cycle": filters.CycleID, "projectMilestone": filters.MilestoneID} {
		if id != "" {
			filter[field] = idFilter("eq", id)
		}
	}
	for field, id := range map[string]string{"assignee": filters.AssigneeID, "delegate": filters.DelegateID} {
		if id != "" {
			filter[field] = userFilter(id)
		}
	}
	if filters.Identifier != "" {
		filter["identifier"] = map[string]interface{}{"eq": filters.Identifier}
	}
	if len(filters.StateIDs) > 0 {
		filter["state"] = idFilter("in", filters.StateIDs)
	}
	if filters.Priority != nil {
		filter["priority"] = map[string]interface{}{"eq": *filters.Priority}
	}
	if filters.SearchTerm != "" {
		filter["searchableContent"] = map[string]interface{}{"contains": filters.SearchTerm}
	}
	if created := dateFilter(filters.CreatedAfter, filters.CreatedBefore); created != nil {
		filter["createdAt"] = created
	}
	if updated := dateFilter(filters.UpdatedAfter, filters.UpdatedBefore); updated != nil {
		filter["updatedAt"] = updated
	}
	if completed := dateFilter(filters.CompletedAfter, filters.CompletedBefore); completed != nil {
		filter["completedAt"] = completed
	}
	if filters.Blocked {
		filter["hasBlockedByRelations"] = map[string]interface{}{"eq": true}
	}
	if len(filters.IDs) > 0 || len(filters.ExcludeIDs) > 0 {
		ids := make(map[string]interface{})
		if len(filters.IDs) > 0 {
			ids["in"] = filters.IDs
		}
		if len(filters.ExcludeIDs) > 0 {
			ids["nin"] = filters.ExcludeIDs
		}
		filter["id"] = ids
	}
	addLabelFilter(filter, filters.LabelIDs, filters.ExcludeLabelIDs)
	return filter
}

// addLabelFilter keeps issues with any of the included labels and none of the
// excluded ones
func addLabelFilter(filter map[string]interface{}, include, exclude []string) {
	included := map[string]interface{}{"some": idFilter("in", include)}
	excluded := map[string]interface{}{"every": idFilter("nin", exclude)}
	switch {
	case len(include) > 0 && len(exclude) > 0: // one "labels" key cannot hold both
		filter["and"] = []interface{}{
			map[string]interface{}{"labels": included},
			map[string]interface{}{"labels": excluded},
		}
	case len(include) > 0:
		filter["labels"] = included
	case len(exclude) > 0:
		filter["labels"] = excluded
	}
}

// idFilter compares the ID of a related object
func idFilter(operator string, value interface{}) map[string]interface{} {
	return map[string]interface{}{"id": map[string]interface{}{operator: value}}
}

// dateFilter limits a date to a range; an empty side is open. It returns nil
// when both sides are open.
func dateFilter(after, before string) map[string]interface{} {
	if after == "" && before == "" {
		return nil
	}
	dates := make(map[string]interface{})
	if after != "" {
		dates["gte"] = after
	}
	if before != "" {
		dates["lte"] = before
	}
	return dates
}
