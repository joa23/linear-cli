package projects

import (
	"fmt"
	"strings"

	"github.com/joa23/linear-cli/pkg/linear/core"
	"github.com/joa23/linear-cli/pkg/linear/guidance"
	"github.com/joa23/linear-cli/pkg/linear/metadata"
)

// ProjectClient handles all project-related operations for the Linear API.
// It uses the shared BaseClient for HTTP communication and focuses on
// project management functionality.
type Client struct {
	base *core.BaseClient
}

// NewProjectClient creates a new project client with the provided base client
func NewClient(base *core.BaseClient) *Client {
	return &Client{base: base}
}

const projectFields = ` id name description content state createdAt updatedAt `

// finishProject moves metadata out of the content. Older projects have it in
// the description.
func finishProject(project *core.Project) {
	if project.Content != "" {
		project.Metadata = metadata.Split(&project.Content)
		return
	}
	project.Metadata = metadata.Split(&project.Description)
}

// listProjects lists projects that match a ProjectFilter; nil matches all
func (pc *Client) listProjects(filter map[string]interface{}, limit int) ([]core.Project, error) {
	if limit <= 0 {
		limit = 50
	}
	const query = `
		query ListProjects($first: Int, $filter: ProjectFilter) {
			projects(first: $first, filter: $filter) { nodes {` + projectFields + `} }
		}
	`
	variables := map[string]interface{}{"first": limit}
	if len(filter) > 0 {
		variables["filter"] = filter
	}
	var response struct {
		Projects struct {
			Nodes []core.Project `json:"nodes"`
		} `json:"projects"`
	}
	if err := pc.base.ExecuteRequest(query, variables, &response); err != nil {
		return nil, fmt.Errorf("failed to list projects: %w", err)
	}
	for i := range response.Projects.Nodes {
		finishProject(&response.Projects.Nodes[i])
	}
	return response.Projects.Nodes, nil
}

// CreateProject creates a new project in Linear
// Why: Projects are containers for organizing related issues. This method
// enables project creation with proper team assignment.
func (pc *Client) CreateProject(name, description, teamID string) (*core.Project, error) {
	// Validate required inputs
	// Why: Name and teamID are mandatory for project creation. Early
	// validation provides clearer error messages than API errors.
	if name == "" {
		return nil, &core.ValidationError{Field: "name", Message: "name cannot be empty"}
	}
	if teamID == "" {
		return nil, &core.ValidationError{Field: "teamID", Message: "teamID cannot be empty"}
	}

	const mutation = `
		mutation CreateProject($input: ProjectCreateInput!) {
			projectCreate(input: $input) {
				success
				project {
					id
					name
					description
					state
					createdAt
					updatedAt
					issues {
						nodes {
							id
							identifier
							title
						}
					}
				}
			}
		}
	`

	// Build the input object
	// Why: Linear's API expects specific fields. We conditionally include
	// description only if provided to avoid sending empty strings.
	// Note: Linear API requires teamIds (plural, array) not teamId (singular).
	input := map[string]interface{}{
		"name":    name,
		"teamIds": []string{teamID},
	}
	if description != "" {
		input["description"] = description
	}

	variables := map[string]interface{}{
		"input": input,
	}

	var response struct {
		ProjectCreate struct {
			Success bool         `json:"success"`
			Project core.Project `json:"project"`
		} `json:"projectCreate"`
	}

	err := pc.base.ExecuteRequest(mutation, variables, &response)
	if err != nil {
		return nil, fmt.Errorf("failed to create project: %w", err)
	}

	if !response.ProjectCreate.Success {
		return nil, fmt.Errorf("project creation was not successful")
	}

	finishProject(&response.ProjectCreate.Project)
	return &response.ProjectCreate.Project, nil
}

// GetProject retrieves a single project by ID
// Why: This is the primary method for fetching detailed project information
// including associated issues and metadata.
func (pc *Client) GetProject(projectID string) (*core.Project, error) {
	// Validate input
	// Why: Empty project ID would cause the query to fail with unclear
	// GraphQL errors. Early validation improves error clarity.
	if projectID == "" {
		return nil, &core.ValidationError{Field: "projectID", Message: "projectID cannot be empty"}
	}

	const query = `
		query GetProject($id: String!) {
			project(id: $id) {
				id
				name
				description
				content
				state
				createdAt
				updatedAt
				issues {
					nodes {
						id
						identifier
						title
						state {
							id
							name
						}
						assignee {
							id
							name
							email
						}
					}
				}
			}
		}
	`

	variables := map[string]interface{}{
		"id": projectID,
	}

	var response struct {
		Project core.Project `json:"project"`
	}

	err := pc.base.ExecuteRequest(query, variables, &response)
	if err != nil {
		// Check if this is a "not found" error and provide helpful guidance
		if strings.Contains(err.Error(), "Entity not found") || strings.Contains(err.Error(), "Project") {
			return nil, &guidance.ErrorWithGuidance{
				Operation: "Get project",
				Reason:    fmt.Sprintf("project with ID '%s' not found", projectID),
				Guidance: []string{
					"Verify the project ID is correct (Linear uses UUID format)",
					"Check if you have access to this project",
					"The project may have been deleted or archived",
					"Use project discovery tools to find valid project IDs",
				},
				Tools: []string{
					"linear_list_projects(filter='all') - List all projects to find the correct one",
					"linear_list_projects(filter='user') - List projects with your assigned issues",
					"linear_search_issues() - Find issues and get project IDs from them",
				},
				Example: fmt.Sprintf(`// Find projects first:
projects = linear_list_projects(filter="all")
// Look for your project by name, then use its ID:
correctProject = projects.find(p => p.name.includes("Your Project Name"))
linear_get_project(correctProject.id)`),
				OriginalErr: err,
			}
		}
		return nil, guidance.EnhanceGenericError("get project", err)
	}

	// Check if project was found
	if response.Project.ID == "" {
		return nil, &core.NotFoundError{
			ResourceType: "project",
			ResourceID:   projectID,
		}
	}

	finishProject(&response.Project)
	return &response.Project, nil
}

// ListAllProjects retrieves all projects in the workspace
// Why: Users need to discover available projects. This method provides
// a complete list with optional limiting for performance.
func (pc *Client) ListAllProjects(limit int) ([]core.Project, error) {
	return pc.SearchProjects("", limit)
}

// SearchProjects lists projects whose name contains a text, ignoring upper and
// lower case. An empty text matches all projects.
func (pc *Client) SearchProjects(name string, limit int) ([]core.Project, error) {
	return pc.FindProjects(name, "", limit)
}

// FindProjects is SearchProjects for one team. An empty team ID means all teams.
func (pc *Client) FindProjects(name, teamID string, limit int) ([]core.Project, error) {
	filter := make(map[string]interface{})
	if name != "" {
		filter["name"] = map[string]interface{}{"containsIgnoreCase": name}
	}
	if teamID != "" {
		team := map[string]interface{}{"id": map[string]interface{}{"eq": teamID}}
		filter["accessibleTeams"] = map[string]interface{}{"some": team}
	}
	return pc.listProjects(filter, limit)
}

// ListByTeam lists the projects of a team
func (pc *Client) ListByTeam(teamID string, limit int) ([]core.Project, error) {
	if teamID == "" {
		return nil, &core.ValidationError{Field: "teamID", Message: "teamID cannot be empty"}
	}
	if limit <= 0 {
		limit = 50
	}
	const query = `
		query ListProjectsByTeam($teamId: String!, $first: Int) {
			team(id: $teamId) { projects(first: $first) { nodes {` + projectFields + `} } }
		}
	`
	var response struct {
		Team struct {
			Projects struct {
				Nodes []core.Project `json:"nodes"`
			} `json:"projects"`
		} `json:"team"`
	}
	if err := pc.base.ExecuteRequest(query, map[string]interface{}{"teamId": teamID, "first": limit}, &response); err != nil {
		return nil, fmt.Errorf("failed to list projects by team: %w", err)
	}
	projects := response.Team.Projects.Nodes
	for i := range projects {
		finishProject(&projects[i])
	}
	return projects, nil
}

// ListUserProjects lists projects with issues that the user owns
func (pc *Client) ListUserProjects(userID string, limit int) ([]core.Project, error) {
	if userID == "" {
		return nil, &core.ValidationError{Field: "userID", Message: "userID cannot be empty"}
	}
	owned := map[string]interface{}{"assignee": map[string]interface{}{"id": map[string]interface{}{"eq": userID}}}
	return pc.listProjects(map[string]interface{}{"issues": map[string]interface{}{"some": owned}}, limit)
}

// UpdateProjectInput represents the input for updating a project
type UpdateProjectInput struct {
	Name        *string `json:"name,omitempty"`
	Description *string `json:"description,omitempty"`
	Content     *string `json:"content,omitempty"`
	State       *string `json:"state,omitempty"`
	LeadID      *string `json:"leadId,omitempty"`
	StartDate   *string `json:"startDate,omitempty"`
	TargetDate  *string `json:"targetDate,omitempty"`
}

// UpdateProject changes the given fields and leaves the others as they are
func (pc *Client) UpdateProject(projectID string, input UpdateProjectInput) (*core.Project, error) {
	fields := make(map[string]interface{})
	for field, value := range map[string]*string{
		"name":        input.Name,
		"description": input.Description,
		"content":     input.Content,
		"state":       input.State,
		"leadId":      input.LeadID,
		"startDate":   input.StartDate,
		"targetDate":  input.TargetDate,
	} {
		if value != nil {
			fields[field] = *value
		}
	}
	if len(fields) == 0 {
		return nil, &core.ValidationError{Field: "input", Message: "at least one field must be provided"}
	}
	return pc.changeProject(projectID, fields)
}

// changeProject sends a ProjectUpdateInput and returns the changed project
func (pc *Client) changeProject(projectID string, input map[string]interface{}) (*core.Project, error) {
	if projectID == "" {
		return nil, &core.ValidationError{Field: "projectID", Message: "projectID cannot be empty"}
	}
	const mutation = `
		mutation UpdateProject($projectId: String!, $input: ProjectUpdateInput!) {
			projectUpdate(id: $projectId, input: $input) { success project {` + projectFields + `} }
		}
	`
	var response struct {
		ProjectUpdate struct {
			Success bool         `json:"success"`
			Project core.Project `json:"project"`
		} `json:"projectUpdate"`
	}
	if err := pc.base.ExecuteRequest(mutation, map[string]interface{}{"projectId": projectID, "input": input}, &response); err != nil {
		return nil, fmt.Errorf("failed to update project: %w", err)
	}
	if !response.ProjectUpdate.Success {
		return nil, fmt.Errorf("project update was not successful")
	}
	finishProject(&response.ProjectUpdate.Project)
	return &response.ProjectUpdate.Project, nil
}

// UpdateProjectState moves a project to another state
func (pc *Client) UpdateProjectState(projectID, state string) error {
	if state == "" {
		return &core.ValidationError{Field: "state", Message: "state cannot be empty"}
	}
	_, err := pc.changeProject(projectID, map[string]interface{}{"state": state})
	return err
}

// UpdateProjectDescription replaces the content and keeps the metadata in it.
// Linear limits a project's description to 255 characters, but not its content.
func (pc *Client) UpdateProjectDescription(projectID, newContent string) error {
	project, err := pc.GetProject(projectID)
	if err != nil {
		return fmt.Errorf("failed to get current project: %w", err)
	}
	project.Content = newContent
	return pc.saveMetadata(projectID, project)
}

// UpdateProjectMetadataKey sets one metadata value and keeps the others
func (pc *Client) UpdateProjectMetadataKey(projectID, key string, value interface{}) error {
	if key == "" {
		return &core.ValidationError{Field: "key", Message: "key cannot be empty"}
	}
	project, err := pc.GetProject(projectID)
	if err != nil {
		return fmt.Errorf("failed to get current project: %w", err)
	}
	if project.Content == "" {
		project.Content = " " // Linear may refuse to change empty content
	}
	if project.Metadata == nil {
		project.Metadata = make(map[string]interface{})
	}
	project.Metadata[key] = value
	return pc.saveMetadata(projectID, project)
}

// RemoveProjectMetadataKey removes one metadata value and keeps the others
func (pc *Client) RemoveProjectMetadataKey(projectID, key string) error {
	if key == "" {
		return &core.ValidationError{Field: "key", Message: "key cannot be empty"}
	}
	project, err := pc.GetProject(projectID)
	if err != nil {
		return fmt.Errorf("failed to get current project: %w", err)
	}
	if _, exists := project.Metadata[key]; !exists {
		return nil
	}
	delete(project.Metadata, key)
	return pc.saveMetadata(projectID, project)
}

// saveMetadata writes a project's content together with its metadata
func (pc *Client) saveMetadata(projectID string, project *core.Project) error {
	_, err := pc.changeProject(projectID, map[string]interface{}{"content": metadata.Join(project.Content, project.Metadata)})
	return err
}
