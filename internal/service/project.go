package service

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/joa23/linear-cli/internal/format"
	"github.com/joa23/linear-cli/pkg/linear/core"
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
	Name     string   // Part of the name
	TeamID   string   // Key, name or ID
	Statuses []string // Names or types
	Mine     bool     // Only projects with issues that the logged-in user owns
	Limit    int
	After    string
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
	if len(filters.Statuses) > 0 {
		statuses, err := s.client.ProjectClient().ListStatuses()
		if err != nil {
			return "", err
		}
		for _, name := range filters.Statuses {
			matches, err := matchStatuses(statuses, name)
			if err != nil {
				return "", err
			}
			for _, status := range matches {
				query.StatusIDs = append(query.StatusIDs, status.ID)
			}
		}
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

// matchStatuses finds statuses by name, or else by type. Upper and lower case
// are the same.
func matchStatuses(statuses []core.ProjectStatus, name string) ([]core.ProjectStatus, error) {
	var byName, byType []core.ProjectStatus
	var known []string
	for _, status := range statuses {
		if strings.EqualFold(status.Name, name) {
			byName = append(byName, status)
		}
		if strings.EqualFold(status.Type, name) {
			byType = append(byType, status)
		}
		known = append(known, status.Name)
	}
	if len(byName) > 0 {
		return byName, nil
	}
	if len(byType) > 0 {
		return byType, nil
	}
	return nil, fmt.Errorf("project status '%s' not found; use one of: %s", name, strings.Join(known, ", "))
}

// statusID returns the one status that a name or type stands for
func (s *ProjectService) statusID(name string) (string, error) {
	statuses, err := s.client.ProjectClient().ListStatuses()
	if err != nil {
		return "", err
	}
	matches, err := matchStatuses(statuses, name)
	if err != nil {
		return "", err
	}
	if len(matches) > 1 {
		var names []string
		for _, status := range matches {
			names = append(names, status.Name)
		}
		return "", fmt.Errorf("'%s' can mean several project statuses; use one of: %s", name, strings.Join(names, ", "))
	}
	return matches[0].ID, nil
}

// maxProjectDescription is Linear's limit, in characters
const maxProjectDescription = 255

func checkProjectDescription(description string) error {
	if length := utf8.RuneCountInString(description); length > maxProjectDescription {
		return fmt.Errorf("the description has %d characters, but Linear allows %d; use --content for a longer text", length, maxProjectDescription)
	}
	return nil
}

// CreateProjectInput represents input for creating a project
type CreateProjectInput struct {
	Name        string
	Description string // Short text below the title
	Content     string // The project's document
	TeamID      string
	State       string // Status name or type
	LeadID      string // Name, email or ID
	StartDate   string // YYYY-MM-DD
	EndDate     string // YYYY-MM-DD
}

// Create creates a project. It resolves all names first, so that an unknown
// name changes nothing.
func (s *ProjectService) Create(input *CreateProjectInput) (string, error) {
	if input.Name == "" {
		return "", fmt.Errorf("name is required")
	}
	if input.TeamID == "" {
		return "", fmt.Errorf("teamId is required")
	}
	if err := checkProjectDescription(input.Description); err != nil {
		return "", err
	}
	project := projects.NewProject{
		Name:        input.Name,
		Description: input.Description,
		Content:     input.Content,
		StartDate:   input.StartDate,
		TargetDate:  input.EndDate,
	}
	var err error
	if project.TeamID, err = s.client.ResolveTeamIdentifier(input.TeamID); err != nil {
		return "", fmt.Errorf("failed to resolve team '%s': %w", input.TeamID, err)
	}
	if input.LeadID != "" {
		if project.LeadID, err = s.leadID(input.LeadID); err != nil {
			return "", err
		}
	}
	if input.State != "" {
		if project.StatusID, err = s.statusID(input.State); err != nil {
			return "", err
		}
	}

	created, err := s.client.ProjectClient().Create(project)
	if err != nil {
		return "", err
	}
	return s.formatter.RenderProject(created, format.VerbosityFull, format.OutputText), nil
}

func (s *ProjectService) leadID(name string) (string, error) {
	lead, err := s.client.ResolveUserIdentifier(name)
	if err != nil {
		return "", fmt.Errorf("failed to resolve lead '%s': %w", name, err)
	}
	return lead.ID, nil
}

// UpdateProjectInput has the fields to change; nil means "do not change"
type UpdateProjectInput struct {
	Name        *string
	Description *string // Short text below the title
	Content     *string // The project's document
	State       *string // Status name or type
	LeadID      *string // Name, email or ID
	StartDate   *string // YYYY-MM-DD
	EndDate     *string // YYYY-MM-DD
}

// Update updates an existing project
func (s *ProjectService) Update(projectID string, input *UpdateProjectInput) (string, error) {
	if input.Description != nil {
		if err := checkProjectDescription(*input.Description); err != nil {
			return "", err
		}
	}
	change := projects.UpdateProjectInput{
		Name:        input.Name,
		Description: input.Description,
		Content:     input.Content,
		StartDate:   input.StartDate,
		TargetDate:  input.EndDate,
	}
	if input.LeadID != nil {
		id, err := s.leadID(*input.LeadID)
		if err != nil {
			return "", err
		}
		change.LeadID = &id
	}
	if input.State != nil {
		id, err := s.statusID(*input.State)
		if err != nil {
			return "", err
		}
		change.StatusID = &id
	}

	project, err := s.client.ProjectClient().UpdateProject(projectID, change)
	if err != nil {
		return "", err
	}
	return s.formatter.RenderProject(project, format.VerbosityFull, format.OutputText), nil
}
