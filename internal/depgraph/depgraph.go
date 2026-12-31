// Package depgraph answers questions about which issues block each other.
package depgraph

import (
	"sort"

	"github.com/dominikbraun/graph"
)

// Graph maps each issue to the issues it blocks
type Graph map[string][]string

// Add records that one issue blocks another. Repeats are ignored, and it
// reports whether the link is new.
func (g Graph) Add(blocker, blocked string) bool {
	for _, known := range g[blocker] {
		if known == blocked {
			return false
		}
	}
	g[blocker] = append(g[blocker], blocked)
	return true
}

// Loops returns the groups of issues that block each other in a circle
func (g Graph) Loops() [][]string {
	directed := graph.New(graph.StringHash, graph.Directed())
	for blocker, blocked := range g {
		_ = directed.AddVertex(blocker)
		for _, issue := range blocked {
			_ = directed.AddVertex(issue)
			_ = directed.AddEdge(blocker, issue)
		}
	}
	groups, _ := graph.StronglyConnectedComponents(directed) // fails only for undirected graphs

	var loops [][]string
	for _, group := range groups {
		if len(group) > 1 || g.blocksItself(group[0]) {
			sort.Strings(group)
			loops = append(loops, group)
		}
	}
	sort.Slice(loops, func(i, j int) bool { return loops[i][0] < loops[j][0] })
	return loops
}

func (g Graph) blocksItself(issue string) bool {
	for _, blocked := range g[issue] {
		if blocked == issue {
			return true
		}
	}
	return false
}

// DeeperThan returns the issues that start a chain of more than max links. A
// chain that runs into a loop never ends, so it is always deeper.
func (g Graph) DeeperThan(max int) []string {
	// First all issues that block something: they start chains of one link. Each
	// round keeps those that block an issue from the round before, which makes
	// the chain one link longer.
	deep := make(map[string]bool)
	for blocker := range g {
		deep[blocker] = true
	}
	for links := 1; links <= max && len(deep) > 0; links++ {
		deeper := make(map[string]bool)
		for blocker, blocked := range g {
			for _, issue := range blocked {
				if deep[issue] {
					deeper[blocker] = true
				}
			}
		}
		if len(deeper) == len(deep) {
			break // only loops, and chains into loops, are left
		}
		deep = deeper
	}

	result := make([]string, 0, len(deep))
	for issue := range deep {
		result = append(result, issue)
	}
	sort.Strings(result)
	return result
}
