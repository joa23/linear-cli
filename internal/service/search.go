package service

import (
	"fmt"

	"github.com/joa23/linear-cli/internal/depgraph"
	"github.com/joa23/linear-cli/internal/format"
	"github.com/joa23/linear-cli/pkg/linear/core"
)

// SearchService handles unified search operations across entities
type SearchService struct {
	client    SearchClientOperations
	formatter *format.Formatter
}

// NewSearchService creates a new SearchService
func NewSearchService(client SearchClientOperations, formatter *format.Formatter) *SearchService {
	return &SearchService{
		client:    client,
		formatter: formatter,
	}
}

// SearchOptions holds an issue search with dependency filters
type SearchOptions struct {
	SearchFilters

	BlockedBy   string // Issue ID that blocks results
	Blocks      string // Issue ID that results block
	HasBlockers bool   // Filter to issues with blockers
	HasDeps     bool   // Same as HasBlockers: a dependency is an issue that must be done first
	HasCircular bool   // Issues that block each other in a circle
	MaxDepth    int    // Issues that start a chain of at most this many links
}

// Search finds issues, by the usual filters and by how they block each other
func (s *SearchService) Search(opts *SearchOptions, verbosity format.Verbosity, outputType format.OutputType) (string, error) {
	if opts == nil {
		opts = &SearchOptions{}
	}
	filters, err := resolveIssueFilters(s.client, &opts.SearchFilters)
	if err != nil {
		return "", err
	}
	canMatch, err := s.applyDependencyFilters(opts, filters)
	if err != nil {
		return "", fmt.Errorf("failed to apply dependency filters: %w", err)
	}
	if !canMatch {
		return s.formatter.RenderIssueList(nil, verbosity, outputType, nil), nil
	}
	return searchIssues(s.client, s.formatter, filters, verbosity, outputType)
}

// issueSearcher runs an issue search with resolved filters
type issueSearcher interface {
	SearchIssues(filters *core.IssueSearchFilters) (*core.IssueSearchResult, error)
}

func searchIssues(client issueSearcher, formatter *format.Formatter, filters *core.IssueSearchFilters, verbosity format.Verbosity, outputType format.OutputType) (string, error) {
	result, err := client.SearchIssues(filters)
	if err != nil {
		return "", fmt.Errorf("failed to search issues: %w", err)
	}
	return formatter.RenderIssueList(result.Issues, verbosity, outputType, &format.Pagination{
		HasNextPage: result.HasNextPage,
		EndCursor:   result.EndCursor,
	}), nil
}

// applyDependencyFilters turns the dependency options into filters that Linear
// applies itself. So the limit counts matching issues, not checked ones. It
// returns false if no issue can match.
func (s *SearchService) applyDependencyFilters(opts *SearchOptions, filters *core.IssueSearchFilters) (bool, error) {
	filters.Blocked = opts.HasBlockers || opts.HasDeps

	var only idSet
	if opts.BlockedBy != "" {
		issue, err := s.client.IssueClient().GetIssueWithRelations(opts.BlockedBy)
		if err != nil {
			return false, err
		}
		only = only.and(blockedIDs(issue))
	}
	if opts.Blocks != "" {
		issue, err := s.client.IssueClient().GetIssueWithRelations(opts.Blocks)
		if err != nil {
			return false, err
		}
		only = only.and(blockerIDs(issue))
	}
	if opts.HasCircular || opts.MaxDepth > 0 {
		graph, err := s.blockingGraph()
		if err != nil {
			return false, err
		}
		if opts.HasCircular {
			var inLoop []string
			for _, loop := range graph.Loops() {
				inLoop = append(inLoop, loop...)
			}
			only = only.and(inLoop)
		}
		if opts.MaxDepth > 0 {
			filters.ExcludeIDs = graph.DeeperThan(opts.MaxDepth)
		}
	}

	if only == nil {
		return true, nil
	}
	for id := range only {
		filters.IDs = append(filters.IDs, id)
	}
	return len(filters.IDs) > 0, nil
}

// blockingGraph reads the links between all issues. It covers all teams,
// because a loop or a chain can cross teams.
func (s *SearchService) blockingGraph() (depgraph.Graph, error) {
	linked, err := s.client.IssueClient().ListLinkedIssues("", "")
	if err != nil {
		return nil, err
	}
	graph := depgraph.Graph{}
	for i := range linked {
		for _, blocked := range blockedIDs(&linked[i]) {
			graph.Add(linked[i].ID, blocked)
		}
	}
	return graph, nil
}

// blockedIDs returns the issues that an issue blocks
func blockedIDs(issue *core.IssueWithRelations) []string {
	var ids []string
	for _, link := range issue.Relations.Nodes {
		if link.Type == core.RelationBlocks && link.RelatedIssue != nil {
			ids = append(ids, link.RelatedIssue.ID)
		}
	}
	return ids
}

// blockerIDs returns the issues that block an issue
func blockerIDs(issue *core.IssueWithRelations) []string {
	var ids []string
	for _, link := range issue.InverseRelations.Nodes {
		if link.Type == core.RelationBlocks && link.Issue != nil {
			ids = append(ids, link.Issue.ID)
		}
	}
	return ids
}

// idSet is a set of issue IDs; nil means "no restriction yet"
type idSet map[string]bool

// and keeps only the IDs that are also in the list
func (set idSet) and(ids []string) idSet {
	result := make(idSet)
	for _, id := range ids {
		if set == nil || set[id] {
			result[id] = true
		}
	}
	return result
}
