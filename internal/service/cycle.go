package service

import (
	"fmt"

	"github.com/joa23/linear-cli/internal/format"
	"github.com/joa23/linear-cli/pkg/linear"
	"github.com/joa23/linear-cli/pkg/linear/core"
	"github.com/joa23/linear-cli/pkg/linear/cycles"
)

const (
	defaultAnalyzedCycles = 10
	maxAnalyzedCycles     = 100
	maxCycleIssues        = 100
)

// CycleService handles cycle-related operations
type CycleService struct {
	client    CycleClientOperations
	formatter *format.Formatter
}

// NewCycleService creates a new CycleService
func NewCycleService(client CycleClientOperations, formatter *format.Formatter) *CycleService {
	return &CycleService{
		client:    client,
		formatter: formatter,
	}
}

// CycleFilters represents filters for searching cycles
type CycleFilters struct {
	TeamID   string
	IsActive *bool
	IsFuture *bool
	IsPast   *bool
	Limit    int
	After    string
	Format   format.Format
}

// Get retrieves a single cycle by ID, number, or name (legacy method)
func (s *CycleService) Get(cycleIDOrNumber string, teamID string, outputFormat format.Format) (string, error) {
	// Resolve cycle identifier (number/name/UUID) to UUID
	// teamID is optional - if empty, cycleIDOrNumber must be a UUID
	resolvedID := cycleIDOrNumber
	if teamID != "" {
		var err error
		resolvedID, err = s.client.ResolveCycleIdentifier(cycleIDOrNumber, teamID)
		if err != nil {
			return "", fmt.Errorf("failed to resolve cycle '%s': %w", cycleIDOrNumber, err)
		}
	}

	cycle, err := s.client.CycleClient().GetCycle(resolvedID)
	if err != nil {
		return "", fmt.Errorf("failed to get cycle %s: %w", cycleIDOrNumber, err)
	}

	return s.formatter.Cycle(cycle, outputFormat), nil
}

// GetWithOutput retrieves a single cycle with new renderer architecture
func (s *CycleService) GetWithOutput(cycleIDOrNumber string, teamID string, verbosity format.Verbosity, outputType format.OutputType) (string, error) {
	// Resolve cycle identifier (number/name/UUID) to UUID
	// teamID is optional - if empty, cycleIDOrNumber must be a UUID
	resolvedID := cycleIDOrNumber
	if teamID != "" {
		var err error
		resolvedID, err = s.client.ResolveCycleIdentifier(cycleIDOrNumber, teamID)
		if err != nil {
			return "", fmt.Errorf("failed to resolve cycle '%s': %w", cycleIDOrNumber, err)
		}
	}

	cycle, err := s.client.CycleClient().GetCycle(resolvedID)
	if err != nil {
		return "", fmt.Errorf("failed to get cycle %s: %w", cycleIDOrNumber, err)
	}

	return s.formatter.RenderCycle(cycle, verbosity, outputType), nil
}

// Search searches for cycles with the given filters (legacy method)
func (s *CycleService) Search(filters *CycleFilters) (string, error) {
	if filters == nil {
		filters = &CycleFilters{}
	}

	// Set defaults
	if filters.Limit <= 0 {
		filters.Limit = 10
	}
	if filters.Format == "" {
		filters.Format = format.Compact
	}

	// Build Linear API filter
	linearFilters := &core.CycleFilter{
		Limit:    filters.Limit,
		After:    filters.After,
		IsActive: filters.IsActive,
		IsFuture: filters.IsFuture,
		IsPast:   filters.IsPast,
		Format:   core.ResponseFormat(filters.Format),
	}

	// Resolve team identifier if provided
	if filters.TeamID != "" {
		teamID, err := s.client.ResolveTeamIdentifier(filters.TeamID)
		if err != nil {
			return "", fmt.Errorf("failed to resolve team '%s': %w", filters.TeamID, err)
		}
		linearFilters.TeamID = teamID
	}

	// Execute search
	result, err := s.client.ListCycles(linearFilters)
	if err != nil {
		return "", fmt.Errorf("failed to search cycles: %w", err)
	}

	// Format output
	pagination := &format.Pagination{
		HasNextPage: result.HasNextPage,
		EndCursor:   result.EndCursor,
	}

	return s.formatter.CycleList(result.Cycles, filters.Format, pagination), nil
}

// SearchWithOutput searches for cycles with new renderer architecture
func (s *CycleService) SearchWithOutput(filters *CycleFilters, verbosity format.Verbosity, outputType format.OutputType) (string, error) {
	if filters == nil {
		filters = &CycleFilters{}
	}

	// Set defaults
	if filters.Limit <= 0 {
		filters.Limit = 10
	}

	// Build Linear API filter
	linearFilters := &core.CycleFilter{
		Limit:    filters.Limit,
		After:    filters.After,
		IsActive: filters.IsActive,
		IsFuture: filters.IsFuture,
		IsPast:   filters.IsPast,
	}

	// Resolve team identifier if provided
	if filters.TeamID != "" {
		teamID, err := s.client.ResolveTeamIdentifier(filters.TeamID)
		if err != nil {
			return "", fmt.Errorf("failed to resolve team '%s': %w", filters.TeamID, err)
		}
		linearFilters.TeamID = teamID
	}

	// Execute search
	result, err := s.client.ListCycles(linearFilters)
	if err != nil {
		return "", fmt.Errorf("failed to search cycles: %w", err)
	}

	// Format output with new renderer
	pagination := &format.Pagination{
		HasNextPage: result.HasNextPage,
		EndCursor:   result.EndCursor,
	}

	return s.formatter.RenderCycleList(result.Cycles, verbosity, outputType, pagination), nil
}

// CreateCycleInput represents input for creating a cycle
type CreateCycleInput struct {
	TeamID      string
	Name        string
	Description string
	StartsAt    string
	EndsAt      string
}

// Create creates a new cycle
func (s *CycleService) Create(input *CreateCycleInput) (string, error) {
	if input.TeamID == "" {
		return "", fmt.Errorf("teamId is required")
	}
	if input.StartsAt == "" {
		return "", fmt.Errorf("startsAt is required")
	}
	if input.EndsAt == "" {
		return "", fmt.Errorf("endsAt is required")
	}

	// Resolve team identifier
	teamID, err := s.client.ResolveTeamIdentifier(input.TeamID)
	if err != nil {
		return "", fmt.Errorf("failed to resolve team '%s': %w", input.TeamID, err)
	}

	linearInput := &core.CreateCycleInput{
		TeamID:      teamID,
		Name:        input.Name,
		Description: input.Description,
		StartsAt:    input.StartsAt,
		EndsAt:      input.EndsAt,
	}

	cycle, err := s.client.CreateCycle(linearInput)
	if err != nil {
		return "", fmt.Errorf("failed to create cycle: %w", err)
	}

	return s.formatter.Cycle(cycle, format.Full), nil
}

// AnalyzeInput represents input for cycle analysis
type AnalyzeInput struct {
	TeamID                string
	CycleCount            int
	AssigneeID            string
	IncludeRecommendation bool
}

// AnalyzeWithOutput reports how much a team, or one person, finishes per cycle.
// The report is always text: there is no JSON form of it yet.
func (s *CycleService) AnalyzeWithOutput(input *AnalyzeInput, _ format.Verbosity, _ format.OutputType) (string, error) {
	if input.TeamID == "" {
		return "", fmt.Errorf("teamId is required")
	}
	teamID, err := s.client.ResolveTeamIdentifier(input.TeamID)
	if err != nil {
		return "", fmt.Errorf("failed to resolve team '%s': %w", input.TeamID, err)
	}
	var assignee *linear.ResolvedUser
	if input.AssigneeID != "" {
		if assignee, err = s.client.ResolveUserIdentifier(input.AssigneeID); err != nil {
			return "", fmt.Errorf("failed to resolve user '%s': %w", input.AssigneeID, err)
		}
	}

	past, err := s.pastCycles(teamID, input.CycleCount)
	if err != nil {
		return "", err
	}
	if len(past) == 0 {
		return "No completed cycles found for analysis.", nil
	}
	loaded := s.loadCycles(past)
	if len(loaded) == 0 {
		return "No cycle data available for analysis.", nil
	}

	teamName := input.TeamID
	if loaded[0].Team != nil {
		teamName = loaded[0].Team.Name
	}
	var assigneeName string
	var issuesByCycle map[string][]core.Issue
	if assignee != nil {
		assigneeName = input.AssigneeID
		if issuesByCycle, err = s.issuesOf(assignee.ID, loaded); err != nil {
			return "", err
		}
		for _, issues := range issuesByCycle {
			if len(issues) > 0 {
				assigneeName = issues[0].Assignee.Name
				break
			}
		}
	}

	analysis := cycles.AnalyzeMultipleCycles(loaded, issuesByCycle)
	return s.formatter.CycleAnalysis(analysis, teamName, assigneeName, input.IncludeRecommendation), nil
}

// pastCycles lists the most recent finished cycles of a team
func (s *CycleService) pastCycles(teamID string, count int) ([]core.Cycle, error) {
	if count <= 0 || count > maxAnalyzedCycles {
		count = defaultAnalyzedCycles
	}
	isPast := true
	result, err := s.client.ListCycles(&core.CycleFilter{TeamID: teamID, IsPast: &isPast, Limit: count, Format: core.FormatFull})
	if err != nil {
		return nil, fmt.Errorf("failed to list cycles: %w", err)
	}
	if result == nil {
		return nil, nil
	}
	return result.Cycles, nil
}

// loadCycles gets the history of each cycle and skips those that cannot be read
func (s *CycleService) loadCycles(list []core.Cycle) []*core.Cycle {
	var loaded []*core.Cycle
	for _, cycle := range list {
		if full, err := s.client.CycleClient().GetCycle(cycle.ID); err == nil {
			loaded = append(loaded, full)
		}
	}
	return loaded
}

// issuesOf returns the issues a person owns, per cycle. Each cycle has an
// entry: a missing one would stand for the whole team.
func (s *CycleService) issuesOf(userID string, list []*core.Cycle) (map[string][]core.Issue, error) {
	owned := make(map[string][]core.Issue, len(list))
	for _, cycle := range list {
		issues, err := s.client.CycleClient().GetCycleIssues(cycle.ID, maxCycleIssues)
		if err != nil {
			return nil, err
		}
		owned[cycle.ID] = []core.Issue{}
		for _, issue := range issues {
			if issue.Assignee != nil && issue.Assignee.ID == userID {
				owned[cycle.ID] = append(owned[cycle.ID], issue)
			}
		}
	}
	return owned, nil
}
