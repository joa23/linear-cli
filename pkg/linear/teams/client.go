package teams

import (
	"fmt"

	"github.com/joa23/linear-cli/pkg/linear/core"
)

// TeamClient handles all team and user-related operations for the Linear API.
// It uses the shared BaseClient for HTTP communication and focuses on
// organizational structure queries.
type Client struct {
	base *core.BaseClient
}

// NewTeamClient creates a new team client with the provided base client
func NewClient(base *core.BaseClient) *Client {
	return &Client{base: base}
}

// GetTeams lists all teams of the workspace
func (tc *Client) GetTeams() ([]core.Team, error) {
	const query = `
		query GetTeams($after: String) {
			teams(first: 100, after: $after) {
				nodes {
					id name key description
					issueEstimationType issueEstimationAllowZero issueEstimationExtended defaultIssueEstimate
				}
				pageInfo { hasNextPage endCursor }
			}
		}
	`
	var teams []core.Team
	variables := map[string]interface{}{}
	for {
		var response struct {
			Teams struct {
				Nodes    []core.Team `json:"nodes"`
				PageInfo pageInfo    `json:"pageInfo"`
			} `json:"teams"`
		}
		if err := tc.base.ExecuteRequest(query, variables, &response); err != nil {
			return nil, fmt.Errorf("failed to get teams: %w", err)
		}
		teams = append(teams, response.Teams.Nodes...)
		if !response.Teams.PageInfo.HasNextPage {
			return teams, nil
		}
		variables["after"] = response.Teams.PageInfo.EndCursor
	}
}

// pageInfo says whether a list has more results and where they start
type pageInfo struct {
	HasNextPage bool   `json:"hasNextPage"`
	EndCursor   string `json:"endCursor"`
}

// GetTeam retrieves a single team by ID with estimate settings
// Why: Users need to get details about a specific team including
// the estimate scale configuration for that team.
func (tc *Client) GetTeam(teamID string) (*core.Team, error) {
	const query = `
		query GetTeam($id: String!) {
			team(id: $id) {
				id
				name
				key
				description
				issueEstimationType
				issueEstimationAllowZero
				issueEstimationExtended
				defaultIssueEstimate
			}
		}
	`

	variables := map[string]interface{}{
		"id": teamID,
	}

	var response struct {
		Team *core.Team `json:"team"`
	}

	err := tc.base.ExecuteRequest(query, variables, &response)
	if err != nil {
		return nil, fmt.Errorf("failed to get team: %w", err)
	}

	if response.Team == nil {
		return nil, fmt.Errorf("team not found: %s", teamID)
	}

	return response.Team, nil
}

// GetViewer retrieves information about the authenticated user
// Why: Users need to know their own identity and capabilities within
// the system. This is essential for determining permissions and context.
func (tc *Client) GetViewer() (*core.User, error) {
	const query = `
		query GetViewer {
			viewer {
				id
				name
				email
				displayName
				avatarUrl
				app
				createdAt
				isMe
			}
		}
	`

	var response struct {
		Viewer core.User `json:"viewer"`
	}

	err := tc.base.ExecuteRequest(query, nil, &response)
	if err != nil {
		return nil, fmt.Errorf("failed to get viewer: %w", err)
	}

	return &response.Viewer, nil
}

// ListUsers is ListUsersWithPagination without the paging information
func (tc *Client) ListUsers(filter *core.UserFilter) ([]core.User, error) {
	result, err := tc.ListUsersWithPagination(filter)
	if err != nil {
		return nil, err
	}
	return result.Users, nil
}

// ListUsersWithPagination lists the users of the workspace, or of one team
func (tc *Client) ListUsersWithPagination(filter *core.UserFilter) (*core.ListUsersResult, error) {
	if filter == nil {
		filter = &core.UserFilter{}
	}
	first := filter.First
	if first == 0 {
		first = 10 // small by default, to save tokens
	}
	variables := map[string]interface{}{"first": first}
	if filter.After != "" {
		variables["after"] = filter.After
	}
	if conditions := userConditions(filter); len(conditions) > 0 {
		variables["filter"] = conditions
	}

	const users = `(first: $first, after: $after, filter: $filter) {
		nodes { id name displayName email avatarUrl app active admin createdAt }
		pageInfo { hasNextPage endCursor }
	}`
	type page struct {
		Nodes    []core.User `json:"nodes"`
		PageInfo pageInfo    `json:"pageInfo"`
	}
	var response struct {
		Users page `json:"users"`
		Team  struct {
			Members page `json:"members"`
		} `json:"team"`
	}

	query := `query ListUsers($first: Int!, $after: String, $filter: UserFilter) { users` + users + ` }`
	if filter.TeamID != "" {
		query = `query ListTeamMembers($teamId: String!, $first: Int!, $after: String, $filter: UserFilter) { team(id: $teamId) { members` + users + ` } }`
		variables["teamId"] = filter.TeamID
	}
	if err := tc.base.ExecuteRequest(query, variables, &response); err != nil {
		return nil, fmt.Errorf("failed to list users: %w", err)
	}

	result := response.Users
	if filter.TeamID != "" {
		result = response.Team.Members
	}
	return &core.ListUsersResult{
		Users:       result.Nodes,
		HasNextPage: result.PageInfo.HasNextPage,
		EndCursor:   result.PageInfo.EndCursor,
	}, nil
}

// userConditions converts our filter to Linear's UserFilter
func userConditions(filter *core.UserFilter) map[string]interface{} {
	conditions := make(map[string]interface{})
	if filter.ActiveOnly != nil && *filter.ActiveOnly {
		conditions["active"] = map[string]interface{}{"eq": true}
	}
	if filter.Name != "" {
		contains := map[string]interface{}{"containsIgnoreCase": filter.Name}
		conditions["or"] = []interface{}{
			map[string]interface{}{"name": contains},
			map[string]interface{}{"displayName": contains},
			map[string]interface{}{"email": contains},
		}
	}
	return conditions
}

// GetUser retrieves a specific user by ID with optional team memberships and preferences
// Why: Users need to look up specific team members by their unique ID to view
// profile details, team associations, and notification preferences.
func (tc *Client) GetUser(userID string) (*core.User, error) {
	const query = `
		query GetUser($userId: String!) {
			user(id: $userId) {
				id
				name
				displayName
				email
				avatarUrl
				app
				active
				admin
				createdAt
				isMe
				teams {
					nodes {
						id
						name
						key
						description
					}
				}
			}
		}
	`

	variables := map[string]interface{}{
		"userId": userID,
	}

	var response struct {
		User *core.User `json:"user"`
	}

	err := tc.base.ExecuteRequest(query, variables, &response)
	if err != nil {
		return nil, fmt.Errorf("failed to get user: %w", err)
	}

	if response.User == nil {
		return nil, fmt.Errorf("user not found")
	}

	return response.User, nil
}

// GetUserByEmail retrieves a user by their email address
// Why: Email is a common identifier for users. This allows finding users
// when only their email is known, useful for mentions and assignments.
func (tc *Client) GetUserByEmail(email string) (*core.User, error) {
	const query = `
		query GetUserByEmail($email: String!) {
			users(filter: { email: { eqIgnoreCase: $email } }) {
				nodes {
					id
					name
					displayName
					email
					avatarUrl
					app
					active
					admin
					createdAt
					isMe
					teams {
						nodes {
							id
							name
							key
							description
						}
					}
				}
			}
		}
	`

	variables := map[string]interface{}{
		"email": email,
	}

	var response struct {
		Users struct {
			Nodes []core.User `json:"nodes"`
		} `json:"users"`
	}

	err := tc.base.ExecuteRequest(query, variables, &response)
	if err != nil {
		return nil, fmt.Errorf("failed to get user by email: %w", err)
	}

	if len(response.Users.Nodes) == 0 {
		return nil, fmt.Errorf("user not found with email: %s", email)
	}

	if len(response.Users.Nodes) > 1 {
		return nil, fmt.Errorf("multiple users found with email: %s", email)
	}

	return &response.Users.Nodes[0], nil
}

// ListUsersWithDisplayNameFilter retrieves users whose name or displayName contains
// the given text (ignoring case), with optional active status
// Why: Efficient server-side filtering for user name resolution, to avoid downloading all users when searching by name.
func (tc *Client) ListUsersWithDisplayNameFilter(name string, activeOnly *bool, limit int) ([]core.User, error) {
	// Build filter object
	filter := make(map[string]interface{})

	// Match the full name or the handle; the two can differ completely
	contains := map[string]interface{}{"containsIgnoreCase": name}
	filter["or"] = []interface{}{
		map[string]interface{}{"name": contains},
		map[string]interface{}{"displayName": contains},
	}

	// Add active filter if specified
	if activeOnly != nil {
		filter["active"] = map[string]interface{}{
			"eq": *activeOnly,
		}
	}

	const query = `
		query ListUsersByDisplayName($filter: UserFilter!, $first: Int!) {
			users(filter: $filter, first: $first) {
				nodes {
					id
					name
					displayName
					email
					avatarUrl
					app
					active
					admin
					createdAt
				}
			}
		}
	`

	variables := map[string]interface{}{
		"filter": filter,
		"first":  limit,
	}

	var response struct {
		Users struct {
			Nodes []core.User `json:"nodes"`
		} `json:"users"`
	}

	err := tc.base.ExecuteRequest(query, variables, &response)
	if err != nil {
		return nil, fmt.Errorf("failed to list users by display name: %w", err)
	}

	return response.Users.Nodes, nil
}

// ListLabels lists all labels of a team
func (tc *Client) ListLabels(teamID string) ([]core.Label, error) {
	const query = `
		query GetTeamLabels($teamId: String!, $after: String) {
			team(id: $teamId) {
				labels(first: 100, after: $after) {
					nodes { id name color description parent { id name } }
					pageInfo { hasNextPage endCursor }
				}
			}
		}
	`
	var labels []core.Label
	variables := map[string]interface{}{"teamId": teamID}
	for {
		var response struct {
			Team *struct {
				Labels struct {
					Nodes    []core.Label `json:"nodes"`
					PageInfo pageInfo     `json:"pageInfo"`
				} `json:"labels"`
			} `json:"team"`
		}
		if err := tc.base.ExecuteRequest(query, variables, &response); err != nil {
			return nil, fmt.Errorf("failed to list labels: %w", err)
		}
		if response.Team == nil {
			return nil, fmt.Errorf("team not found")
		}
		labels = append(labels, response.Team.Labels.Nodes...)
		if !response.Team.Labels.PageInfo.HasNextPage {
			return labels, nil
		}
		variables["after"] = response.Team.Labels.PageInfo.EndCursor
	}
}

// CreateLabel creates a new label for a team
func (tc *Client) CreateLabel(input *core.CreateLabelInput) (*core.Label, error) {
	if input.Name == "" {
		return nil, fmt.Errorf("label name is required")
	}
	if input.TeamID == "" {
		return nil, fmt.Errorf("team ID is required")
	}

	const mutation = `
		mutation CreateLabel($input: IssueLabelCreateInput!) {
			issueLabelCreate(input: $input) {
				success
				issueLabel {
					id
					name
					color
					description
				}
			}
		}
	`

	inputMap := map[string]interface{}{
		"name":   input.Name,
		"teamId": input.TeamID,
	}
	if input.Color != "" {
		inputMap["color"] = input.Color
	}
	if input.Description != "" {
		inputMap["description"] = input.Description
	}
	if input.ParentID != "" {
		inputMap["parentId"] = input.ParentID
	}

	variables := map[string]interface{}{
		"input": inputMap,
	}

	var response struct {
		IssueLabelCreate struct {
			Success    bool       `json:"success"`
			IssueLabel core.Label `json:"issueLabel"`
		} `json:"issueLabelCreate"`
	}

	err := tc.base.ExecuteRequest(mutation, variables, &response)
	if err != nil {
		return nil, fmt.Errorf("failed to create label: %w", err)
	}

	if !response.IssueLabelCreate.Success {
		return nil, fmt.Errorf("label creation was not successful")
	}

	return &response.IssueLabelCreate.IssueLabel, nil
}

// UpdateLabel updates an existing label
func (tc *Client) UpdateLabel(labelID string, input *core.UpdateLabelInput) (*core.Label, error) {
	if labelID == "" {
		return nil, fmt.Errorf("label ID is required")
	}

	const mutation = `
		mutation UpdateLabel($id: String!, $input: IssueLabelUpdateInput!) {
			issueLabelUpdate(id: $id, input: $input) {
				success
				issueLabel {
					id
					name
					color
					description
				}
			}
		}
	`

	inputMap := make(map[string]interface{})
	if input.Name != nil {
		inputMap["name"] = *input.Name
	}
	if input.Color != nil {
		inputMap["color"] = *input.Color
	}
	if input.Description != nil {
		inputMap["description"] = *input.Description
	}
	if input.ParentID != nil {
		inputMap["parentId"] = *input.ParentID
	}

	if len(inputMap) == 0 {
		return nil, fmt.Errorf("at least one field must be provided for update")
	}

	variables := map[string]interface{}{
		"id":    labelID,
		"input": inputMap,
	}

	var response struct {
		IssueLabelUpdate struct {
			Success    bool       `json:"success"`
			IssueLabel core.Label `json:"issueLabel"`
		} `json:"issueLabelUpdate"`
	}

	err := tc.base.ExecuteRequest(mutation, variables, &response)
	if err != nil {
		return nil, fmt.Errorf("failed to update label: %w", err)
	}

	if !response.IssueLabelUpdate.Success {
		return nil, fmt.Errorf("label update was not successful")
	}

	return &response.IssueLabelUpdate.IssueLabel, nil
}

// DeleteLabel deletes a label by ID
func (tc *Client) DeleteLabel(labelID string) error {
	if labelID == "" {
		return fmt.Errorf("label ID is required")
	}

	const mutation = `
		mutation DeleteLabel($id: String!) {
			issueLabelDelete(id: $id) {
				success
			}
		}
	`

	variables := map[string]interface{}{
		"id": labelID,
	}

	var response struct {
		IssueLabelDelete struct {
			Success bool `json:"success"`
		} `json:"issueLabelDelete"`
	}

	err := tc.base.ExecuteRequest(mutation, variables, &response)
	if err != nil {
		return fmt.Errorf("failed to delete label: %w", err)
	}

	if !response.IssueLabelDelete.Success {
		return fmt.Errorf("label deletion was not successful")
	}

	return nil
}
