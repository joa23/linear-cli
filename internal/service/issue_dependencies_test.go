package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/joa23/linear-cli/internal/format"
	"github.com/joa23/linear-cli/pkg/linear/core"
	"github.com/joa23/linear-cli/pkg/linear/issues"
)

// graphClient serves a fixed graph of blocked issues, one issue per page, and
// records the filters of the final issue search.
type graphClient struct {
	mockSearchClient
	issues  *issues.Client
	filters *core.IssueSearchFilters
}

func (c *graphClient) IssueClient() *issues.Client { return c.issues }
func (c *graphClient) SearchIssues(f *core.IssueSearchFilters) (*core.IssueSearchResult, error) {
	c.filters = f
	return &core.IssueSearchResult{}, nil
}

// A blocks B, B blocks C, C blocks A (a loop of three); D blocks E, E blocks F
var testGraph = [][2]string{{"A", "B"}, {"B", "C"}, {"C", "A"}, {"D", "E"}, {"E", "F"}}

func issueReply(name string) string {
	var blocks, blockedBy []string
	for _, edge := range testGraph {
		if edge[0] == name {
			blocks = append(blocks, fmt.Sprintf(`{"type":"blocks","relatedIssue":{"id":"%s-id","identifier":"%s"}}`, edge[1], edge[1]))
		}
		if edge[1] == name {
			blockedBy = append(blockedBy, fmt.Sprintf(`{"type":"blocks","issue":{"id":"%s-id","identifier":"%s"}}`, edge[0], edge[0]))
		}
	}
	blocks = append(blocks, `{"type":"related","relatedIssue":{"id":"X-id","identifier":"X"}}`)
	return fmt.Sprintf(`{"id":"%s-id","identifier":"%s","relations":{"nodes":[%s]},"inverseRelations":{"nodes":[%s]}}`,
		name, name, strings.Join(blocks, ","), strings.Join(blockedBy, ","))
}

func newGraphClient(t *testing.T) *graphClient {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Variables map[string]interface{} `json:"variables"`
		}
		_ = json.NewDecoder(r.Body).Decode(&request)
		if id, ok := request.Variables["id"].(string); ok {
			_, _ = io.WriteString(w, `{"data":{"issue":`+issueReply(id)+`}}`)
			return
		}
		at := 0
		if after, ok := request.Variables["after"].(string); ok {
			_, _ = fmt.Sscan(after, &at)
		}
		const names = "ABCDEF"
		_, _ = fmt.Fprintf(w, `{"data":{"issues":{"nodes":[%s],"pageInfo":{"hasNextPage":%t,"endCursor":"%d"}}}}`,
			issueReply(names[at:at+1]), at+1 < len(names), at+1)
	}))
	t.Cleanup(server.Close)
	return &graphClient{issues: issues.NewClient(core.NewTestBaseClient("t", server.URL, server.Client()))}
}

func TestSearch_DependencyFilters(t *testing.T) {
	tests := []struct {
		name    string
		opts    SearchOptions
		want    []string // IDs that Linear is asked for
		exclude []string
		blocked bool
		noQuery bool // nothing can match
	}{
		{name: "has blockers", opts: SearchOptions{HasBlockers: true}, blocked: true},
		{name: "has dependencies", opts: SearchOptions{HasDeps: true}, blocked: true},
		{name: "blocked by", opts: SearchOptions{BlockedBy: "D"}, want: []string{"E-id"}},
		{name: "blocks", opts: SearchOptions{Blocks: "F"}, want: []string{"E-id"}},
		{name: "blocked by and blocks", opts: SearchOptions{BlockedBy: "A", Blocks: "C"}, want: []string{"B-id"}},
		{name: "nothing in common", opts: SearchOptions{BlockedBy: "A", Blocks: "F"}, noQuery: true},
		{name: "loop of three", opts: SearchOptions{HasCircular: true}, want: []string{"A-id", "B-id", "C-id"}},
		{name: "chain of at most one; loops never end", opts: SearchOptions{MaxDepth: 1}, exclude: []string{"A-id", "B-id", "C-id", "D-id"}},
		{name: "chain of at most two", opts: SearchOptions{MaxDepth: 2}, exclude: []string{"A-id", "B-id", "C-id"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := newGraphClient(t)
			out, err := NewSearchService(client, format.New()).Search(&tt.opts, format.VerbosityCompact, format.OutputJSON)
			if err != nil {
				t.Fatal(err)
			}
			if tt.noQuery {
				if client.filters != nil || out != "[]" {
					t.Errorf("filters = %+v, output = %q", client.filters, out)
				}
				return
			}
			sort.Strings(client.filters.IDs)
			sort.Strings(client.filters.ExcludeIDs)
			if !reflect.DeepEqual(client.filters.IDs, tt.want) || !reflect.DeepEqual(client.filters.ExcludeIDs, tt.exclude) || client.filters.Blocked != tt.blocked {
				t.Errorf("only %v, not %v, blocked %v", client.filters.IDs, client.filters.ExcludeIDs, client.filters.Blocked)
			}
		})
	}
}

// linkFailureClient creates the issue but cannot link it
type linkFailureClient struct{ ownershipClient }

func (*linkFailureClient) CreateRelation(string, string, core.IssueRelationType) error {
	return errors.New("no such issue")
}

// Without the identifier in the error, a caller repeats the create command and
// gets a second issue.
func TestCreate_FailedLinkNamesTheCreatedIssue(t *testing.T) {
	_, err := NewIssueService(&linkFailureClient{}, format.New()).
		Create(&CreateIssueInput{Title: "t", TeamID: "QA", BlockedBy: []string{"QA-404"}}, format.OutputText)
	if err == nil || !strings.Contains(err.Error(), "QA-1 was created") || !strings.Contains(err.Error(), "QA-404") {
		t.Errorf("error = %v", err)
	}
}

// treeClient answers for the task export: P has the child F; see testGraph
type treeClient struct {
	IssueClientOperations
	graph *graphClient
}

func (c *treeClient) IssueClient() *issues.Client { return c.graph.issues }
func (c *treeClient) GetIssue(id string) (*core.Issue, error) {
	issue := &core.Issue{ID: id + "-id", Identifier: id}
	if id == "P" {
		issue.Children.Nodes = []core.SubIssue{{Identifier: "F"}}
	}
	return issue, nil
}

func TestTaskExport_FollowsChildrenAndBlockers(t *testing.T) {
	service := NewTaskExportService(&treeClient{graph: newGraphClient(t)})
	result, err := service.Export("P", "", true) // F is a child of P; E blocks F; D blocks E
	if err != nil {
		t.Fatal(err)
	}
	if result.TotalTasks != 4 || result.DependencyCount != 3 {
		t.Errorf("got %d tasks and %d links, want 4 and 3", result.TotalTasks, result.DependencyCount)
	}
	_, err = service.Export("A", "", true)
	if err == nil || !strings.Contains(err.Error(), "A, B, C") {
		t.Errorf("the loop is not reported: %v", err)
	}
}
