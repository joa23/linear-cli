package config

import (
	"fmt"
	"strings"
)

// Workspace returns a stored workspace. An unknown name is always an error, so
// that work meant for one workspace never lands in another.
func (c *Config) Workspace(name string) (WorkspaceConfig, error) {
	if err := ValidateWorkspaceName(name); err != nil {
		return WorkspaceConfig{}, err
	}
	workspace, ok := c.Workspaces[name]
	if !ok {
		known := firstOr(strings.Join(c.WorkspaceNames(), ", "), "none")
		return WorkspaceConfig{}, fmt.Errorf("unknown workspace '%s' (known workspaces: %s). Run 'linear auth login --workspace %s'", name, known, name)
	}
	return workspace, nil
}

// ValidateWorkspaceName checks a local workspace name
func ValidateWorkspaceName(name string) error {
	return validateName("workspace", name)
}

// WorkspaceNames returns the names of all stored workspaces in alphabetical order
func (c *Config) WorkspaceNames() []string {
	return sortedKeys(c.Workspaces)
}

func firstOr(text, fallback string) string {
	if text == "" {
		return fallback
	}
	return text
}
