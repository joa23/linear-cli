package issues

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/joa23/linear-cli/pkg/linear/core"
)

const (
	issueWithMoreComments = `{"data":{"issue":{"id":"issue-uuid","identifier":"TL-1","comments":{
		"nodes":[{"id":"c1","body":"newest","parent":{"id":"c2"}}],
		"pageInfo":{"hasNextPage":true,"endCursor":"next"}}}}}`
	issueWithAllComments = `{"data":{"issue":{"id":"issue-uuid","identifier":"TL-1","comments":{
		"nodes":[{"id":"c1","body":"only"}],
		"pageInfo":{"hasNextPage":false,"endCursor":"end"}}}}}`
	remainingComments = `{"data":{"issue":{"comments":{
		"nodes":[{"id":"c2","body":"oldest"}],
		"pageInfo":{"hasNextPage":false,"endCursor":"end"}}}}}`
)

// newCommentsTestClient wires a Client to a test server, so tests see the real
// query and control each response.
func newCommentsTestClient(t *testing.T, handler func(w http.ResponseWriter, body []byte)) *Client {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("failed to read request: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		handler(w, body)
	}))
	t.Cleanup(server.Close)

	return NewClient(core.NewTestBaseClient("test-token", server.URL, server.Client()))
}

func requestQuery(t *testing.T, body []byte) string {
	t.Helper()

	var request struct {
		Query string `json:"query"`
	}
	if err := json.Unmarshal(body, &request); err != nil {
		t.Fatalf("invalid request: %v", err)
	}
	return request.Query
}

// issueGetters are all queries that return an issue with its comments.
var issueGetters = map[string]func(*Client) (*core.Issue, error){
	"GetIssue":                   func(c *Client) (*core.Issue, error) { return c.GetIssue("TL-1") },
	"GetIssueWithProjectContext": func(c *Client) (*core.Issue, error) { return c.GetIssueWithProjectContext("TL-1") },
	"GetIssueWithParentContext":  func(c *Client) (*core.Issue, error) { return c.GetIssueWithParentContext("TL-1") },
}

func TestIssueQueries_LoadRemainingComments(t *testing.T) {
	commentParent := regexp.MustCompile(`(?s)comments\(first: 50\) \{.*parent \{\s*id\s*\}.*pageInfo \{`)

	for name, get := range issueGetters {
		t.Run(name, func(t *testing.T) {
			var bodies []string
			client := newCommentsTestClient(t, func(w http.ResponseWriter, body []byte) {
				bodies = append(bodies, string(body))
				if len(bodies) == 1 {
					if !commentParent.MatchString(requestQuery(t, body)) {
						t.Error("query must request the comment parent and pageInfo")
					}
					_, _ = w.Write([]byte(issueWithMoreComments))
					return
				}
				_, _ = w.Write([]byte(remainingComments))
			})

			issue, err := get(client)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			nodes := issue.Comments.Nodes
			if len(nodes) != 2 || nodes[0].ID != "c1" || nodes[1].ID != "c2" {
				t.Fatalf("comments = %#v, want c1 and c2", nodes)
			}
			if nodes[0].Parent == nil || nodes[0].Parent.ID != "c2" {
				t.Errorf("reply parent = %#v, want c2", nodes[0].Parent)
			}
			if len(bodies) != 2 || !strings.Contains(bodies[1], `"after":"next"`) {
				t.Errorf("second request must continue after the first page, got %d requests", len(bodies))
			}
		})
	}
}

func TestIssueQueries_OnePageNeedsNoExtraRequest(t *testing.T) {
	for name, get := range issueGetters {
		t.Run(name, func(t *testing.T) {
			requests := 0
			client := newCommentsTestClient(t, func(w http.ResponseWriter, _ []byte) {
				requests++
				_, _ = w.Write([]byte(issueWithAllComments))
			})

			issue, err := get(client)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(issue.Comments.Nodes) != 1 || requests != 1 {
				t.Errorf("got %d comments in %d requests, want 1 in 1", len(issue.Comments.Nodes), requests)
			}
		})
	}
}

func TestGetIssue_FailsWhenRemainingCommentsCannotBeLoaded(t *testing.T) {
	requests := 0
	client := newCommentsTestClient(t, func(w http.ResponseWriter, _ []byte) {
		requests++
		if requests == 1 {
			_, _ = w.Write([]byte(issueWithMoreComments))
			return
		}
		_, _ = w.Write([]byte(`{"errors":[{"message":"boom"}]}`))
	})

	if _, err := client.GetIssue("TL-1"); err == nil || !strings.Contains(err.Error(), "remaining comments") {
		t.Fatalf("got error %v, want one about the remaining comments", err)
	}
}
