package cli

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/joa23/linear-cli/internal/depgraph"
	"github.com/joa23/linear-cli/internal/format"
	"github.com/joa23/linear-cli/pkg/linear/core"
	"github.com/spf13/cobra"
)

// DepNode is an issue in the dependency graph
type DepNode struct {
	Identifier string `json:"identifier"`
	Title      string `json:"title"`
	State      string `json:"state"`
}

// DepEdge says that one issue blocks another
type DepEdge struct {
	From string `json:"from"`
	To   string `json:"to"`
	Type string `json:"type"`
}

// DepsGraphJSON is the JSON representation of a full dependency graph.
type DepsGraphJSON struct {
	RootIssue string     `json:"rootIssue,omitempty"`
	Nodes     []*DepNode `json:"nodes"`
	Edges     []DepEdge  `json:"edges"`
	Cycles    [][]string `json:"cycles"`
}

// depsGraph collects issues and the links between them
type depsGraph struct {
	nodes map[string]*DepNode
	edges []DepEdge
	links depgraph.Graph
}

// addIssue adds an issue with all issues it blocks or is blocked by
func (g *depsGraph) addIssue(issue *core.IssueWithRelations) {
	g.addNode(issue.Identifier, issue.Title, issue.State.Name)
	for _, rel := range issue.Relations.Nodes {
		if rel.Type == core.RelationBlocks && rel.RelatedIssue != nil {
			g.addNode(rel.RelatedIssue.Identifier, rel.RelatedIssue.Title, rel.RelatedIssue.State.Name)
			g.addEdge(issue.Identifier, rel.RelatedIssue.Identifier)
		}
	}
	for _, rel := range issue.InverseRelations.Nodes {
		if rel.Type == core.RelationBlocks && rel.Issue != nil {
			g.addNode(rel.Issue.Identifier, rel.Issue.Title, rel.Issue.State.Name)
			g.addEdge(rel.Issue.Identifier, issue.Identifier)
		}
	}
}

func (g *depsGraph) addNode(identifier, title, state string) {
	g.nodes[identifier] = &DepNode{Identifier: identifier, Title: title, State: state}
}

// addEdge skips known links: Linear reports each link from both sides
func (g *depsGraph) addEdge(from, to string) {
	if g.links.Add(from, to) {
		g.edges = append(g.edges, DepEdge{From: from, To: to, Type: "blocks"})
	}
}

func newDepsGraph() *depsGraph {
	return &depsGraph{nodes: map[string]*DepNode{}, links: depgraph.Graph{}}
}

func newDepsCmd() *cobra.Command {
	var teamID string
	var project string
	var outputType string

	cmd := &cobra.Command{
		Use:   "deps [issue-id]",
		Short: "Visualize issue dependency graph",
		Long: `Display issue dependencies as an ASCII tree.

Shows blocking relationships between issues. Each issue shows:
  - What it blocks (→)
  - What blocks it (←)

Detects and warns about circular dependencies.
With --team, only open issues are read; a finished issue shows up if it is
linked to an open one. Use --project to see one project.`,
		Example: `  # Show dependencies for a single issue
  linear deps ENG-100

  # Show all dependencies for a team
  linear deps --team ENG

  # Show dependencies for a specific project
  linear deps --team ENG --project "My Project"`,
		RunE: func(cmd *cobra.Command, args []string) error {
			deps, err := getDeps(cmd)
			if err != nil {
				return err
			}

			// Use default project if not specified
			if project == "" {
				project = GetDefaultProject()
			}

			output, err := format.ParseOutputType(outputType)
			if err != nil {
				return err
			}

			if len(args) > 0 {
				return showIssueDeps(deps, args[0], output)
			}

			if teamID != "" {
				return showTeamDeps(deps, teamID, project, output)
			}

			return fmt.Errorf("provide an issue ID or use --team to show team dependencies")
		},
	}

	cmd.Flags().StringVarP(&teamID, "team", "t", "", TeamFlagDescription)
	cmd.Flags().StringVarP(&project, "project", "P", "", ProjectFlagDescription)
	cmd.Flags().StringVarP(&outputType, "output", "o", "text", "Output: text|json")

	return cmd
}

func showIssueDeps(deps *Dependencies, issueID string, output format.OutputType) error {
	issue, err := deps.Client.Issues.GetIssueWithRelations(issueID)
	if err != nil {
		return fmt.Errorf("failed to get issue: %w", err)
	}

	graph := newDepsGraph()
	graph.addIssue(issue)
	if output.IsJSON() {
		fmt.Println(renderDepsJSON(issue.Identifier, graph.nodes, graph.edges))
		return nil
	}
	return renderDependencyGraph(issue.Identifier, graph.nodes, graph.edges)
}

func showTeamDeps(deps *Dependencies, team string, project string, output format.OutputType) error {
	teamID, err := deps.Client.ResolveTeamIdentifier(team)
	if err != nil {
		return fmt.Errorf("failed to resolve team '%s': %w", team, err)
	}
	var projectID string
	if project != "" {
		if projectID, err = deps.Client.ResolveProjectIdentifier(project, teamID); err != nil {
			return fmt.Errorf("failed to resolve project '%s': %w", project, err)
		}
	}
	issues, err := deps.Client.Issues.ListLinkedIssues(teamID, projectID)
	if err != nil {
		return fmt.Errorf("failed to get team issues: %w", err)
	}

	graph := newDepsGraph()
	for i := range issues {
		graph.addIssue(&issues[i])
	}
	switch {
	case output.IsJSON():
		fmt.Println(renderDepsJSON("", graph.nodes, graph.edges))
		return nil
	case len(graph.edges) == 0:
		fmt.Printf("No dependencies found for team %s\n", team)
		return nil
	default:
		return renderTeamDependencyGraph(team, graph.nodes, graph.edges)
	}
}

func renderDependencyGraph(rootID string, nodes map[string]*DepNode, edges []DepEdge) error {
	root := nodes[rootID]
	if root == nil {
		return fmt.Errorf("root issue not found")
	}

	// First what the issue blocks, then what blocks it
	var lines []string
	for _, e := range edges {
		if e.From == rootID {
			lines = append(lines, "→ "+describeNode(nodes[e.To], 30))
		}
	}
	for _, e := range edges {
		if e.To == rootID {
			lines = append(lines, "← "+describeNode(nodes[e.From], 30))
		}
	}

	var b strings.Builder
	fmt.Fprintf(&b, "DEPENDENCY GRAPH: %s\n%s\n", rootID, strings.Repeat("═", 50))
	fmt.Fprintf(&b, "%s %s\n", root.Identifier, format.Truncate(root.Title, 40))
	for i, line := range lines {
		connector := "├─"
		if i == len(lines)-1 {
			connector = "└─"
		}
		fmt.Fprintf(&b, "%s %s\n", connector, line)
	}
	fmt.Fprintf(&b, "%s\n%d issues, %d dependencies", strings.Repeat("─", 50), len(nodes), len(edges))
	writeLoops(&b, edges)
	fmt.Print(b.String())
	return nil
}

func describeNode(node *DepNode, titleLength int) string {
	return fmt.Sprintf("%s [%s] %s", node.Identifier, node.State, format.Truncate(node.Title, titleLength))
}

// writeLoops ends a graph with a warning about circular dependencies, if any
func writeLoops(b *strings.Builder, edges []DepEdge) {
	if loops := detectCycles(edges); len(loops) > 0 {
		b.WriteString("\n\n⚠ Circular dependencies detected:\n")
		for _, loop := range loops {
			fmt.Fprintf(b, "  %s\n", strings.Join(loop, " → "))
		}
	}
	b.WriteString("\n")
}

// detectCycles returns each loop with its first issue repeated at the end
func detectCycles(edges []DepEdge) [][]string {
	graph := depgraph.Graph{}
	for _, e := range edges {
		graph.Add(e.From, e.To)
	}
	loops := [][]string{} // not nil, so that JSON shows an empty list
	for _, loop := range graph.Loops() {
		loops = append(loops, append(loop, loop[0]))
	}
	return loops
}

func renderTeamDependencyGraph(team string, nodes map[string]*DepNode, edges []DepEdge) error {
	children := make(map[string][]string)
	blocked := make(map[string]bool)
	for _, e := range edges {
		children[e.From] = append(children[e.From], e.To)
		blocked[e.To] = true
	}

	// Start with issues that nothing blocks. The rest is reached from there,
	// except for loops, which have no start: they follow at the end.
	var free, others []string
	for id := range children {
		if blocked[id] {
			others = append(others, id)
		} else {
			free = append(free, id)
		}
	}
	sort.Strings(free)
	sort.Strings(others)

	var b strings.Builder
	fmt.Fprintf(&b, "DEPENDENCY GRAPH: Team %s\n%s\n", team, strings.Repeat("═", 50))
	written := make(map[string]bool)
	for _, id := range append(free, others...) {
		if !written[id] {
			writeTree(&b, id, nodes, children, written)
		}
	}
	fmt.Fprintf(&b, "%s\n%d issues with dependencies, %d blocking relationships", strings.Repeat("─", 50), len(nodes), len(edges))
	writeLoops(&b, edges)
	fmt.Print(b.String())
	return nil
}

// maxTreeDepth stops very long chains from running off the screen
const maxTreeDepth = 10

// writeTree writes an issue and, indented below it, the issues it blocks. An
// issue that was written before is not repeated.
func writeTree(b *strings.Builder, id string, nodes map[string]*DepNode, children map[string][]string, written map[string]bool) {
	fmt.Fprintf(b, "%s\n", describeNode(nodes[id], 35))
	written[id] = true
	writeBranches(b, id, "", nodes, children, written, 1)
}

func writeBranches(b *strings.Builder, id, indent string, nodes map[string]*DepNode, children map[string][]string, written map[string]bool, depth int) {
	if depth > maxTreeDepth {
		return
	}
	for i, child := range children[id] {
		connector, childIndent := "├─", "│  "
		if i == len(children[id])-1 {
			connector, childIndent = "└─", "   "
		}
		if written[child] {
			fmt.Fprintf(b, "%s%s %s [%s] (see above)\n", indent, connector, child, nodes[child].State)
			continue
		}
		fmt.Fprintf(b, "%s%s %s\n", indent, connector, describeNode(nodes[child], 35))
		written[child] = true
		writeBranches(b, child, indent+childIndent, nodes, children, written, depth+1)
	}
}

// renderDepsJSON marshals the dependency graph as JSON.
// rootIssue is the identifier of the queried issue (empty for team mode).
func renderDepsJSON(rootIssue string, nodes map[string]*DepNode, edges []DepEdge) string {
	graph := DepsGraphJSON{
		RootIssue: rootIssue,
		Nodes:     make([]*DepNode, 0, len(nodes)),
		Edges:     append([]DepEdge{}, edges...),
		Cycles:    detectCycles(edges),
	}
	for _, node := range nodes {
		graph.Nodes = append(graph.Nodes, node)
	}
	sort.Slice(graph.Nodes, func(i, j int) bool { return graph.Nodes[i].Identifier < graph.Nodes[j].Identifier })

	data, err := json.MarshalIndent(graph, "", "  ")
	if err != nil {
		return fmt.Sprintf(`{"error": "failed to marshal JSON: %s"}`, err)
	}
	return string(data)
}
