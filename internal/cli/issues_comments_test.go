package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/joa23/linear-cli/pkg/linear"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// runIssuesComments runs `issues comments CEN-123` against a canned "nodes" array.
func runIssuesComments(t *testing.T, nodes string, args ...string) string {
	t.Helper()

	requests := 0
	client := linear.NewClient("test-token")
	client.GetBase().SetHTTPClient(&http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		requests++
		body := `{"data":{"issue":{"id":"issue-uuid","identifier":"CEN-123","comments":{"nodes":` + nodes +
			`,"pageInfo":{"hasNextPage":false,"endCursor":null}}}}}`
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(body)),
		}, nil
	})})

	var out bytes.Buffer
	cmd := NewCmdWithDeps(&Dependencies{Client: client}, newIssuesCommentsCmd)
	cmd.SetOut(&out)
	cmd.SetArgs(append([]string{"CEN-123"}, args...))
	if err := cmd.Execute(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if requests != 1 {
		t.Errorf("made %d requests, want 1: the comments already come with the issue", requests)
	}
	return out.String()
}

func TestIssuesComments_ShowsFullBodies(t *testing.T) {
	longBody := "## Heading\n\n" + strings.Repeat("Long **Markdown** text. ", 40) + "\n\nThe end"
	encoded, err := json.Marshal(longBody)
	if err != nil {
		t.Fatal(err)
	}
	nodes := `[
		{"id":"reply","body":"Line one\nLine two","createdAt":"2026-01-02T10:00:00Z","user":{"id":"u2","name":"Bob"},"parent":{"id":"root"}},
		{"id":"root","body":` + string(encoded) + `,"createdAt":"2026-01-01T10:00:00Z","updatedAt":"2026-01-01T11:00:00Z","user":{"id":"u1","name":"Ann"}}
	]`

	t.Run("text", func(t *testing.T) {
		got := runIssuesComments(t, nodes)
		for _, want := range []string{
			"COMMENTS ON CEN-123 (2)",
			"  ↳ Bob (2026-01-02):\n  ↳   Line one\n      Line two\n",
			"Ann (2026-01-01):\n  ## Heading\n",
			"The end",
		} {
			if !strings.Contains(got, want) {
				t.Errorf("output is missing %q\ngot:\n%s", want, got)
			}
		}
		if strings.Contains(got, "...") {
			t.Errorf("output must not be shortened\ngot:\n%s", got)
		}
	})

	t.Run("json", func(t *testing.T) {
		var got []struct {
			ID        string                `json:"id"`
			Body      string                `json:"body"`
			CreatedAt string                `json:"createdAt"`
			UpdatedAt string                `json:"updatedAt"`
			User      struct{ Name string } `json:"user"`
			Parent    *struct{ ID string }  `json:"parent"`
		}
		out := runIssuesComments(t, nodes, "--output", "json")
		if err := json.Unmarshal([]byte(out), &got); err != nil {
			t.Fatalf("invalid JSON: %v\n%s", err, out)
		}
		if len(got) != 2 {
			t.Fatalf("got %d comments, want 2", len(got))
		}
		if got[0].Parent == nil || got[0].Parent.ID != "root" || got[1].Parent != nil {
			t.Errorf("parents = %v, %v; want root, nil", got[0].Parent, got[1].Parent)
		}
		root := got[1]
		if root.Body != longBody {
			t.Errorf("body changed\ngot:  %q\nwant: %q", root.Body, longBody)
		}
		if root.ID != "root" || root.User.Name != "Ann" || root.CreatedAt == "" || root.UpdatedAt == "" {
			t.Errorf("metadata is incomplete: %#v", root)
		}
	})
}

func TestIssuesComments_NoComments(t *testing.T) {
	if got := runIssuesComments(t, "[]"); got != "No comments on CEN-123\n" {
		t.Errorf("text = %q", got)
	}
	if got := strings.TrimSpace(runIssuesComments(t, "[]", "--output", "json")); got != "[]" {
		t.Errorf("json = %q, want []", got)
	}
}
