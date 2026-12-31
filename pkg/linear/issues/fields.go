package issues

import (
	"github.com/joa23/linear-cli/pkg/linear/core"
	"github.com/joa23/linear-cli/pkg/linear/metadata"
)

const (
	parentFields = ` parent { id identifier title } `

	projectFields = ` project { id name } `

	childrenFields = ` children { nodes { id identifier title state { id name } } } `

	// ownFields are the fields of an issue without its parent, project and children
	ownFields = `
		id identifier title description
		priority estimate dueDate createdAt updatedAt startedAt completedAt canceledAt url
		state { id name }
		assignee { id name email }
		delegate { id name email }
		creator { id name email }
		labels { nodes { id name color parent { id name } } }
		cycle { id number name }
		projectMilestone { id name }
	`

	// issueFields are the fields that lists and changes return
	issueFields = ownFields + parentFields + projectFields + childrenFields

	// discussionFields are the attachments and comments of a single issue
	discussionFields = `
		attachments(first: 50) { nodes { id url title subtitle createdAt sourceType } }
		comments(first: 50) {
			nodes { id body createdAt updatedAt user { id name email } parent { id } }
			pageInfo { hasNextPage endCursor }
		}
	`

	// fullParentFields and fullProjectFields add details for the "context" reads
	fullParentFields  = ` parent { id identifier title description state { id name } } `
	fullProjectFields = ` project { id name description state createdAt updatedAt } `
)

// pageInfo says whether a list has more results and where they start
type pageInfo struct {
	HasNextPage bool   `json:"hasNextPage"`
	EndCursor   string `json:"endCursor"`
}

// finishIssue moves metadata out of the descriptions, where Linear stores it,
// and fills the computed fields
func finishIssue(issue *core.Issue) {
	issue.Metadata = metadata.Split(&issue.Description)
	if issue.Parent != nil {
		issue.Parent.Metadata = metadata.Split(&issue.Parent.Description)
	}
	if issue.Project != nil {
		issue.Project.Metadata = metadata.Split(&issue.Project.Description)
	}
	if issue.Attachments != nil {
		issue.AttachmentCount = len(issue.Attachments.Nodes)
		issue.HasAttachments = issue.AttachmentCount > 0
	}
}

func finishIssues(issues []core.Issue) []core.Issue {
	for i := range issues {
		finishIssue(&issues[i])
	}
	return issues
}
