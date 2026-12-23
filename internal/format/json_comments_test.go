package format

import (
	"testing"

	"github.com/joa23/linear-cli/pkg/linear/core"
)

func TestIssueDTOs_CommentParentIdentifiesReplies(t *testing.T) {
	issue := &core.Issue{Identifier: "TL-1", Comments: &core.CommentConnection{Nodes: []core.Comment{
		{ID: "reply", Body: "reply", UpdatedAt: "2026-01-02T00:00:00Z", Parent: &core.CommentParent{ID: "root"}},
		{ID: "root", Body: "root"},
	}}}

	full, detailed := IssueToFullDTO(issue), IssueToDetailedDTO(issue)

	if got := full.Comments[0].Parent; got == nil || got.ID != "root" {
		t.Errorf("full: reply parent = %#v, want root", got)
	}
	if got := detailed.Comments[0].Parent; got == nil || got.ID != "root" {
		t.Errorf("detailed: reply parent = %#v, want root", got)
	}
	if full.Comments[1].Parent != nil || detailed.Comments[1].Parent != nil {
		t.Error("top-level comment must have no parent")
	}
	if got := full.Comments[0].UpdatedAt; got != "2026-01-02T00:00:00Z" {
		t.Errorf("full: updatedAt = %q, want the comment's value", got)
	}
}
