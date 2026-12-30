package issues

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/joa23/linear-cli/pkg/linear/core"
)

type sentRequest struct {
	Query string                 `json:"query"`
	Raw   map[string]interface{} `json:"variables"`
}

// capture runs call against a fake API and returns the request it sent.
func capture(t *testing.T, reply string, call func(*Client) error) sentRequest {
	t.Helper()
	var sent sentRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&sent)
		_, _ = io.WriteString(w, reply)
	}))
	defer server.Close()
	if err := call(NewClient(core.NewTestBaseClient("token", server.URL, server.Client()))); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(sent.Query, "delegate {") {
		t.Error("the query does not ask for the delegate")
	}
	return sent
}

func TestSearchIssues_OwnershipFilters(t *testing.T) {
	byID := func(id string) interface{} {
		return map[string]interface{}{"id": map[string]interface{}{"eq": id}}
	}
	empty := map[string]interface{}{"null": true}

	tests := []struct {
		name    string
		filters core.IssueSearchFilters
		want    map[string]interface{}
	}{
		{"delegate only", core.IssueSearchFilters{DelegateID: "agent"}, map[string]interface{}{"delegate": byID("agent")}},
		{"both", core.IssueSearchFilters{AssigneeID: "person", DelegateID: "agent"}, map[string]interface{}{"assignee": byID("person"), "delegate": byID("agent")}},
		{"none", core.IssueSearchFilters{AssigneeID: core.NoUser, DelegateID: core.NoUser}, map[string]interface{}{"assignee": empty, "delegate": empty}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sent := capture(t, `{"data":{"issues":{"nodes":[]}}}`, func(c *Client) error {
				_, err := c.SearchIssuesEnhanced(&tt.filters)
				return err
			})
			if got := sent.Raw["filter"]; !reflect.DeepEqual(got, tt.want) {
				t.Errorf("filter = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestCreateIssue_SendsAssigneeAndDelegate(t *testing.T) {
	sent := capture(t, `{"data":{"issueCreate":{"success":true,"issue":{"id":"1"}}}}`, func(c *Client) error {
		_, err := c.CreateIssue(&core.IssueCreateInput{Title: "T", TeamID: "team", AssigneeID: "person", DelegateID: "agent"})
		return err
	})
	input := sent.Raw["input"].(map[string]interface{})
	if input["assigneeId"] != "person" || input["delegateId"] != "agent" {
		t.Errorf("input = %v", input)
	}
}
