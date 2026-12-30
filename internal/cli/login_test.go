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
	for _, name := range []string{"LINEAR_AGENT", "LINEAR_API_KEY", "LINEAR_CLIENT_ID", "LINEAR_CLIENT_SECRET"} {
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

func TestSelectedAgent_Order(t *testing.T) {
	tests := []struct {
		name, flag, env, file, want string
	}{
		{"nothing selected", "", "", "", ""},
		{"folder", "", "", "in-file", "in-file"},
		{"environment beats folder", "", "in-env", "in-file", "in-env"},
		{"flag beats all", "in-flag", "in-env", "in-file", "in-flag"},
		{"none selects your own login", "none", "in-env", "in-file", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			useTempHome(t)
			t.Setenv("LINEAR_AGENT", tt.env)
			if tt.file != "" {
				require.NoError(t, os.WriteFile(".linear.yaml", []byte("team: QA\nagent: "+tt.file+"\n"), 0644))
			}
			got, err := selectedAgent(tt.flag)
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestSelectedAgent_BrokenFolderConfigIsAnError(t *testing.T) {
	useTempHome(t)
	require.NoError(t, os.WriteFile(".linear.yaml", []byte("agent: [oops"), 0644))
	_, err := selectedAgent("")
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
		out, err := renderAgentList(cfg, "builder", asJSON)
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
