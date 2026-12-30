package cli

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/joa23/linear-cli/internal/config"
	"github.com/joa23/linear-cli/internal/oauth"
	"github.com/joa23/linear-cli/internal/token"
	"github.com/joa23/linear-cli/pkg/linear"
	"github.com/joa23/linear-cli/pkg/linear/core"
	"github.com/spf13/cobra"
)

// agentEnvVar selects a stored agent for all commands in one terminal
const agentEnvVar = "LINEAR_AGENT"

// agentName is the value of --agent. An empty name is an error: it comes from
// an unset shell variable, and must not select another login.
type agentName string

func (n *agentName) String() string { return string(*n) }
func (n *agentName) Type() string   { return "name" }
func (n *agentName) Set(name string) error {
	if name == "" {
		return fmt.Errorf("the name is empty; use '%s' for your own login", config.NoAgent)
	}
	*n = agentName(name)
	return nil
}

// selectedAgent returns the name of the agent to act as, or "" for the user's
// own login. The flag wins over the environment, which wins over .linear.yaml.
func selectedAgent(flag string) (string, error) {
	name := flag
	if name == "" {
		name = os.Getenv(agentEnvVar)
	}
	if name == "" {
		project, err := LoadProjectConfig()
		if err != nil {
			return "", fmt.Errorf("failed to read %s: %w", configFileName, err)
		}
		if project != nil {
			name = project.Agent
		}
	}
	if name == config.NoAgent {
		return "", nil
	}
	return name, nil
}

// newAgentClient creates a client for a stored agent
func newAgentClient(name string) (*linear.Client, error) {
	cfg, err := config.NewManager("").Load()
	if err != nil {
		return nil, fmt.Errorf("failed to load config: %w", err)
	}
	agent, err := cfg.Agent(name)
	if err != nil {
		return nil, err
	}
	return linear.NewAgentClient(linear.AgentLogin{
		TokenPath:    token.GetAgentTokenPath(name),
		ClientID:     agent.ClientID,
		ClientSecret: agent.ClientSecret,
		Owner:        agent.Owner,
	}), nil
}

// loginAgent asks for an agent's settings, checks them with verify, and stores
// them. Nothing is stored if the check fails.
func loginAgent(name string, answers *bufio.Reader, verify func(config.AgentConfig) (*token.TokenData, error)) error {
	if err := config.ValidateAgentName(name); err != nil {
		return err
	}
	manager := config.NewManager("")
	cfg, err := manager.Load()
	if err != nil {
		return fmt.Errorf("failed to load config: %w", err)
	}
	agent := cfg.Agents[name] // empty for a new agent

	fmt.Printf("Log in agent '%s'\n\n", name)
	fmt.Println("You need a Linear app for this agent:")
	fmt.Println("  Linear → Settings → API → OAuth Applications → New")
	fmt.Println("  Turn on client credentials tokens for the app.")
	fmt.Println()

	for _, question := range []struct {
		label  string
		secret bool
		answer *string
	}{
		{"Client ID", false, &agent.ClientID},
		{"Client secret", true, &agent.ClientSecret},
		{"Owner (name or email of the person who owns this agent's issues)", false, &agent.Owner},
	} {
		if err := ask(answers, question.label, question.secret, question.answer); err != nil {
			return err
		}
	}

	tokenData, err := verify(agent)
	if err != nil {
		return err
	}
	tokenData.AuthMode = "agent"
	if err := token.NewStorage(token.GetAgentTokenPath(name)).SaveTokenData(tokenData); err != nil {
		return fmt.Errorf("failed to save token: %w", err)
	}
	if err := manager.Update(func(c *config.Config) { c.SetAgent(name, agent) }); err != nil {
		return fmt.Errorf("failed to save agent: %w", err)
	}

	fmt.Printf("\n✅ Stored agent '%s'\n", name)
	fmt.Printf("Use it with --agent %s or %s=%s\n", name, agentEnvVar, name)
	return nil
}

// ask reads one answer. Enter keeps the current value; an empty value is an error.
func ask(answers *bufio.Reader, label string, secret bool, value *string) error {
	switch {
	case *value == "":
		fmt.Printf("%s: ", label)
	case secret:
		fmt.Printf("%s [keep current]: ", label)
	default:
		fmt.Printf("%s [%s]: ", label, *value)
	}
	line, _ := answers.ReadString('\n') // at the end of input the answer is empty
	if line = strings.TrimSpace(line); line != "" {
		*value = line
	}
	if *value == "" {
		return fmt.Errorf("%s is required", strings.ToLower(strings.SplitN(label, " (", 2)[0]))
	}
	return nil
}

// verifyAgentLogin gets a token from Linear and checks that the login is an
// agent and that its owner is a person
func verifyAgentLogin(agent config.AgentConfig) (*token.TokenData, error) {
	tokenData, err := oauth.NewHandlerWithClient(agent.ClientID, agent.ClientSecret, core.GetSharedHTTPClient()).RequestAgentToken()
	if err != nil {
		return nil, err
	}
	client := linear.NewClientWithAuthMode(tokenData.AccessToken, "agent")
	viewer, err := client.GetViewer()
	if err != nil {
		return nil, fmt.Errorf("the new token does not work: %w", err)
	}
	if !viewer.App {
		return nil, fmt.Errorf("this login is a person (%s), not an agent", viewer.Name)
	}
	owner, err := client.ResolveUserIdentifier(agent.Owner)
	if err != nil {
		return nil, fmt.Errorf("failed to find owner '%s': %w", agent.Owner, err)
	}
	if owner.IsApplication {
		return nil, fmt.Errorf("owner '%s' is an agent: the owner must be a person", agent.Owner)
	}
	fmt.Printf("\nLinear knows this agent as: %s\n", viewer.Name)
	return tokenData, nil
}

// logoutAgent removes an agent's token and its app secret from this computer
func logoutAgent(name string) error {
	manager := config.NewManager("")
	cfg, err := manager.Load()
	if err != nil {
		return fmt.Errorf("failed to load config: %w", err)
	}
	if _, err := cfg.Agent(name); err != nil {
		return err
	}
	if err := token.NewStorage(token.GetAgentTokenPath(name)).DeleteToken(); err != nil {
		return fmt.Errorf("failed to delete token: %w", err)
	}
	if err := manager.Update(func(c *config.Config) { delete(c.Agents, name) }); err != nil {
		return fmt.Errorf("failed to remove agent: %w", err)
	}
	fmt.Printf("✅ Removed agent '%s' from this computer\n", name)
	return nil
}

// printAgentStatus shows which agent is selected and checks its login
func printAgentStatus(name string) error {
	client, err := newAgentClient(name)
	if err != nil {
		return err
	}
	viewer, err := client.GetViewer()
	if err != nil {
		return fmt.Errorf("the login of agent '%s' does not work: %w", name, err)
	}
	fmt.Println("✅ Logged in to Linear")
	fmt.Printf("Agent: %s (in Linear: %s)\n", name, viewer.Name)
	fmt.Printf("ID: %s\n", viewer.ID)
	fmt.Printf("Owner: %s\n", client.AgentOwner())
	fmt.Println("Mode: Agent (--delegate me means this agent)")
	return nil
}

func newAgentListCmd() *cobra.Command {
	var outputType string
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List stored agents",
		Long:  "List the agents stored on this computer and show which one is selected. Never shows secrets.",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.NewManager("").Load()
			if err != nil {
				return fmt.Errorf("failed to load config: %w", err)
			}
			selected, err := selectedAgent(agentFlag)
			if err != nil {
				return err
			}
			out, err := renderAgentList(cfg, selected, outputType == "json")
			if err != nil {
				return err
			}
			fmt.Println(out)
			return nil
		},
	}
	cmd.Flags().StringVarP(&outputType, "output", "o", "text", "Output format: text|json")
	return cmd
}

func renderAgentList(cfg *config.Config, selected string, asJSON bool) (string, error) {
	type row struct {
		Name     string `json:"name"`
		Owner    string `json:"owner"`
		Selected bool   `json:"selected"`
	}
	rows := make([]row, 0, len(cfg.Agents))
	for _, name := range cfg.AgentNames() {
		rows = append(rows, row{name, cfg.Agents[name].Owner, name == selected})
	}
	if asJSON {
		data, err := json.MarshalIndent(rows, "", "  ")
		return string(data), err
	}
	if len(rows) == 0 {
		return "No agents stored. Add one with 'linear auth login --agent <name>'.", nil
	}
	lines := []string{"AGENTS"}
	for _, r := range rows {
		mark := " "
		if r.Selected {
			mark = "*"
		}
		lines = append(lines, fmt.Sprintf("%s %s (owner: %s)", mark, r.Name, r.Owner))
	}
	return strings.Join(lines, "\n"), nil
}
