package projects

import (
	"fmt"

	"github.com/joa23/linear-cli/pkg/linear/core"
)

const (
	linkFields   = ` id url label createdAt creator { id name } `
	updateFields = ` id body health url createdAt user { id name } `
)

// ListLinks lists the links in a project's resources, at most 250
func (pc *Client) ListLinks(projectID string) ([]core.ProjectLink, error) {
	if projectID == "" {
		return nil, &core.ValidationError{Field: "projectID", Message: "projectID cannot be empty"}
	}
	const query = `
		query ListProjectLinks($id: String!) {
			project(id: $id) { externalLinks(first: 250) { nodes {` + linkFields + `} } }
		}
	`
	var response struct {
		Project struct {
			ExternalLinks struct {
				Nodes []core.ProjectLink `json:"nodes"`
			} `json:"externalLinks"`
		} `json:"project"`
	}
	if err := pc.base.ExecuteRequest(query, map[string]interface{}{"id": projectID}, &response); err != nil {
		return nil, fmt.Errorf("failed to list project links: %w", err)
	}
	return response.Project.ExternalLinks.Nodes, nil
}

// AddLink adds a link to a project's resources
func (pc *Client) AddLink(projectID, url, label string) (*core.ProjectLink, error) {
	if projectID == "" {
		return nil, &core.ValidationError{Field: "projectID", Message: "projectID cannot be empty"}
	}
	if url == "" || label == "" {
		return nil, &core.ValidationError{Field: "link", Message: "a link needs a URL and a label"}
	}
	const mutation = `
		mutation AddProjectLink($input: EntityExternalLinkCreateInput!) {
			entityExternalLinkCreate(input: $input) { success entityExternalLink {` + linkFields + `} }
		}
	`
	var response struct {
		Result struct {
			Success bool             `json:"success"`
			Link    core.ProjectLink `json:"entityExternalLink"`
		} `json:"entityExternalLinkCreate"`
	}
	input := map[string]interface{}{"projectId": projectID, "url": url, "label": label}
	if err := pc.base.ExecuteRequest(mutation, map[string]interface{}{"input": input}, &response); err != nil {
		return nil, fmt.Errorf("failed to add project link: %w", err)
	}
	if !response.Result.Success {
		return nil, fmt.Errorf("adding the project link was not successful")
	}
	return &response.Result.Link, nil
}

// DeleteLink removes a link from a project's resources
func (pc *Client) DeleteLink(linkID string) error {
	if linkID == "" {
		return &core.ValidationError{Field: "linkID", Message: "linkID cannot be empty"}
	}
	const mutation = `mutation DeleteProjectLink($id: String!) { entityExternalLinkDelete(id: $id) { success } }`
	var response struct {
		Result struct {
			Success bool `json:"success"`
		} `json:"entityExternalLinkDelete"`
	}
	if err := pc.base.ExecuteRequest(mutation, map[string]interface{}{"id": linkID}, &response); err != nil {
		return fmt.Errorf("failed to delete project link: %w", err)
	}
	if !response.Result.Success {
		return fmt.Errorf("deleting the project link was not successful")
	}
	return nil
}

// UpdatePage is a part of a project's status updates
type UpdatePage struct {
	Updates     []core.ProjectUpdate
	HasNextPage bool
	EndCursor   string
}

// ListUpdates lists the status updates of a project, newest first
func (pc *Client) ListUpdates(projectID string, limit int, after string) (*UpdatePage, error) {
	if projectID == "" {
		return nil, &core.ValidationError{Field: "projectID", Message: "projectID cannot be empty"}
	}
	const query = `
		query ListProjectUpdates($id: String!, $first: Int, $after: String) {
			project(id: $id) {
				projectUpdates(first: $first, after: $after) {
					nodes {` + updateFields + `}
					pageInfo { hasNextPage endCursor }
				}
			}
		}
	`
	variables := map[string]interface{}{"id": projectID, "first": limit}
	if after != "" {
		variables["after"] = after
	}
	var response struct {
		Project struct {
			ProjectUpdates struct {
				Nodes    []core.ProjectUpdate `json:"nodes"`
				PageInfo core.PageInfo        `json:"pageInfo"`
			} `json:"projectUpdates"`
		} `json:"project"`
	}
	if err := pc.base.ExecuteRequest(query, variables, &response); err != nil {
		return nil, fmt.Errorf("failed to list project updates: %w", err)
	}
	found := response.Project.ProjectUpdates
	return &UpdatePage{Updates: found.Nodes, HasNextPage: found.PageInfo.HasNextPage, EndCursor: found.PageInfo.EndCursor}, nil
}

// PostUpdate adds a status update to a project. The health is onTrack, atRisk
// or offTrack; if it is empty, Linear chooses it.
func (pc *Client) PostUpdate(projectID, body, health string) (*core.ProjectUpdate, error) {
	if projectID == "" {
		return nil, &core.ValidationError{Field: "projectID", Message: "projectID cannot be empty"}
	}
	if body == "" {
		return nil, &core.ValidationError{Field: "body", Message: "body cannot be empty"}
	}
	input := map[string]interface{}{"projectId": projectID, "body": body}
	if health != "" {
		input["health"] = health
	}
	const mutation = `
		mutation PostProjectUpdate($input: ProjectUpdateCreateInput!) {
			projectUpdateCreate(input: $input) { success projectUpdate {` + updateFields + `} }
		}
	`
	var response struct {
		Result struct {
			Success bool               `json:"success"`
			Update  core.ProjectUpdate `json:"projectUpdate"`
		} `json:"projectUpdateCreate"`
	}
	if err := pc.base.ExecuteRequest(mutation, map[string]interface{}{"input": input}, &response); err != nil {
		return nil, fmt.Errorf("failed to post project update: %w", err)
	}
	if !response.Result.Success {
		return nil, fmt.Errorf("posting the project update was not successful")
	}
	return &response.Result.Update, nil
}
