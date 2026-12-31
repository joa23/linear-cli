package service

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/joa23/linear-cli/internal/format"
	"github.com/joa23/linear-cli/pkg/linear"
	"github.com/joa23/linear-cli/pkg/linear/core"
	"github.com/joa23/linear-cli/pkg/linear/cycles"
)

// analyzeClient knows two past cycles; "broken" cannot be loaded
type analyzeClient struct {
	CycleClientOperations
	cycles []core.Cycle
	client *cycles.Client
	limit  int
}

func (c *analyzeClient) ResolveTeamIdentifier(string) (string, error) { return "team-id", nil }
func (c *analyzeClient) ResolveUserIdentifier(name string) (*linear.ResolvedUser, error) {
	return &linear.ResolvedUser{ID: name + "-id"}, nil
}
func (c *analyzeClient) ListCycles(filter *core.CycleFilter) (*core.CycleSearchResult, error) {
	c.limit = filter.Limit
	return &core.CycleSearchResult{Cycles: c.cycles}, nil
}
func (c *analyzeClient) CycleClient() *cycles.Client { return c.client }

func newAnalyzeClient(t *testing.T, ids ...string) *analyzeClient {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Query     string                 `json:"query"`
			Variables map[string]interface{} `json:"variables"`
		}
		_ = json.NewDecoder(r.Body).Decode(&request)
		switch {
		case strings.Contains(request.Query, "GetCycleIssues"):
			// Two pages, filtered by owner as Linear does
			nodes, more := "", false
			if filter, _ := json.Marshal(request.Variables["filter"]); strings.Contains(string(filter), "anna-id") {
				nodes, more = `{"id":"1","estimate":3,"state":{"id":"s","name":"Done"},"assignee":{"id":"anna-id","name":"Anna"}}`, request.Variables["after"] == nil
			}
			_, _ = fmt.Fprintf(w, `{"data":{"cycle":{"issues":{"nodes":[%s],"pageInfo":{"hasNextPage":%t,"endCursor":"p2"}}}}}`, nodes, more)
		case request.Variables["id"] == "broken":
			_, _ = io.WriteString(w, `{"data":{}}`)
		default:
			_, _ = io.WriteString(w, `{"data":{"cycle":{"id":"c1","number":1,"team":{"id":"team-id","name":"Core"},
				"scopeHistory":[10,10],"completedScopeHistory":[0,8],"issueCountHistory":[4,4],"completedIssueCountHistory":[0,3]}}}`)
		}
	}))
	t.Cleanup(server.Close)
	client := &analyzeClient{client: cycles.NewClient(core.NewTestBaseClient("t", server.URL, server.Client()))}
	for _, id := range ids {
		client.cycles = append(client.cycles, core.Cycle{ID: id})
	}
	return client
}

func TestAnalyze(t *testing.T) {
	tests := []struct {
		name   string
		cycles []string
		input  AnalyzeInput
		want   []string
	}{
		{"team", []string{"c1", "broken"}, AnalyzeInput{TeamID: "CEN"}, []string{"CYCLE ANALYSIS: Core (Team)", "Cycles Analyzed: 1", "Avg Velocity: 8.0"}},
		{"one person", []string{"c1"}, AnalyzeInput{TeamID: "CEN", AssigneeID: "anna"}, []string{"CYCLE ANALYSIS: Anna (Core)", "Avg Velocity: 6.0"}},
		{"person without tickets", []string{"c1"}, AnalyzeInput{TeamID: "CEN", AssigneeID: "carl"}, []string{"CYCLE ANALYSIS: carl (Core)", "Cycles Analyzed: 1", "Avg Velocity: 0.0"}},
		{"recommendation", []string{"c1"}, AnalyzeInput{TeamID: "CEN", IncludeRecommendation: true}, []string{"RECOMMENDATION"}},
		{"no cycles", nil, AnalyzeInput{TeamID: "CEN"}, []string{"No completed cycles found"}},
		{"nothing could be loaded", []string{"broken"}, AnalyzeInput{TeamID: "CEN"}, []string{"No cycle data available"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := newAnalyzeClient(t, tt.cycles...)
			got, err := NewCycleService(client, format.New()).Analyze(&tt.input, format.VerbosityCompact, format.OutputText)
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range tt.want {
				if !strings.Contains(got, want) {
					t.Errorf("output lacks %q:\n%s", want, got)
				}
			}
			if client.limit != 10 {
				t.Errorf("asked for %d cycles, want the default 10", client.limit)
			}
		})
	}
}

func TestAnalyze_JSON(t *testing.T) {
	for name, cycles := range map[string][]string{"with cycles": {"c1"}, "no cycles": nil, "nothing could be loaded": {"broken"}} {
		out, err := NewCycleService(newAnalyzeClient(t, cycles...), format.New()).Analyze(&AnalyzeInput{TeamID: "CEN", IncludeRecommendation: true}, format.VerbosityCompact, format.OutputJSON)
		if err != nil {
			t.Fatal(err)
		}
		var got format.CycleAnalysisDTO
		if err := json.Unmarshal([]byte(out), &got); err != nil {
			t.Fatalf("%s: not JSON: %v\n%s", name, err, out)
		}
		if name == "with cycles" && (got.AvgVelocity != 8 || got.Team != "Core" || len(got.Cycles) != 1 || got.Recommendation == nil) || name != "with cycles" && got.CyclesAnalyzed != 0 {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

func TestAnalyze_TooManyCyclesIsAnError(t *testing.T) {
	_, err := NewCycleService(newAnalyzeClient(t, "c1"), format.New()).Analyze(&AnalyzeInput{TeamID: "CEN", CycleCount: 150}, format.VerbosityCompact, format.OutputText)
	if err == nil {
		t.Error("150 cycles were cut without notice")
	}
}
