package service

import (
	"fmt"

	"github.com/joa23/linear-cli/internal/format"
	"github.com/joa23/linear-cli/pkg/linear/projects"
)

// ProjectService handles project-related operations
type ProjectService struct {
	client    ProjectClientOperations
	formatter *format.Formatter
}

// NewProjectService creates a new ProjectService
func NewProjectService(client ProjectClientOperations, formatter *format.Formatter) *ProjectService {
	return &ProjectService{
		client:    client,
		formatter: formatter,
	}
}

// Get retrieves a single project
func (s *ProjectService) Get(projectID string, verbosity format.Verbosity, outputType format.OutputType) (string, error) {
	project, err := s.client.ProjectClient().GetProject(projectID)
	if err != nil {
		return "", fmt.Errorf("failed to get project %s: %w", projectID, err)
	}

	return s.formatter.RenderProject(project, verbosity, outputType), nil
}

// ProjectFilters says which projects to list; empty fields match all
type ProjectFilters struct {
	Name   string // Part of the name
	TeamID string // Key, name or ID
	Mine   bool   // Only projects with issues that the logged-in user owns
	Limit  int
	After  string
}

// Search lists projects
func (s *ProjectService) Search(filters *ProjectFilters, verbosity format.Verbosity, outputType format.OutputType) (string, error) {
	query := projects.Query{Name: filters.Name, Limit: filters.Limit, After: filters.After}
	if filters.TeamID != "" {
		teamID, err := s.client.ResolveTeamIdentifier(filters.TeamID)
		if err != nil {
			return "", fmt.Errorf("failed to resolve team '%s': %w", filters.TeamID, err)
		}
		query.TeamID = teamID
	}
	if filters.Mine {
		viewer, err := s.client.TeamClient().GetViewer()
		if err != nil {
			return "", fmt.Errorf("failed to get current user: %w", err)
		}
		query.UserID = viewer.ID
	}
	page, err := s.client.ProjectClient().Find(query)
	if err != nil {
		return "", err
	}
	return s.formatter.RenderProjectList(page.Projects, verbosity, outputType, &format.Pagination{
		HasNextPage: page.HasNextPage,
		EndCursor:   page.EndCursor,
	}), nil
}

// CreateProjectInput represents input for creating a project
type CreateProjectInput struct {
	Name        string
	Description string
	TeamID      string
	State       string // planned, started, paused, completed, canceled
	LeadID      string // Project lead user ID
	StartDate   string // Start date YYYY-MM-DD
	EndDate     string // Target end date YYYY-MM-DD
}

// Create creates a new project
func (s *ProjectService) Create(input *CreateProjectInput) (string, error) {
	if input.Name == "" {
		return "", fmt.Errorf("name is required")
	}
	if input.TeamID == "" {
		return "", fmt.Errorf("teamId is required")
	}

	// Resolve team identifier
	teamID, err := s.client.ResolveTeamIdentifier(input.TeamID)
	if err != nil {
		return "", fmt.Errorf("failed to resolve team '%s': %w", input.TeamID, err)
	}

	if input.LeadID != "" { // before the project exists, so that an unknown name changes nothing
		lead, err := s.client.ResolveUserIdentifier(input.LeadID)
		if err != nil {
			return "", fmt.Errorf("failed to resolve lead '%s': %w", input.LeadID, err)
		}
		input.LeadID = lead.ID
	}

	project, err := s.client.CreateProject(input.Name, input.Description, teamID)
	if err != nil {
		return "", fmt.Errorf("failed to create project: %w", err)
	}

	details := projects.UpdateProjectInput{
		State:      optional(input.State),
		LeadID:     optional(input.LeadID),
		StartDate:  optional(input.StartDate),
		TargetDate: optional(input.EndDate),
	}
	if details != (projects.UpdateProjectInput{}) {
		id := project.ID
		if project, err = s.client.ProjectClient().UpdateProject(id, details); err != nil {
			return "", fmt.Errorf("the project was created (ID %s), so do not create it again, but its state, lead or dates are missing: %w", id, err)
		}
	}

	return s.formatter.RenderProject(project, format.VerbosityFull, format.OutputText), nil
}

// UpdateProjectInput represents input for updating a project
type UpdateProjectInput struct {
	Name        *string
	Description *string
	State       *string // planned, started, paused, completed, canceled
	LeadID      *string // Project lead user ID
	StartDate   *string // Start date YYYY-MM-DD
	EndDate     *string // Target end date YYYY-MM-DD
}

// Update updates an existing project
func (s *ProjectService) Update(projectID string, input *UpdateProjectInput) (string, error) {
	// Build Linear client input
	linearInput := projects.UpdateProjectInput{}

	if input.Name != nil {
		linearInput.Name = input.Name
	}
	if input.Description != nil {
		linearInput.Description = input.Description
	}
	if input.State != nil {
		linearInput.State = input.State
	}
	if input.LeadID != nil {
		// Resolve lead user identifier
		if *input.LeadID != "" {
			resolved, err := s.client.ResolveUserIdentifier(*input.LeadID)
			if err != nil {
				return "", fmt.Errorf("failed to resolve lead '%s': %w", *input.LeadID, err)
			}
			linearInput.LeadID = &resolved.ID
		} else {
			linearInput.LeadID = input.LeadID
		}
	}
	if input.StartDate != nil {
		linearInput.StartDate = input.StartDate
	}
	if input.EndDate != nil {
		linearInput.TargetDate = input.EndDate
	}

	// Update project
	project, err := s.client.ProjectClient().UpdateProject(projectID, linearInput)
	if err != nil {
		return "", fmt.Errorf("failed to update project: %w", err)
	}

	return s.formatter.RenderProject(project, format.VerbosityFull, format.OutputText), nil
}
