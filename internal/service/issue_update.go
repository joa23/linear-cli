package service

import (
	"fmt"
	"sort"
	"strings"

	"github.com/joa23/linear-cli/internal/format"
	"github.com/joa23/linear-cli/pkg/linear/core"
	"github.com/joa23/linear-cli/pkg/linear/identifiers"
)

// UpdateIssueInput represents input for updating an issue
type UpdateIssueInput struct {
	Title          *string
	Description    *string
	StateID        *string
	AssigneeID     *string // Person who owns the issue; "none" clears it
	DelegateID     *string // Agent who works on the issue; "none" clears it
	ProjectID      *string // "none" clears it
	MilestoneID    *string // "none" clears it
	ParentID       *string // "none" clears it
	TeamID         *string // Moves the issue to this team
	CycleID        *string // "none" clears it
	Priority       *int
	Estimate       *float64
	DueDate        *string  // "none" clears it
	LabelIDs       []string // Replace mode: replaces all labels; only "none" removes all
	AddLabelIDs    []string // Additive mode: labels to add (names, resolved later)
	RemoveLabelIDs []string // Subtractive mode: labels to remove (names, resolved later)
	DependsOn      []string // Issue identifiers this issue depends on (stored in metadata)
	BlockedBy      []string // Issue identifiers that block this issue (stored in metadata)
}

// Update updates an existing issue
func (s *IssueService) Update(identifier string, input *UpdateIssueInput) (string, error) {
	issue, err := s.client.GetIssue(identifier)
	if err != nil {
		return "", fmt.Errorf("failed to get issue %s: %w", identifier, err)
	}
	change, err := s.resolveUpdate(issue, input)
	if err != nil {
		return "", err
	}

	updated := issue
	if hasServiceFieldsToUpdate(change) {
		if updated, err = s.client.UpdateIssue(issue.ID, change); err != nil {
			return "", err
		}
	}
	if err := s.addBlockers(issue.Identifier, input.DependsOn, input.BlockedBy); err != nil {
		return "", err
	}
	return s.formatter.RenderIssue(updated, format.VerbosityFull, format.OutputText), nil
}

// isNoneOrEmpty reports whether a value stands for "no value"
func isNoneOrEmpty(value string) bool {
	return value == "" || strings.EqualFold(value, "none")
}

// noneToEmpty turns "none" into an empty value, which clears the field
func noneToEmpty(value *string) *string {
	if value != nil && isNoneOrEmpty(*value) {
		return new(string)
	}
	return value
}

// resolveUpdate turns the names in the input into a change for the Linear API.
// States and projects belong to the issue's current team; cycles and labels
// belong to the team the issue moves to, if it moves.
func (s *IssueService) resolveUpdate(issue *core.Issue, input *UpdateIssueInput) (core.UpdateIssueInput, error) {
	change := core.UpdateIssueInput{
		Title:       input.Title,
		Description: input.Description,
		Priority:    input.Priority,
		Estimate:    input.Estimate,
		DueDate:     noneToEmpty(input.DueDate),
		ParentID:    noneToEmpty(input.ParentID),
	}

	ownership, err := resolveOwnership(s.client, input.AssigneeID, input.DelegateID, issue.Assignee != nil)
	if err != nil {
		return change, err
	}
	change.AssigneeID, change.DelegateID = ownership.assigneeID, ownership.delegateID

	if input.TeamID != nil {
		teamID, err := s.client.ResolveTeamIdentifier(*input.TeamID)
		if err != nil {
			return change, fmt.Errorf("failed to resolve team '%s': %w", *input.TeamID, err)
		}
		change.TeamID = &teamID
	}
	if input.ProjectID != nil && isNoneOrEmpty(*input.ProjectID) {
		change.ProjectID = new(string)
	}
	if input.CycleID != nil && isNoneOrEmpty(*input.CycleID) {
		change.CycleID = new(string)
	}
	if input.StateID != nil || input.ProjectID != nil && change.ProjectID == nil {
		if err := s.resolveCurrentTeamFields(issue, input, &change); err != nil {
			return change, err
		}
	}
	if input.MilestoneID != nil {
		if change.MilestoneID, err = s.resolveNewMilestone(issue, *input.MilestoneID, change.ProjectID); err != nil {
			return change, err
		}
	}
	if input.CycleID != nil && change.CycleID == nil || input.changesLabels() {
		if err := s.resolveNewTeamFields(issue, input, &change); err != nil {
			return change, err
		}
	}
	return change, nil
}

// resolveCurrentTeamFields resolves the state and project in the issue's team
func (s *IssueService) resolveCurrentTeamFields(issue *core.Issue, input *UpdateIssueInput, change *core.UpdateIssueInput) error {
	teamID, err := s.teamOf(issue)
	if err != nil {
		return err
	}
	if input.StateID != nil {
		stateID, err := resolveState(s.client.WorkflowClient(), *input.StateID, teamID)
		if err != nil {
			return fmt.Errorf("could not resolve state '%s': %w\n\nRun 'linear onboard' to see valid states for your teams", *input.StateID, err)
		}
		change.StateID = &stateID
	}
	if input.ProjectID != nil && change.ProjectID == nil {
		projectID, err := s.client.ResolveProjectIdentifier(*input.ProjectID, teamID)
		if err != nil {
			return fmt.Errorf("failed to resolve project '%s': %w", *input.ProjectID, err)
		}
		change.ProjectID = &projectID
	}
	return nil
}

// resolveMilestone returns the ID of a milestone in a project
func resolveMilestone(client IssueClientOperations, name, projectID string) (string, error) {
	if projectID == "" {
		return "", fmt.Errorf("the issue has no project, so it cannot have the milestone '%s': add --project", name)
	}
	id, err := client.ResolveMilestoneIdentifier(name, projectID)
	if err != nil {
		return "", fmt.Errorf("failed to resolve milestone '%s': %w", name, err)
	}
	return id, nil
}

// resolveNewMilestone looks in the project that the issue has after the update
func (s *IssueService) resolveNewMilestone(issue *core.Issue, name string, newProjectID *string) (*string, error) {
	if isNoneOrEmpty(name) {
		return new(string), nil
	}
	projectID := ""
	if newProjectID != nil {
		projectID = *newProjectID
	} else if issue.Project != nil {
		projectID = issue.Project.ID
	}
	id, err := resolveMilestone(s.client, name, projectID)
	return &id, err
}

// resolveNewTeamFields resolves the cycle and labels in the team the issue
// will be in after the update
func (s *IssueService) resolveNewTeamFields(issue *core.Issue, input *UpdateIssueInput, change *core.UpdateIssueInput) error {
	var teamID string
	var err error
	if change.TeamID != nil {
		teamID = *change.TeamID
	} else if teamID, err = s.teamOf(issue); err != nil {
		return err
	}

	if input.CycleID != nil && change.CycleID == nil {
		cycleID, err := s.client.ResolveCycleIdentifier(*input.CycleID, teamID)
		if err != nil {
			return fmt.Errorf("failed to resolve cycle '%s': %w", *input.CycleID, err)
		}
		change.CycleID = &cycleID
	}
	if input.changesLabels() {
		if change.LabelIDs, err = s.resolveLabelChange(issue, input, teamID); err != nil {
			return err
		}
	}
	return nil
}

func (in *UpdateIssueInput) changesLabels() bool {
	return len(in.LabelIDs) > 0 || len(in.AddLabelIDs) > 0 || len(in.RemoveLabelIDs) > 0
}

// resolveLabelChange returns all labels the issue has after the update. The
// result is never nil: an empty list removes the last label.
func (s *IssueService) resolveLabelChange(issue *core.Issue, input *UpdateIssueInput, teamID string) ([]string, error) {
	if len(input.LabelIDs) == 1 && isNoneOrEmpty(input.LabelIDs[0]) {
		return []string{}, nil
	}
	if len(input.LabelIDs) > 0 {
		return resolveLabels(s.client, input.LabelIDs, teamID)
	}

	add, err := resolveLabels(s.client, input.AddLabelIDs, teamID)
	if err != nil {
		return nil, err
	}
	remove, err := resolveLabels(s.client, input.RemoveLabelIDs, teamID)
	if err != nil {
		return nil, err
	}

	labels := make(map[string]bool)
	if issue.Labels != nil {
		for _, label := range issue.Labels.Nodes {
			labels[label.ID] = true
		}
	}
	for _, id := range add {
		labels[id] = true
	}
	for _, id := range remove {
		delete(labels, id)
	}

	result := make([]string, 0, len(labels))
	for id := range labels {
		result = append(result, id)
	}
	sort.Strings(result)
	return result, nil
}

// teamOf returns the ID of the team that an issue is in, from its identifier
func (s *IssueService) teamOf(issue *core.Issue) (string, error) {
	key, _, err := identifiers.ParseIssueIdentifier(issue.Identifier)
	if err != nil {
		return "", fmt.Errorf("invalid issue identifier '%s': %w", issue.Identifier, err)
	}
	teamID, err := s.client.ResolveTeamIdentifier(key)
	if err != nil {
		return "", fmt.Errorf("could not resolve team '%s': %w", key, err)
	}
	return teamID, nil
}

// addBlockers records which issues must be done before this one. Both lists
// mean the same to Linear; they differ only in the flag the user typed.
func (s *IssueService) addBlockers(identifier string, dependsOn, blockedBy []string) error {
	for _, blocker := range append(append([]string{}, dependsOn...), blockedBy...) {
		if err := s.client.CreateRelation(blocker, identifier, core.RelationBlocks); err != nil {
			return fmt.Errorf("failed to record that %s blocks %s: %w", blocker, identifier, err)
		}
	}
	return nil
}

// hasServiceFieldsToUpdate checks if the UpdateIssueInput has any fields that
// require a GraphQL UpdateIssue call (excludes relation-only operations).
func hasServiceFieldsToUpdate(input core.UpdateIssueInput) bool {
	return input.Title != nil ||
		input.Description != nil ||
		input.Priority != nil ||
		input.Estimate != nil ||
		input.DueDate != nil ||
		input.StateID != nil ||
		input.AssigneeID != nil ||
		input.DelegateID != nil ||
		input.ProjectID != nil ||
		input.MilestoneID != nil ||
		input.ParentID != nil ||
		input.TeamID != nil ||
		input.CycleID != nil ||
		input.LabelIDs != nil
}
