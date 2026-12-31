package cli

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// asJSON makes inputs with many pointers easy to compare
func asJSON(t *testing.T, v interface{}) map[string]interface{} {
	t.Helper()
	data, err := json.Marshal(v)
	require.NoError(t, err)
	out := map[string]interface{}{}
	require.NoError(t, json.Unmarshal(data, &out))
	for key, value := range out {
		if value == nil || value == "" {
			delete(out, key)
		}
	}
	return out
}

func TestIssueUpdate_PassesEveryFlag(t *testing.T) {
	useTempHome(t)
	issues := &recordingIssues{}
	runCommand(t, &Dependencies{Issues: issues}, "issues", "update", "CEN-1",
		"--title", "T", "--description", "D", "--state", "Done", "--priority", "high", "--estimate", "0",
		"--add-labels", "a, b", "--remove-labels", "c", "--cycle", "65", "--project", "P", "--assignee", "anna",
		"--delegate", "builder", "--due", "2027-01-01", "--parent", "CEN-9", "--depends-on", "CEN-2,CEN-3", "--blocked-by", "CEN-4", "--team", "QA")
	assert.Equal(t, map[string]interface{}{
		"Title": "T", "Description": "D", "StateID": "Done", "Priority": 2.0, "Estimate": 0.0,
		"AddLabelIDs": []interface{}{"a", "b"}, "RemoveLabelIDs": []interface{}{"c"}, "CycleID": "65", "ProjectID": "P",
		"AssigneeID": "anna", "DelegateID": "builder", "DueDate": "2027-01-01", "ParentID": "CEN-9",
		"DependsOn": []interface{}{"CEN-2", "CEN-3"}, "BlockedBy": []interface{}{"CEN-4"}, "TeamID": "QA",
	}, asJSON(t, issues.updated))
}

func TestIssueCreate_PassesEveryFlag(t *testing.T) {
	useTempHome(t)
	issues := &recordingIssues{}
	runCommand(t, &Dependencies{Issues: issues}, "issues", "create", "T", "--team", "QA",
		"--description", "D", "--state", "Todo", "--priority", "0", "--estimate", "3", "--labels", "a,b", "--cycle", "65",
		"--project", "P", "--assignee", "anna", "--delegate", "builder", "--due", "2027-01-01", "--parent", "CEN-9",
		"--depends-on", "CEN-2", "--blocked-by", "CEN-4")
	assert.Equal(t, map[string]interface{}{
		"Title": "T", "TeamID": "QA", "Description": "D", "StateID": "Todo", "Priority": 0.0, "Estimate": 3.0,
		"LabelIDs": []interface{}{"a", "b"}, "CycleID": "65", "ProjectID": "P", "AssigneeID": "anna", "DelegateID": "builder",
		"DueDate": "2027-01-01", "ParentID": "CEN-9", "DependsOn": []interface{}{"CEN-2"}, "BlockedBy": []interface{}{"CEN-4"},
	}, asJSON(t, issues.created))
}

func TestIssueFilters_SameForListAndSearch(t *testing.T) {
	useTempHome(t)
	args := []string{"--team", "QA", "--project", "P", "--state", "Todo,Done", "--priority", "0", "--assignee", "anna",
		"--delegate", "none", "--cycle", "65", "--labels", "a", "--exclude-labels", "b", "--created-after", "2026-01-01",
		"--created-before", "2026-02-01", "--limit", "5"}
	want := map[string]interface{}{
		"TeamID": "QA", "ProjectID": "P", "StateIDs": []interface{}{"Todo", "Done"}, "Priority": 0.0, "AssigneeID": "anna",
		"DelegateID": "none", "CycleID": "65", "LabelIDs": []interface{}{"a"}, "ExcludeLabelIDs": []interface{}{"b"},
		"CreatedAfter": "2026-01-01", "CreatedBefore": "2026-02-01", "Limit": 5.0,
	}
	issues := &recordingIssues{}
	deps := &Dependencies{Issues: issues}
	runCommand(t, deps, append([]string{"issues", "list"}, args...)...)
	assert.Equal(t, want, asJSON(t, issues.searched), "list")
	runCommand(t, deps, append([]string{"search"}, args...)...)
	assert.Equal(t, want, asJSON(t, issues.searched), "search")
}

func TestIssueFlags_BadInputIsAnError(t *testing.T) {
	useTempHome(t)
	for _, args := range [][]string{
		{"update", "CEN-1"},
		{"update", "CEN-1", "--labels", "a", "--add-labels", "b"},
		{"update", "CEN-1", "--priority", "9"},
		{"update", "CEN-1", "--estimate", "many"},
		{"create", "T"},
		{"list", "--team", "QA", "--limit", "251"},
		{"list"},
	} {
		cmd := NewCmdWithDeps(&Dependencies{Issues: &recordingIssues{}}, newIssuesCmd)
		cmd.SetArgs(args)
		cmd.SilenceErrors, cmd.SilenceUsage = true, true
		assert.Error(t, cmd.Execute(), "%v", args)
	}
}
