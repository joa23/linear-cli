package linear

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/joa23/linear-cli/pkg/linear/cycles"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// answer starts a client whose requests are answered by reply. It gets the
// query and the variables of each request.
func answer(t *testing.T, reply func(query, variables string) string) *Client {
	t.Helper()
	server, client := setupMockServer(t, func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Query     string          `json:"query"`
			Variables json.RawMessage `json:"variables"`
		}
		_ = json.NewDecoder(r.Body).Decode(&request)
		_, _ = io.WriteString(w, reply(request.Query, string(request.Variables)))
	})
	t.Cleanup(server.Close)
	client.Cycles = cycles.NewClient(client.base)
	client.resolver = NewResolver(client)
	return client
}

func TestResolveCycle(t *testing.T) {
	const (
		sprint     = `{"id":"sprint","number":7,"name":"Sprint"}`
		sprintTwo  = `{"id":"sprint-2","number":8,"name":"Sprint two"}`
		planning   = `{"id":"planning","number":9,"name":"2026 planning"}`
		cycle2026  = `{"id":"c2026","number":2026,"name":""}`
		activeOnly = `"isActive":{"eq":true}`
	)
	client := answer(t, func(_, variables string) string {
		nodes := ""
		switch {
		case strings.Contains(variables, `"isFuture":{"eq":true}`):
			nodes = cycle2026 + "," + planning
		case strings.Contains(variables, activeOnly):
			nodes = sprintTwo
		case strings.Contains(variables, `"containsIgnoreCase":"2026 planning"`):
			nodes = planning
		case strings.Contains(variables, `"containsIgnoreCase":"2026"`):
			nodes = planning + "," + cycle2026
		case strings.Contains(strings.ToLower(variables), `"containsignorecase":"spr`):
			nodes = sprint + "," + sprintTwo
		}
		return `{"data":{"cycles":{"nodes":[` + nodes + `]}}}`
	})

	for text, want := range map[string]string{
		"sprint":        "sprint", // the exact name wins over "Sprint two"
		"current":       "sprint-2",
		"next":          "planning", // the lowest number of those to come
		"2026":          "c2026",
		"Cycle 2026":    "c2026",
		"2026 planning": "planning", // not cycle number 2026
	} {
		got, err := client.resolver.ResolveCycle(text, "team")
		require.NoError(t, err, text)
		assert.Equal(t, want, got, text)
	}
	_, err := client.resolver.ResolveCycle("spr", "team")
	assert.ErrorContains(t, err, "multiple cycles")
	_, err = client.resolver.ResolveCycle("nothing", "team")
	assert.ErrorContains(t, err, "not found")
}

func TestResolveProject_AsksLinearForTheName(t *testing.T) {
	client := answer(t, func(_, variables string) string {
		if !strings.Contains(variables, `"containsIgnoreCase":"apollo"`) || !strings.Contains(variables, `"eq":"team"`) {
			return `{"data":{"projects":{"nodes":[]}}}`
		}
		return `{"data":{"projects":{"nodes":[{"id":"p2","name":"Apollo 2"},{"id":"p1","name":"Apollo"}]}}}`
	})
	got, err := client.resolver.ResolveProject("apollo", "team")
	require.NoError(t, err)
	assert.Equal(t, "p1", got)
}

func TestAddReaction_NamesTheKindOfTarget(t *testing.T) {
	var sent []string
	client := answer(t, func(_, variables string) string {
		sent = append(sent, variables)
		if strings.Contains(variables, "commentId") && strings.Contains(variables, "issue-uuid") {
			return `{"errors":[{"message":"Entity not found: Comment"}]}`
		}
		return `{"data":{"reactionCreate":{"success":true}}}`
	})
	for target, want := range map[string]string{"CEN-1": `"issueId":"CEN-1"`, "comment-uuid": `"commentId":"comment-uuid"`, "issue-uuid": `"issueId":"issue-uuid"`} {
		require.NoError(t, client.AddReaction(target, "👍"), target)
		assert.Contains(t, sent[len(sent)-1], want)
	}
}

func TestGetIssueComments_ReadsAllPages(t *testing.T) {
	client := answer(t, func(_, variables string) string {
		if strings.Contains(variables, `"after":"next"`) {
			return `{"data":{"issue":{"comments":{"nodes":[{"id":"c2"}],"pageInfo":{}}}}}`
		}
		return `{"data":{"issue":{"comments":{"nodes":[{"id":"c1"}],"pageInfo":{"hasNextPage":true,"endCursor":"next"}}}}}`
	})
	comments, err := client.Comments.GetIssueComments("i")
	require.NoError(t, err)
	require.Len(t, comments, 2)
	assert.Equal(t, "c2", comments[1].ID)
}

func TestLookupCache(t *testing.T) {
	cache := newLookupCache[string](time.Hour)
	cache.set("Builder", "id")
	got, found := cache.get("builder")
	assert.True(t, found)
	assert.Equal(t, "id", got)

	expired := newLookupCache[string](-time.Second)
	expired.set("a", "b")
	_, found = expired.get("a")
	assert.False(t, found)
}

func TestResolveTeam_ByIDKeyAndNameOnEveryPage(t *testing.T) {
	const id = "3122d282-c31c-4851-b769-fd322c769b6f"
	client := answer(t, func(_, variables string) string {
		if strings.Contains(variables, `"after":"p2"`) {
			return `{"data":{"teams":{"nodes":[{"id":"` + id + `","key":"PLATSEC","name":"Platform Security"}]}}}`
		}
		return `{"data":{"teams":{"nodes":[{"id":"other","key":"X","name":"X"}],"pageInfo":{"hasNextPage":true,"endCursor":"p2"}}}}`
	})
	for _, name := range []string{id, "platsec", "Platform Security"} {
		got, err := client.ResolveTeamIdentifier(name)
		require.NoError(t, err, name)
		assert.Equal(t, id, got, name)
	}
}
