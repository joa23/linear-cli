package service

import (
	"fmt"

	"github.com/joa23/linear-cli/internal/format"
	"github.com/joa23/linear-cli/pkg/linear/milestones"
)

// MilestoneClientOperations is what MilestoneService needs from the client
type MilestoneClientOperations interface {
	ResolveTeamIdentifier(keyOrName string) (string, error)
	ResolveProjectIdentifier(nameOrID, teamID string) (string, error)
	ResolveMilestoneIdentifier(nameOrID, projectID string) (string, error)
	MilestoneClient() *milestones.Client
}

// MilestoneService reads and changes the milestones of projects
type MilestoneService struct {
	client    MilestoneClientOperations
	formatter *format.Formatter
}

// NewMilestoneService creates a MilestoneService
func NewMilestoneService(client MilestoneClientOperations, formatter *format.Formatter) *MilestoneService {
	return &MilestoneService{client: client, formatter: formatter}
}

// ProjectRef names a project. The team is optional; it tells apart projects
// with the same name.
type ProjectRef struct {
	Project string // Name or ID
	Team    string // Key, name or ID
}

type projectResolver interface {
	ResolveTeamIdentifier(keyOrName string) (string, error)
	ResolveProjectIdentifier(nameOrID, teamID string) (string, error)
}

// resolveProject returns the ID of a project
func resolveProject(r projectResolver, ref ProjectRef) (string, error) {
	if ref.Project == "" {
		return "", fmt.Errorf("a project is required: use --project, or set 'project' in .linear.yaml")
	}
	teamID := ""
	if ref.Team != "" {
		var err error
		if teamID, err = r.ResolveTeamIdentifier(ref.Team); err != nil {
			return "", fmt.Errorf("failed to resolve team '%s': %w", ref.Team, err)
		}
	}
	projectID, err := r.ResolveProjectIdentifier(ref.Project, teamID)
	if err != nil {
		return "", fmt.Errorf("failed to resolve project '%s': %w", ref.Project, err)
	}
	return projectID, nil
}

// find returns the ID of a milestone. Without a project it looks in all of them.
func (s *MilestoneService) find(nameOrID string, in ProjectRef) (string, error) {
	projectID := ""
	if in.Project != "" {
		var err error
		if projectID, err = resolveProject(s.client, in); err != nil {
			return "", err
		}
	}
	return s.client.ResolveMilestoneIdentifier(nameOrID, projectID)
}

// List lists the milestones of a project
func (s *MilestoneService) List(in ProjectRef, outputType format.OutputType) (string, error) {
	projectID, err := resolveProject(s.client, in)
	if err != nil {
		return "", err
	}
	found, err := s.client.MilestoneClient().Find(milestones.Query{ProjectID: projectID})
	if err != nil {
		return "", err
	}
	return s.formatter.RenderMilestoneList(found, outputType), nil
}

// Get shows one milestone
func (s *MilestoneService) Get(nameOrID string, in ProjectRef, outputType format.OutputType) (string, error) {
	id, err := s.find(nameOrID, in)
	if err != nil {
		return "", err
	}
	milestone, err := s.client.MilestoneClient().Get(id)
	if err != nil {
		return "", err
	}
	return s.formatter.RenderMilestone(milestone, outputType), nil
}

// Create adds a milestone to a project
func (s *MilestoneService) Create(in ProjectRef, fields milestones.Fields, outputType format.OutputType) (string, error) {
	projectID, err := resolveProject(s.client, in)
	if err != nil {
		return "", err
	}
	milestone, err := s.client.MilestoneClient().Create(projectID, fields)
	if err != nil {
		return "", err
	}
	return s.formatter.RenderMilestone(milestone, outputType), nil
}

// Update changes a milestone. The target date "none" clears it.
func (s *MilestoneService) Update(nameOrID string, in ProjectRef, fields milestones.Fields, outputType format.OutputType) (string, error) {
	id, err := s.find(nameOrID, in)
	if err != nil {
		return "", err
	}
	fields.TargetDate = noneToEmpty(fields.TargetDate)
	milestone, err := s.client.MilestoneClient().Update(id, fields)
	if err != nil {
		return "", err
	}
	return s.formatter.RenderMilestone(milestone, outputType), nil
}

// Delete removes a milestone. Its issues stay in the project.
func (s *MilestoneService) Delete(nameOrID string, in ProjectRef) error {
	id, err := s.find(nameOrID, in)
	if err != nil {
		return err
	}
	return s.client.MilestoneClient().Delete(id)
}
