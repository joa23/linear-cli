package service

import (
	"fmt"

	"github.com/joa23/linear-cli/internal/format"
	"github.com/joa23/linear-cli/pkg/linear/core"
)

// UserService handles user-related operations
type UserService struct {
	client    UserClientOperations
	formatter *format.Formatter
}

// NewUserService creates a new UserService
func NewUserService(client UserClientOperations, formatter *format.Formatter) *UserService {
	return &UserService{
		client:    client,
		formatter: formatter,
	}
}

// UserFilters represents filters for searching users
type UserFilters struct {
	Name       string // Part of the name or email
	TeamID     string
	ActiveOnly *bool
	Limit      int
	After      string
}

// GetViewer returns the current user
func (s *UserService) GetViewer(verbosity format.Verbosity, outputType format.OutputType) (string, error) {
	viewer, err := s.client.TeamClient().GetViewer()
	if err != nil {
		return "", fmt.Errorf("failed to get current user: %w", err)
	}

	return s.formatter.RenderUser(viewer, verbosity, outputType), nil
}

// Get retrieves a single user
func (s *UserService) Get(identifier string, verbosity format.Verbosity, outputType format.OutputType) (string, error) {
	// Resolve user identifier
	resolved, err := s.client.ResolveUserIdentifier(identifier)
	if err != nil {
		return "", fmt.Errorf("failed to resolve user '%s': %w", identifier, err)
	}

	user, err := s.client.GetUser(resolved.ID)
	if err != nil {
		return "", fmt.Errorf("failed to get user: %w", err)
	}

	return s.formatter.RenderUser(user, verbosity, outputType), nil
}

// Search searches for users
func (s *UserService) Search(filters *UserFilters, verbosity format.Verbosity, outputType format.OutputType) (string, error) {
	if filters == nil {
		filters = &UserFilters{}
	}

	// Set defaults
	if filters.Limit <= 0 {
		filters.Limit = 50
	}

	// Build Linear API filter
	linearFilters := &core.UserFilter{
		Name:       filters.Name,
		First:      filters.Limit,
		After:      filters.After,
		ActiveOnly: filters.ActiveOnly,
	}

	// Resolve team identifier if provided
	if filters.TeamID != "" {
		teamID, err := s.client.ResolveTeamIdentifier(filters.TeamID)
		if err != nil {
			return "", fmt.Errorf("failed to resolve team '%s': %w", filters.TeamID, err)
		}
		linearFilters.TeamID = teamID
	}

	// Execute search with pagination
	result, err := s.client.TeamClient().ListUsersWithPagination(linearFilters)
	if err != nil {
		return "", fmt.Errorf("failed to list users: %w", err)
	}

	return s.formatter.RenderUserList(result.Users, verbosity, outputType, &format.Pagination{
		HasNextPage: result.HasNextPage,
		EndCursor:   result.EndCursor,
	}), nil
}

// ResolveByName resolves a user by name and returns their ID
// Supports:
// - "me" - returns current authenticated user
// - Email addresses: "john@example.com"
// - Display names: "John Doe"
// - Partial names: "John" (errors if ambiguous with suggestions)
//
// Returns error with multiple user names if ambiguous
func (s *UserService) ResolveByName(name string) (string, error) {
	if name == "" {
		return "", fmt.Errorf("user name cannot be empty")
	}

	// Handle "me" as current user
	if name == "me" {
		viewer, err := s.client.TeamClient().GetViewer()
		if err != nil {
			return "", fmt.Errorf("failed to get current user: %w", err)
		}
		return viewer.ID, nil
	}

	// Use the client's resolver for name/email resolution
	resolved, err := s.client.ResolveUserIdentifier(name)
	if err != nil {
		return "", err
	}

	return resolved.ID, nil
}
