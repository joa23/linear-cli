package linear

import (
	"net/http"
	"os"

	"github.com/joa23/linear-cli/internal/config"
	"github.com/joa23/linear-cli/internal/oauth"
	"github.com/joa23/linear-cli/internal/token"
	"github.com/joa23/linear-cli/pkg/linear/attachments"
	"github.com/joa23/linear-cli/pkg/linear/comments"
	"github.com/joa23/linear-cli/pkg/linear/core"
	"github.com/joa23/linear-cli/pkg/linear/cycles"
	"github.com/joa23/linear-cli/pkg/linear/documents"
	"github.com/joa23/linear-cli/pkg/linear/identifiers"
	"github.com/joa23/linear-cli/pkg/linear/issues"
	"github.com/joa23/linear-cli/pkg/linear/milestones"
	"github.com/joa23/linear-cli/pkg/linear/projects"
	"github.com/joa23/linear-cli/pkg/linear/teams"
	"github.com/joa23/linear-cli/pkg/linear/users"
	"github.com/joa23/linear-cli/pkg/linear/workflows"
)

// Client represents the main Linear API client that orchestrates all sub-clients.
// It provides a single entry point for all Linear API operations while delegating
// to specialized sub-clients for specific functionality.
type Client struct {
	// Base client with shared HTTP functionality
	base *core.BaseClient

	// Sub-clients for different domains
	Issues        *issues.Client
	Projects      *projects.Client
	Comments      *comments.Client
	Teams         *teams.Client
	Notifications *users.NotificationClient
	Workflows     *workflows.Client
	Attachments   *attachments.Client
	Cycles        *cycles.Client
	Documents     *documents.Client
	Milestones    *milestones.Client

	// Resolver for human-readable identifier translation
	resolver *Resolver

	// Direct access to API token for compatibility
	apiToken string

	// authMode stores how the user authenticated: "user", "agent", or "" (legacy token)
	// When "agent", "me" resolution uses delegateId instead of assigneeId
	authMode string

	// agentOwner is the person who owns issues that this agent delegates
	// when they have no owner. Empty for people and unnamed agents.
	agentOwner string
}

// NewClient creates a new Linear API client with all sub-clients initialized
func NewClient(apiToken string) *Client {
	return NewClientWithAuthMode(apiToken, "")
}

// NewClientWithAuthMode creates a new Linear API client with explicit auth mode.
// authMode should be "user" or "agent". Empty string defaults to email suffix detection
// for backward compatibility with existing tokens.
func NewClientWithAuthMode(apiToken string, authMode string) *Client {
	return newClient(core.NewBaseClient(apiToken), apiToken, authMode)
}

// NewClientWithTokenPath creates a new Linear API client with token loading.
// It intelligently selects between static and refreshing token providers based on:
// - Whether a refresh token is available
// - Whether OAuth credentials are configured
func NewClientWithTokenPath(tokenPath string) *Client {
	storage := token.NewStorage(tokenPath)
	if storage.TokenExists() {
		if stored, err := storage.LoadTokenData(); err == nil {
			return newClient(core.NewBaseClientWithProvider(storedTokenProvider(storage, stored)), stored.AccessToken, stored.AuthMode)
		}
	}
	if apiToken := token.LoadTokenFromEnv(); apiToken != "" {
		return newClient(core.NewBaseClientWithProvider(token.NewStaticProvider(apiToken)), apiToken, "")
	}
	return nil // not logged in
}

// storedTokenProvider renews the token when it expires, if that is possible
func storedTokenProvider(storage *token.Storage, stored *token.TokenData) token.TokenProvider {
	clientID, clientSecret := os.Getenv("LINEAR_CLIENT_ID"), os.Getenv("LINEAR_CLIENT_SECRET")
	if cfg, err := config.NewManager("").Load(); err == nil {
		clientID = firstNonEmpty(cfg.Linear.ClientID, clientID)
		clientSecret = firstNonEmpty(cfg.Linear.ClientSecret, clientSecret)
	}
	return appTokenProvider(storage, stored, clientID, clientSecret)
}

// appTokenProvider renews the token through the given Linear app
func appTokenProvider(storage *token.Storage, stored *token.TokenData, clientID, clientSecret string) token.TokenProvider {
	if clientID == "" || clientSecret == "" || stored.RefreshToken == "" {
		return token.NewStaticProvider(stored.AccessToken)
	}
	handler := oauth.NewHandlerWithClient(clientID, clientSecret, core.GetSharedHTTPClient())
	return token.NewRefreshingProvider(token.NewRefresher(storage, oauth.NewRefresherAdapter(handler)))
}

// WorkspaceLogin is a login in one of several workspaces: its Linear app and
// stored token
type WorkspaceLogin struct {
	TokenPath    string
	ClientID     string
	ClientSecret string
}

// NewWorkspaceClient creates a client for a login in a named workspace. It
// ignores LINEAR_* environment variables, which may belong to another workspace.
// It returns nil if there is no stored token.
func NewWorkspaceClient(login WorkspaceLogin) *Client {
	storage := token.NewStorage(login.TokenPath)
	if exists, err := storage.TokenExistsWithError(); err != nil || !exists {
		return nil
	}
	stored, err := storage.LoadTokenData()
	if err != nil {
		return nil
	}
	provider := appTokenProvider(storage, stored, login.ClientID, login.ClientSecret)
	return newClient(core.NewBaseClientWithProvider(provider), stored.AccessToken, stored.AuthMode)
}

// AgentLogin identifies one named agent: its Linear app and stored token
type AgentLogin struct {
	TokenPath    string
	ClientID     string
	ClientSecret string
	Owner        string // person who owns issues this agent delegates without an owner
}

// NewAgentClient creates a client that acts as a named agent. It uses only the
// given login and ignores LINEAR_* environment variables.
func NewAgentClient(login AgentLogin) *Client {
	storage := token.NewStorage(login.TokenPath)
	handler := oauth.NewHandlerWithClient(login.ClientID, login.ClientSecret, core.GetSharedHTTPClient())

	apiToken := "" // empty until the first request gets a token
	if exists, err := storage.TokenExistsWithError(); err == nil && exists {
		if data, err := storage.LoadTokenData(); err == nil {
			apiToken = data.AccessToken
		}
	}

	client := newClient(core.NewBaseClientWithProvider(token.NewAgentProvider(storage, handler.RequestAgentToken)), apiToken, "agent")
	client.agentOwner = login.Owner
	return client
}

// newClient builds a client with all its sub-clients
func newClient(base *core.BaseClient, apiToken, authMode string) *Client {
	client := &Client{
		base:          base,
		Issues:        issues.NewClient(base),
		Projects:      projects.NewClient(base),
		Comments:      comments.NewClient(base),
		Teams:         teams.NewClient(base),
		Notifications: users.NewNotificationClient(base),
		Workflows:     workflows.NewClient(base),
		Attachments:   attachments.NewClient(base),
		Cycles:        cycles.NewClient(base),
		Documents:     documents.NewClient(base),
		Milestones:    milestones.NewClient(base),
		apiToken:      apiToken,
		authMode:      authMode,
	}

	client.resolver = NewResolver(client)

	return client
}

// NewDefaultClient creates a new Linear API client using default token path
func NewDefaultClient() *Client {
	return NewClientWithTokenPath(token.GetDefaultTokenPath())
}

// GetAPIToken returns the current API token
// Why: Some operations may need direct access to the token,
// such as checking authentication status.
func (c *Client) GetAPIToken() string {
	return c.apiToken
}

// GetHTTPClient returns the underlying HTTP client for testing purposes
func (c *Client) GetHTTPClient() *http.Client {
	return c.base.HTTPClient
}

// SetBase sets the base client (for testing purposes)
func (c *Client) SetBase(base *core.BaseClient) {
	c.base = base
}

// GetBase returns the base client (for testing purposes)
func (c *Client) GetBase() *core.BaseClient {
	return c.base
}

// IsAgentMode returns whether the client is authenticated as an OAuth application
// When true, "me" resolution will use delegateId instead of assigneeId
func (c *Client) IsAgentMode() bool {
	return c.authMode == "agent"
}

// AgentOwner returns the name or email of the person who owns this agent's
// issues by default, or "" when none is configured
func (c *Client) AgentOwner() string {
	return c.agentOwner
}

// GetAuthMode returns the authentication mode: "user", "agent", or "" (legacy token)
// Empty string indicates a legacy token without explicit auth mode
func (c *Client) GetAuthMode() string {
	return c.authMode
}

// TestConnection tests if the client can connect to Linear API
// Why: Users need to verify their authentication and network connectivity
// before attempting other operations.
func (c *Client) TestConnection() error {
	// Delegate to the Teams client to get viewer info as a connection test
	_, err := c.Teams.GetViewer()
	return err
}

// Sub-client accessor methods for service layer
// These provide interface-based access to sub-clients

func (c *Client) CommentClient() *comments.Client {
	return c.Comments
}

func (c *Client) WorkflowClient() *workflows.Client {
	return c.Workflows
}

func (c *Client) IssueClient() *issues.Client {
	return c.Issues
}

func (c *Client) CycleClient() *cycles.Client {
	return c.Cycles
}

func (c *Client) ProjectClient() *projects.Client {
	return c.Projects
}

func (c *Client) TeamClient() *teams.Client {
	return c.Teams
}

func (c *Client) DocumentClient() *documents.Client {
	return c.Documents
}

func (c *Client) MilestoneClient() *milestones.Client {
	return c.Milestones
}

// Direct method delegates for backward compatibility
// These methods maintain the existing API surface while delegating to sub-clients

// Issue operations
func (c *Client) CreateIssue(input *core.IssueCreateInput) (*core.Issue, error) {
	return c.Issues.CreateIssue(input)
}

// GetIssue retrieves an issue with the best context automatically determined
// This is the preferred method for getting issues as it intelligently chooses
// whether to include parent or project context based on the issue's relationships.
func (c *Client) GetIssue(identifierOrID string) (*core.Issue, error) {
	issueID, err := c.issueID(identifierOrID)
	if err != nil {
		return nil, err
	}
	return c.Issues.GetIssueWithBestContext(issueID)
}

// GetIssueBasic retrieves basic issue information without additional context
// Use this when you only need basic issue data without parent/project details.
func (c *Client) GetIssueBasic(issueID string) (*core.Issue, error) {
	return c.Issues.GetIssue(issueID)
}

// DEPRECATED: Use GetIssue() instead, which automatically determines the best context
func (c *Client) GetIssueWithProjectContext(issueID string) (*core.Issue, error) {
	return c.Issues.GetIssueWithProjectContext(issueID)
}

// DEPRECATED: Use GetIssue() instead, which automatically determines the best context
func (c *Client) GetIssueWithParentContext(issueID string) (*core.Issue, error) {
	return c.Issues.GetIssueWithParentContext(issueID)
}

func (c *Client) UpdateIssueState(identifierOrID, stateID string) error {
	issueID, err := c.issueID(identifierOrID)
	if err != nil {
		return err
	}

	return c.Issues.UpdateIssueState(issueID, stateID)
}

// issueID returns the UUID of an issue, given its UUID or identifier
func (c *Client) issueID(identifierOrID string) (string, error) {
	if !identifiers.IsIssueIdentifier(identifierOrID) {
		return identifierOrID, nil
	}
	return c.resolver.ResolveIssue(identifierOrID)
}

// teamID returns the UUID of a team, given its UUID, key or name
func (c *Client) teamID(keyOrName string) (string, error) {
	if identifiers.IsUUID(keyOrName) {
		return keyOrName, nil
	}
	return c.resolver.ResolveTeam(keyOrName)
}

// personID returns the UUID of a person, given their UUID, name or email. An
// agent is an error, but a UUID is not checked.
func (c *Client) personID(nameOrEmail string) (string, error) {
	if identifiers.IsUUID(nameOrEmail) {
		return nameOrEmail, nil
	}
	user, err := c.resolver.ResolveUser(nameOrEmail)
	if err != nil {
		return "", err
	}
	if user.IsApplication {
		return "", errAgentAsAssignee(nameOrEmail)
	}
	return user.ID, nil
}

// errAgentAsAssignee explains that agents are delegates, not assignees
func errAgentAsAssignee(name string) error {
	return &core.ValidationError{
		Field:  "assigneeId",
		Value:  name,
		Reason: "is an agent; set DelegateID instead",
	}
}

// AssignIssue sets the person who owns the issue. It never changes the delegate.
func (c *Client) AssignIssue(identifierOrID, assigneeNameOrEmail string) error {
	issueID, err := c.issueID(identifierOrID)
	if err != nil {
		return err
	}

	if assigneeNameOrEmail == "" { // remove the owner
		return c.Issues.AssignIssue(issueID, "")
	}
	personID, err := c.personID(assigneeNameOrEmail)
	if err != nil {
		return err
	}
	return c.Issues.AssignIssue(issueID, personID)
}

func (c *Client) ListAssignedIssues(limit int) ([]core.Issue, error) {
	return c.Issues.ListAssignedIssues(limit)
}

func (c *Client) GetSubIssues(parentIssueID string) ([]core.SubIssue, error) {
	return c.Issues.GetSubIssues(parentIssueID)
}

func (c *Client) UpdateIssueDescription(issueID, newDescription string) error {
	return c.Issues.UpdateIssueDescription(issueID, newDescription)
}

func (c *Client) UpdateIssueMetadataKey(issueID, key string, value interface{}) error {
	return c.Issues.UpdateIssueMetadataKey(issueID, key, value)
}

func (c *Client) CreateRelation(issueID, relatedIssueID string, relationType core.IssueRelationType) error {
	return c.Issues.CreateRelation(issueID, relatedIssueID, relationType)
}

func (c *Client) RemoveIssueMetadataKey(issueID, key string) error {
	return c.Issues.RemoveIssueMetadataKey(issueID, key)
}

// GetIssueSimplified retrieves basic issue information using a simplified query
// Use this as a fallback when the full context queries fail due to server issues.
func (c *Client) GetIssueSimplified(issueID string) (*core.Issue, error) {
	return c.Issues.GetIssueSimplified(issueID)
}

func (c *Client) GetIssueWithRelations(identifier string) (*core.IssueWithRelations, error) {
	return c.Issues.GetIssueWithRelations(identifier)
}

func (c *Client) UpdateIssue(identifierOrID string, input core.UpdateIssueInput) (*core.Issue, error) {
	issueID, err := c.issueID(identifierOrID)
	if err != nil {
		return nil, err
	}

	for _, reference := range []struct {
		value **string
		find  func(string) (string, error)
	}{
		{&input.AssigneeID, c.personID},
		{&input.ParentID, c.issueID},
		{&input.TeamID, c.teamID},
	} {
		if *reference.value == nil || **reference.value == "" {
			continue
		}
		id, err := reference.find(**reference.value)
		if err != nil {
			return nil, err
		}
		*reference.value = &id
	}
	return c.Issues.UpdateIssue(issueID, input)
}

func (c *Client) ListAllIssues(filter *core.IssueFilter) (*core.ListAllIssuesResult, error) {
	return c.Issues.ListAllIssues(filter)
}

// Project operations
func (c *Client) CreateProject(name, description, teamKeyOrName string) (*core.Project, error) {
	teamID, err := c.teamID(teamKeyOrName)
	if err != nil {
		return nil, err
	}

	return c.Projects.CreateProject(name, description, teamID)
}

func (c *Client) GetProject(projectID string) (*core.Project, error) {
	return c.Projects.GetProject(projectID)
}

func (c *Client) ListAllProjects(limit int) ([]core.Project, error) {
	return c.Projects.ListAllProjects(limit)
}

func (c *Client) ListByTeam(teamID string, limit int) ([]core.Project, error) {
	return c.Projects.ListByTeam(teamID, limit)
}

func (c *Client) ListUserProjects(userID string, limit int) ([]core.Project, error) {
	return c.Projects.ListUserProjects(userID, limit)
}

func (c *Client) UpdateProject(projectID string, input interface{}) (*core.Project, error) {
	// Convert interface{} to the actual type expected by Projects client
	// This is a temporary solution for Phase 1 to maintain flexibility
	return c.Projects.UpdateProject(projectID, input.(projects.UpdateProjectInput))
}

func (c *Client) UpdateProjectState(projectID, state string) error {
	return c.Projects.UpdateProjectState(projectID, state)
}

func (c *Client) UpdateProjectDescription(projectID, newDescription string) error {
	return c.Projects.UpdateProjectDescription(projectID, newDescription)
}

func (c *Client) UpdateProjectMetadataKey(projectID, key string, value interface{}) error {
	return c.Projects.UpdateProjectMetadataKey(projectID, key, value)
}

func (c *Client) RemoveProjectMetadataKey(projectID, key string) error {
	return c.Projects.RemoveProjectMetadataKey(projectID, key)
}

// Cycle operations
func (c *Client) GetCycle(cycleID string) (*core.Cycle, error) {
	return c.Cycles.GetCycle(cycleID)
}

func (c *Client) GetActiveCycle(teamKeyOrName string) (*core.Cycle, error) {
	teamID, err := c.teamID(teamKeyOrName)
	if err != nil {
		return nil, err
	}
	return c.Cycles.GetActiveCycle(teamID)
}

func (c *Client) ListCycles(filter *core.CycleFilter) (*core.CycleSearchResult, error) {
	if filter != nil && filter.TeamID != "" {
		teamID, err := c.teamID(filter.TeamID)
		if err != nil {
			return nil, err
		}
		filter.TeamID = teamID
	}
	return c.Cycles.ListCycles(filter)
}

func (c *Client) CreateCycle(input *core.CreateCycleInput) (*core.Cycle, error) {
	if input != nil && input.TeamID != "" {
		teamID, err := c.teamID(input.TeamID)
		if err != nil {
			return nil, err
		}
		input.TeamID = teamID
	}
	return c.Cycles.CreateCycle(input)
}

func (c *Client) UpdateCycle(cycleID string, input *core.UpdateCycleInput) (*core.Cycle, error) {
	return c.Cycles.UpdateCycle(cycleID, input)
}

func (c *Client) ArchiveCycle(cycleID string) error {
	return c.Cycles.ArchiveCycle(cycleID)
}

func (c *Client) GetCycleIssues(cycleID string, limit int) ([]core.Issue, error) {
	return c.Cycles.GetCycleIssues(cycleID, limit)
}

// Comment operations
func (c *Client) CreateComment(issueID, body string) (*core.Comment, error) {
	return c.Comments.CreateComment(issueID, body)
}

func (c *Client) CreateCommentReply(issueID, parentID, body string) (*core.Comment, error) {
	return c.Comments.CreateCommentReply(issueID, parentID, body)
}

func (c *Client) GetCommentWithReplies(commentID string) (*core.CommentWithReplies, error) {
	return c.Comments.GetCommentWithReplies(commentID)
}

func (c *Client) AddReaction(targetID, emoji string) error {
	return c.Comments.AddReaction(targetID, emoji)
}

// Team operations
func (c *Client) GetTeams() ([]core.Team, error) {
	return c.Teams.GetTeams()
}

func (c *Client) GetTeam(keyOrName string) (*core.Team, error) {
	teamID, err := c.teamID(keyOrName)
	if err != nil {
		return nil, err
	}
	return c.Teams.GetTeam(teamID)
}

func (c *Client) GetTeamEstimateScale(keyOrName string) (*core.EstimateScale, error) {
	team, err := c.GetTeam(keyOrName)
	if err != nil {
		return nil, err
	}
	return team.GetEstimateScale(), nil
}

func (c *Client) GetViewer() (*core.User, error) {
	return c.Teams.GetViewer()
}

func (c *Client) GetAppUserID() (string, error) {
	viewer, err := c.Teams.GetViewer()
	if err != nil {
		return "", err
	}
	return viewer.ID, nil
}

// Notification operations
func (c *Client) GetNotifications(includeRead bool, limit int) ([]core.Notification, error) {
	return c.Notifications.GetNotifications(includeRead, limit)
}

func (c *Client) MarkNotificationAsRead(notificationID string) error {
	return c.Notifications.MarkNotificationRead(notificationID)
}

// Workflow operations
func (c *Client) GetWorkflowStates(teamID string) ([]core.WorkflowState, error) {
	return c.Workflows.GetWorkflowStates(teamID)
}

func (c *Client) GetWorkflowStateByName(teamID, stateName string) (*core.WorkflowState, error) {
	return c.Workflows.GetWorkflowStateByName(teamID, stateName)
}

// User operations
func (c *Client) ListUsers(filter *core.UserFilter) ([]core.User, error) {
	return c.Teams.ListUsers(filter)
}

func (c *Client) ListUsersWithPagination(filter *core.UserFilter) (*core.ListUsersResult, error) {
	return c.Teams.ListUsersWithPagination(filter)
}

// GetUser finds a user by UUID, email or name
func (c *Client) GetUser(idOrEmail string) (*core.User, error) {
	user, err := c.resolver.ResolveUser(idOrEmail)
	if err != nil {
		return nil, err
	}
	return c.Teams.GetUser(user.ID)
}

// Resolver operations (expose resolver functionality)
func (c *Client) ResolveTeamIdentifier(keyOrName string) (string, error) {
	return c.resolver.ResolveTeam(keyOrName)
}

func (c *Client) ResolveIssueIdentifier(identifier string) (string, error) {
	return c.resolver.ResolveIssue(identifier)
}

func (c *Client) ResolveUserIdentifier(nameOrEmail string) (*ResolvedUser, error) {
	return c.resolver.ResolveUser(nameOrEmail)
}

func (c *Client) ResolveCycleIdentifier(numberOrNameOrID string, teamID string) (string, error) {
	return c.resolver.ResolveCycle(numberOrNameOrID, teamID)
}

func (c *Client) ResolveLabelIdentifier(labelName string, teamID string) (string, error) {
	return c.resolver.ResolveLabel(labelName, teamID)
}

func (c *Client) ResolveProjectIdentifier(nameOrID string, teamID string) (string, error) {
	return c.resolver.ResolveProject(nameOrID, teamID)
}

// ResolveMilestoneIdentifier finds a milestone by name or UUID. An empty project
// ID searches the whole workspace.
func (c *Client) ResolveMilestoneIdentifier(nameOrID, projectID string) (string, error) {
	return c.resolver.ResolveMilestone(nameOrID, projectID)
}

// Issue search operations
func (c *Client) SearchIssues(filters *core.IssueSearchFilters) (*core.IssueSearchResult, error) {
	return c.Issues.SearchIssuesEnhanced(filters)
}
