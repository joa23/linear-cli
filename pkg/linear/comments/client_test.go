package comments

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/joa23/linear-cli/pkg/linear/core"
)

type commentsRequest struct {
	Query     string `json:"query"`
	Variables struct {
		After string `json:"after"`
	} `json:"variables"`
}

// newTestClient serves one canned "comments" connection per cursor and records
// the requests, so tests see the real query and the real paging behavior.
func newTestClient(t *testing.T, pages map[string]string) (*Client, *[]commentsRequest) {
	t.Helper()

	requests := &[]commentsRequest{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req commentsRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("invalid request: %v", err)
		}
		*requests = append(*requests, req)
		if len(*requests) > 10 {
			t.Error("client keeps requesting pages")
			http.Error(w, "too many requests", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"data":{"issue":{"comments":%s}}}`, pages[req.Variables.After])
	}))
	t.Cleanup(server.Close)

	return NewClient(core.NewTestBaseClient("test-token", server.URL, server.Client())), requests
}

func TestGetIssueComments_FollowsAllPages(t *testing.T) {
	client, requests := newTestClient(t, map[string]string{
		"":   `{"nodes":[{"id":"c1","body":"one","user":{"id":"u","name":"Ann"}}],"pageInfo":{"hasNextPage":true,"endCursor":"p2"}}`,
		"p2": `{"nodes":[{"id":"c2","body":"two","user":null,"parent":{"id":"c1"}}],"pageInfo":{"hasNextPage":true,"endCursor":"p3"}}`,
		"p3": `{"nodes":[{"id":"c3","body":"three"}],"pageInfo":{"hasNextPage":false,"endCursor":"end"}}`,
	})

	got, err := client.GetIssueComments("issue-uuid")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	ids := []string{}
	for _, c := range got {
		ids = append(ids, c.ID)
	}
	if strings.Join(ids, ",") != "c1,c2,c3" {
		t.Errorf("comments = %v, want c1, c2, c3 in order", ids)
	}
	if len(*requests) != 3 {
		t.Errorf("made %d requests, want 3", len(*requests))
	}
	if got[0].User.Name != "Ann" {
		t.Errorf("user = %q, want Ann", got[0].User.Name)
	}
	if got[0].Parent != nil || got[1].Parent == nil || got[1].Parent.ID != "c1" {
		t.Errorf("parents = %#v, %#v; want nil, c1", got[0].Parent, got[1].Parent)
	}
}

func TestGetIssueComments_NoComments(t *testing.T) {
	client, requests := newTestClient(t, map[string]string{
		"": `{"nodes":[],"pageInfo":{"hasNextPage":false,"endCursor":null}}`,
	})

	got, err := client.GetIssueComments("issue-uuid")
	if err != nil || len(got) != 0 {
		t.Fatalf("got %v, %v; want no comments and no error", got, err)
	}
	if len(*requests) != 1 {
		t.Errorf("made %d requests, want 1", len(*requests))
	}
}

func TestGetIssueComments_FailsInsteadOfLoopingOrTruncating(t *testing.T) {
	tests := map[string]map[string]string{
		"missing cursor": {
			"": `{"nodes":[{"id":"c1"}],"pageInfo":{"hasNextPage":true,"endCursor":null}}`,
		},
		"repeated cursor": {
			"":   `{"nodes":[{"id":"c1"}],"pageInfo":{"hasNextPage":true,"endCursor":"p2"}}`,
			"p2": `{"nodes":[{"id":"c2"}],"pageInfo":{"hasNextPage":true,"endCursor":"p2"}}`,
		},
	}
	for name, pages := range tests {
		t.Run(name, func(t *testing.T) {
			client, _ := newTestClient(t, pages)
			if got, err := client.GetIssueComments("issue-uuid"); err == nil {
				t.Fatalf("got %d comments without an error, want an error", len(got))
			}
		})
	}
}

func TestLoadAllComments(t *testing.T) {
	const lastPage = `{"nodes":[{"id":"c2"}],"pageInfo":{"hasNextPage":false,"endCursor":"end"}}`
	firstPage := func(info *core.PageInfo) *core.CommentConnection {
		return &core.CommentConnection{Nodes: []core.Comment{{ID: "c1"}}, PageInfo: info}
	}

	tests := []struct {
		name         string
		comments     *core.CommentConnection
		pages        map[string]string
		wantIDs      string
		wantRequests int
		wantErr      bool
	}{
		{"complete first page needs no request", firstPage(&core.PageInfo{EndCursor: "end"}), nil, "c1", 0, false},
		{"continues after the first page", firstPage(&core.PageInfo{HasNextPage: true, EndCursor: "p2"}), map[string]string{"p2": lastPage}, "c1,c2", 1, false},
		{"loads comments that were not requested", nil, map[string]string{"": lastPage}, "c2", 1, false},
		{"missing cursor is an error", firstPage(&core.PageInfo{HasNextPage: true}), nil, "", 0, true},
		{"failed page is an error", firstPage(&core.PageInfo{HasNextPage: true, EndCursor: "p2"}), map[string]string{"p2": `"broken"`}, "", 1, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client, requests := newTestClient(t, tt.pages)
			issue := &core.Issue{ID: "issue-uuid", Comments: tt.comments}

			err := client.LoadAllComments(issue)
			if (err != nil) != tt.wantErr {
				t.Fatalf("error = %v, want error: %v", err, tt.wantErr)
			}
			if len(*requests) != tt.wantRequests {
				t.Errorf("made %d requests, want %d", len(*requests), tt.wantRequests)
			}
			if tt.wantErr {
				return
			}
			ids := []string{}
			for _, c := range issue.Comments.Nodes {
				ids = append(ids, c.ID)
			}
			if got := strings.Join(ids, ","); got != tt.wantIDs {
				t.Errorf("comments = %s, want %s", got, tt.wantIDs)
			}
		})
	}
}
