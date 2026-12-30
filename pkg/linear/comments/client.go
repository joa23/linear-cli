package comments

import (
	"errors"
	"fmt"

	"github.com/joa23/linear-cli/pkg/linear/core"
	"github.com/joa23/linear-cli/pkg/linear/guidance"
	"github.com/joa23/linear-cli/pkg/linear/identifiers"
	"github.com/joa23/linear-cli/pkg/linear/validation"
)

// Client reads and writes comments and reactions
type Client struct {
	base *core.BaseClient
}

// NewClient creates a comment client that sends its requests through base
func NewClient(base *core.BaseClient) *Client {
	return &Client{base: base}
}

const commentFields = `
	id body createdAt updatedAt
	user { id name email }
	parent { id }
	issue { id identifier title }
`

// CreateComment adds a comment to an issue
func (cc *Client) CreateComment(issueID, body string) (*core.Comment, error) {
	if issueID == "" {
		return nil, guidance.ValidationErrorWithExample("issueID", "cannot be empty",
			`// Get issue first, then add comment
issue = linear_get_issue("LIN-123")
linear_create_comment(issue.id, "This is my comment")`)
	}
	if body == "" {
		return nil, guidance.ValidationErrorWithExample("body", "cannot be empty",
			`linear_create_comment(issueId, "Progress update: Completed authentication module")`)
	}

	comment, err := cc.create(map[string]interface{}{"issueId": issueID, "body": body})
	if errors.Is(err, errNotSuccessful) {
		return nil, guidance.OperationFailedError("Create comment", "comment", []string{
			"Verify the issue ID exists using linear_get_issue",
			"Check if you have permission to comment on this issue",
			"Ensure the issue is not locked or archived",
		})
	}
	if err != nil {
		return nil, guidance.EnhanceGenericError("create comment", err)
	}
	return comment, nil
}

// CreateCommentReply answers a comment. The reply joins that comment's thread.
func (cc *Client) CreateCommentReply(issueID, parentID, body string) (*core.Comment, error) {
	if issueID == "" {
		return nil, &core.ValidationError{Field: "issueID", Message: "issueID cannot be empty"}
	}
	if parentID == "" {
		return nil, &core.ValidationError{Field: "parentID", Message: "parentID cannot be empty"}
	}
	if body == "" {
		return nil, &core.ValidationError{Field: "body", Message: "body cannot be empty"}
	}

	comment, err := cc.create(map[string]interface{}{"issueId": issueID, "parentId": parentID, "body": body})
	if err != nil {
		return nil, fmt.Errorf("failed to create comment reply: %w", err)
	}
	return comment, nil
}

// errNotSuccessful means that Linear answered, but did not make the change
var errNotSuccessful = errors.New("the change was not successful")

// create sends a CommentCreateInput
func (cc *Client) create(input map[string]interface{}) (*core.Comment, error) {
	const mutation = `
		mutation CreateComment($input: CommentCreateInput!) {
			commentCreate(input: $input) { success comment {` + commentFields + `} }
		}
	`
	var response struct {
		CommentCreate struct {
			Success bool         `json:"success"`
			Comment core.Comment `json:"comment"`
		} `json:"commentCreate"`
	}
	if err := cc.base.ExecuteRequest(mutation, map[string]interface{}{"input": input}, &response); err != nil {
		return nil, err
	}
	if !response.CommentCreate.Success {
		return nil, errNotSuccessful
	}
	return &response.CommentCreate.Comment, nil
}

// GetIssueComments reads all comments of an issue
func (cc *Client) GetIssueComments(issueID string) ([]core.Comment, error) {
	if issueID == "" {
		return nil, &core.ValidationError{Field: "issueID", Message: "issueID cannot be empty"}
	}
	const query = `
		query GetIssueComments($issueId: String!, $after: String) {
			issue(id: $issueId) {
				comments(first: 100, after: $after) {
					nodes {` + commentFields + `}
					pageInfo { hasNextPage endCursor }
				}
			}
		}
	`
	variables := map[string]interface{}{"issueId": issueID}
	comments := []core.Comment{}
	for {
		var response struct {
			Issue struct {
				Comments struct {
					Nodes    []core.Comment `json:"nodes"`
					PageInfo struct {
						HasNextPage bool   `json:"hasNextPage"`
						EndCursor   string `json:"endCursor"`
					} `json:"pageInfo"`
				} `json:"comments"`
			} `json:"issue"`
		}
		if err := cc.base.ExecuteRequest(query, variables, &response); err != nil {
			return nil, fmt.Errorf("failed to get issue comments: %w", err)
		}
		page := response.Issue.Comments
		comments = append(comments, page.Nodes...)
		if !page.PageInfo.HasNextPage {
			return comments, nil
		}
		variables["after"] = page.PageInfo.EndCursor
	}
}

// GetCommentWithReplies reads a comment and its replies
func (cc *Client) GetCommentWithReplies(commentID string) (*core.CommentWithReplies, error) {
	if commentID == "" {
		return nil, &core.ValidationError{Field: "commentID", Message: "commentID cannot be empty"}
	}
	const query = `
		query GetCommentWithReplies($id: String!) {
			comment(id: $id) {` + commentFields + ` children { nodes {` + commentFields + `} } }
		}
	`
	var response struct {
		Comment struct {
			core.Comment
			Children struct {
				Nodes []core.Comment `json:"nodes"`
			} `json:"children"`
		} `json:"comment"`
	}
	if err := cc.base.ExecuteRequest(query, map[string]interface{}{"id": commentID}, &response); err != nil {
		return nil, fmt.Errorf("failed to get comment with replies: %w", err)
	}
	if response.Comment.ID == "" {
		return nil, &core.NotFoundError{ResourceType: "comment", ResourceID: commentID}
	}
	return &core.CommentWithReplies{Comment: response.Comment.Comment, Replies: response.Comment.Children.Nodes}, nil
}

// AddReaction adds an emoji to an issue or a comment. The target is an issue
// identifier (CEN-123), or the UUID of an issue or a comment.
func (cc *Client) AddReaction(targetID, emoji string) error {
	if targetID == "" {
		return &core.ValidationError{Field: "targetID", Message: "targetID cannot be empty"}
	}
	if emoji == "" {
		return &core.ValidationError{Field: "emoji", Message: "emoji cannot be empty"}
	}
	if !validation.IsValidEmoji(emoji) {
		return &core.ValidationError{Field: "emoji", Value: emoji, Reason: "must be a single valid emoji"}
	}

	if identifiers.IsIssueIdentifier(targetID) {
		return cc.react("issueId", targetID, emoji)
	}
	// A UUID does not say what it belongs to. Linear refuses the wrong kind
	// without adding anything, so try a comment first and then an issue.
	err := cc.react("commentId", targetID, emoji)
	var graphQLErr *core.GraphQLError
	if errors.As(err, &graphQLErr) {
		return cc.react("issueId", targetID, emoji)
	}
	return err
}

func (cc *Client) react(targetField, targetID, emoji string) error {
	const mutation = `
		mutation AddReaction($input: ReactionCreateInput!) {
			reactionCreate(input: $input) { success }
		}
	`
	var response struct {
		ReactionCreate struct {
			Success bool `json:"success"`
		} `json:"reactionCreate"`
	}
	input := map[string]interface{}{targetField: targetID, "emoji": emoji}
	if err := cc.base.ExecuteRequest(mutation, map[string]interface{}{"input": input}, &response); err != nil {
		return fmt.Errorf("failed to add reaction: %w", err)
	}
	if !response.ReactionCreate.Success {
		return fmt.Errorf("reaction creation was not successful")
	}
	return nil
}
