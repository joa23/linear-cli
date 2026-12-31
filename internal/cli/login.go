package cli

import (
	"fmt"
	"os"

	"github.com/joa23/linear-cli/internal/config"
	"github.com/joa23/linear-cli/internal/token"
	"github.com/joa23/linear-cli/pkg/linear"
)

// These variables select a login for all commands in one terminal
const (
	agentEnvVar     = "LINEAR_AGENT"
	workspaceEnvVar = "LINEAR_WORKSPACE"
)

// loginName is the value of --agent and --workspace. An empty name is an error:
// it comes from an unset shell variable, and must not select another login.
type loginName string

func (n *loginName) String() string { return string(*n) }
func (n *loginName) Type() string   { return "name" }
func (n *loginName) Set(name string) error {
	if name == "" {
		return fmt.Errorf("the name is empty; use '%s' for your default login", config.NoAgent)
	}
	*n = loginName(name)
	return nil
}

// login says which stored login to use: an agent, your login in a named
// workspace, or, if both are empty, your default login
type login struct {
	agent, workspace string
}

// choice is a name and where it was given. A lower rank wins.
type choice struct {
	name string
	rank int
}

const notChosen = 3 // after the flag, the environment and the folder

func choose(flag, env, folder string) choice {
	for rank, name := range []string{flag, env, folder} {
		if name != "" {
			return choice{name, rank}
		}
	}
	return choice{"", notChosen}
}

// selectedLogin decides which login to use. A flag wins over the environment,
// which wins over .linear.yaml. An agent has its own workspace, so an agent and
// a workspace cannot be chosen in the same place.
func selectedLogin() (login, error) {
	folder, err := LoadProjectConfig()
	if err != nil {
		return login{}, fmt.Errorf("failed to read %s: %w", configFileName, err)
	}
	if folder == nil {
		folder = &ProjectConfig{}
	}
	agent := choose(agentFlag, os.Getenv(agentEnvVar), folder.Agent)
	workspace := choose(workspaceFlag, os.Getenv(workspaceEnvVar), folder.Workspace)

	if agent.name == config.NoAgent {
		agent = choice{"", notChosen}
	}
	noWorkspace := workspace.name == config.NoAgent
	if noWorkspace {
		workspace.name = ""
	}
	switch {
	case agent.name == "":
		return login{workspace: workspace.name}, nil
	case workspace.rank < agent.rank:
		return login{workspace: workspace.name}, nil
	case workspace.rank == agent.rank && !noWorkspace:
		return login{}, fmt.Errorf("agent '%s' and workspace '%s' are both selected, but an agent has its own workspace: select only one", agent.name, workspace.name)
	default:
		return login{agent: agent.name}, nil
	}
}

// newClient creates the Linear client for this login
func (l login) newClient() (*linear.Client, error) {
	switch {
	case l.agent != "":
		return newAgentClient(l.agent)
	case l.workspace != "":
		return newWorkspaceClient(l.workspace)
	default:
		return initializeClientWithTokenPath(token.GetDefaultTokenPath())
	}
}

// newWorkspaceClient creates a client with your login in a named workspace
func newWorkspaceClient(name string) (*linear.Client, error) {
	cfg, err := config.NewManager("").Load()
	if err != nil {
		return nil, fmt.Errorf("failed to load config: %w", err)
	}
	workspace, err := cfg.Workspace(name)
	if err != nil {
		return nil, err
	}
	client := linear.NewWorkspaceClient(linear.WorkspaceLogin{
		TokenPath:    token.GetWorkspaceTokenPath(name),
		ClientID:     workspace.LinearClientID,
		ClientSecret: workspace.LinearClientSecret,
	})
	if client == nil {
		return nil, fmt.Errorf("not logged in to workspace '%s'. Run 'linear auth login --workspace %s'", name, name)
	}
	return client, nil
}

// loginWorkspace logs in to a named workspace through the browser. Nothing is
// stored if the login fails.
func loginWorkspace(name string, authorize func(config.LinearConfig) (*token.TokenData, error)) error {
	if err := config.ValidateWorkspaceName(name); err != nil {
		return err
	}
	manager := config.NewManager("")
	cfg, err := manager.Load()
	if err != nil {
		return fmt.Errorf("failed to load config: %w", err)
	}
	workspace := cfg.Workspaces[name] // empty for a new workspace
	app := config.LinearConfig{ClientID: workspace.LinearClientID, ClientSecret: workspace.LinearClientSecret, Port: workspace.Port}
	if app.ClientID == "" || app.ClientSecret == "" || app.Port == 0 {
		if app.ClientID, app.ClientSecret, app.Port, err = promptCredentials(); err != nil {
			return err
		}
	}
	tokenData, err := authorize(app)
	if err != nil {
		return err
	}
	if err := token.NewStorage(token.GetWorkspaceTokenPath(name)).SaveTokenData(tokenData); err != nil {
		return fmt.Errorf("failed to save token: %w", err)
	}
	workspace.LinearClientID, workspace.LinearClientSecret, workspace.Port = app.ClientID, app.ClientSecret, app.Port
	if workspace.Name == "" {
		workspace.Name = name
	}
	if err := manager.Update(func(c *config.Config) { c.SetWorkspace(name, workspace) }); err != nil {
		return fmt.Errorf("failed to save workspace: %w", err)
	}
	fmt.Printf("\n✅ Stored workspace '%s'\n", name)
	fmt.Printf("Use it with --workspace %s, %s=%s, or 'workspace: %s' in %s\n", name, workspaceEnvVar, name, name, configFileName)
	return nil
}

// logoutWorkspace removes the token and the app secret of a workspace
func logoutWorkspace(name string) error {
	manager := config.NewManager("")
	cfg, err := manager.Load()
	if err != nil {
		return fmt.Errorf("failed to load config: %w", err)
	}
	if _, err := cfg.Workspace(name); err != nil {
		return err
	}
	if err := token.NewStorage(token.GetWorkspaceTokenPath(name)).DeleteToken(); err != nil {
		return fmt.Errorf("failed to delete token: %w", err)
	}
	if err := manager.Update(func(c *config.Config) { c.DeleteWorkspace(name) }); err != nil {
		return fmt.Errorf("failed to remove workspace: %w", err)
	}
	fmt.Printf("✅ Removed workspace '%s' from this computer\n", name)
	return nil
}

// printWorkspaceStatus shows which workspace is selected and checks its login
func printWorkspaceStatus(name string) error {
	client, err := newWorkspaceClient(name)
	if err != nil {
		return err
	}
	viewer, err := client.GetViewer()
	if err != nil {
		return fmt.Errorf("the login of workspace '%s' does not work: %w", name, err)
	}
	fmt.Println("✅ Logged in to Linear")
	fmt.Printf("Workspace: %s\n", name)
	fmt.Printf("User: %s (%s)\n", viewer.Name, viewer.Email)
	fmt.Printf("ID: %s\n", viewer.ID)
	if client.IsAgentMode() {
		fmt.Println("Mode: Agent (--delegate me means this agent)")
	} else {
		fmt.Println("Mode: User (--assignee me means you)")
	}
	return nil
}
