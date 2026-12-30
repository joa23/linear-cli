package service

import (
	"strings"
	"testing"

	"github.com/joa23/linear-cli/internal/format"
	"github.com/joa23/linear-cli/pkg/linear"
	"github.com/joa23/linear-cli/pkg/linear/core"
)

// ownershipClient is a fake Linear with known people and agents. The embedded
// interface panics on any call these tests do not expect.
type ownershipClient struct {
	IssueClientOperations

	me         string // key into directory
	agentOwner string
	issue      *core.Issue

	updated *core.UpdateIssueInput
	created *core.IssueCreateInput
	search  *core.IssueSearchFilters
}

var directory = map[string]linear.ResolvedUser{
	"stefan":  {ID: "stefan-id"},
	"anna":    {ID: "anna-id"},
	"builder": {ID: "builder-id", IsApplication: true},
}

func (c *ownershipClient) ResolveUserIdentifier(name string) (*linear.ResolvedUser, error) {
	if name == "me" {
		name = c.me
	}
	user, ok := directory[name]
	if !ok {
		return nil, &core.NotFoundError{ResourceType: "user", ResourceID: name}
	}
	return &user, nil
}
func (c *ownershipClient) AgentOwner() string                           { return c.agentOwner }
func (c *ownershipClient) GetIssue(string) (*core.Issue, error)         { return c.issue, nil }
func (c *ownershipClient) ResolveTeamIdentifier(string) (string, error) { return "team-id", nil }
func (c *ownershipClient) UpdateIssue(_ string, in core.UpdateIssueInput) (*core.Issue, error) {
	c.updated = &in
	return c.issue, nil
}
func (c *ownershipClient) CreateIssue(in *core.IssueCreateInput) (*core.Issue, error) {
	c.created = in
	return &core.Issue{Identifier: "QA-1"}, nil
}
func (c *ownershipClient) SearchIssues(f *core.IssueSearchFilters) (*core.IssueSearchResult, error) {
	c.search = f
	return &core.IssueSearchResult{}, nil
}

func str(s string) *string { return &s }

// show renders an update field: "-" means "not sent", "" means "cleared".
func show(s *string) string {
	if s == nil {
		return "-"
	}
	return *s
}

func TestUpdate_AssignAndDelegate(t *testing.T) {
	owned := &core.User{ID: "anna-id"}
	tests := []struct {
		name               string
		me, agentOwner     string
		currentOwner       *core.User
		assignee, delegate *string
		wantAssignee       string
		wantDelegate       string
		wantErr            string
	}{
		{name: "assign leaves the agent alone", me: "stefan", assignee: str("anna"), wantAssignee: "anna-id", wantDelegate: "-"},
		{name: "unassign", me: "stefan", currentOwner: owned, assignee: str("none"), wantAssignee: "", wantDelegate: "-"},
		{name: "delegate keeps the owner", me: "stefan", currentOwner: owned, delegate: str("builder"), wantAssignee: "-", wantDelegate: "builder-id"},
		{name: "delegate without owner makes me the owner", me: "stefan", delegate: str("builder"), wantAssignee: "stefan-id", wantDelegate: "builder-id"},
		{name: "agent delegates without owner uses its configured owner", me: "builder", agentOwner: "anna", delegate: str("me"), wantAssignee: "anna-id", wantDelegate: "builder-id"},
		{name: "agent without configured owner", me: "builder", delegate: str("me"), wantErr: "no owner"},
		{name: "remove delegate keeps the owner", me: "stefan", currentOwner: owned, delegate: str("none"), wantAssignee: "-", wantDelegate: ""},
		{name: "remove delegate never sets an owner", me: "stefan", delegate: str("none"), wantAssignee: "-", wantDelegate: ""},
		{name: "both at once", me: "stefan", assignee: str("anna"), delegate: str("builder"), wantAssignee: "anna-id", wantDelegate: "builder-id"},
		{name: "explicitly no owner", me: "stefan", assignee: str("none"), delegate: str("builder"), wantAssignee: "", wantDelegate: "builder-id"},
		{name: "agent as assignee", me: "stefan", assignee: str("builder"), wantErr: "--delegate builder"},
		{name: "agent assigns me", me: "builder", assignee: str("me"), wantErr: "--delegate me"},
		{name: "person as delegate", me: "stefan", delegate: str("anna"), wantErr: "--assignee anna"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := &ownershipClient{me: tt.me, agentOwner: tt.agentOwner,
				issue: &core.Issue{ID: "issue-id", Identifier: "QA-1", Assignee: tt.currentOwner}}
			_, err := NewIssueService(client, format.New()).Update("QA-1",
				&UpdateIssueInput{AssigneeID: tt.assignee, DelegateID: tt.delegate})
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("error = %v, want it to contain %q", err, tt.wantErr)
				}
				if client.updated != nil {
					t.Fatal("the issue was changed despite the error")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got := show(client.updated.AssigneeID); got != tt.wantAssignee {
				t.Errorf("assignee = %q, want %q", got, tt.wantAssignee)
			}
			if got := show(client.updated.DelegateID); got != tt.wantDelegate {
				t.Errorf("delegate = %q, want %q", got, tt.wantDelegate)
			}
		})
	}
}

func TestCreate_AssignAndDelegate(t *testing.T) {
	tests := []struct {
		name, assignee, delegate   string
		wantAssignee, wantDelegate string
	}{
		{"neither", "", "", "", ""},
		{"assign only", "anna", "", "anna-id", ""},
		{"delegate only makes me the owner", "", "builder", "stefan-id", "builder-id"},
		{"both", "anna", "builder", "anna-id", "builder-id"},
		{"explicitly no owner", "none", "builder", "", "builder-id"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := &ownershipClient{me: "stefan"}
			_, err := NewIssueService(client, format.New()).Create(&CreateIssueInput{
				Title: "T", TeamID: "QA", AssigneeID: tt.assignee, DelegateID: tt.delegate}, format.OutputText)
			if err != nil {
				t.Fatal(err)
			}
			if client.created.AssigneeID != tt.wantAssignee || client.created.DelegateID != tt.wantDelegate {
				t.Errorf("got assignee=%q delegate=%q, want %q and %q", client.created.AssigneeID,
					client.created.DelegateID, tt.wantAssignee, tt.wantDelegate)
			}
		})
	}
}

func TestSearch_AssigneeAndDelegateFilters(t *testing.T) {
	tests := []struct {
		name, me, assignee, delegate string
		wantAssignee, wantDelegate   string
		wantErr                      string
	}{
		{name: "my tickets", me: "stefan", assignee: "me", wantAssignee: "stefan-id"},
		{name: "agent pulls its tickets", me: "builder", delegate: "me", wantDelegate: "builder-id"},
		{name: "a person looks at an agent's tickets", me: "stefan", delegate: "builder", wantDelegate: "builder-id"},
		{name: "none", me: "stefan", assignee: "none", delegate: "none", wantAssignee: core.NoUser, wantDelegate: core.NoUser},
		{name: "agent uses the old flag", me: "builder", assignee: "me", wantErr: "--delegate me"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := &ownershipClient{me: tt.me}
			_, err := NewIssueService(client, format.New()).SearchWithOutput(
				&SearchFilters{AssigneeID: tt.assignee, DelegateID: tt.delegate}, format.VerbosityCompact, format.OutputText)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("error = %v, want it to contain %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if client.search.AssigneeID != tt.wantAssignee || client.search.DelegateID != tt.wantDelegate {
				t.Errorf("got assignee=%q delegate=%q, want %q and %q", client.search.AssigneeID,
					client.search.DelegateID, tt.wantAssignee, tt.wantDelegate)
			}
		})
	}
}
