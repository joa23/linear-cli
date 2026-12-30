package oauth

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"

	"github.com/joa23/linear-cli/internal/token"
)

// agentScopes must stay the same for every request: Linear replaces an app's
// existing tokens when the requested scopes change.
const agentScopes = "read,write,app:assignable,app:mentionable"

// RequestAgentToken gets a token that acts as the app itself, without a
// browser. The app must have client credentials tokens turned on in Linear.
func (h *Handler) RequestAgentToken() (*token.TokenData, error) {
	resp, err := h.httpClient.PostForm(linearTokenURL, url.Values{
		"grant_type":    {"client_credentials"},
		"client_id":     {h.clientID},
		"client_secret": {h.clientSecret},
		"scope":         {agentScopes},
	})
	if err != nil {
		return nil, fmt.Errorf("failed to request agent token: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read agent token response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Linear refused the agent login (status %d%s)", resp.StatusCode, refusalReason(body))
	}

	var tokenResp TokenResponse
	if err := json.Unmarshal(body, &tokenResp); err != nil {
		return nil, fmt.Errorf("failed to decode agent token response: %w", err)
	}
	if tokenResp.AccessToken == "" {
		return nil, fmt.Errorf("no access token in agent token response")
	}
	return tokenResp.ToTokenData(), nil
}

// refusalReason extracts the standard OAuth error text, if there is any
func refusalReason(body []byte) string {
	var reply struct {
		Error       string `json:"error"`
		Description string `json:"error_description"`
	}
	if json.Unmarshal(body, &reply) != nil {
		return ""
	}
	if reply.Description != "" {
		return ": " + reply.Description
	}
	if reply.Error != "" {
		return ": " + reply.Error
	}
	return ""
}
