package config

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// AgentConfig holds the Linear app behind one named agent
type AgentConfig struct {
	ClientID     string `yaml:"client_id"`
	ClientSecret string `yaml:"client_secret"`
	Owner        string `yaml:"owner"` // person who owns issues this agent delegates without an owner
}

// NoAgent selects the user's own login, even when a folder or the environment
// selects an agent
const NoAgent = "none"

// agentNamePattern keeps names safe to use as folder names
var agentNamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

// ValidateAgentName checks a local agent name
func ValidateAgentName(name string) error {
	if !agentNamePattern.MatchString(name) {
		return fmt.Errorf("invalid agent name '%s': use only a-z, 0-9 and '-'", name)
	}
	if name == NoAgent || name == "me" {
		return fmt.Errorf("invalid agent name '%s': this word has a special meaning", name)
	}
	return nil
}

// Agent returns a configured agent. An unknown name is always an error, so
// that work meant for an agent never runs under another login.
func (c *Config) Agent(name string) (AgentConfig, error) {
	if err := ValidateAgentName(name); err != nil {
		return AgentConfig{}, err
	}
	agent, ok := c.Agents[name]
	if !ok {
		known := "none"
		if len(c.Agents) > 0 {
			known = strings.Join(c.AgentNames(), ", ")
		}
		return AgentConfig{}, fmt.Errorf("unknown agent '%s' (known agents: %s). Run 'linear auth login --agent %s'", name, known, name)
	}
	return agent, nil
}

// AgentNames returns the names of all configured agents in alphabetical order
func (c *Config) AgentNames() []string {
	names := make([]string, 0, len(c.Agents))
	for name := range c.Agents {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// SetAgent adds or replaces an agent
func (c *Config) SetAgent(name string, agent AgentConfig) {
	if c.Agents == nil {
		c.Agents = make(map[string]AgentConfig)
	}
	c.Agents[name] = agent
}
