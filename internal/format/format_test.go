package format

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/joa23/linear-cli/pkg/linear/core"
	"github.com/joa23/linear-cli/pkg/linear/cycles"
)

func TestFormatter_Issue(t *testing.T) {
	f := New()

	priority := 2
	estimate := 3.0
	dueDate := "2025-01-20"

	issue := &core.Issue{
		ID:         "uuid-123",
		Identifier: "CEN-123",
		Title:      "Add login functionality",
		State: struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		}{Name: "In Progress"},
		Assignee: &core.User{Name: "Stefan", Email: "stefan@test.com"},
		Priority: &priority,
		Estimate: &estimate,
		DueDate:  &dueDate,
		Project:  &core.Project{Name: "Auth System"},
		Cycle:    &core.CycleReference{Number: 67, Name: "Cycle 67"},
	}

	t.Run("minimal format", func(t *testing.T) {
		result := f.RenderIssue(issue, VerbosityMinimal, OutputText)
		if !strings.Contains(result, "CEN-123") {
			t.Error("minimal format should contain identifier")
		}
		if !strings.Contains(result, "In Progress") {
			t.Error("minimal format should contain state")
		}
		if !strings.Contains(result, "Add login") {
			t.Error("minimal format should contain title")
		}
	})

	t.Run("compact format", func(t *testing.T) {
		result := f.RenderIssue(issue, VerbosityCompact, OutputText)
		if !strings.Contains(result, "CEN-123") {
			t.Error("compact format should contain identifier")
		}
		if !strings.Contains(result, "@Stefan") {
			t.Error("compact format should contain assignee")
		}
		if !strings.Contains(result, "P2:High") {
			t.Error("compact format should contain priority")
		}
		if !strings.Contains(result, "Est:3") {
			t.Error("compact format should contain estimate")
		}
		if !strings.Contains(result, "Cycle:67") {
			t.Error("compact format should contain cycle")
		}
		if !strings.Contains(result, "Project: Auth System") {
			t.Error("compact format should contain project")
		}
	})

	t.Run("full format", func(t *testing.T) {
		result := f.RenderIssue(issue, VerbosityFull, OutputText)
		if !strings.Contains(result, "CEN-123: Add login functionality") {
			t.Error("full format should contain identifier and title")
		}
		if !strings.Contains(result, "Status: In Progress") {
			t.Error("full format should contain status")
		}
		if !strings.Contains(result, "stefan@test.com") {
			t.Error("full format should contain email")
		}
	})

	t.Run("nil issue", func(t *testing.T) {
		result := f.RenderIssue(nil, VerbosityFull, OutputText)
		if result != "" {
			t.Error("nil issue should return empty string")
		}
	})
}

func TestFormatter_IssueList(t *testing.T) {
	f := New()

	issues := []core.Issue{
		{
			Identifier: "CEN-1",
			Title:      "First issue",
			State: struct {
				ID   string `json:"id"`
				Name string `json:"name"`
			}{Name: "Todo"},
		},
		{
			Identifier: "CEN-2",
			Title:      "Second issue",
			State: struct {
				ID   string `json:"id"`
				Name string `json:"name"`
			}{Name: "Done"},
		},
	}

	t.Run("list with issues", func(t *testing.T) {
		result := f.RenderIssueList(issues, VerbosityMinimal, OutputText, nil)
		if !strings.Contains(result, "ISSUES (2)") {
			t.Error("should contain count header")
		}
		if !strings.Contains(result, "CEN-1") {
			t.Error("should contain first issue")
		}
		if !strings.Contains(result, "CEN-2") {
			t.Error("should contain second issue")
		}
	})

	t.Run("empty list", func(t *testing.T) {
		result := f.RenderIssueList([]core.Issue{}, VerbosityMinimal, OutputText, nil)
		if result != "No issues found." {
			t.Errorf("expected 'No issues found.', got '%s'", result)
		}
	})

	t.Run("with pagination", func(t *testing.T) {
		page := &Pagination{
			HasNextPage: true,
			EndCursor:   "cur-1",
		}
		result := f.RenderIssueList(issues, VerbosityMinimal, OutputText, page)
		if !strings.Contains(result, "--after cur-1") {
			t.Error("should say how to get the next page")
		}
		if !strings.Contains(result, "More results") {
			t.Error("should contain pagination message")
		}
		if !strings.Contains(result, "ISSUES (2+)") {
			t.Error("should show that there are more")
		}
	})
}

func TestFormatter_Cycle(t *testing.T) {
	f := New()

	cycle := &core.Cycle{
		ID:       "uuid-cycle",
		Name:     "Sprint 67",
		Number:   67,
		StartsAt: "2025-01-15T00:00:00Z",
		EndsAt:   "2025-01-28T00:00:00Z",
		Progress: 0.45,
		IsActive: true,
		Team:     &core.Team{Name: "Engineering", Key: "ENG"},
	}

	t.Run("minimal format", func(t *testing.T) {
		result := f.RenderCycle(cycle, VerbosityMinimal, OutputText)
		if !strings.Contains(result, "Cycle 67") {
			t.Error("minimal format should contain cycle number")
		}
		if !strings.Contains(result, "Active") {
			t.Error("minimal format should contain status")
		}
	})

	t.Run("compact format", func(t *testing.T) {
		result := f.RenderCycle(cycle, VerbosityCompact, OutputText)
		if !strings.Contains(result, "Sprint 67") {
			t.Error("compact format should contain name")
		}
		if !strings.Contains(result, "45%") {
			t.Error("compact format should contain progress")
		}
		if !strings.Contains(result, "Team: Engineering") {
			t.Error("compact format should contain team")
		}
	})

	t.Run("full format", func(t *testing.T) {
		result := f.RenderCycle(cycle, VerbosityFull, OutputText)
		if !strings.Contains(result, "Cycle 67: Sprint 67") {
			t.Error("full format should contain number and name")
		}
		if !strings.Contains(result, "Progress: 45.0%") {
			t.Error("full format should contain progress")
		}
	})
}

func TestFormatter_Project(t *testing.T) {
	f := New()

	project := &core.Project{
		Name:        "Auth System",
		Description: "Authentication and authorization",
		State:       "started",
		CreatedAt:   "2025-01-01T00:00:00Z",
		UpdatedAt:   "2025-01-15T00:00:00Z",
	}

	t.Run("project format", func(t *testing.T) {
		result := f.RenderProject(project, VerbosityFull, OutputText)
		if !strings.Contains(result, "Auth System") {
			t.Error("should contain project name")
		}
		if !strings.Contains(result, "started") {
			t.Error("should contain state")
		}
		if !strings.Contains(result, "Authentication") {
			t.Error("should contain description")
		}
	})

	t.Run("nil project", func(t *testing.T) {
		result := f.RenderProject(nil, VerbosityFull, OutputText)
		if result != "" {
			t.Error("nil project should return empty string")
		}
	})
}

func TestFormatter_Team(t *testing.T) {
	f := New()

	team := &core.Team{
		Name:                "Engineering",
		Key:                 "ENG",
		Description:         "Core engineering team",
		IssueEstimationType: "fibonacci",
	}

	t.Run("team format", func(t *testing.T) {
		result := f.RenderTeam(team, VerbosityFull, OutputText)
		if !strings.Contains(result, "Engineering (ENG)") {
			t.Error("should contain team name and key")
		}
		if !strings.Contains(result, "Core engineering team") {
			t.Error("should contain description")
		}
		if !strings.Contains(result, "fibonacci") {
			t.Error("should contain estimation type")
		}
	})
}

func TestFormatter_User(t *testing.T) {
	f := New()

	user := &core.User{
		Name:        "Stefan",
		DisplayName: "Stefan M",
		Email:       "stefan@test.com",
		Active:      true,
		Admin:       true,
		CreatedAt:   "2024-01-01T00:00:00Z",
		Teams: []core.Team{
			{Name: "Engineering", Key: "ENG"},
		},
	}

	t.Run("user format", func(t *testing.T) {
		result := f.RenderUser(user, VerbosityFull, OutputText)
		if !strings.Contains(result, "Stefan M") {
			t.Error("should prefer display name")
		}
		if !strings.Contains(result, "stefan@test.com") {
			t.Error("should contain email")
		}
		if !strings.Contains(result, "Admin") {
			t.Error("should show admin status")
		}
		if !strings.Contains(result, "Engineering") {
			t.Error("should contain team")
		}
	})
}

func TestFormatter_Comment(t *testing.T) {
	f := New()

	comment := &core.Comment{
		ID:        "comment-1",
		Body:      "This is a comment body",
		CreatedAt: "2025-01-15T10:30:00Z",
		User:      core.User{Name: "Stefan"},
		Issue: core.CommentIssue{
			Identifier: "CEN-123",
			Title:      "Test issue",
		},
	}

	t.Run("comment format", func(t *testing.T) {
		result := f.RenderComment(comment, VerbosityFull, OutputText)
		if !strings.Contains(result, "@Stefan") {
			t.Error("should contain author")
		}
		if !strings.Contains(result, "This is a comment body") {
			t.Error("should contain body")
		}
		if !strings.Contains(result, "CEN-123") {
			t.Error("should contain issue reference")
		}
	})
}

func TestUtilityFunctions(t *testing.T) {
	t.Run("line", func(t *testing.T) {
		result := line(5)
		if result != "─────" {
			t.Errorf("expected 5 dashes, got '%s'", result)
		}
	})

	t.Run("formatDate", func(t *testing.T) {
		result := formatDate("2025-01-15T10:30:00Z")
		if result != "2025-01-15" {
			t.Errorf("expected '2025-01-15', got '%s'", result)
		}
	})

	t.Run("formatDateTime", func(t *testing.T) {
		result := formatDateTime("2025-01-15T10:30:00Z")
		if result != "2025-01-15 10:30" {
			t.Errorf("expected '2025-01-15 10:30', got '%s'", result)
		}
	})

	t.Run("truncate", func(t *testing.T) {
		result := Truncate("Hello World", 5)
		if result != "He..." {
			t.Errorf("expected 'He...', got '%s'", result)
		}

		result = Truncate("Hi", 10)
		if result != "Hi" {
			t.Errorf("expected 'Hi', got '%s'", result)
		}
	})

	t.Run("priorityLabel", func(t *testing.T) {
		tests := []struct {
			priority *int
			want     string
		}{
			{nil, ""},
			{intPtr(0), ""},
			{intPtr(1), "P1:Urgent"},
			{intPtr(2), "P2:High"},
			{intPtr(3), "P3:Medium"},
			{intPtr(4), "P4:Low"},
		}

		for _, tt := range tests {
			got := priorityLabel(tt.priority)
			if got != tt.want {
				t.Errorf("priorityLabel(%v) = %v, want %v", tt.priority, got, tt.want)
			}
		}
	})

	t.Run("cleanDescription", func(t *testing.T) {
		input := "## Header\n\nSome content\n\n---\n\n```code```\n\nMore text"
		result := cleanDescription(input)
		if strings.Contains(result, "##") {
			t.Error("should remove markdown headers")
		}
		if strings.Contains(result, "---") {
			t.Error("should remove horizontal rules")
		}
		if !strings.Contains(result, "Some content") {
			t.Error("should keep content")
		}
	})
}

func TestFormatter_CycleAnalysis(t *testing.T) {
	f := New()

	analysis := &cycles.CycleAnalysis{
		CycleCount:           10,
		AvgVelocity:          25.5,
		AvgCompletionRate:    85.0,
		AvgScopeCreepPercent: 12.0,
		AvgThroughput:        8.5,
		StdDevVelocity:       5.2,
		MedianVelocity:       24.0,
		P80Velocity:          28.0,
		P20Velocity:          22.0,
	}

	t.Run("team analysis", func(t *testing.T) {
		result := f.CycleAnalysis(analysis, "Engineering", "", true)
		if !strings.Contains(result, "Engineering (Team)") {
			t.Error("should contain team name")
		}
		if !strings.Contains(result, "Cycles Analyzed: 10") {
			t.Error("should contain cycle count")
		}
		if !strings.Contains(result, "Avg Velocity: 25.5") {
			t.Error("should contain velocity")
		}
		if !strings.Contains(result, "RECOMMENDATION") {
			t.Error("should contain recommendation section")
		}
	})

	t.Run("per-user analysis", func(t *testing.T) {
		result := f.CycleAnalysis(analysis, "Engineering", "Stefan", true)
		if !strings.Contains(result, "Stefan (Engineering)") {
			t.Error("should contain user and team name")
		}
	})

	t.Run("no recommendation", func(t *testing.T) {
		result := f.CycleAnalysis(analysis, "Engineering", "", false)
		if strings.Contains(result, "RECOMMENDATION") {
			t.Error("should not contain recommendation section")
		}
	})
}

func TestFormatter_CycleList(t *testing.T) {
	f := New()

	cycles := []core.Cycle{
		{
			Number:   67,
			Name:     "Sprint 67",
			StartsAt: "2025-01-15T00:00:00Z",
			EndsAt:   "2025-01-28T00:00:00Z",
			IsActive: true,
		},
		{
			Number:   68,
			Name:     "Sprint 68",
			StartsAt: "2025-01-29T00:00:00Z",
			EndsAt:   "2025-02-11T00:00:00Z",
			IsFuture: true,
		},
	}

	t.Run("list with cycles", func(t *testing.T) {
		result := f.RenderCycleList(cycles, VerbosityCompact, OutputText, nil)
		if !strings.Contains(result, "CYCLES (2)") {
			t.Error("should contain count header")
		}
		if !strings.Contains(result, "Cycle 67") {
			t.Error("should contain first cycle")
		}
		if !strings.Contains(result, "Cycle 68") {
			t.Error("should contain second cycle")
		}
	})

	t.Run("empty list", func(t *testing.T) {
		result := f.RenderCycleList([]core.Cycle{}, VerbosityCompact, OutputText, nil)
		if result != "No cycles found." {
			t.Errorf("expected 'No cycles found.', got '%s'", result)
		}
	})
}

func TestFormatter_ProjectList(t *testing.T) {
	f := New()

	projects := []core.Project{
		{Name: "Project A", State: "started"},
		{Name: "Project B", State: "completed"},
	}

	t.Run("list with projects", func(t *testing.T) {
		result := f.RenderProjectList(projects, VerbosityCompact, OutputText, nil)
		if !strings.Contains(result, "PROJECTS (2)") {
			t.Error("should contain count header")
		}
		if !strings.Contains(result, "Project A") {
			t.Error("should contain first project")
		}
	})

	t.Run("empty list", func(t *testing.T) {
		result := f.RenderProjectList([]core.Project{}, VerbosityCompact, OutputText, nil)
		if result != "No projects found." {
			t.Errorf("expected 'No projects found.', got '%s'", result)
		}
	})
}

func TestFormatter_TeamList(t *testing.T) {
	f := New()

	teams := []core.Team{
		{Name: "Engineering", Key: "ENG"},
		{Name: "Product", Key: "PROD"},
	}

	t.Run("list with teams", func(t *testing.T) {
		result := f.RenderTeamList(teams, VerbosityCompact, OutputText)
		if !strings.Contains(result, "TEAMS (2)") {
			t.Error("should contain count header")
		}
		if !strings.Contains(result, "Engineering (ENG)") {
			t.Error("should contain first team")
		}
	})

	t.Run("empty list", func(t *testing.T) {
		result := f.RenderTeamList([]core.Team{}, VerbosityCompact, OutputText)
		if result != "No teams found." {
			t.Errorf("expected 'No teams found.', got '%s'", result)
		}
	})
}

func TestFormatter_UserList(t *testing.T) {
	f := New()

	users := []core.User{
		{Name: "Stefan", Email: "stefan@test.com", Active: true},
		{Name: "Maria", Email: "maria@test.com", Active: true, Admin: true},
	}

	t.Run("list with users", func(t *testing.T) {
		result := f.RenderUserList(users, VerbosityCompact, OutputText, nil)
		if !strings.Contains(result, "USERS (2)") {
			t.Error("should contain count header")
		}
		if !strings.Contains(result, "Stefan") {
			t.Error("should contain first user")
		}
	})

	t.Run("empty list", func(t *testing.T) {
		result := f.RenderUserList([]core.User{}, VerbosityCompact, OutputText, nil)
		if result != "No users found." {
			t.Errorf("expected 'No users found.', got '%s'", result)
		}
	})
}

func TestFormatter_CommentList(t *testing.T) {
	f := New()

	comments := []core.Comment{
		{
			ID:        "c1",
			Body:      "First comment",
			CreatedAt: "2025-01-15T10:00:00Z",
			User:      core.User{Name: "Stefan"},
		},
	}

	t.Run("list with comments", func(t *testing.T) {
		result := f.RenderCommentList(comments, VerbosityCompact, OutputText)
		if !strings.Contains(result, "COMMENTS (1)") {
			t.Error("should contain count header")
		}
	})

	t.Run("empty list", func(t *testing.T) {
		result := f.RenderCommentList([]core.Comment{}, VerbosityCompact, OutputText)
		if result != "No comments found." {
			t.Errorf("expected 'No comments found.', got '%s'", result)
		}
	})
}

func TestFormatter_Issue_Full_WithAllFields(t *testing.T) {
	f := New()

	priority := 1
	estimate := 5.0
	dueDate := "2025-01-30"

	issue := &core.Issue{
		ID:          "uuid-123",
		Identifier:  "CEN-999",
		Title:       "Complete Feature",
		Description: "## Overview\n\nThis is a detailed description.",
		URL:         "https://linear.app/test/issue/CEN-999",
		CreatedAt:   "2025-01-10T10:00:00Z",
		UpdatedAt:   "2025-01-15T15:30:00Z",
		State: struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		}{Name: "In Progress"},
		Assignee: &core.User{Name: "Stefan", Email: "stefan@test.com"},
		Priority: &priority,
		Estimate: &estimate,
		DueDate:  &dueDate,
		Project:  &core.Project{Name: "Main Project"},
		Cycle:    &core.CycleReference{Number: 67, Name: "Sprint 67"},
		Labels:   &core.LabelConnection{Nodes: []core.Label{{Name: "urgent"}, {Name: "frontend"}}},
		Parent:   &core.ParentIssue{Identifier: "CEN-100", Title: "Epic"},
		Children: core.ChildrenNodes{Nodes: []core.SubIssue{{Identifier: "CEN-1000", Title: "Subtask", State: struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		}{Name: "Todo"}}}},
	}

	result := f.RenderIssue(issue, VerbosityFull, OutputText)

	// Check all major sections are present
	if !strings.Contains(result, "CEN-999: Complete Feature") {
		t.Error("should contain header")
	}
	if !strings.Contains(result, "Status: In Progress") {
		t.Error("should contain status")
	}
	if !strings.Contains(result, "P1:Urgent") {
		t.Error("should contain priority")
	}
	if !strings.Contains(result, "5 points") {
		t.Error("should contain estimate")
	}
	if !strings.Contains(result, "2025-01-30") {
		t.Error("should contain due date")
	}
	if !strings.Contains(result, "DESCRIPTION") {
		t.Error("should contain description section")
	}
	if !strings.Contains(result, "Parent: CEN-100") {
		t.Error("should contain parent")
	}
	if !strings.Contains(result, "SUB-ISSUES") {
		t.Error("should contain sub-issues section")
	}
	if !strings.Contains(result, "urgent, frontend") {
		t.Error("should contain labels")
	}
}

func TestFormatter_Issue_Detailed_CommentsHint(t *testing.T) {
	f := New()

	// Realistic markdown comment body that exercises cleanDescription
	longBody := "## Investigation Notes\n\nI've looked into this issue and found the root cause.\n\n---\n\n" +
		"The problem is in the `authenticateUser()` function where we're not handling the **token refresh** correctly.\n\n" +
		"```go\nfunc authenticateUser(token string) error {\n    // This doesn't check expiry\n    return validate(token)\n}\n```\n\n" +
		"We need to add an expiry check before validation. See [RFC 7519](https://tools.ietf.org/html/rfc7519) for details on JWT claims.\n\n" +
		"Steps to reproduce:\n1. Login with valid credentials\n2. Wait for token to expire\n3. Try to access protected route\n\n" +
		"The fix should be straightforward — just add a time check."

	priority := 2
	estimate := 3.0
	dueDate := "2025-02-01"

	issue := &core.Issue{
		ID:         "uuid-hint",
		Identifier: "CEN-456",
		Title:      "Issue with comments",
		URL:        "https://linear.app/test/issue/CEN-456",
		State: struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		}{Name: "Todo"},
		Assignee:  &core.User{Name: "Alice", Email: "alice@test.com"},
		Priority:  &priority,
		Estimate:  &estimate,
		DueDate:   &dueDate,
		Project:   &core.Project{Name: "Auth Rewrite"},
		Cycle:     &core.CycleReference{Number: 12, Name: "Sprint 12"},
		Labels:    &core.LabelConnection{Nodes: []core.Label{{Name: "bug"}, {Name: "auth"}}},
		CreatedAt: "2025-01-10T10:00:00Z",
		UpdatedAt: "2025-01-15T15:30:00Z",
		Comments: &core.CommentConnection{
			Nodes: []core.Comment{
				{
					ID:        "c1",
					Body:      longBody,
					CreatedAt: "2025-01-15T10:00:00Z",
					User:      core.User{Name: "Alice"},
				},
			},
		},
	}

	// Verify detailed format renders all metadata fields
	t.Run("detailed format includes metadata", func(t *testing.T) {
		result := f.RenderIssue(issue, VerbosityDetailed, OutputText)
		checks := map[string]string{
			"header":   "CEN-456: Issue with comments",
			"status":   "Status: Todo",
			"assignee": "Assignee: Alice <alice@test.com>",
			"priority": "Priority: P2:High",
			"estimate": "Estimate: 3 points",
			"dueDate":  "Due Date: 2025-02-01",
			"project":  "Project: Auth Rewrite",
			"cycle":    "Cycle: Sprint 12 (#12)",
			"labels":   "Labels: bug, auth",
			"url":      "https://linear.app/test/issue/CEN-456",
		}
		for field, expected := range checks {
			if !strings.Contains(result, expected) {
				t.Errorf("detailed format should contain %s (%q)", field, expected)
			}
		}
	})

	t.Run("old formatter detailed includes hint", func(t *testing.T) {
		result := f.RenderIssue(issue, VerbosityDetailed, OutputText)
		if !strings.Contains(result, "COMMENTS (1)") {
			t.Error("should contain comment count")
		}
		if !strings.Contains(result, "linear issues comments CEN-456") {
			t.Error("should contain hint with issue identifier")
		}
	})

	t.Run("old formatter detailed truncates comment body", func(t *testing.T) {
		result := f.RenderIssue(issue, VerbosityDetailed, OutputText)
		if strings.Contains(result, "The fix should be straightforward") {
			t.Error("detailed format should truncate long comment bodies")
		}
		if !strings.Contains(result, "...") {
			t.Error("truncated comment should end with ellipsis")
		}
		if !strings.Contains(result, "Investigation Notes") {
			t.Error("truncated comment should contain beginning of cleaned body")
		}
	})

	t.Run("old formatter full does NOT truncate", func(t *testing.T) {
		result := f.RenderIssue(issue, VerbosityFull, OutputText)
		if !strings.Contains(result, "The fix should be straightforward") {
			t.Error("full format should show untruncated comment bodies")
		}
		if strings.Contains(result, "linear issues comments") {
			t.Error("full format should not contain hint")
		}
	})

	t.Run("new renderer detailed includes hint", func(t *testing.T) {
		result := f.RenderIssue(issue, VerbosityDetailed, OutputText)
		if !strings.Contains(result, "linear issues comments CEN-456") {
			t.Error("text renderer detailed should contain hint")
		}
	})

	t.Run("new renderer detailed truncates comment body", func(t *testing.T) {
		result := f.RenderIssue(issue, VerbosityDetailed, OutputText)
		if strings.Contains(result, "The fix should be straightforward") {
			t.Error("text renderer detailed should truncate long comment bodies")
		}
	})

	t.Run("new renderer full does NOT truncate", func(t *testing.T) {
		result := f.RenderIssue(issue, VerbosityFull, OutputText)
		if !strings.Contains(result, "The fix should be straightforward") {
			t.Error("text renderer full should show untruncated comment bodies")
		}
		if strings.Contains(result, "linear issues comments") {
			t.Error("text renderer full should not contain hint")
		}
	})

	t.Run("JSON full does NOT truncate comment body", func(t *testing.T) {
		result := f.RenderIssue(issue, VerbosityFull, OutputJSON)
		if !strings.Contains(result, "The fix should be straightforward") {
			t.Error("JSON full should show untruncated comment bodies")
		}
	})
}

func TestFormatter_Cycle_Full(t *testing.T) {
	f := New()

	cycle := &core.Cycle{
		ID:                    "cycle-uuid",
		Name:                  "Sprint 67",
		Number:                67,
		Description:           "Main sprint for Q1",
		StartsAt:              "2025-01-15T00:00:00Z",
		EndsAt:                "2025-01-28T00:00:00Z",
		CreatedAt:             "2025-01-01T00:00:00Z",
		UpdatedAt:             "2025-01-14T00:00:00Z",
		Progress:              0.75,
		IsActive:              true,
		Team:                  &core.Team{Name: "Engineering", Key: "ENG"},
		ScopeHistory:          []int{50, 52, 55},
		CompletedScopeHistory: []int{10, 25, 40},
		IssueCountHistory:     []int{20, 22, 24},
	}

	result := f.RenderCycle(cycle, VerbosityFull, OutputText)

	if !strings.Contains(result, "Cycle 67: Sprint 67") {
		t.Error("should contain header")
	}
	if !strings.Contains(result, "Status: Active") {
		t.Error("should contain status")
	}
	if !strings.Contains(result, "Progress: 75.0%") {
		t.Error("should contain progress")
	}
	if !strings.Contains(result, "Team: Engineering") {
		t.Error("should contain team")
	}
	if !strings.Contains(result, "Main sprint for Q1") {
		t.Error("should contain description")
	}
	if !strings.Contains(result, "METRICS") {
		t.Error("should contain metrics section")
	}
}

func TestFormatter_NilInputs(t *testing.T) {
	f := New()

	t.Run("nil cycle", func(t *testing.T) {
		result := f.RenderCycle(nil, VerbosityFull, OutputText)
		if result != "" {
			t.Error("nil cycle should return empty string")
		}
	})

	t.Run("nil team", func(t *testing.T) {
		result := f.RenderTeam(nil, VerbosityFull, OutputText)
		if result != "" {
			t.Error("nil team should return empty string")
		}
	})

	t.Run("nil user", func(t *testing.T) {
		result := f.RenderUser(nil, VerbosityFull, OutputText)
		if result != "" {
			t.Error("nil user should return empty string")
		}
	})

	t.Run("nil comment", func(t *testing.T) {
		result := f.RenderComment(nil, VerbosityFull, OutputText)
		if result != "" {
			t.Error("nil comment should return empty string")
		}
	})

	t.Run("nil cycle analysis", func(t *testing.T) {
		result := f.CycleAnalysis(nil, "Team", "", false)
		if result != "No cycle analysis data available." {
			t.Error("nil analysis should return message")
		}
	})
}

// Helper function
func intPtr(i int) *int {
	return &i
}

// --- Tests for new renderer architecture ---

func TestParseVerbosity(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    Verbosity
		wantErr bool
	}{
		{"empty returns compact", "", VerbosityCompact, false},
		{"minimal", "minimal", VerbosityMinimal, false},
		{"compact", "compact", VerbosityCompact, false},
		{"full", "full", VerbosityFull, false},
		{"min alias", "min", VerbosityMinimal, false},
		{"default alias", "default", VerbosityCompact, false},
		{"detailed", "detailed", VerbosityDetailed, false},
		{"invalid", "invalid", VerbosityCompact, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseVerbosity(tt.input)
			if (err != nil) != tt.wantErr {
				t.Errorf("ParseVerbosity() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if got != tt.want {
				t.Errorf("ParseVerbosity() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestParseOutputType(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    OutputType
		wantErr bool
	}{
		{"empty returns text", "", OutputText, false},
		{"text", "text", OutputText, false},
		{"json", "json", OutputJSON, false},
		{"ascii alias", "ascii", OutputText, false},
		{"txt alias", "txt", OutputText, false},
		{"invalid", "xml", OutputText, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseOutputType(tt.input)
			if (err != nil) != tt.wantErr {
				t.Errorf("ParseOutputType() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if got != tt.want {
				t.Errorf("ParseOutputType() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestRenderer_JSONOutput(t *testing.T) {
	f := New()

	priority := 2
	estimate := 3.0
	dueDate := "2025-01-20"

	issue := &core.Issue{
		ID:         "uuid-123",
		Identifier: "CEN-123",
		Title:      "Add login functionality",
		State: struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		}{Name: "In Progress"},
		Assignee:  &core.User{Name: "Stefan", Email: "stefan@test.com"},
		Priority:  &priority,
		Estimate:  &estimate,
		DueDate:   &dueDate,
		Project:   &core.Project{Name: "Auth System"},
		Cycle:     &core.CycleReference{Number: 67, Name: "Cycle 67"},
		CreatedAt: "2025-01-10T10:00:00Z",
		UpdatedAt: "2025-01-15T15:30:00Z",
	}

	t.Run("JSON minimal", func(t *testing.T) {
		result := f.RenderIssue(issue, VerbosityMinimal, OutputJSON)
		if !strings.Contains(result, `"identifier": "CEN-123"`) {
			t.Error("JSON should contain identifier")
		}
		if !strings.Contains(result, `"state": "In Progress"`) {
			t.Error("JSON should contain state")
		}
		if !strings.Contains(result, `"title": "Add login functionality"`) {
			t.Error("JSON should contain title")
		}
	})

	t.Run("JSON compact", func(t *testing.T) {
		result := f.RenderIssue(issue, VerbosityCompact, OutputJSON)
		if !strings.Contains(result, `"identifier": "CEN-123"`) {
			t.Error("JSON should contain identifier")
		}
		if !strings.Contains(result, `"assignee": "Stefan"`) {
			t.Error("JSON should contain assignee")
		}
		if !strings.Contains(result, `"priority": 2`) {
			t.Error("JSON should contain priority")
		}
		if !strings.Contains(result, `"estimate": 3`) {
			t.Error("JSON should contain estimate")
		}
		if !strings.Contains(result, `"cycleNumber": 67`) {
			t.Error("JSON should contain cycle number")
		}
	})

	t.Run("JSON full", func(t *testing.T) {
		result := f.RenderIssue(issue, VerbosityFull, OutputJSON)
		if !strings.Contains(result, `"identifier": "CEN-123"`) {
			t.Error("JSON should contain identifier")
		}
		if !strings.Contains(result, `"email": "stefan@test.com"`) {
			t.Error("JSON should contain assignee email")
		}
		if !strings.Contains(result, `"url"`) {
			t.Error("JSON should contain URL field")
		}
	})
}

func TestRenderer_JSONList(t *testing.T) {
	f := New()

	issues := []core.Issue{
		{
			Identifier: "CEN-1",
			Title:      "First issue",
			State: struct {
				ID   string `json:"id"`
				Name string `json:"name"`
			}{Name: "Todo"},
			CreatedAt: "2025-01-10T10:00:00Z",
			UpdatedAt: "2025-01-15T15:30:00Z",
		},
		{
			Identifier: "CEN-2",
			Title:      "Second issue",
			State: struct {
				ID   string `json:"id"`
				Name string `json:"name"`
			}{Name: "Done"},
			CreatedAt: "2025-01-11T10:00:00Z",
			UpdatedAt: "2025-01-16T15:30:00Z",
		},
	}

	t.Run("JSON list output", func(t *testing.T) {
		result := f.RenderIssueList(issues, VerbosityMinimal, OutputJSON, nil)

		// Should be a JSON array
		if !strings.HasPrefix(result, "[") || !strings.HasSuffix(strings.TrimSpace(result), "]") {
			t.Error("JSON list should be an array")
		}
		if !strings.Contains(result, "CEN-1") {
			t.Error("should contain first issue")
		}
		if !strings.Contains(result, "CEN-2") {
			t.Error("should contain second issue")
		}
	})

	t.Run("empty JSON list", func(t *testing.T) {
		result := f.RenderIssueList([]core.Issue{}, VerbosityMinimal, OutputJSON, nil)
		if result != "[]" {
			t.Errorf("expected empty array '[]', got '%s'", result)
		}
	})
}

func TestRenderer_TextOutput(t *testing.T) {
	f := New()

	priority := 2
	issue := &core.Issue{
		Identifier: "CEN-123",
		Title:      "Test issue",
		State: struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		}{Name: "Todo"},
		Priority: &priority,
	}

	t.Run("Text minimal", func(t *testing.T) {
		result := f.RenderIssue(issue, VerbosityMinimal, OutputText)
		if !strings.Contains(result, "CEN-123") {
			t.Error("Text should contain identifier")
		}
		if !strings.Contains(result, "[Todo]") {
			t.Error("Text should contain state in brackets")
		}
	})

	t.Run("Text compact", func(t *testing.T) {
		result := f.RenderIssue(issue, VerbosityCompact, OutputText)
		if !strings.Contains(result, "CEN-123") {
			t.Error("Text should contain identifier")
		}
		if !strings.Contains(result, "P2:High") {
			t.Error("Text should contain priority label")
		}
	})
}

func TestJSONRenderer_ErrorHandling(t *testing.T) {
	renderer := &JSONRenderer{}

	t.Run("nil issue", func(t *testing.T) {
		result := renderer.RenderIssue(nil, VerbosityCompact)
		if !strings.Contains(result, `"error"`) {
			t.Error("should return error JSON for nil issue")
		}
	})

	t.Run("nil cycle", func(t *testing.T) {
		result := renderer.RenderCycle(nil, VerbosityCompact)
		if !strings.Contains(result, `"error"`) {
			t.Error("should return error JSON for nil cycle")
		}
	})
}

func TestRendererFactory(t *testing.T) {
	factory := NewRendererFactory()

	t.Run("GetRenderer text", func(t *testing.T) {
		renderer := factory.GetRenderer(OutputText)
		if _, ok := renderer.(*TextRenderer); !ok {
			t.Error("should return TextRenderer for OutputText")
		}
	})

	t.Run("GetRenderer JSON", func(t *testing.T) {
		renderer := factory.GetRenderer(OutputJSON)
		if _, ok := renderer.(*JSONRenderer); !ok {
			t.Error("should return JSONRenderer for OutputJSON")
		}
	})

	t.Run("GetRenderer invalid defaults to text", func(t *testing.T) {
		renderer := factory.GetRenderer("invalid")
		if _, ok := renderer.(*TextRenderer); !ok {
			t.Error("should default to TextRenderer for invalid type")
		}
	})
}

func TestCycleAnalysis_ConservativePlanIsTheSmallest(t *testing.T) {
	analysis := &cycles.CycleAnalysis{CycleCount: 5, P20Velocity: 10, MedianVelocity: 20, P80Velocity: 30}
	text := New().CycleAnalysis(analysis, "T", "", true)
	for _, want := range []string{"Conservative: 10", "Target: 20", "Optimistic: 30"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in:\n%s", want, text)
		}
	}
}

func TestJSONList_SaysThatThereIsMore(t *testing.T) {
	var notices strings.Builder
	f := New()
	f.Notices = &notices
	page := &Pagination{HasNextPage: true, EndCursor: "cur-1"}
	out := f.RenderIssueList([]core.Issue{{Identifier: "A-1"}}, VerbosityMinimal, OutputJSON, page)
	if !strings.Contains(notices.String(), "--after cur-1") || strings.Contains(out, "cur-1") {
		t.Errorf("notice %q, output %s", notices.String(), out)
	}
	notices.Reset()
	f.RenderIssueList(nil, VerbosityMinimal, OutputJSON, &Pagination{})
	f.RenderIssueList([]core.Issue{{Identifier: "A-1"}}, VerbosityMinimal, OutputText, page)
	if notices.String() != "" {
		t.Errorf("unexpected notice %q", notices.String())
	}
}

func TestIssueJSON_CommentsAreCompleteAndNameTheirParent(t *testing.T) {
	body := "**bold** " + strings.Repeat("ä", 500)
	done := "2026-02-01T00:00:00Z"
	issue := &core.Issue{Identifier: "A-1", CompletedAt: &done, Comments: &core.CommentConnection{Nodes: []core.Comment{
		{ID: "reply", Body: body, Parent: &core.CommentParent{ID: "top"}},
	}}}
	for _, verbosity := range []Verbosity{VerbosityDetailed, VerbosityFull} {
		var got struct {
			CompletedAt string
			Comments    []struct {
				Body   string
				Parent struct{ ID string }
			}
		}
		if err := json.Unmarshal([]byte(New().RenderIssue(issue, verbosity, OutputJSON)), &got); err != nil {
			t.Fatal(err)
		}
		if got.Comments[0].Body != body || got.Comments[0].Parent.ID != "top" || got.CompletedAt != done {
			t.Errorf("%v: %+v", verbosity, got)
		}
	}
}

func TestIssueJSON_EmptyListsAreNotNull(t *testing.T) {
	loaded := &core.Issue{Identifier: "A-1", Comments: &core.CommentConnection{}, Attachments: &core.AttachmentConnection{}}
	for _, verbosity := range []Verbosity{VerbosityDetailed, VerbosityFull} {
		var got map[string]interface{}
		if err := json.Unmarshal([]byte(New().RenderIssue(loaded, verbosity, OutputJSON)), &got); err != nil {
			t.Fatal(err)
		}
		for _, field := range []string{"labels", "children", "attachments", "comments"} {
			if got[field] == nil {
				t.Errorf("%v: %s is null", verbosity, field)
			}
		}
	}
}
