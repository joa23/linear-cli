package cli

import (
	"bufio"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/joa23/linear-cli/internal/config"
	"github.com/joa23/linear-cli/internal/token"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// useTempHome isolates a test from the real login files and environment, and
// runs it in an empty folder.
func useTempHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	for _, name := range []string{"LINEAR_AGENT", "LINEAR_API_KEY", "LINEAR_CLIENT_ID", "LINEAR_CLIENT_SECRET", "LINEAR_WORKSPACE", "XDG_CONFIG_HOME"} {
		t.Setenv(name, "")
	}
	t.Chdir(t.TempDir())
	return home
}

func addAgent(t *testing.T, name string) {
	t.Helper()
	require.NoError(t, config.NewManager("").Update(func(c *config.Config) {
		c.SetAgent(name, config.AgentConfig{ClientID: name + "-id", ClientSecret: name + "-secret", Owner: "anna"})
	}))
	require.NoError(t, token.NewStorage(token.GetAgentTokenPath(name)).SaveTokenData(
		&token.TokenData{AccessToken: name + "-token", AuthMode: "agent"}))
}

func TestSelectedLogin(t *testing.T) {
	tests := []struct {
		name                    string
		agentFlag, agentEnv     string
		workspaceFlag, spaceEnv string
		file                    string
		want                    login
	}{
		{name: "nothing selected"},
		{name: "folder", file: "agent: in-file", want: login{agent: "in-file"}},
		{name: "environment beats folder", agentEnv: "in-env", file: "agent: in-file", want: login{agent: "in-env"}},
		{name: "flag beats all", agentFlag: "in-flag", agentEnv: "in-env", file: "agent: in-file", want: login{agent: "in-flag"}},
		{name: "none selects your own login", agentFlag: "none", agentEnv: "in-env", file: "agent: in-file"},
		{name: "workspace in folder", file: "workspace: work", want: login{workspace: "work"}},
		{name: "workspace flag beats all", workspaceFlag: "home", spaceEnv: "x", file: "workspace: work", want: login{workspace: "home"}},
		{name: "no workspace", workspaceFlag: "none", file: "workspace: work"},
		{name: "agent from the terminal beats workspace of the folder", agentEnv: "builder", file: "workspace: work", want: login{agent: "builder"}},
		{name: "workspace flag beats agent of the terminal", workspaceFlag: "work", agentEnv: "builder", want: login{workspace: "work"}},
		{name: "no workspace flag beats agent of the terminal", workspaceFlag: "none", agentEnv: "builder"},
		{name: "no agent leaves the workspace", agentFlag: "none", agentEnv: "builder", file: "workspace: work", want: login{workspace: "work"}},
		{name: "agent with no workspace", agentFlag: "builder", workspaceFlag: "none", want: login{agent: "builder"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			useTempHome(t)
			agentFlag, workspaceFlag = tt.agentFlag, tt.workspaceFlag
			defer func() { agentFlag, workspaceFlag = "", "" }()
			t.Setenv("LINEAR_AGENT", tt.agentEnv)
			t.Setenv("LINEAR_WORKSPACE", tt.spaceEnv)
			require.NoError(t, os.WriteFile(".linear.yaml", []byte("team: QA\n"+tt.file+"\n"), 0644))
			got, err := selectedLogin()
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
	useTempHome(t)
	t.Setenv("LINEAR_AGENT", "builder")
	t.Setenv("LINEAR_WORKSPACE", "work")
	_, err := selectedLogin()
	assert.ErrorContains(t, err, "select only one")
}

func TestWorkspaceLogin(t *testing.T) {
	useTempHome(t)
	t.Setenv("LINEAR_API_KEY", "lin_api_mine")
	_, err := clientFor(t, "--workspace", "work")
	assert.ErrorContains(t, err, "unknown workspace 'work'", "must not use another workspace")

	require.NoError(t, config.NewManager("").Update(func(c *config.Config) {
		c.SetWorkspace("work", config.WorkspaceConfig{Name: "work", LinearClientID: "work-id", LinearClientSecret: "work-secret", Port: 1})
	}))
	_, err = clientFor(t, "--workspace", "work")
	assert.ErrorContains(t, err, "not logged in to workspace 'work'", "must not use another workspace")

	refuse := func(config.LinearConfig) (*token.TokenData, error) { return nil, errors.New("refused") }
	require.Error(t, loginWorkspace("work", refuse))
	accept := func(app config.LinearConfig) (*token.TokenData, error) {
		assert.Equal(t, config.LinearConfig{ClientID: "work-id", ClientSecret: "work-secret", Port: 1}, app)
		return &token.TokenData{AccessToken: "work-token", AuthMode: "user"}, nil
	}
	require.NoError(t, loginWorkspace("work", accept))
	require.Error(t, loginWorkspace("../x", accept))

	deps, err := clientFor(t, "--workspace", "work")
	require.NoError(t, err)
	assert.Equal(t, "work-token", deps.Client.GetAPIToken())
	deps, err = clientFor(t)
	require.NoError(t, err)
	assert.Equal(t, "lin_api_mine", deps.Client.GetAPIToken())

	require.NoError(t, logoutWorkspace("work"))
	_, err = clientFor(t, "--workspace", "work")
	assert.ErrorContains(t, err, "unknown workspace")
}

func TestInitStoresTheWorkspaceOfTheTeam(t *testing.T) {
	useTempHome(t)
	defer func() { workspaceFlag = "" }()
	workspaceFlag = "work"
	assert.Equal(t, ProjectConfig{Team: "QA", Workspace: "work"}, projectConfigFor("QA"))
	require.NoError(t, os.WriteFile(".linear.yaml", []byte("team: QA\nworkspace: work\n"), 0644))
	workspaceFlag = ""
	assert.Equal(t, "work", projectConfigFor("CEN").Workspace)
	workspaceFlag = "none"
	assert.Empty(t, projectConfigFor("CEN").Workspace)
}

func TestEmptyListsInFlagsAreErrors(t *testing.T) {
	useTempHome(t)
	t.Setenv("LINEAR_API_KEY", "lin_api_x")
	for want, args := range map[string][]string{
		"--labels is empty": {"issues", "update", "CEN-1", "--title", "x", "--labels", ""},
		"--status is empty": {"projects", "list", "--mine", "--status", ","},
		"--health needs":    {"projects", "comment", "P", "--body", "x", "--health", "at-risk"},
	} {
		root := NewRootCmd()
		root.SetArgs(args)
		assert.ErrorContains(t, root.Execute(), want)
	}
}

func TestIssueUpdate_DoesNotUseTheFoldersProject(t *testing.T) {
	useTempHome(t)
	require.NoError(t, os.WriteFile(".linear.yaml", []byte("team: QA\nproject: Folder\n"), 0644))
	flags := issueUpdateFlags{title: "x"}
	input, err := flags.input(nil)
	require.NoError(t, err)
	assert.Nil(t, input.ProjectID, "an update must not move the issue")
	flags.project = "Other"
	input, err = flags.input(nil)
	require.NoError(t, err)
	assert.Equal(t, "Other", *input.ProjectID)
}

func TestSelectedLogin_BrokenFolderConfigIsAnError(t *testing.T) {
	useTempHome(t)
	require.NoError(t, os.WriteFile(".linear.yaml", []byte("agent: [oops"), 0644))
	_, err := selectedLogin()
	assert.Error(t, err, "a broken file must not silently select your own login")
}

// clientFor runs a command through the real root and returns its dependencies.
func clientFor(t *testing.T, args ...string) (*Dependencies, error) {
	t.Helper()
	var got *Dependencies
	root := NewRootCmd()
	root.AddCommand(&cobra.Command{Use: "probe", RunE: func(cmd *cobra.Command, _ []string) error {
		deps, err := getDeps(cmd)
		got = deps
		return err
	}})
	root.SetArgs(append([]string{"probe"}, args...))
	err := root.ExecuteContext(context.Background())
	return got, err
}

func TestAgentLogin_IsUsed(t *testing.T) {
	useTempHome(t)
	addAgent(t, "builder")
	t.Setenv("LINEAR_API_KEY", "lin_api_mine")
	require.NoError(t, token.NewStorage(token.GetDefaultTokenPath()).SaveTokenData(&token.TokenData{AccessToken: "mine", AuthMode: "user"}))

	deps, err := clientFor(t, "--agent", "builder")
	require.NoError(t, err)
	assert.True(t, deps.Client.IsAgentMode())
	assert.Equal(t, "anna", deps.Client.AgentOwner())
	assert.Equal(t, "builder-token", deps.Client.GetAPIToken())

	deps, err = clientFor(t)
	require.NoError(t, err)
	assert.Equal(t, "mine", deps.Client.GetAPIToken())
	assert.Empty(t, deps.Client.AgentOwner())
}

func TestAgentLogin_UnknownNameNeverUsesYourLogin(t *testing.T) {
	useTempHome(t)
	t.Setenv("LINEAR_API_KEY", "lin_api_mine")
	t.Setenv("LINEAR_AGENT", "tester")
	deps, err := clientFor(t)
	assert.Nil(t, deps)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unknown agent 'tester'")
}

func TestCommandsThatNeedNoLogin(t *testing.T) {
	useTempHome(t)
	for _, args := range [][]string{
		{}, {"--help"}, {"-h"}, {"--version"}, {"help", "issues"}, {"completion", "zsh"},
		{"issues", "create", "--help"}, {"auth", "status"}, {"auth", "list"}, {"--verbose", "auth", "status"},
	} {
		root := NewRootCmd()
		root.SetArgs(args)
		root.SetOut(&strings.Builder{})
		assert.NoError(t, root.Execute(), "%v", args)
	}
	for _, args := range [][]string{{"issues", "list"}, {"search", "help wanted"}} {
		root := NewRootCmd()
		root.SetArgs(args)
		assert.ErrorContains(t, root.Execute(), "not authenticated", "%v", args)
	}
}

func TestLoginAgent_SavesOnlyAfterLinearAccepts(t *testing.T) {
	home := useTempHome(t)
	answers := "my-id\nmy-secret\nanna@example.com\n"

	refuse := func(config.AgentConfig) (*token.TokenData, error) { return nil, errors.New("refused") }
	require.Error(t, loginAgent("builder", bufio.NewReader(strings.NewReader(answers)), refuse))
	_, err := os.Stat(filepath.Join(home, ".config", "linear", "config.yaml"))
	assert.True(t, os.IsNotExist(err), "nothing may be saved after a refusal")

	accept := func(c config.AgentConfig) (*token.TokenData, error) {
		assert.Equal(t, config.AgentConfig{ClientID: "my-id", ClientSecret: "my-secret", Owner: "anna@example.com"}, c)
		return &token.TokenData{AccessToken: "tok"}, nil
	}
	require.NoError(t, loginAgent("builder", bufio.NewReader(strings.NewReader(answers)), accept))
	cfg, err := config.NewManager("").Load()
	require.NoError(t, err)
	assert.Equal(t, "anna@example.com", cfg.Agents["builder"].Owner)

	// Pressing Enter keeps the earlier answers
	require.NoError(t, loginAgent("builder", bufio.NewReader(strings.NewReader("\n\n\n")), accept))
}

func TestLoginAgent_RequiresAllAnswers(t *testing.T) {
	useTempHome(t)
	never := func(config.AgentConfig) (*token.TokenData, error) { t.Fatal("must not ask Linear"); return nil, nil }
	for _, answers := range []string{"\n\n\n", "id\nsecret\n\n", "id\n"} {
		assert.Error(t, loginAgent("builder", bufio.NewReader(strings.NewReader(answers)), never), "%q", answers)
	}
	assert.Error(t, loginAgent("../x", bufio.NewReader(strings.NewReader("a\nb\nc\n")), never))
}

func TestLogoutAgent_RemovesOnlyThatAgent(t *testing.T) {
	useTempHome(t)
	addAgent(t, "builder")
	addAgent(t, "reviewer")
	require.NoError(t, logoutAgent("builder"))

	_, err := clientFor(t, "--agent", "builder")
	assert.ErrorContains(t, err, "unknown agent")
	_, err = clientFor(t, "--agent", "reviewer")
	assert.NoError(t, err)
	assert.Error(t, logoutAgent("builder"))
}

func TestAgentList_ShowsNoSecrets(t *testing.T) {
	useTempHome(t)
	addAgent(t, "builder")
	cfg, err := config.NewManager("").Load()
	require.NoError(t, err)
	for _, asJSON := range []bool{false, true} {
		out, err := renderLogins(cfg, login{agent: "builder"}, asJSON)
		require.NoError(t, err)
		assert.Contains(t, out, "builder")
		assert.Contains(t, out, "anna")
		assert.NotContains(t, out, "builder-secret")
		assert.NotContains(t, out, "builder-id")
	}
}

func TestInitKeepsAgentAndProject(t *testing.T) {
	useTempHome(t)
	require.NoError(t, os.WriteFile(".linear.yaml", []byte("team: QA\nproject: p\nagent: builder\n"), 0644))
	assert.Equal(t, ProjectConfig{Team: "QA", Project: "p", Agent: "builder"}, projectConfigFor("QA"))
	assert.Equal(t, ProjectConfig{Team: "CEN", Agent: "builder"}, projectConfigFor("CEN"), "a project belongs to its team")
}

// An unset shell variable must not act under another name
func TestAgentFlag_EmptyNameIsAnError(t *testing.T) {
	useTempHome(t)
	cmd := NewRootCmd()
	cmd.SetArgs([]string{"--agent", "", "auth", "status"})
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	if err := cmd.Execute(); err == nil || !strings.Contains(err.Error(), "name is empty") {
		t.Errorf("error = %v", err)
	}
}
