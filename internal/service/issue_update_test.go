package service

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/joa23/linear-cli/internal/format"
	"github.com/joa23/linear-cli/pkg/linear/core"
	"github.com/joa23/linear-cli/pkg/linear/workflows"
)

// updateClient resolves every name to "<name>-id" and records the team that
// was used, so tests can see in which team a name was looked up.
type updateClient struct {
	ownershipClient
	workflow  *workflows.Client
	relations []string
}

func (c *updateClient) ResolveTeamIdentifier(key string) (string, error) { return key + "-id", nil }
func (c *updateClient) ResolveProjectIdentifier(name, team string) (string, error) {
	return name + "@" + team, nil
}
func (c *updateClient) ResolveCycleIdentifier(name, team string) (string, error) {
	return name + "@" + team, nil
}
func (c *updateClient) ResolveLabelIdentifier(name, team string) (string, error) {
	return name + "@" + team, nil
}
func (c *updateClient) WorkflowClient() *workflows.Client { return c.workflow }
func (c *updateClient) CreateRelation(from, to string, kind core.IssueRelationType) error {
	c.relations = append(c.relations, from+" "+string(kind)+" "+to)
	return nil
}

func newUpdateClient(t *testing.T, labels ...string) *updateClient {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"data":{"team":{"states":{"nodes":[{"id":"done-id","name":"Done"}]}},"workflowStates":{"nodes":[{"id":"done-id","name":"Done"}]}}}`)
	}))
	t.Cleanup(server.Close)

	issue := &core.Issue{ID: "issue-id", Identifier: "CEN-1", Assignee: &core.User{ID: "anna-id"}}
	data := `{"nodes":[`
	for i, label := range labels {
		if i > 0 {
			data += ","
		}
		data += `{"id":"` + label + `"}`
	}
	if err := json.Unmarshal([]byte(`{"labels":`+data+`]}}`), issue); err != nil {
		t.Fatal(err)
	}
	client := &updateClient{workflow: workflows.NewClient(core.NewTestBaseClient("t", server.URL, server.Client()))}
	client.me, client.issue = "stefan", issue
	return client
}

func TestUpdate_ResolvesNames(t *testing.T) {
	priority := 2
	tests := []struct {
		name   string
		labels []string
		input  UpdateIssueInput
		want   core.UpdateIssueInput
	}{
		{"plain fields", nil, UpdateIssueInput{Title: str("T"), Description: str("D"), Priority: &priority, DueDate: str("2027-01-01"), ParentID: str("CEN-9")},
			core.UpdateIssueInput{Title: str("T"), Description: str("D"), Priority: &priority, DueDate: str("2027-01-01"), ParentID: str("CEN-9")}},
		{"none clears", nil, UpdateIssueInput{ProjectID: str("none"), CycleID: str("None"), ParentID: str("none"), DueDate: str("none")},
			core.UpdateIssueInput{ProjectID: str(""), CycleID: str(""), ParentID: str(""), DueDate: str("")}},
		{"no labels", []string{"old"}, UpdateIssueInput{LabelIDs: []string{"none"}}, core.UpdateIssueInput{LabelIDs: []string{}}},
		{"milestone of the new project", nil, UpdateIssueInput{ProjectID: str("P"), MilestoneID: str("Beta")},
			core.UpdateIssueInput{ProjectID: str("P@CEN-id"), MilestoneID: str("Beta@P@CEN-id")}},
		{"clear milestone", nil, UpdateIssueInput{MilestoneID: str("none")}, core.UpdateIssueInput{MilestoneID: str("")}},
		{"state", nil, UpdateIssueInput{StateID: str("done")}, core.UpdateIssueInput{StateID: str("done-id")}},
		{"project in the issue's team", nil, UpdateIssueInput{ProjectID: str("p")}, core.UpdateIssueInput{ProjectID: str("p@CEN-id")}},
		{"cycle in the issue's team", nil, UpdateIssueInput{CycleID: str("65")}, core.UpdateIssueInput{CycleID: str("65@CEN-id")}},
		{"cycle in the new team", nil, UpdateIssueInput{CycleID: str("65"), TeamID: str("QA")}, core.UpdateIssueInput{CycleID: str("65@QA-id"), TeamID: str("QA-id")}},
		{"replace labels", []string{"old"}, UpdateIssueInput{LabelIDs: []string{"a", "b"}}, core.UpdateIssueInput{LabelIDs: []string{"a@CEN-id", "b@CEN-id"}}},
		{"replace labels in the new team", nil, UpdateIssueInput{LabelIDs: []string{"a"}, TeamID: str("QA")}, core.UpdateIssueInput{LabelIDs: []string{"a@QA-id"}, TeamID: str("QA-id")}},
		{"add and remove labels", []string{"keep", "x@CEN-id"}, UpdateIssueInput{AddLabelIDs: []string{"a"}, RemoveLabelIDs: []string{"x"}},
			core.UpdateIssueInput{LabelIDs: []string{"a@CEN-id", "keep"}}},
		{"remove the last label", []string{"x@CEN-id"}, UpdateIssueInput{RemoveLabelIDs: []string{"x"}}, core.UpdateIssueInput{LabelIDs: []string{}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := newUpdateClient(t, tt.labels...)
			if _, err := NewIssueService(client, format.New()).Update("CEN-1", &tt.input); err != nil {
				t.Fatal(err)
			}
			if client.updated == nil {
				t.Fatal("Linear was not asked to change anything")
			}
			sort.Strings(client.updated.LabelIDs)
			if !reflect.DeepEqual(*client.updated, tt.want) {
				got, _ := json.Marshal(client.updated)
				want, _ := json.Marshal(tt.want)
				t.Errorf("sent %s, want %s", got, want)
			}
		})
	}
}

func TestUpdate_OnlyRelations(t *testing.T) {
	client := newUpdateClient(t)
	_, err := NewIssueService(client, format.New()).Update("CEN-1", &UpdateIssueInput{DependsOn: []string{"CEN-2"}, BlockedBy: []string{"CEN-3"}})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"CEN-2 blocks CEN-1", "CEN-3 blocks CEN-1"}; !reflect.DeepEqual(client.relations, want) {
		t.Errorf("relations = %v, want %v", client.relations, want)
	}
	if client.updated != nil {
		t.Error("an update without field changes was sent")
	}
}

func TestUpdate_UnknownState(t *testing.T) {
	client := newUpdateClient(t)
	_, err := NewIssueService(client, format.New()).Update("CEN-1", &UpdateIssueInput{StateID: str("Nope")})
	if err == nil || !strings.Contains(err.Error(), "Nope") {
		t.Errorf("error = %v", err)
	}
}

func (m *updateClient) ResolveMilestoneIdentifier(nameOrID, projectID string) (string, error) {
	return nameOrID + "@" + projectID, nil
}

func TestUpdate_MilestoneNeedsAProject(t *testing.T) {
	client := newUpdateClient(t)
	_, err := NewIssueService(client, format.New()).Update("CEN-1", &UpdateIssueInput{MilestoneID: str("Beta")})
	if err == nil || !strings.Contains(err.Error(), "add --project") {
		t.Errorf("error = %v", err)
	}
}
