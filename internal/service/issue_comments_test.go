package service

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/joa23/linear-cli/internal/format"
	"github.com/joa23/linear-cli/pkg/linear"
)

const longHistory = 151

// commentHistoryTransport serves an issue with longHistory comments and pages
// through them like Linear does. It counts how often each comment is sent.
type commentHistoryTransport struct {
	sent map[int]int
	// pageRequests counts requests for further comment pages.
	pageRequests int
}

func (tr *commentHistoryTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	var req struct {
		Query     string `json:"query"`
		Variables struct {
			First int    `json:"first"`
			After string `json:"after"`
		} `json:"variables"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		return nil, err
	}

	first, start := 50, 0
	if strings.Contains(req.Query, "query GetIssueComments") {
		tr.pageRequests++
		first = req.Variables.First
		start, _ = strconv.Atoi(req.Variables.After)
	}
	end := min(start+first, longHistory)
	nodes := []string{}
	for i := start; i < end; i++ {
		tr.sent[i]++
		nodes = append(nodes, fmt.Sprintf(`{"id":"c%d","body":"comment-%d-end","createdAt":"2026-01-01T00:00:00Z"}`, i, i))
	}
	body := fmt.Sprintf(`{"data":{"issue":{"id":"issue-uuid","identifier":"TL-1","title":"Long","attachments":{"nodes":[]},
		"comments":{"nodes":[%s],"pageInfo":{"hasNextPage":%t,"endCursor":"%d"}}}}}`,
		strings.Join(nodes, ","), end < longHistory, end)
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(body)),
	}, nil
}

func newLongHistoryClient() (*linear.Client, *commentHistoryTransport) {
	transport := &commentHistoryTransport{sent: map[int]int{}}
	client := linear.NewClient("test-token")
	client.GetBase().SetHTTPClient(&http.Client{Transport: transport})
	return client, transport
}

// checkLoadedOnce verifies that every comment is in the output, and that the
// comments after the first page were requested exactly once.
func checkLoadedOnce(t *testing.T, output string, transport *commentHistoryTransport) {
	t.Helper()

	for i := 0; i < longHistory; i++ {
		if !strings.Contains(output, fmt.Sprintf("comment-%d-end", i)) {
			t.Fatalf("comment %d is missing", i)
		}
		if i >= 50 && transport.sent[i] != 1 {
			t.Fatalf("comment %d was requested %d times, want 1", i, transport.sent[i])
		}
	}
	// 50 comments come with the issue, the other 101 fit into two pages of 100.
	if transport.pageRequests != 2 {
		t.Errorf("made %d requests for further comments, want 2", transport.pageRequests)
	}
}

func TestIssueGet_LoadsLongCommentHistoryOnce(t *testing.T) {
	for name, verbosity := range map[string]format.Verbosity{"detailed": format.VerbosityDetailed, "full": format.VerbosityFull} {
		t.Run(name, func(t *testing.T) {
			client, transport := newLongHistoryClient()
			out, err := NewIssueService(client, format.New()).GetWithOutput("TL-1", verbosity, format.OutputJSON)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			checkLoadedOnce(t, out, transport)
		})
	}
}

func TestIssueGet_SkipsFurtherCommentsWhenNotShown(t *testing.T) {
	for name, verbosity := range map[string]format.Verbosity{"minimal": format.VerbosityMinimal, "compact": format.VerbosityCompact} {
		t.Run(name, func(t *testing.T) {
			client, transport := newLongHistoryClient()
			if _, err := NewIssueService(client, format.New()).GetWithOutput("TL-1", verbosity, format.OutputJSON); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if transport.pageRequests != 0 {
				t.Errorf("made %d requests for further comments, want 0", transport.pageRequests)
			}
		})
	}
}

func TestIssueExport_LoadsLongCommentHistoryOnce(t *testing.T) {
	client, transport := newLongHistoryClient()
	result, err := NewIssueExportService(client).Export("TL-1", t.TempDir())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	markdown, err := os.ReadFile(result.MarkdownPath)
	if err != nil {
		t.Fatal(err)
	}
	checkLoadedOnce(t, string(markdown), transport)
	if result.CommentCount != longHistory {
		t.Errorf("CommentCount = %d, want %d", result.CommentCount, longHistory)
	}
}
