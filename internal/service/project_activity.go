package service

import (
	"fmt"
	"strings"

	"github.com/joa23/linear-cli/internal/format"
	"github.com/joa23/linear-cli/pkg/linear/core"
)

// This file has the links, status updates and comments of a project.

// ListLinks lists the links in a project's resources
func (s *ProjectService) ListLinks(in ProjectRef, outputType format.OutputType) (string, error) {
	projectID, err := resolveProject(s.client, in)
	if err != nil {
		return "", err
	}
	links, err := s.client.ProjectClient().ListLinks(projectID)
	if err != nil {
		return "", err
	}
	return s.formatter.RenderProjectLinks(links, outputType), nil
}

// AddLink adds a link to a project's resources. The label is the URL if empty.
func (s *ProjectService) AddLink(in ProjectRef, url, label string) (*core.ProjectLink, error) {
	projectID, err := resolveProject(s.client, in)
	if err != nil {
		return nil, err
	}
	if label == "" {
		label = url
	}
	return s.client.ProjectClient().AddLink(projectID, url, label)
}

// DeleteLink removes a link by its ID
func (s *ProjectService) DeleteLink(linkID string) error {
	return s.client.ProjectClient().DeleteLink(linkID)
}

// ListUpdates lists the status updates of a project, newest first
func (s *ProjectService) ListUpdates(in ProjectRef, limit int, after string, outputType format.OutputType) (string, error) {
	projectID, err := resolveProject(s.client, in)
	if err != nil {
		return "", err
	}
	page, err := s.client.ProjectClient().ListUpdates(projectID, limit, after)
	if err != nil {
		return "", err
	}
	return s.formatter.RenderProjectUpdates(page.Updates, outputType, &format.Pagination{
		HasNextPage: page.HasNextPage,
		EndCursor:   page.EndCursor,
	}), nil
}

// PostUpdate adds a status update to a project. The health may be empty.
func (s *ProjectService) PostUpdate(in ProjectRef, body, health string) (*core.ProjectUpdate, error) {
	health, err := parseHealth(health)
	if err != nil {
		return nil, err
	}
	projectID, err := resolveProject(s.client, in)
	if err != nil {
		return nil, err
	}
	return s.client.ProjectClient().PostUpdate(projectID, body, health)
}

// parseHealth accepts Linear's words in any spelling: onTrack, on-track, "On track"
func parseHealth(text string) (string, error) {
	if text == "" {
		return "", nil
	}
	plain := strings.NewReplacer("-", "", "_", "", " ", "").Replace(text)
	for _, health := range []string{"onTrack", "atRisk", "offTrack"} {
		if strings.EqualFold(plain, health) {
			return health, nil
		}
	}
	return "", fmt.Errorf("invalid health '%s': use on-track, at-risk or off-track", text)
}

// ListComments reads all comments of a project
func (s *ProjectService) ListComments(in ProjectRef) ([]core.Comment, error) {
	projectID, err := resolveProject(s.client, in)
	if err != nil {
		return nil, err
	}
	return s.client.CommentClient().GetProjectComments(projectID)
}

// AddComment adds a comment to a project
func (s *ProjectService) AddComment(in ProjectRef, body string) (*core.Comment, error) {
	projectID, err := resolveProject(s.client, in)
	if err != nil {
		return nil, err
	}
	return s.client.CommentClient().CreateProjectComment(projectID, body)
}
