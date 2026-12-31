// Package milestones reads and writes the milestones of Linear projects.
package milestones

import (
	"fmt"

	"github.com/joa23/linear-cli/pkg/linear/core"
)

// Client reads and writes project milestones
type Client struct {
	base *core.BaseClient
}

// NewClient creates a milestone client that sends its requests through base
func NewClient(base *core.BaseClient) *Client {
	return &Client{base: base}
}

const milestoneFields = ` id name description targetDate status progress project { id name } `

// Query says which milestones to find; empty fields match all
type Query struct {
	ProjectID string
	Name      string // Part of the name, ignoring upper and lower case
}

// Find lists milestones, at most 250
func (c *Client) Find(q Query) ([]core.ProjectMilestone, error) {
	filter := make(map[string]interface{})
	if q.ProjectID != "" {
		filter["project"] = map[string]interface{}{"id": map[string]interface{}{"eq": q.ProjectID}}
	}
	if q.Name != "" {
		filter["name"] = map[string]interface{}{"containsIgnoreCase": q.Name}
	}
	const query = `
		query ListMilestones($filter: ProjectMilestoneFilter) {
			projectMilestones(first: 250, filter: $filter) { nodes {` + milestoneFields + `} }
		}
	`
	var response struct {
		ProjectMilestones struct {
			Nodes []core.ProjectMilestone `json:"nodes"`
		} `json:"projectMilestones"`
	}
	if err := c.base.ExecuteRequest(query, map[string]interface{}{"filter": filter}, &response); err != nil {
		return nil, fmt.Errorf("failed to list milestones: %w", err)
	}
	return response.ProjectMilestones.Nodes, nil
}

// Get reads one milestone
func (c *Client) Get(id string) (*core.ProjectMilestone, error) {
	if id == "" {
		return nil, &core.ValidationError{Field: "id", Message: "id cannot be empty"}
	}
	const query = `query GetMilestone($id: String!) { projectMilestone(id: $id) {` + milestoneFields + `} }`
	var response struct {
		ProjectMilestone core.ProjectMilestone `json:"projectMilestone"`
	}
	if err := c.base.ExecuteRequest(query, map[string]interface{}{"id": id}, &response); err != nil {
		return nil, fmt.Errorf("failed to get milestone: %w", err)
	}
	if response.ProjectMilestone.ID == "" {
		return nil, &core.NotFoundError{ResourceType: "milestone", ResourceID: id}
	}
	return &response.ProjectMilestone, nil
}

// Fields are the values of a milestone. nil means "do not set"; an empty
// target date clears it.
type Fields struct {
	Name        *string
	Description *string
	TargetDate  *string // YYYY-MM-DD
}

func (f Fields) input() map[string]interface{} {
	input := make(map[string]interface{})
	if f.Name != nil {
		input["name"] = *f.Name
	}
	if f.Description != nil {
		input["description"] = *f.Description
	}
	if f.TargetDate != nil {
		input["targetDate"] = nil
		if *f.TargetDate != "" {
			input["targetDate"] = *f.TargetDate
		}
	}
	return input
}

type changed struct {
	Success          bool                  `json:"success"`
	ProjectMilestone core.ProjectMilestone `json:"projectMilestone"`
}

// Create adds a milestone to a project. The name is required.
func (c *Client) Create(projectID string, fields Fields) (*core.ProjectMilestone, error) {
	if projectID == "" {
		return nil, &core.ValidationError{Field: "projectID", Message: "projectID cannot be empty"}
	}
	if fields.Name == nil || *fields.Name == "" {
		return nil, &core.ValidationError{Field: "name", Message: "name cannot be empty"}
	}
	input := fields.input()
	input["projectId"] = projectID
	const mutation = `
		mutation CreateMilestone($input: ProjectMilestoneCreateInput!) {
			projectMilestoneCreate(input: $input) { success projectMilestone {` + milestoneFields + `} }
		}
	`
	var response struct {
		Result changed `json:"projectMilestoneCreate"`
	}
	if err := c.base.ExecuteRequest(mutation, map[string]interface{}{"input": input}, &response); err != nil {
		return nil, fmt.Errorf("failed to create milestone: %w", err)
	}
	if !response.Result.Success {
		return nil, fmt.Errorf("milestone creation was not successful")
	}
	return &response.Result.ProjectMilestone, nil
}

// Update changes the given fields and leaves the others as they are
func (c *Client) Update(id string, fields Fields) (*core.ProjectMilestone, error) {
	if id == "" {
		return nil, &core.ValidationError{Field: "id", Message: "id cannot be empty"}
	}
	input := fields.input()
	if len(input) == 0 {
		return nil, &core.ValidationError{Field: "fields", Message: "at least one field must be provided"}
	}
	const mutation = `
		mutation UpdateMilestone($id: String!, $input: ProjectMilestoneUpdateInput!) {
			projectMilestoneUpdate(id: $id, input: $input) { success projectMilestone {` + milestoneFields + `} }
		}
	`
	var response struct {
		Result changed `json:"projectMilestoneUpdate"`
	}
	if err := c.base.ExecuteRequest(mutation, map[string]interface{}{"id": id, "input": input}, &response); err != nil {
		return nil, fmt.Errorf("failed to update milestone: %w", err)
	}
	if !response.Result.Success {
		return nil, fmt.Errorf("milestone update was not successful")
	}
	return &response.Result.ProjectMilestone, nil
}

// Delete removes a milestone. Its issues stay in the project.
func (c *Client) Delete(id string) error {
	if id == "" {
		return &core.ValidationError{Field: "id", Message: "id cannot be empty"}
	}
	const mutation = `mutation DeleteMilestone($id: String!) { projectMilestoneDelete(id: $id) { success } }`
	var response struct {
		Result struct {
			Success bool `json:"success"`
		} `json:"projectMilestoneDelete"`
	}
	if err := c.base.ExecuteRequest(mutation, map[string]interface{}{"id": id}, &response); err != nil {
		return fmt.Errorf("failed to delete milestone: %w", err)
	}
	if !response.Result.Success {
		return fmt.Errorf("milestone deletion was not successful")
	}
	return nil
}
