package format

import (
	"strings"
	"testing"

	"github.com/joa23/linear-cli/pkg/linear/core"
)

func TestIssueText_ShowsAssigneeAndDelegate(t *testing.T) {
	anna := &core.User{Name: "Anna", Email: "anna@example.com"}
	builder := &core.User{Name: "Builder", Email: "builder@example.com"}

	tests := []struct {
		name               string
		assignee, delegate *core.User
		compact            string
		full               []string
	}{
		{"both", anna, builder, "@Anna | Delegate:Builder", []string{"Assignee: Anna", "Delegate: Builder"}},
		{"person only", anna, nil, "@Anna", []string{"Assignee: Anna"}},
		{"agent only", nil, builder, "Unassigned | Delegate:Builder", []string{"Assignee: Unassigned", "Delegate: Builder"}},
		{"nobody", nil, nil, "Unassigned", []string{"Assignee: Unassigned"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			issue := &core.Issue{Identifier: "QA-1", Title: "T", Assignee: tt.assignee, Delegate: tt.delegate}
			f := New()
			for renderer, out := range map[string]string{
				"formatter": f.Issue(issue, Compact),
				"renderer":  f.RenderIssue(issue, VerbosityCompact, OutputText),
			} {
				if !strings.Contains(out, tt.compact) {
					t.Errorf("%s compact = %q, want it to contain %q", renderer, out, tt.compact)
				}
			}
			for renderer, out := range map[string]string{
				"formatter": f.Issue(issue, Full),
				"renderer":  f.RenderIssue(issue, VerbosityFull, OutputText),
			} {
				for _, want := range tt.full {
					if !strings.Contains(out, want) {
						t.Errorf("%s full lacks %q:\n%s", renderer, want, out)
					}
				}
				if tt.delegate == nil && strings.Contains(out, "Delegate") {
					t.Errorf("%s full shows a delegate that is not set", renderer)
				}
			}
		})
	}
}
