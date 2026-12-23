package issues

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"

	"github.com/joa23/linear-cli/pkg/linear/core"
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

// Resolving an identifier must not pull in a long comment history, but callers
// that show comments need to know that there are more, and where to continue.
func TestIssueQueries_ReturnFirstCommentPageAndItsCursor(t *testing.T) {
	commentFields := regexp.MustCompile(`(?s)comments\(first: 50\) \{.*parent \{\s*id\s*\}.*pageInfo \{`)

	for name, get := range issueGetters {
		t.Run(name, func(t *testing.T) {
			requests := 0
			client := newCommentsTestClient(t, func(w http.ResponseWriter, body []byte) {
				requests++
				if !commentFields.MatchString(requestQuery(t, body)) {
					t.Error("query must request the comment parent and pageInfo")
				}
				_, _ = w.Write([]byte(`{"data":{"issue":{"id":"issue-uuid","identifier":"TL-1","comments":{
					"nodes":[{"id":"c1","body":"newest","parent":{"id":"c2"}}],
					"pageInfo":{"hasNextPage":true,"endCursor":"next"}}}}}`))
			})

			issue, err := get(client)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if requests != 1 {
				t.Errorf("made %d requests, want 1", requests)
			}
			comments := issue.Comments
			if len(comments.Nodes) != 1 || comments.Nodes[0].Parent == nil || comments.Nodes[0].Parent.ID != "c2" {
				t.Errorf("comments = %#v, want c1 as a reply to c2", comments.Nodes)
			}
			if comments.PageInfo == nil || !comments.PageInfo.HasNextPage || comments.PageInfo.EndCursor != "next" {
				t.Errorf("pageInfo = %#v, want the cursor of the next page", comments.PageInfo)
			}
		})
	}
}
