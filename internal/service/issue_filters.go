package service

import (
	"fmt"

	"github.com/joa23/linear-cli/pkg/linear/core"
	"github.com/joa23/linear-cli/pkg/linear/workflows"
)

// defaultSearchLimit keeps results small unless the caller asks for more
const defaultSearchLimit = 10

// filterResolver turns the names in a search into Linear IDs
type filterResolver interface {
	userResolver
	labelResolver
	ResolveTeamIdentifier(keyOrName string) (string, error)
	ResolveProjectIdentifier(nameOrID, teamID string) (string, error)
	ResolveMilestoneIdentifier(nameOrID, projectID string) (string, error)
	ResolveCycleIdentifier(numberOrNameOrID, teamID string) (string, error)
	WorkflowClient() *workflows.Client
}

type labelResolver interface {
	ResolveLabelIdentifier(labelName, teamID string) (string, error)
}

// resolveIssueFilters converts user input into filters for the Linear API
func resolveIssueFilters(r filterResolver, in *SearchFilters) (*core.IssueSearchFilters, error) {
	out := &core.IssueSearchFilters{
		Limit:           in.Limit,
		After:           in.After,
		Priority:        in.Priority,
		SearchTerm:      in.SearchTerm,
		OrderBy:         in.OrderBy,
		CreatedAfter:    in.CreatedAfter,
		CreatedBefore:   in.CreatedBefore,
		CompletedAfter:  in.CompletedAfter,
		CompletedBefore: in.CompletedBefore,
	}
	if out.Limit <= 0 {
		out.Limit = defaultSearchLimit
	}

	var err error
	if in.TeamID != "" {
		if out.TeamID, err = r.ResolveTeamIdentifier(in.TeamID); err != nil {
			return nil, fmt.Errorf("failed to resolve team '%s': %w", in.TeamID, err)
		}
	}
	if in.ProjectID != "" { // works without a team: searches the whole workspace
		if out.ProjectID, err = r.ResolveProjectIdentifier(in.ProjectID, out.TeamID); err != nil {
			return nil, fmt.Errorf("failed to resolve project '%s': %w", in.ProjectID, err)
		}
	}
	if in.MilestoneID != "" {
		if out.MilestoneID, err = r.ResolveMilestoneIdentifier(in.MilestoneID, out.ProjectID); err != nil {
			return nil, fmt.Errorf("failed to resolve milestone '%s': %w", in.MilestoneID, err)
		}
	}
	if err := applyOwnershipFilter(r, in.AssigneeID, in.DelegateID, out); err != nil {
		return nil, err
	}
	if err := applyTeamFilters(r, in, out); err != nil {
		return nil, err
	}
	return out, nil
}

// applyTeamFilters resolves the names that exist only within a team
func applyTeamFilters(r filterResolver, in *SearchFilters, out *core.IssueSearchFilters) error {
	needsTeam := []struct {
		used bool
		name string
	}{
		{in.CycleID != "", "cycle"},
		{len(in.StateIDs) > 0, "state"},
		{len(in.LabelIDs) > 0 || len(in.ExcludeLabelIDs) > 0, "labels"},
	}
	for _, filter := range needsTeam {
		if filter.used && out.TeamID == "" {
			return fmt.Errorf("--team is required when filtering by %s", filter.name)
		}
	}

	var err error
	if in.CycleID != "" {
		if out.CycleID, err = r.ResolveCycleIdentifier(in.CycleID, out.TeamID); err != nil {
			return fmt.Errorf("failed to resolve cycle '%s': %w", in.CycleID, err)
		}
	}
	for _, name := range in.StateIDs {
		id, err := resolveState(r.WorkflowClient(), name, out.TeamID)
		if err != nil {
			return err
		}
		out.StateIDs = append(out.StateIDs, id)
	}
	if out.LabelIDs, err = resolveLabels(r, in.LabelIDs, out.TeamID); err != nil {
		return err
	}
	out.ExcludeLabelIDs, err = resolveLabels(r, in.ExcludeLabelIDs, out.TeamID)
	return err
}

// resolveState returns the ID of a workflow state, looked up by name
func resolveState(client *workflows.Client, name, teamID string) (string, error) {
	state, err := client.GetWorkflowStateByName(teamID, name)
	if err != nil {
		return "", fmt.Errorf("state '%s' not found in team workflow: %w", name, err)
	}
	if state == nil {
		return "", fmt.Errorf("state '%s' not found in team workflow", name)
	}
	return state.ID, nil
}

// resolveLabels returns the IDs of labels, looked up by name
func resolveLabels(r labelResolver, names []string, teamID string) ([]string, error) {
	var ids []string
	for _, name := range names {
		id, err := r.ResolveLabelIdentifier(name, teamID)
		if err != nil {
			return nil, fmt.Errorf("failed to resolve label '%s': %w", name, err)
		}
		ids = append(ids, id)
	}
	return ids, nil
}
