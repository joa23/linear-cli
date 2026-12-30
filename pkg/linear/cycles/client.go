package cycles

import (
	"fmt"
	"strconv"

	"github.com/joa23/linear-cli/pkg/linear/core"
)

// CycleClient handles all cycle-related operations for the Linear API.
// It uses the shared BaseClient for HTTP communication and focuses on
// cycle (sprint/iteration) management functionality.
type Client struct {
	base *core.BaseClient
}

// NewCycleClient creates a new cycle client with the provided base client
func NewClient(base *core.BaseClient) *Client {
	return &Client{base: base}
}

// GetCycle retrieves a single cycle by ID
// Why: This is the primary method for fetching detailed cycle information
// including progress metrics and state indicators.
func (cc *Client) GetCycle(cycleID string) (*core.Cycle, error) {
	if cycleID == "" {
		return nil, &core.ValidationError{Field: "cycleID", Message: "cycleID cannot be empty"}
	}

	const query = `
		query GetCycle($id: String!) {
			cycle(id: $id) {
				id
				name
				number
				description
				startsAt
				endsAt
				completedAt
				progress
				team {
					id
					name
					key
				}
				isActive
				isFuture
				isPast
				isNext
				isPrevious
				scopeHistory
				completedScopeHistory
				completedIssueCountHistory
				inProgressScopeHistory
				issueCountHistory
				createdAt
				updatedAt
				archivedAt
				autoArchivedAt
			}
		}
	`

	variables := map[string]interface{}{
		"id": cycleID,
	}

	var response struct {
		Cycle core.Cycle `json:"cycle"`
	}

	err := cc.base.ExecuteRequest(query, variables, &response)
	if err != nil {
		return nil, fmt.Errorf("failed to get cycle: %w", err)
	}

	if response.Cycle.ID == "" {
		return nil, &core.NotFoundError{ResourceType: "cycle", ResourceID: cycleID}
	}

	return &response.Cycle, nil
}

// ListCycles retrieves cycles with optional filtering
// Why: Users need to discover and browse cycles by team, status (active/future/past),
// with pagination support for large cycle histories.
func (cc *Client) ListCycles(filter *core.CycleFilter) (*core.CycleSearchResult, error) {
	if filter == nil {
		filter = &core.CycleFilter{}
	}
	if filter.Limit <= 0 {
		filter.Limit = 10
	}

	const query = `
		query ListCycles($filter: CycleFilter, $first: Int, $after: String) {
			cycles(filter: $filter, first: $first, after: $after) {
				nodes {
					id
					name
					number
					description
					startsAt
					endsAt
					completedAt
					progress
					team {
						id
						name
						key
					}
					isActive
					isFuture
					isPast
					isNext
					isPrevious
					createdAt
					updatedAt
					archivedAt
				}
				pageInfo {
					hasNextPage
					endCursor
				}
			}
		}
	`

	// Build filter object for GraphQL
	// Why: Linear's GraphQL API expects specific filter structure
	// with nested comparators for boolean fields.
	filterObj := make(map[string]interface{})
	if filter.TeamID != "" {
		filterObj["team"] = map[string]interface{}{
			"id": map[string]interface{}{
				"eq": filter.TeamID,
			},
		}
	}
	if filter.IsActive != nil {
		filterObj["isActive"] = map[string]interface{}{"eq": *filter.IsActive}
	}
	if filter.IsFuture != nil {
		filterObj["isFuture"] = map[string]interface{}{"eq": *filter.IsFuture}
	}
	if filter.IsPast != nil {
		filterObj["isPast"] = map[string]interface{}{"eq": *filter.IsPast}
	}

	if filter.Name != "" {
		either := []interface{}{map[string]interface{}{"name": map[string]interface{}{"containsIgnoreCase": filter.Name}}}
		if number, err := strconv.Atoi(filter.Name); err == nil {
			either = append(either, map[string]interface{}{"number": map[string]interface{}{"eq": number}})
		}
		filterObj["or"] = either
	}

	variables := map[string]interface{}{
		"first": filter.Limit,
	}
	if len(filterObj) > 0 {
		variables["filter"] = filterObj
	}
	if filter.After != "" {
		variables["after"] = filter.After
	}

	var response struct {
		Cycles struct {
			Nodes    []core.Cycle `json:"nodes"`
			PageInfo struct {
				HasNextPage bool   `json:"hasNextPage"`
				EndCursor   string `json:"endCursor"`
			} `json:"pageInfo"`
		} `json:"cycles"`
	}

	err := cc.base.ExecuteRequest(query, variables, &response)
	if err != nil {
		return nil, fmt.Errorf("failed to list cycles: %w", err)
	}

	return &core.CycleSearchResult{
		Cycles:      response.Cycles.Nodes,
		HasNextPage: response.Cycles.PageInfo.HasNextPage,
		EndCursor:   response.Cycles.PageInfo.EndCursor,
	}, nil
}

// GetActiveCycle retrieves the current active cycle for a team
// Why: Most common use case is finding what cycle is currently active
// for sprint planning and issue assignment.
func (cc *Client) GetActiveCycle(teamID string) (*core.Cycle, error) {
	if teamID == "" {
		return nil, &core.ValidationError{Field: "teamID", Message: "teamID cannot be empty"}
	}

	isActive := true
	result, err := cc.ListCycles(&core.CycleFilter{
		TeamID:   teamID,
		IsActive: &isActive,
		Limit:    1,
	})
	if err != nil {
		return nil, err
	}

	if len(result.Cycles) == 0 {
		return nil, &core.NotFoundError{ResourceType: "active cycle", ResourceID: teamID}
	}

	return &result.Cycles[0], nil
}

// GetCycleIssues reads up to limit issues of a cycle
func (cc *Client) GetCycleIssues(cycleID string, limit int) ([]core.Issue, error) {
	if limit <= 0 {
		limit = 50
	}
	return cc.cycleIssues(cycleID, nil, limit)
}

// GetCycleIssuesOf reads all issues of a cycle that a person owns
func (cc *Client) GetCycleIssuesOf(cycleID, userID string) ([]core.Issue, error) {
	owner := map[string]interface{}{"assignee": map[string]interface{}{"id": map[string]interface{}{"eq": userID}}}
	return cc.cycleIssues(cycleID, owner, 0)
}

// cycleIssues reads pages until it has limit issues; zero means all issues
func (cc *Client) cycleIssues(cycleID string, filter map[string]interface{}, limit int) ([]core.Issue, error) {
	if cycleID == "" {
		return nil, &core.ValidationError{Field: "cycleID", Message: "cycleID cannot be empty"}
	}
	const query = `
		query GetCycleIssues($cycleId: String!, $first: Int, $after: String, $filter: IssueFilter) {
			cycle(id: $cycleId) {
				issues(first: $first, after: $after, filter: $filter) {
					nodes {
						id identifier title description priority estimate createdAt updatedAt url
						state { id name }
						assignee { id name email }
					}
					pageInfo { hasNextPage endCursor }
				}
			}
		}
	`
	const pageSize = 100
	variables := map[string]interface{}{"cycleId": cycleID}
	if filter != nil {
		variables["filter"] = filter
	}
	var issues []core.Issue
	for {
		variables["first"] = pageSize
		if limit > 0 {
			variables["first"] = min(pageSize, limit-len(issues))
		}
		var response struct {
			Cycle struct {
				Issues struct {
					Nodes    []core.Issue `json:"nodes"`
					PageInfo struct {
						HasNextPage bool   `json:"hasNextPage"`
						EndCursor   string `json:"endCursor"`
					} `json:"pageInfo"`
				} `json:"issues"`
			} `json:"cycle"`
		}
		if err := cc.base.ExecuteRequest(query, variables, &response); err != nil {
			return nil, fmt.Errorf("failed to get cycle issues: %w", err)
		}
		page := response.Cycle.Issues
		issues = append(issues, page.Nodes...)
		if !page.PageInfo.HasNextPage || limit > 0 && len(issues) >= limit {
			return issues, nil
		}
		variables["after"] = page.PageInfo.EndCursor
	}
}

// CreateCycle creates a new cycle in Linear
// Why: Teams need to create new sprints/iterations for planning work.
func (cc *Client) CreateCycle(input *core.CreateCycleInput) (*core.Cycle, error) {
	if input == nil {
		return nil, &core.ValidationError{Field: "input", Message: "input cannot be nil"}
	}
	if input.TeamID == "" {
		return nil, &core.ValidationError{Field: "teamId", Message: "teamId cannot be empty"}
	}
	if input.StartsAt == "" {
		return nil, &core.ValidationError{Field: "startsAt", Message: "startsAt cannot be empty"}
	}
	if input.EndsAt == "" {
		return nil, &core.ValidationError{Field: "endsAt", Message: "endsAt cannot be empty"}
	}

	const mutation = `
		mutation CreateCycle($input: CycleCreateInput!) {
			cycleCreate(input: $input) {
				success
				cycle {
					id
					name
					number
					description
					startsAt
					endsAt
					completedAt
					progress
					team {
						id
						name
						key
					}
					isActive
					isFuture
					isPast
					isNext
					isPrevious
					createdAt
					updatedAt
				}
			}
		}
	`

	// Build input object
	inputObj := map[string]interface{}{
		"teamId":   input.TeamID,
		"startsAt": input.StartsAt,
		"endsAt":   input.EndsAt,
	}
	if input.Name != "" {
		inputObj["name"] = input.Name
	}
	if input.Description != "" {
		inputObj["description"] = input.Description
	}

	variables := map[string]interface{}{
		"input": inputObj,
	}

	var response struct {
		CycleCreate struct {
			Success bool       `json:"success"`
			Cycle   core.Cycle `json:"cycle"`
		} `json:"cycleCreate"`
	}

	err := cc.base.ExecuteRequest(mutation, variables, &response)
	if err != nil {
		return nil, fmt.Errorf("failed to create cycle: %w", err)
	}

	if !response.CycleCreate.Success {
		return nil, fmt.Errorf("cycle creation was not successful")
	}

	return &response.CycleCreate.Cycle, nil
}

// UpdateCycle updates an existing cycle
// Why: Teams need to modify cycle dates, names, or mark cycles as completed.
func (cc *Client) UpdateCycle(cycleID string, input *core.UpdateCycleInput) (*core.Cycle, error) {
	if cycleID == "" {
		return nil, &core.ValidationError{Field: "cycleID", Message: "cycleID cannot be empty"}
	}
	if input == nil {
		return nil, &core.ValidationError{Field: "input", Message: "input cannot be nil"}
	}

	const mutation = `
		mutation UpdateCycle($id: String!, $input: CycleUpdateInput!) {
			cycleUpdate(id: $id, input: $input) {
				success
				cycle {
					id
					name
					number
					description
					startsAt
					endsAt
					completedAt
					progress
					team {
						id
						name
						key
					}
					isActive
					isFuture
					isPast
					isNext
					isPrevious
					createdAt
					updatedAt
				}
			}
		}
	`

	// Build input object with only provided fields
	inputObj := make(map[string]interface{})
	if input.Name != nil {
		inputObj["name"] = *input.Name
	}
	if input.Description != nil {
		inputObj["description"] = *input.Description
	}
	if input.StartsAt != nil {
		inputObj["startsAt"] = *input.StartsAt
	}
	if input.EndsAt != nil {
		inputObj["endsAt"] = *input.EndsAt
	}
	if input.CompletedAt != nil {
		inputObj["completedAt"] = *input.CompletedAt
	}

	variables := map[string]interface{}{
		"id":    cycleID,
		"input": inputObj,
	}

	var response struct {
		CycleUpdate struct {
			Success bool       `json:"success"`
			Cycle   core.Cycle `json:"cycle"`
		} `json:"cycleUpdate"`
	}

	err := cc.base.ExecuteRequest(mutation, variables, &response)
	if err != nil {
		return nil, fmt.Errorf("failed to update cycle: %w", err)
	}

	if !response.CycleUpdate.Success {
		return nil, fmt.Errorf("cycle update was not successful")
	}

	return &response.CycleUpdate.Cycle, nil
}

// ArchiveCycle archives a cycle
// Why: Completed or obsolete cycles should be archived to keep the workspace clean.
func (cc *Client) ArchiveCycle(cycleID string) error {
	if cycleID == "" {
		return &core.ValidationError{Field: "cycleID", Message: "cycleID cannot be empty"}
	}

	const mutation = `
		mutation ArchiveCycle($id: String!) {
			cycleArchive(id: $id) {
				success
			}
		}
	`

	variables := map[string]interface{}{
		"id": cycleID,
	}

	var response struct {
		CycleArchive struct {
			Success bool `json:"success"`
		} `json:"cycleArchive"`
	}

	err := cc.base.ExecuteRequest(mutation, variables, &response)
	if err != nil {
		return fmt.Errorf("failed to archive cycle: %w", err)
	}

	if !response.CycleArchive.Success {
		return fmt.Errorf("cycle archival was not successful")
	}

	return nil
}
