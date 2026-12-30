package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAgent_UnknownNameListsKnownAgents(t *testing.T) {
	cfg := &Config{Agents: map[string]AgentConfig{"reviewer": {}, "builder": {ClientID: "id"}}}

	if agent, err := cfg.Agent("builder"); err != nil || agent.ClientID != "id" {
		t.Errorf("Agent(builder) = %+v, %v", agent, err)
	}
	_, err := cfg.Agent("tester")
	if err == nil || !strings.Contains(err.Error(), "builder, reviewer") || !strings.Contains(err.Error(), "auth login --agent tester") {
		t.Errorf("error should list known agents and the login command, got: %v", err)
	}
}

func TestValidateAgentName(t *testing.T) {
	for _, name := range []string{"builder", "code-reviewer", "agent2"} {
		if err := ValidateAgentName(name); err != nil {
			t.Errorf("%q should be valid: %v", name, err)
		}
	}
	for _, name := range []string{"", "Builder", "../token", "a/b", "a b", "-x", "."} {
		if ValidateAgentName(name) == nil {
			t.Errorf("%q should be invalid", name)
		}
	}
}

func TestUpdate_DoesNotSaveEnvironmentValues(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("linear:\n  client_id: from-file\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LINEAR_CLIENT_SECRET", "from-env")

	m := NewManager(path)
	err := m.Update(func(c *Config) { c.SetAgent("builder", AgentConfig{ClientID: "id", ClientSecret: "s", Owner: "anna"}) })
	if err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	if strings.Contains(string(data), "from-env") {
		t.Error("a secret from the environment was written to the file")
	}
	cfg, err := m.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Linear.ClientID != "from-file" || cfg.Agents["builder"].Owner != "anna" {
		t.Errorf("config was not kept: %+v", cfg)
	}
	info, _ := os.Stat(path)
	if info.Mode().Perm() != 0600 {
		t.Errorf("mode = %v, want 0600", info.Mode().Perm())
	}
}
