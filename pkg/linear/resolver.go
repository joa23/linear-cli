package linear

import (
	"github.com/joa23/linear-cli/pkg/linear/core"
	"github.com/joa23/linear-cli/pkg/linear/guidance"
	"github.com/joa23/linear-cli/pkg/linear/identifiers"
	"github.com/joa23/linear-cli/pkg/linear/milestones"
	"github.com/joa23/linear-cli/pkg/linear/projects"

	"fmt"
	"strconv"
	"strings"
	"time"
)

// Default cache TTL for all resolution operations
const defaultCacheTTL = 5 * time.Minute

// ResolvedUser contains the resolved user ID and whether it's an OAuth application
type ResolvedUser struct {
	ID            string
	IsApplication bool
}

// resolvedUserFrom keeps the two facts callers need: the ID, and person or agent
func resolvedUserFrom(user *core.User) *ResolvedUser {
	return &ResolvedUser{ID: user.ID, IsApplication: user.App}
}

// Resolver handles intelligent resolution of human-readable identifiers to UUIDs
// It manages caching and provides smart matching with ambiguity detection
//
// Why: The MCP server should accept human-readable inputs (emails, names, CEN-123)
// instead of forcing clients to look up UUIDs. The resolver handles this translation.
type Resolver struct {
	client   *Client
	users    *lookupCache[ResolvedUser] // by name and email
	teams    *lookupCache[string]       // IDs by name and key
	issues   *lookupCache[string]       // IDs by identifier
	labels   *lookupCache[string]       // IDs by team ID and name
	projects *lookupCache[string]       // IDs by team ID and name
}

// NewResolver creates a new resolver with the default cache TTL
func NewResolver(client *Client) *Resolver {
	return &Resolver{
		client:   client,
		users:    newLookupCache[ResolvedUser](defaultCacheTTL),
		teams:    newLookupCache[string](defaultCacheTTL),
		issues:   newLookupCache[string](defaultCacheTTL),
		labels:   newLookupCache[string](defaultCacheTTL),
		projects: newLookupCache[string](defaultCacheTTL),
	}
}

// ResolveUser resolves a user identifier (email or name) to a ResolvedUser
// containing the UUID and whether it's an OAuth application.
// Supports:
// - "me" - resolves to the authenticated user
// - UUIDs - looked up, to learn whether the user is an agent
// - Email addresses: "john@company.com"
// - Display names: "John Doe"
// - First names: "John" (errors if ambiguous)
//
// Returns error with suggestions if multiple users match
func (r *Resolver) ResolveUser(nameOrEmail string) (*ResolvedUser, error) {
	// Validate input
	if nameOrEmail == "" {
		return nil, &core.ValidationError{
			Field:   "user",
			Message: "user identifier cannot be empty",
		}
	}

	// Handle special "me" value - resolve to current authenticated user
	if strings.ToLower(nameOrEmail) == "me" {
		viewer, err := r.client.Teams.GetViewer()
		if err != nil {
			return nil, fmt.Errorf("failed to resolve 'me': %w", err)
		}
		return resolvedUserFrom(viewer), nil
	}

	// A UUID does not say whether it is a person or an agent, so look it up
	if identifiers.IsUUID(nameOrEmail) {
		user, err := r.client.Teams.GetUser(nameOrEmail)
		if err != nil {
			return nil, fmt.Errorf("failed to resolve user by ID: %w", err)
		}
		return resolvedUserFrom(user), nil
	}

	// Check if it's an email
	if identifiers.IsEmail(nameOrEmail) {
		return r.resolveUserByEmail(nameOrEmail)
	}

	// Otherwise treat as a name
	return r.resolveUserByName(nameOrEmail)
}

// resolveUserByEmail resolves a user by their email address
func (r *Resolver) resolveUserByEmail(email string) (*ResolvedUser, error) {
	// Check cache first
	if user, found := r.users.get(email); found {
		return &user, nil
	}

	// Use the existing GetUserByEmail method
	user, err := r.client.Teams.GetUserByEmail(email)
	if err != nil {
		// If not found, return helpful error
		if core.IsNotFoundError(err) {
			return nil, &core.NotFoundError{
				ResourceType: "user",
				ResourceID:   email,
			}
		}
		return nil, fmt.Errorf("failed to resolve user by email: %w", err)
	}

	// Cache the result
	resolved := resolvedUserFrom(user)
	r.users.set(email, *resolved)
	r.users.set(user.Name, *resolved)
	return resolved, nil
}

// resolveUserByName resolves a user by their name (display name or full name)
// Performs fuzzy matching and errors if multiple matches are found
func (r *Resolver) resolveUserByName(name string) (*ResolvedUser, error) {
	// Check cache first
	if user, found := r.users.get(name); found {
		return &user, nil
	}

	// Use Linear's displayName filter for efficient server-side search
	// Try exact match first
	activeOnly := true
	users, err := r.client.Teams.ListUsersWithDisplayNameFilter(name, &activeOnly, 50)
	if err != nil {
		return nil, fmt.Errorf("failed to list users for name resolution: %w", err)
	}

	matches := bestMatches(users, name, func(user core.User) []string { return []string{user.Name, user.DisplayName} })

	// Handle no matches
	if len(matches) == 0 {
		return nil, &core.NotFoundError{
			ResourceType: "user",
			ResourceID:   name,
		}
	}

	// Handle ambiguous matches
	if len(matches) > 1 {
		// Build suggestions
		var suggestions []string
		for _, user := range matches {
			suggestions = append(suggestions, fmt.Sprintf("%s (%s)", user.Name, user.Email))
		}

		return nil, &guidance.ErrorWithGuidance{
			Operation: "Resolve user",
			Reason:    fmt.Sprintf("multiple users match '%s'", name),
			Guidance: []string{
				"Use the full email address for exact matching",
				"Use the complete display name",
				"Choose from the suggestions below",
			},
			Example: fmt.Sprintf(`// Use email for exact match:
linear_update_issue("CEN-123", {assigneeId: "%s"})

// Or use full name:
linear_update_issue("CEN-123", {assigneeId: "%s"})`,
				matches[0].Email, matches[0].Name),
			OriginalErr: &core.ValidationError{
				Field:  "user",
				Value:  name,
				Reason: fmt.Sprintf("ambiguous, matches: %s", strings.Join(suggestions, ", ")),
			},
		}
	}

	// Single match found
	resolved := resolvedUserFrom(&matches[0])

	// Cache the result
	r.users.set(name, *resolved)
	r.users.set(matches[0].Email, *resolved)

	return resolved, nil
}

// ResolveTeam resolves a team identifier (name or key) to a team UUID
// Supports:
// - Team keys: "ENG", "PRODUCT"
// - Team names: "Engineering", "Product Team"
//
// Returns error if team not found
func (r *Resolver) ResolveTeam(keyOrName string) (string, error) {
	// Validate input
	if keyOrName == "" {
		return "", &core.ValidationError{
			Field:   "team",
			Message: "team identifier cannot be empty",
		}
	}

	if teamID, found := r.teams.get(keyOrName); found {
		return teamID, nil
	}

	// Fetch all teams
	teams, err := r.client.Teams.GetTeams()
	if err != nil {
		return "", fmt.Errorf("failed to fetch teams for resolution: %w", err)
	}

	// An ID wins over a key, and a key over a name
	for _, matches := range []func(core.Team) bool{
		func(team core.Team) bool { return strings.EqualFold(team.ID, keyOrName) },
		func(team core.Team) bool { return strings.EqualFold(team.Key, keyOrName) },
		func(team core.Team) bool { return strings.EqualFold(team.Name, keyOrName) },
	} {
		for _, team := range teams {
			if matches(team) {
				r.teams.set(keyOrName, team.ID)
				return team.ID, nil
			}
		}
	}

	// No match found
	return "", &core.NotFoundError{
		ResourceType: "team",
		ResourceID:   keyOrName,
	}
}

// ResolveIssue resolves an issue identifier (CEN-123) to an issue UUID
// Only accepts Linear identifiers in format TEAM-NUMBER
//
// Returns error if identifier invalid or issue not found
func (r *Resolver) ResolveIssue(identifier string) (string, error) {
	// Validate input
	if identifier == "" {
		return "", &core.ValidationError{
			Field:   "identifier",
			Message: "issue identifier cannot be empty",
		}
	}

	// Validate format
	if !identifiers.IsIssueIdentifier(identifier) {
		return "", &core.ValidationError{
			Field:  "identifier",
			Value:  identifier,
			Reason: "must be in format TEAM-NUMBER (e.g., CEN-123)",
		}
	}

	// Check cache
	if issueID, found := r.issues.get(identifier); found {
		return issueID, nil
	}

	// Use GetIssue directly with the identifier
	// Linear's issue(id:) query accepts both UUIDs and identifiers (e.g., "CEN-123")
	issue, err := r.client.Issues.GetIssue(identifier)
	if err != nil {
		// Check if it's a not found error (null response or 404)
		if core.IsNotFoundError(err) {
			return "", &core.NotFoundError{
				ResourceType: "issue",
				ResourceID:   identifier,
			}
		}
		return "", fmt.Errorf("failed to get issue %s: %w", identifier, err)
	}

	// Cache and return the result
	r.issues.set(identifier, issue.ID)
	return issue.ID, nil
}

// bestMatches returns the items with exactly this name. If there are none, it
// returns those with the text in their name. Upper and lower case are the same.
func bestMatches[T any](items []T, text string, names func(T) []string) []T {
	var exact, partial []T
	text = strings.ToLower(text)
	for _, item := range items {
		isExact, isPartial := false, false
		for _, name := range names(item) {
			name = strings.ToLower(name)
			isExact = isExact || name == text
			isPartial = isPartial || strings.Contains(name, text)
		}
		if isExact {
			exact = append(exact, item)
		} else if isPartial {
			partial = append(partial, item)
		}
	}
	if len(exact) > 0 {
		return exact
	}
	return partial
}

// ResolveCycle finds the UUID of a team's cycle. It accepts:
//   - a UUID, returned as it is
//   - "current" for the active cycle, "next" for the one after it
//   - a number: "62" or "Cycle 62"
//   - a name or a part of one
//
// If several cycles match, the error lists them.
func (r *Resolver) ResolveCycle(numberOrNameOrID string, teamID string) (string, error) {
	if numberOrNameOrID == "" {
		return "", &core.ValidationError{Field: "cycle", Message: "cycle identifier cannot be empty"}
	}
	if teamID == "" {
		return "", &core.ValidationError{Field: "teamId", Message: "team ID is required for cycle resolution"}
	}
	if identifiers.IsUUID(numberOrNameOrID) {
		return numberOrNameOrID, nil
	}
	if strings.EqualFold(numberOrNameOrID, "current") {
		return r.activeCycle(teamID)
	}
	if strings.EqualFold(numberOrNameOrID, "next") {
		return r.nextCycle(teamID)
	}
	cycles, err := r.cyclesNamed(numberOrNameOrID, teamID)
	if err != nil {
		return "", err
	}
	if len(cycles) == 0 {
		// Linear shows a cycle without a name as "Cycle 62"
		if number, found := strings.CutPrefix(strings.ToLower(numberOrNameOrID), "cycle "); found {
			if cycles, err = r.cyclesNamed(strings.TrimSpace(number), teamID); err != nil {
				return "", err
			}
		}
	}
	switch len(cycles) {
	case 0:
		return "", &core.NotFoundError{ResourceType: "cycle", ResourceID: numberOrNameOrID}
	case 1:
		return cycles[0].ID, nil
	default:
		return "", ambiguousCycle(numberOrNameOrID, cycles)
	}
}

// activeCycle returns the cycle that runs now
func (r *Resolver) activeCycle(teamID string) (string, error) {
	active := true
	result, err := r.client.Cycles.ListCycles(&core.CycleFilter{TeamID: teamID, IsActive: &active, Limit: 1})
	if err != nil {
		return "", fmt.Errorf("failed to find the current cycle: %w", err)
	}
	if len(result.Cycles) == 0 {
		return "", &core.NotFoundError{ResourceType: "cycle", ResourceID: "current"}
	}
	return result.Cycles[0].ID, nil
}

// nextCycle returns the first cycle that has not started yet
func (r *Resolver) nextCycle(teamID string) (string, error) {
	future := true
	result, err := r.client.Cycles.ListCycles(&core.CycleFilter{TeamID: teamID, IsFuture: &future, Limit: 100})
	if err != nil {
		return "", fmt.Errorf("failed to find the next cycle: %w", err)
	}
	if len(result.Cycles) == 0 {
		return "", &core.NotFoundError{ResourceType: "cycle", ResourceID: "next"}
	}
	next := result.Cycles[0]
	for _, cycle := range result.Cycles {
		if cycle.Number < next.Number {
			next = cycle
		}
	}
	return next.ID, nil
}

// cyclesNamed finds cycles by number, which wins, or by name
func (r *Resolver) cyclesNamed(text, teamID string) ([]core.Cycle, error) {
	result, err := r.client.Cycles.ListCycles(&core.CycleFilter{TeamID: teamID, Name: text, Limit: 100})
	if err != nil {
		return nil, fmt.Errorf("failed to list cycles: %w", err)
	}
	if number, err := strconv.Atoi(text); err == nil {
		for _, cycle := range result.Cycles {
			if cycle.Number == number {
				return []core.Cycle{cycle}, nil
			}
		}
	}
	return bestMatches(result.Cycles, text, func(cycle core.Cycle) []string { return []string{cycle.Name} }), nil
}

func ambiguousCycle(text string, cycles []core.Cycle) error {
	var suggestions []string
	for _, cycle := range cycles {
		suggestions = append(suggestions, fmt.Sprintf("#%d: %s", cycle.Number, cycle.Name))
	}
	return &guidance.ErrorWithGuidance{
		Operation: "Resolve cycle",
		Reason:    fmt.Sprintf("multiple cycles match '%s'", text),
		Guidance: []string{
			"Use the cycle number for exact matching (e.g., '62')",
			"Use the complete cycle name",
			"Choose from the suggestions below",
		},
		Example: fmt.Sprintf("Matching cycles: %s", strings.Join(suggestions, ", ")),
		OriginalErr: &core.ValidationError{
			Field:  "cycle",
			Value:  text,
			Reason: fmt.Sprintf("ambiguous, matches: %s", strings.Join(suggestions, ", ")),
		},
	}
}

// ResolveProject resolves a project identifier (name or UUID) to a project UUID
// Supports:
// - UUIDs - returned as-is
// - Project names: "My Project" (case-insensitive match)
//
// When teamID is provided, only projects for that team are searched.
// When teamID is empty, all workspace projects are searched.
//
// Returns error with suggestions if multiple projects match
func (r *Resolver) ResolveProject(nameOrID string, teamID string) (string, error) {
	// Validate input
	if nameOrID == "" {
		return "", &core.ValidationError{
			Field:   "project",
			Message: "project identifier cannot be empty",
		}
	}

	// If it's already a UUID, return as-is
	if identifiers.IsUUID(nameOrID) {
		return nameOrID, nil
	}

	cacheKey := teamID + ":" + nameOrID
	if projectID, found := r.projects.get(cacheKey); found {
		return projectID, nil
	}

	page, err := r.client.Projects.Find(projects.Query{Name: nameOrID, TeamID: teamID, Limit: 250})
	if err != nil {
		return "", fmt.Errorf("failed to fetch projects for resolution: %w", err)
	}
	candidates := page.Projects
	var matches []core.Project
	for _, project := range candidates {
		if strings.EqualFold(project.Name, nameOrID) {
			matches = append(matches, project)
		}
	}

	// Handle no matches
	if len(matches) == 0 {
		var similar []string
		for _, p := range candidates {
			similar = append(similar, p.Name)
		}

		return "", &guidance.ErrorWithGuidance{
			Operation: "Resolve project",
			Reason:    fmt.Sprintf("project '%s' not found", nameOrID),
			Guidance: []string{
				"Check the project name spelling (case-insensitive)",
				"Use 'linear projects list' to see available projects",
				"Use the project UUID for exact matching",
			},
			Example: fmt.Sprintf("Projects with a similar name: %s", firstNonEmpty(strings.Join(similar, ", "), "none")),
			OriginalErr: &core.NotFoundError{
				ResourceType: "project",
				ResourceID:   nameOrID,
			},
		}
	}

	// Handle ambiguous matches (unlikely for exact name match, but be safe)
	if len(matches) > 1 {
		var suggestions []string
		for _, p := range matches {
			suggestions = append(suggestions, fmt.Sprintf("%s (ID: %s)", p.Name, p.ID))
		}

		return "", &guidance.ErrorWithGuidance{
			Operation: "Resolve project",
			Reason:    fmt.Sprintf("multiple projects match '%s'", nameOrID),
			Guidance: []string{
				"Use the project UUID for exact matching",
				"Choose from the suggestions below",
			},
			Example: fmt.Sprintf("Matching projects: %s", strings.Join(suggestions, ", ")),
			OriginalErr: &core.ValidationError{
				Field:  "project",
				Value:  nameOrID,
				Reason: fmt.Sprintf("ambiguous, matches: %s", strings.Join(suggestions, ", ")),
			},
		}
	}

	// Single match found — cache and return
	project := matches[0]
	r.projects.set(cacheKey, project.ID)
	return project.ID, nil
}

// ResolveMilestone finds the UUID of a project milestone by its full name. A UUID
// is returned as it is. An empty project ID searches the whole workspace.
func (r *Resolver) ResolveMilestone(nameOrID, projectID string) (string, error) {
	if nameOrID == "" {
		return "", &core.ValidationError{Field: "milestone", Message: "milestone cannot be empty"}
	}
	if identifiers.IsUUID(nameOrID) {
		return nameOrID, nil
	}
	found, err := r.client.Milestones.Find(milestones.Query{ProjectID: projectID, Name: nameOrID})
	if err != nil {
		return "", err
	}
	var matches []core.ProjectMilestone
	var similar, places []string
	for _, milestone := range found {
		similar = append(similar, milestone.Name)
		if strings.EqualFold(milestone.Name, nameOrID) {
			matches = append(matches, milestone)
			if milestone.Project != nil {
				places = append(places, fmt.Sprintf("%s (ID: %s)", milestone.Project.Name, milestone.ID))
			}
		}
	}
	switch len(matches) {
	case 1:
		return matches[0].ID, nil
	case 0:
		return "", &guidance.ErrorWithGuidance{
			Operation: "Resolve milestone",
			Reason:    fmt.Sprintf("milestone '%s' not found", nameOrID),
			Guidance:  []string{"Use 'linear milestones list --project <project>' to see the milestones"},
			Example:   fmt.Sprintf("Milestones with a similar name: %s", firstNonEmpty(strings.Join(similar, ", "), "none")),
			OriginalErr: &core.NotFoundError{
				ResourceType: "milestone",
				ResourceID:   nameOrID,
			},
		}
	default:
		return "", &core.ValidationError{
			Field:  "milestone",
			Value:  nameOrID,
			Reason: fmt.Sprintf("several milestones have this name; add --project or use the ID. Projects: %s", strings.Join(places, ", ")),
		}
	}
}

// ResolveLabel resolves a label name to a label UUID within a specific team
// Labels are team-scoped, so teamID is required
//
// Returns error if label not found
func (r *Resolver) ResolveLabel(labelName string, teamID string) (string, error) {
	// Validate input
	if labelName == "" {
		return "", &core.ValidationError{
			Field:   "label",
			Message: "label name cannot be empty",
		}
	}

	if teamID == "" {
		return "", &core.ValidationError{
			Field:   "teamId",
			Message: "team ID is required for label resolution",
		}
	}

	if identifiers.IsUUID(labelName) {
		return labelName, nil
	}
	if labelID, found := r.labels.get(teamID + ":" + labelName); found {
		return labelID, nil
	}

	// Fetch labels for the team
	labels, err := r.client.Teams.ListLabels(teamID)
	if err != nil {
		return "", fmt.Errorf("failed to list labels for resolution: %w", err)
	}

	// Find matching label by name (case-insensitive)
	nameLower := strings.ToLower(labelName)
	for _, label := range labels {
		if strings.ToLower(label.Name) == nameLower {
			// Cache and return
			r.labels.set(teamID+":"+labelName, label.ID)
			return label.ID, nil
		}
	}

	// No match found - build helpful error with suggestions
	var availableLabels []string
	for _, label := range labels {
		availableLabels = append(availableLabels, label.Name)
	}

	return "", &guidance.ErrorWithGuidance{
		Operation: "Resolve label",
		Reason:    fmt.Sprintf("label '%s' not found in team", labelName),
		Guidance: []string{
			"Check the label name spelling",
			"Use 'linear teams labels <TEAM>' to see available labels",
			"Create the label in Linear if it doesn't exist",
		},
		Example: fmt.Sprintf("Available labels: %s", strings.Join(availableLabels, ", ")),
		OriginalErr: &core.NotFoundError{
			ResourceType: "label",
			ResourceID:   labelName,
		},
	}
}

func firstNonEmpty(text, fallback string) string {
	if text == "" {
		return fallback
	}
	return text
}
