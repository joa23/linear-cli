package cli

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/joa23/linear-cli/internal/format"
	"github.com/joa23/linear-cli/internal/service"
	"github.com/joa23/linear-cli/pkg/linear/core"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeCycles struct {
	service.CycleServiceInterface
	filters *service.CycleFilters
}

func (f *fakeCycles) Search(filters *service.CycleFilters, _ format.Verbosity, _ format.OutputType) (string, error) {
	f.filters = filters
	return "[]", nil
}

type fakeProjects struct {
	service.ProjectServiceInterface
	name string
	err  error
}

func (f *fakeProjects) Search(filters *service.ProjectFilters, _ format.Verbosity, _ format.OutputType) (string, error) {
	f.name = filters.Name
	return "[]", f.err
}

type fakeUsers struct {
	service.UserServiceInterface
	filters *service.UserFilters
}

func (f *fakeUsers) Search(filters *service.UserFilters, _ format.Verbosity, _ format.OutputType) (string, error) {
	f.filters = filters
	return "[]", nil
}

type jsonIssues struct{ recordingIssues }

func (*jsonIssues) Search(*service.SearchFilters, format.Verbosity, format.OutputType) (string, error) {
	return "[]", nil
}

func TestSearch_EveryTypeUsesTheText(t *testing.T) {
	useTempHome(t)
	cycles, projects, users := &fakeCycles{}, &fakeProjects{}, &fakeUsers{}
	deps := &Dependencies{Issues: &recordingIssues{}, Cycles: cycles, Projects: projects, Users: users}
	runCommand(t, deps, "search", "oauth", "--type", "cycles", "--team", "QA", "--after", "x")
	assert.Equal(t, &service.CycleFilters{Name: "oauth", TeamID: "QA", Limit: 10, After: "x"}, cycles.filters)
	runCommand(t, deps, "search", "oauth", "--type", "projects")
	assert.Equal(t, "oauth", projects.name)
	runCommand(t, deps, "search", "oauth", "--type", "users")
	assert.Equal(t, "oauth", users.filters.Name)
}

func TestSearchAll_IsOneJSONObject(t *testing.T) {
	projects := &fakeProjects{}
	deps := &Dependencies{Issues: &jsonIssues{}, Cycles: &fakeCycles{}, Projects: projects, Users: &fakeUsers{}}
	projects.err = errors.New("down")
	out, err := searchAll(&service.SearchFilters{SearchTerm: "x", Limit: 5})(deps, format.VerbosityCompact, format.OutputJSON)
	require.NoError(t, err, "one failed kind must not hide the others")
	var got map[string]json.RawMessage
	require.NoError(t, json.Unmarshal([]byte(out), &got))
	assert.Contains(t, got, "issues")
	assert.Contains(t, got, "cycles")
	assert.Contains(t, got, "users")
	assert.NotContains(t, got, "projects")
}

func TestRenderComments(t *testing.T) {
	long := strings.Repeat("ä", 500)
	comments := []core.Comment{
		{Body: "newest", CreatedAt: "2026-03-01T00:00:00Z"},
		{Body: "oldest", CreatedAt: "2026-01-01T00:00:00Z"},
		{Body: long, CreatedAt: "2026-02-01T00:00:00Z", Parent: &core.CommentParent{ID: "p"}},
	}
	all := renderComments("QA-1", newestComments(comments, 0), 3)
	assert.Contains(t, all, "(3)")
	assert.Contains(t, all, long, "the text must not be cut")
	assert.Less(t, strings.Index(all, "oldest"), strings.Index(all, "newest"))

	last := renderComments("QA-1", newestComments(comments, 2), 3)
	assert.Contains(t, last, "(last 2 of 3)")
	assert.NotContains(t, last, "oldest")
	assert.Equal(t, "No comments on QA-1", renderComments("QA-1", nil, 0))
}

func TestCommentAndSort_BadInputIsAnError(t *testing.T) {
	useTempHome(t)
	for _, args := range [][]string{
		{"comment", "QA-1"},
		{"reply", "QA-1", "c"},
		{"list", "--team", "QA", "--sort", "priority"},
	} {
		cmd := NewCmdWithDeps(&Dependencies{Issues: &recordingIssues{}}, func() *cobra.Command { return newIssuesCmd() })
		cmd.SetArgs(args)
		cmd.SilenceErrors, cmd.SilenceUsage = true, true
		assert.Error(t, cmd.Execute(), "%v", args)
	}
}
