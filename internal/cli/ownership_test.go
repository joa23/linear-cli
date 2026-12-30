package cli

import (
	"context"
	"io"
	"os"
	"testing"

	"github.com/joa23/linear-cli/internal/format"
	"github.com/joa23/linear-cli/internal/service"
)

// recordingIssues records what the commands ask the service to do. The
// embedded interface panics on any other call.
type recordingIssues struct {
	service.IssueServiceInterface

	issue              string
	assignee, delegate *string
	created            *service.CreateIssueInput
	updated            *service.UpdateIssueInput
	searched           *service.SearchFilters
}

func (r *recordingIssues) SetOwnership(issue string, assignee, delegate *string, _ format.OutputType) (string, error) {
	r.issue, r.assignee, r.delegate = issue, assignee, delegate
	return "", nil
}
func (r *recordingIssues) Create(in *service.CreateIssueInput, _ format.OutputType) (string, error) {
	r.created = in
	return "", nil
}
func (r *recordingIssues) Update(_ string, in *service.UpdateIssueInput) (string, error) {
	r.updated = in
	return "", nil
}
func (r *recordingIssues) SearchWithOutput(f *service.SearchFilters, _ format.Verbosity, _ format.OutputType) (string, error) {
	r.searched = f
	return "", nil
}

type recordingSearch struct {
	opts   *service.SearchOptions
	output format.OutputType
}

func (r *recordingSearch) Search(o *service.SearchOptions, _ format.Verbosity, output format.OutputType) (string, error) {
	r.opts, r.output = o, output
	return "", nil
}

func runCommand(t *testing.T, deps *Dependencies, args ...string) {
	t.Helper()
	ctx := context.WithValue(context.Background(), dependenciesKey, deps)
	cmd := newIssuesCmd()
	if args[0] == "search" {
		cmd = newSearchCmd()
	}
	cmd.SetArgs(args[1:])
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	if err := cmd.ExecuteContext(ctx); err != nil {
		t.Fatalf("%v: %v", args, err)
	}
}

func deref(s *string) string {
	if s == nil {
		return "-"
	}
	return *s
}

func TestAssignAndDelegateCommands(t *testing.T) {
	tests := []struct {
		args                       []string
		wantAssignee, wantDelegate string
	}{
		{[]string{"issues", "assign", "QA-1", "anna"}, "anna", "-"},
		{[]string{"issues", "assign", "QA-1", "none"}, "none", "-"},
		{[]string{"issues", "delegate", "QA-1", "builder"}, "-", "builder"},
	}
	for _, tt := range tests {
		issues := &recordingIssues{}
		runCommand(t, &Dependencies{Issues: issues}, tt.args...)
		if issues.issue != "QA-1" || deref(issues.assignee) != tt.wantAssignee || deref(issues.delegate) != tt.wantDelegate {
			t.Errorf("%v: got issue=%q assignee=%q delegate=%q", tt.args, issues.issue, deref(issues.assignee), deref(issues.delegate))
		}
	}
}

func TestDelegateFlag(t *testing.T) {
	issues, search := &recordingIssues{}, &recordingSearch{}
	deps := &Dependencies{Issues: issues, Search: search}

	runCommand(t, deps, "issues", "create", "T", "--team", "QA", "--delegate", "builder")
	if issues.created.DelegateID != "builder" {
		t.Errorf("create sent delegate %q", issues.created.DelegateID)
	}
	runCommand(t, deps, "issues", "update", "QA-1", "--delegate", "builder")
	if deref(issues.updated.DelegateID) != "builder" || issues.updated.AssigneeID != nil {
		t.Errorf("update sent delegate %q, assignee %q", deref(issues.updated.DelegateID), deref(issues.updated.AssigneeID))
	}
	runCommand(t, deps, "issues", "list", "--team", "QA", "--delegate", "me")
	if issues.searched.DelegateID != "me" {
		t.Errorf("list sent delegate %q", issues.searched.DelegateID)
	}
	runCommand(t, deps, "search", "x", "--team", "QA", "--delegate", "builder")
	if issues.searched.DelegateID != "builder" {
		t.Errorf("search sent delegate %q", issues.searched.DelegateID)
	}
	runCommand(t, deps, "search", "--team", "QA", "--has-blockers", "--delegate", "builder")
	if search.opts.DelegateID != "builder" {
		t.Errorf("dependency search sent delegate %q", search.opts.DelegateID)
	}
}

func TestUpdate_FolderTeamDoesNotMoveTheIssue(t *testing.T) {
	useTempHome(t)
	if err := os.WriteFile(".linear.yaml", []byte("team: QA\n"), 0644); err != nil {
		t.Fatal(err)
	}
	issues := &recordingIssues{}
	deps := &Dependencies{Issues: issues}

	runCommand(t, deps, "issues", "update", "CEN-1", "--state", "Done")
	if issues.updated.TeamID != nil {
		t.Errorf("the update moves the issue to team %q", *issues.updated.TeamID)
	}
	runCommand(t, deps, "issues", "update", "CEN-1", "--team", "QA")
	if deref(issues.updated.TeamID) != "QA" {
		t.Error("an explicit --team must still move the issue")
	}
}

func TestDependencySearch_KeepsAllFilters(t *testing.T) {
	useTempHome(t)
	search := &recordingSearch{}
	runCommand(t, &Dependencies{Issues: &recordingIssues{}, Search: search}, "search", "x", "--team", "QA", "--has-blockers",
		"--exclude-labels", "wontfix", "--created-after", "2026-01-01", "--priority", "0", "--output", "json")
	got := search.opts
	if len(got.ExcludeLabelIDs) != 1 || got.CreatedAfter != "2026-01-01" || got.Priority == nil || search.output != format.OutputJSON {
		t.Errorf("filters were dropped: %+v, output %v", got, search.output)
	}
}
