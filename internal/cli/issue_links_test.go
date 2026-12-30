package cli

import (
	"encoding/json"
	"testing"

	"github.com/joa23/linear-cli/pkg/linear/core"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestIssueLinks_ReadLinearsOwnLinks(t *testing.T) {
	var issue core.IssueWithRelations
	require.NoError(t, json.Unmarshal([]byte(`{
		"relations":{"nodes":[
			{"type":"blocks","relatedIssue":{"identifier":"QA-3"}},
			{"type":"related","relatedIssue":{"identifier":"QA-4"}}]},
		"inverseRelations":{"nodes":[
			{"type":"blocks","issue":{"identifier":"QA-1"}},
			{"type":"duplicate","issue":{"identifier":"QA-5"}}]}}`), &issue))

	blockers, blocked := blockersOf(&issue), blockedBy(&issue)
	require.Len(t, blockers, 1)
	assert.Equal(t, "QA-1", blockers[0].Identifier)
	require.Len(t, blocked, 1)
	assert.Equal(t, "QA-3", blocked[0].Identifier)
}
