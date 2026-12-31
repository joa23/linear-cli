package cli

import (
	"bufio"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/joa23/linear-cli/internal/config"
	"github.com/joa23/linear-cli/internal/oauth"
	"github.com/joa23/linear-cli/internal/token"
	"github.com/joa23/linear-cli/pkg/linear"
	"github.com/joa23/linear-cli/pkg/linear/core"
	"github.com/spf13/cobra"
)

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

func newAuthListCmd() *cobra.Command {
	var outputType string
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List stored agents and workspaces",
		Long:  "List the agents and workspaces stored on this computer, and mark the selected one. Never shows secrets.",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.NewManager("").Load()
			if err != nil {
				return fmt.Errorf("failed to load config: %w", err)
			}
			selected, err := selectedLogin()
			if err != nil {
				return err
			}
			out, err := renderLogins(cfg, selected, outputType == "json")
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

// storedLogin is one line of 'auth list'
type storedLogin struct {
	Kind     string `json:"kind"` // agent or workspace
	Name     string `json:"name"`
	Owner    string `json:"owner,omitempty"` // of an agent
	Selected bool   `json:"selected"`
}

func renderLogins(cfg *config.Config, selected login, asJSON bool) (string, error) {
	logins := make([]storedLogin, 0, len(cfg.Agents)+len(cfg.Workspaces))
	for _, name := range cfg.AgentNames() {
		logins = append(logins, storedLogin{"agent", name, cfg.Agents[name].Owner, name == selected.agent})
	}
	for _, name := range cfg.WorkspaceNames() {
		logins = append(logins, storedLogin{"workspace", name, "", name == selected.workspace})
	}
	if asJSON {
		data, err := json.MarshalIndent(logins, "", "  ")
		return string(data), err
	}
	if len(logins) == 0 {
		return "No agents or workspaces stored. Add one with 'linear auth login --agent <name>' or '--workspace <name>'.", nil
	}
	lines := []string{"STORED LOGINS"}
	for _, stored := range logins {
		mark := " "
		if stored.Selected {
			mark = "*"
		}
		text := fmt.Sprintf("%s %s %s", mark, stored.Kind, stored.Name)
		if stored.Owner != "" {
			text += fmt.Sprintf(" (owner: %s)", stored.Owner)
		}
		lines = append(lines, text)
	}
	return strings.Join(lines, "\n"), nil
}
