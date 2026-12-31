package service

import (
	"encoding/json"
	"fmt"

	"github.com/joa23/linear-cli/internal/format"
	"github.com/joa23/linear-cli/pkg/linear"
)

// TeamService handles team-related operations
type TeamService struct {
	client    *linear.Client
	formatter *format.Formatter
}

// NewTeamService creates a new TeamService
func NewTeamService(client *linear.Client, formatter *format.Formatter) *TeamService {
	return &TeamService{
		client:    client,
		formatter: formatter,
	}
}

// Get retrieves a single team
func (s *TeamService) Get(identifier string, verbosity format.Verbosity, outputType format.OutputType) (string, error) {
	// Try to resolve the identifier first
	teamID, err := s.client.ResolveTeamIdentifier(identifier)
	if err != nil {
		return "", fmt.Errorf("failed to resolve team '%s': %w", identifier, err)
	}

	team, err := s.client.Teams.GetTeam(teamID)
	if err != nil {
		return "", fmt.Errorf("failed to get team: %w", err)
	}

	return s.formatter.RenderTeam(team, verbosity, outputType), nil
}

// ListAll lists all teams
func (s *TeamService) ListAll(verbosity format.Verbosity, outputType format.OutputType) (string, error) {
	teams, err := s.client.GetTeams()
	if err != nil {
		return "", fmt.Errorf("failed to list teams: %w", err)
	}

	return s.formatter.RenderTeamList(teams, verbosity, outputType), nil
}

// GetLabels returns labels for a team
func (s *TeamService) GetLabels(identifier string, verbosity format.Verbosity, outputType format.OutputType) (string, error) {
	// Resolve team identifier
	teamID, err := s.client.ResolveTeamIdentifier(identifier)
	if err != nil {
		return "", fmt.Errorf("failed to resolve team '%s': %w", identifier, err)
	}

	labels, err := s.client.Teams.ListLabels(teamID)
	if err != nil {
		return "", fmt.Errorf("failed to list labels: %w", err)
	}

	if outputType.IsJSON() {
		return listAsJSON(labels)
	}
	if len(labels) == 0 {
		return "No labels found.", nil
	}

	// Format labels as simple list
	output := fmt.Sprintf("LABELS (%d)\n────────────────────────────────────────\n", len(labels))
	for _, label := range labels {
		output += fmt.Sprintf("  %s [%s]%s\n", label.Name, label.Color, labelGroup(label))
		if label.Description != "" {
			output += fmt.Sprintf("    %s\n", label.Description)
		}
	}

	return output, nil
}

// GetWorkflowStates returns workflow states
func (s *TeamService) GetWorkflowStates(identifier string, verbosity format.Verbosity, outputType format.OutputType) (string, error) {
	// Resolve team identifier
	teamID, err := s.client.ResolveTeamIdentifier(identifier)
	if err != nil {
		return "", fmt.Errorf("failed to resolve team '%s': %w", identifier, err)
	}

	states, err := s.client.GetWorkflowStates(teamID)
	if err != nil {
		return "", fmt.Errorf("failed to list workflow states: %w", err)
	}

	if outputType.IsJSON() {
		return listAsJSON(states)
	}
	if len(states) == 0 {
		return "No workflow states found.", nil
	}

	// Format states
	output := fmt.Sprintf("WORKFLOW STATES (%d)\n────────────────────────────────────────\n", len(states))
	for _, state := range states {
		output += fmt.Sprintf("  %s [%s] - %s\n", state.Name, state.Type, state.ID)
	}

	return output, nil
}

// listAsJSON returns a list as JSON; an empty one is [], never null
func listAsJSON[T any](items []T) (string, error) {
	if items == nil {
		items = []T{}
	}
	data, err := json.MarshalIndent(items, "", "  ")
	if err != nil {
		return "", fmt.Errorf("failed to marshal JSON: %w", err)
	}
	return string(data), nil
}
