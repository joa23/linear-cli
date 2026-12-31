package cli

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"

	"github.com/joa23/linear-cli/internal/config"
	"github.com/joa23/linear-cli/internal/oauth"
	"github.com/joa23/linear-cli/internal/token"
	"github.com/joa23/linear-cli/pkg/linear"
	"github.com/joa23/linear-cli/pkg/linear/core"
	"github.com/spf13/cobra"
)

func newAuthCmd() *cobra.Command {
	authCmd := &cobra.Command{
		Use:   "auth",
		Short: "Manage Linear authentication",
		Long:  "Authenticate with Linear, check authentication status, and manage credentials.",
	}

	authCmd.AddCommand(
		newLoginCmd(),
		newLogoutCmd(),
		newStatusCmd(),
		newAuthListCmd(),
	)

	return authCmd
}

func newLoginCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "login",
		Short: "Authenticate with Linear",
		Long: `Authenticate with Linear using OAuth2. Opens your browser for authorization.

You'll choose an authentication mode:
  - User mode:  --assignee me means you
  - Agent mode: --delegate me means the agent

To store a login for a named agent, add --agent. This needs no browser: it asks
for the client ID and secret of a Linear app that has client credentials tokens
turned on, and for the person who owns the agent's issues. Repeat it for as many
agents as you want.

To use several Linear workspaces, add --workspace. Each one needs its own Linear
app, because an app belongs to one workspace.

Run 'linear auth status' to check your current mode.`,
		Example: `  # Your own login
  linear auth login

  # Store an agent, then use it
  linear auth login --agent builder
  linear issues list --delegate me --agent builder

  # Store a second workspace, then use it
  linear auth login --workspace personal
  linear issues list --team HOME --workspace personal`,
		RunE: func(cmd *cobra.Command, args []string) error {
			selected, err := selectedLogin()
			if err != nil {
				return err
			}
			switch {
			case selected.agent != "":
				return loginAgent(selected.agent, bufio.NewReader(os.Stdin), verifyAgentLogin)
			case selected.workspace != "":
				return loginWorkspace(selected.workspace, authorizeWorkspace)
			default:
				return handleLogin()
			}
		},
	}
}

func newLogoutCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "logout",
		Short: "Log out from Linear",
		Long:  "Remove stored Linear credentials from your system.",
		RunE: func(cmd *cobra.Command, args []string) error {
			selected, err := selectedLogin()
			if err != nil {
				return err
			}
			switch {
			case selected.agent != "":
				return logoutAgent(selected.agent)
			case selected.workspace != "":
				return logoutWorkspace(selected.workspace)
			default:
				return handleLogout()
			}
		},
	}
}

func newStatusCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Check Linear authentication status",
		Long: `Display your current Linear authentication status and user information.

Shows your auth mode, which determines what 'me' means:
  - User mode:  --assignee me means you
  - Agent mode: --delegate me means the agent`,
		RunE: func(cmd *cobra.Command, args []string) error {
			selected, err := selectedLogin()
			if err != nil {
				return err
			}
			switch {
			case selected.agent != "":
				return printAgentStatus(selected.agent)
			case selected.workspace != "":
				return printWorkspaceStatus(selected.workspace)
			default:
				return handleStatus()
			}
		},
	}
}

// handleLogin logs in through the browser and stores the token
func handleLogin() error {
	fmt.Println("\nWelcome to Linear CLI!")

	authMode, err := promptAuthMode()
	if err != nil {
		return err
	}
	app, err := loginApp(config.NewManager(""))
	if err != nil {
		return err
	}
	tokenData, err := authorize(app, authMode)
	if err != nil {
		return err
	}
	if err := token.NewStorage(token.GetDefaultTokenPath()).SaveTokenData(tokenData); err != nil {
		return fmt.Errorf("failed to save token: %w", err)
	}

	fmt.Println("\nSuccessfully authenticated with Linear!")
	fmt.Println("Token saved to:", token.GetDefaultTokenPath())
	if tokenData.RefreshToken != "" {
		fmt.Println("✓ Token will be automatically refreshed before expiration")
	}
	printWorkspace(linear.NewClient(tokenData.AccessToken))
	return nil
}

// authorizeWorkspace asks for access to a workspace in the browser
func authorizeWorkspace(app config.LinearConfig) (*token.TokenData, error) {
	authMode, err := promptAuthMode()
	if err != nil {
		return nil, err
	}
	tokenData, err := authorize(app, authMode)
	if err != nil {
		return nil, err
	}
	printWorkspace(linear.NewClient(tokenData.AccessToken))
	return tokenData, nil
}

// loginApp returns the Linear app to log in with: from the config file, then
// the environment, then the user
func loginApp(manager *config.Manager) (config.LinearConfig, error) {
	cfg, err := manager.Load()
	if err != nil {
		return config.LinearConfig{}, fmt.Errorf("failed to load config: %w", err)
	}
	app := cfg.Linear
	app.ClientID = firstNonEmpty(app.ClientID, os.Getenv("LINEAR_CLIENT_ID"))
	app.ClientSecret = firstNonEmpty(app.ClientSecret, os.Getenv("LINEAR_CLIENT_SECRET"))
	if app.ClientID != "" && app.ClientSecret != "" && app.Port != 0 {
		return app, nil
	}

	app.ClientID, app.ClientSecret, app.Port, err = promptCredentials()
	if err != nil {
		return app, err
	}
	if promptConfirmation(fmt.Sprintf("\nSave credentials to %s?", manager.GetConfigPath())) {
		cfg.Linear = app
		if err := manager.Save(cfg); err != nil {
			fmt.Printf("Warning: Could not save config: %v\n", err)
		} else {
			fmt.Printf("Credentials saved to %s\n", manager.GetConfigPath())
		}
	}
	return app, nil
}

// authorize asks for access in the browser and waits for Linear's answer
func authorize(app config.LinearConfig, authMode string) (*token.TokenData, error) {
	handler := oauth.NewHandlerWithClient(app.ClientID, app.ClientSecret, core.GetSharedHTTPClient())
	state := oauth.GenerateState()
	port := strconv.Itoa(app.Port) // must match the port in the Linear app
	redirectURI := fmt.Sprintf("http://localhost:%s/oauth-callback", port)

	authURL := handler.GetAppAuthorizationURL(redirectURI, state)
	if authMode == "user" {
		authURL = handler.GetAuthorizationURL(redirectURI, state)
	}
	fmt.Println("\nOpening browser for Linear authentication...")
	fmt.Printf("If browser doesn't open, visit: %s\n", authURL)
	openBrowser(authURL)

	response, err := handler.HandleCallback(port, state)
	if err != nil {
		if strings.Contains(err.Error(), "address already in use") {
			return nil, fmt.Errorf("port %s is already in use.\n\nTo fix this:\n  1. Find the process using port %s: lsof -i :%s\n  2. Kill it, or wait and try again\n  3. Or change the port in %s", port, port, port, config.NewManager("").GetConfigPath())
		}
		return nil, fmt.Errorf("OAuth callback failed: %w", err)
	}
	data := response.ToTokenData()
	data.AuthMode = authMode // decides what "me" means
	return data, nil
}

// printWorkspace shows the teams and the user that the new login can see
func printWorkspace(client *linear.Client) {
	fmt.Println("\nAvailable teams:")
	if teams, err := client.GetTeams(); err == nil {
		for _, team := range teams {
			fmt.Printf("  - %s (ID: %s, Key: %s)\n", team.Name, team.ID, team.Key)
		}
		fmt.Println("\nYou can use these team IDs when creating issues.")
	} else {
		fmt.Printf("Warning: Could not fetch teams: %v\n", err)
	}
	if viewer, err := client.GetViewer(); err == nil {
		fmt.Printf("\nLogged in as: %s (%s)\n", viewer.Name, viewer.Email)
	}
}

// promptAuthMode asks the user to choose between user and agent authentication
func promptAuthMode() (string, error) {
	fmt.Println("\n" + strings.Repeat("─", 50))
	fmt.Println("Authentication Mode")
	fmt.Println(strings.Repeat("─", 50))
	fmt.Println("\n[1] As yourself (personal use)")
	fmt.Println("    • Your actions appear under your Linear account")
	fmt.Println("    • For personal task management")
	fmt.Println("\n[2] As an agent (automation, bots)")
	fmt.Println("    • Agent appears as a separate entity in Linear")
	fmt.Println("    • Requires admin approval to install")
	fmt.Println("    • Agent can be @mentioned and assigned issues")
	fmt.Println("    • For automated workflows and integrations")
	fmt.Print("\nChoice [1/2]: ")

	reader := bufio.NewReader(os.Stdin)
	input, err := reader.ReadString('\n')
	if err != nil {
		return "", fmt.Errorf("failed to read input: %w", err)
	}
	input = strings.TrimSpace(input)

	switch input {
	case "1", "":
		return "user", nil
	case "2":
		fmt.Println("\n⚠️  Agent mode requires Linear workspace admin approval")
		return "agent", nil
	default:
		return "", fmt.Errorf("invalid choice: %s (expected 1 or 2)", input)
	}
}

// promptCredentials prompts the user for OAuth credentials
func promptCredentials() (clientID, clientSecret string, port int, err error) {
	fmt.Println("\n" + strings.Repeat("─", 50))
	fmt.Println("Linear OAuth credentials not found.")
	fmt.Println("\nTo get credentials, create an OAuth app at:")
	fmt.Println("  Linear → Settings → API → OAuth Applications → New")
	fmt.Println(strings.Repeat("─", 50))

	reader := bufio.NewReader(os.Stdin)

	// Prompt for port first
	fmt.Print("\nOAuth callback port [37412]: ")
	portInput, err := reader.ReadString('\n')
	if err != nil {
		return "", "", 0, fmt.Errorf("failed to read port: %w", err)
	}
	portInput = strings.TrimSpace(portInput)

	// Use default if empty
	if portInput == "" {
		port = 37412
	} else {
		port, err = strconv.Atoi(portInput)
		if err != nil {
			return "", "", 0, fmt.Errorf("invalid port number: %w", err)
		}
	}

	// Show the callback URL they should configure
	fmt.Printf("\nCallback URL: http://localhost:%d/oauth-callback\n", port)
	fmt.Println("(Configure this in your Linear OAuth app)")

	fmt.Print("\nClient ID: ")
	clientID, err = reader.ReadString('\n')
	if err != nil {
		return "", "", 0, fmt.Errorf("failed to read client ID: %w", err)
	}
	clientID = strings.TrimSpace(clientID)

	fmt.Print("Client Secret: ")
	clientSecret, err = reader.ReadString('\n')
	if err != nil {
		return "", "", 0, fmt.Errorf("failed to read client secret: %w", err)
	}
	clientSecret = strings.TrimSpace(clientSecret)

	if clientID == "" || clientSecret == "" {
		return "", "", 0, fmt.Errorf("client ID and client secret are required")
	}

	return clientID, clientSecret, port, nil
}

// promptConfirmation asks a yes/no question and returns true for yes
func promptConfirmation(question string) bool {
	fmt.Printf("%s [Y/n]: ", question)

	reader := bufio.NewReader(os.Stdin)
	input, err := reader.ReadString('\n')
	if err != nil {
		return false
	}
	input = strings.TrimSpace(strings.ToLower(input))

	return input == "" || input == "y" || input == "yes"
}

// openBrowser opens the given URL in the default browser
func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "linux":
		cmd = exec.Command("xdg-open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	}

	if cmd != nil {
		_ = cmd.Run()
	}
}

func handleLogout() error {
	tokenStorage := token.NewStorage(token.GetDefaultTokenPath())
	if err := tokenStorage.DeleteToken(); err != nil {
		return fmt.Errorf("failed to delete token: %w", err)
	}

	fmt.Println("✅ Successfully logged out from Linear")
	fmt.Println("Token removed from:", token.GetDefaultTokenPath())
	return nil
}

func handleStatus() error {
	tokenStorage := token.NewStorage(token.GetDefaultTokenPath())
	exists, _ := tokenStorage.TokenExistsWithError()
	envToken := token.LoadTokenFromEnv()
	if !exists && envToken == "" {
		fmt.Println("❌ Not logged in to Linear")
		fmt.Println("Run 'linear auth login' or set LINEAR_API_KEY")
		return nil
	}

	tokenSource := "env"
	authMode := ""
	if exists {
		tokenData, err := tokenStorage.LoadTokenData()
		if err != nil || tokenData.AccessToken == "" {
			fmt.Println("⚠️  Token file exists but could not be read")
			return nil
		}
		authMode = tokenData.AuthMode
		tokenSource = "file"
	}

	// Create Linear client and test connection
	client := linear.NewDefaultClient()
	if client == nil {
		fmt.Println("❌ Not logged in to Linear")
		fmt.Println("Run 'linear auth login' or set LINEAR_API_KEY")
		return nil
	}

	if viewer, err := client.GetViewer(); err == nil {
		fmt.Println("✅ Logged in to Linear")
		fmt.Printf("User: %s (%s)\n", viewer.Name, viewer.Email)
		fmt.Printf("ID: %s\n", viewer.ID)
		if tokenSource == "env" {
			fmt.Println("Source: Environment variable (LINEAR_API_KEY)")
		}
		// Show auth mode for stored OAuth sessions
		if tokenSource == "file" {
			switch authMode {
			case "agent":
				fmt.Println("Mode: Agent (--delegate me means this agent)")
			case "user":
				fmt.Println("Mode: User (--assignee me means you)")
			default:
				fmt.Println("\n⚠️  Auth mode not set. Run 'linear auth login' to configure.")
			}
		}
	} else {
		fmt.Println("⚠️  Credentials exist but may be invalid")
		fmt.Println("Error:", err)
		fmt.Println("Try running 'linear auth login' or set a valid LINEAR_API_KEY")
	}

	return nil
}
