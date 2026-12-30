package token

import (
	"fmt"
	"path/filepath"
	"sync"
	"time"
)

// agentRenewBuffer is how long before expiry an agent token is renewed.
// Agent tokens last 30 days.
const agentRenewBuffer = 5 * time.Minute

// AgentProvider provides tokens for a named agent. Agent tokens have no
// refresh token; the provider requests a new one when needed.
type AgentProvider struct {
	storage *Storage
	fetch   func() (*TokenData, error)
	mu      sync.Mutex
}

// NewAgentProvider creates a provider that stores tokens and uses fetch to
// request a new one
func NewAgentProvider(storage *Storage, fetch func() (*TokenData, error)) *AgentProvider {
	return &AgentProvider{storage: storage, fetch: fetch}
}

// GetToken returns the stored token, or a new one if it is missing or expiring
func (p *AgentProvider) GetToken() (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	stored := p.stored()
	if stored != nil && !NeedsRefresh(stored, agentRenewBuffer) {
		return stored.AccessToken, nil
	}
	fresh, err := p.renew()
	if err != nil && stored != nil && !IsExpired(stored) {
		return stored.AccessToken, nil // still valid; try again on the next call
	}
	return fresh, err
}

// RefreshIfNeeded replaces a token that Linear refused
func (p *AgentProvider) RefreshIfNeeded(failedToken string) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	// Another session may already have renewed it
	if stored := p.stored(); stored != nil && stored.AccessToken != failedToken {
		return stored.AccessToken, nil
	}
	return p.renew()
}

// stored returns the saved token, or nil if there is none
func (p *AgentProvider) stored() *TokenData {
	exists, err := p.storage.TokenExistsWithError()
	if err != nil || !exists {
		return nil
	}
	data, err := p.storage.LoadTokenData()
	if err != nil || data.AccessToken == "" {
		return nil
	}
	return data
}

func (p *AgentProvider) renew() (string, error) {
	data, err := p.fetch()
	if err != nil {
		return "", &RefreshFailedError{Reason: err}
	}
	data.AuthMode = "agent"
	if err := p.storage.SaveTokenData(data); err != nil {
		return "", fmt.Errorf("failed to save agent token: %w", err)
	}
	return data.AccessToken, nil
}

// GetAgentTokenPath returns where the token of a named agent is stored
func GetAgentTokenPath(agent string) string {
	return filepath.Join(filepath.Dir(GetDefaultTokenPath()), "agents", agent, "token")
}
