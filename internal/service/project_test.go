package service

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/joa23/linear-cli/internal/format"
	"github.com/joa23/linear-cli/pkg/linear"
	"github.com/joa23/linear-cli/pkg/linear/core"
	"github.com/joa23/linear-cli/pkg/linear/projects"
)

// projectClient answers like a workspace with two statuses of the type
// "started", and records what was sent to change or list projects
type projectClient struct {
	ProjectClientOperations
	projects *projects.Client
	sent     map[string]interface{}
}

func (c *projectClient) ResolveTeamIdentifier(key string) (string, error) { return key + "-id", nil }
func (c *projectClient) ResolveUserIdentifier(name string) (*linear.ResolvedUser, error) {
	return &linear.ResolvedUser{ID: name + "-id"}, nil
}
func (c *projectClient) ProjectClient() *projects.Client { return c.projects }

func newProjectClient(t *testing.T) *projectClient {
	t.Helper()
	client := &projectClient{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Query     string                 `json:"query"`
			Variables map[string]interface{} `json:"variables"`
		}
		_ = json.NewDecoder(r.Body).Decode(&request)
		if strings.Contains(request.Query, "projectStatuses") {
			_, _ = io.WriteString(w, `{"data":{"projectStatuses":{"nodes":[
				{"id":"s-paused","name":"Paused","type":"started"},{"id":"s-progress","name":"In Progress","type":"started"},
				{"id":"s-done","name":"Shipped","type":"completed"}]}}}`)
			return
		}
		client.sent = request.Variables
		const project = `{"id":"p","name":"P","state":"started","status":{"id":"s-paused","name":"Paused","type":"started"}}`
		_, _ = io.WriteString(w, `{"data":{"projects":{"nodes":[`+project+`]},
			"projectCreate":{"success":true,"project":`+project+`},"projectUpdate":{"success":true,"project":`+project+`}}}`)
	}))
	t.Cleanup(server.Close)
	client.projects = projects.NewClient(core.NewTestBaseClient("t", server.URL, server.Client()))
	return client
}

func TestProjectUpdate_Status(t *testing.T) {
	for name, want := range map[string]string{"in progress": "s-progress", "Paused": "s-paused", "completed": "s-done"} {
		client := newProjectClient(t)
		out, err := NewProjectService(client, format.New()).Update("p", &UpdateProjectInput{State: &name})
		if err != nil {
			t.Fatal(err)
		}
		if got := client.sent["input"]; !reflect.DeepEqual(got, map[string]interface{}{"statusId": want}) {
			t.Errorf("%s: sent %v", name, got)
		}
		if !strings.Contains(out, "Paused") {
			t.Errorf("the status name is missing:\n%s", out)
		}
	}
	for name, want := range map[string]string{"started": "Paused, In Progress", "nonsense": "Shipped"} {
		client := newProjectClient(t)
		_, err := NewProjectService(client, format.New()).Update("p", &UpdateProjectInput{State: &name})
		if err == nil || !strings.Contains(err.Error(), want) || client.sent != nil {
			t.Errorf("%s: error = %v, sent %v", name, err, client.sent)
		}
	}
}

func TestProjectCreate_SendsEverythingAtOnce(t *testing.T) {
	client := newProjectClient(t)
	_, err := NewProjectService(client, format.New()).Create(&CreateProjectInput{
		Name: "P", TeamID: "QA", Description: "short", Content: strings.Repeat("long ", 100), State: "Shipped", LeadID: "anna", StartDate: "2027-01-01", EndDate: "2027-02-01",
	})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]interface{}{"name": "P", "teamIds": []interface{}{"QA-id"}, "description": "short", "content": strings.Repeat("long ", 100),
		"statusId": "s-done", "leadId": "anna-id", "startDate": "2027-01-01", "targetDate": "2027-02-01"}
	if got := client.sent["input"]; !reflect.DeepEqual(got, want) {
		t.Errorf("sent %v", got)
	}

	client = newProjectClient(t)
	_, err = NewProjectService(client, format.New()).Create(&CreateProjectInput{Name: "P", TeamID: "QA", Description: strings.Repeat("ä", 256)})
	if err == nil || !strings.Contains(err.Error(), "--content") || client.sent != nil {
		t.Errorf("error = %v", err)
	}
}

func TestProjectSearch_ByStatus(t *testing.T) {
	client := newProjectClient(t)
	out, err := NewProjectService(client, format.New()).Search(&ProjectFilters{Statuses: []string{"started", "Shipped"}}, format.VerbosityCompact, format.OutputJSON)
	if err != nil {
		t.Fatal(err)
	}
	filter, _ := json.Marshal(client.sent["filter"])
	if string(filter) != `{"status":{"id":{"in":["s-paused","s-progress","s-done"]}}}` {
		t.Errorf("filter = %s", filter)
	}
	if !strings.Contains(out, `"name": "Paused"`) || !strings.Contains(out, `"state": "started"`) {
		t.Errorf("output lacks status or state:\n%s", out)
	}
}
