package oauth

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/joa23/linear-cli/internal/token"
)

const (
	// Linear OAuth endpoints
	linearAuthURL  = "https://linear.app/oauth/authorize"
	linearTokenURL = "https://api.linear.app/oauth/token"
)

// Handler handles OAuth flow for Linear.
// It manages the complete OAuth2 authorization code flow including:
// - Authorization URL generation with CSRF protection
// - Callback handling with state validation
// - Secure token exchange
type Handler struct {
	clientID     string
	clientSecret string
	httpClient   *http.Client
}

// TokenResponse represents the response from Linear's token endpoint.
// For OAuth apps created after Oct 1, 2025, includes refresh_token and expires_in.
type TokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token,omitempty"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int    `json:"expires_in,omitempty"` // Seconds until expiration
	Scope        string `json:"scope"`
}

// ToTokenData converts OAuth TokenResponse to storage TokenData format
func (tr *TokenResponse) ToTokenData() *token.TokenData {
	data := &token.TokenData{
		AccessToken:  token.SanitizeToken(tr.AccessToken),
		RefreshToken: token.SanitizeToken(tr.RefreshToken),
		TokenType:    tr.TokenType,
		Scope:        tr.Scope,
	}
	if tr.ExpiresIn > 0 {
		data.ExpiresAt = time.Now().Add(time.Duration(tr.ExpiresIn) * time.Second)
	}
	return data
}

// NewHandler creates a new OAuth handler
func NewHandler(clientID, clientSecret string) *Handler {
	return &Handler{
		clientID:     clientID,
		clientSecret: clientSecret,
		httpClient:   http.DefaultClient, // Use default client for backward compatibility
	}
}

// NewHandlerWithClient creates a new OAuth handler with a custom HTTP client
func NewHandlerWithClient(clientID, clientSecret string, httpClient *http.Client) *Handler {
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	return &Handler{
		clientID:     clientID,
		clientSecret: clientSecret,
		httpClient:   httpClient,
	}
}

// GetAuthorizationURL generates the Linear OAuth authorization URL for user authentication.
//
// Why include state: The state parameter prevents CSRF attacks by ensuring
// the callback we receive corresponds to an authorization request we initiated.
// Linear will include this state in the callback, and we verify it matches.
//
// Scope explanation:
// - "read": Access to read Linear data (issues, projects, comments)
// - "write": Ability to create and modify Linear data
func (h *Handler) GetAuthorizationURL(redirectURI, state string) string {
	params := url.Values{
		"client_id":     []string{h.clientID},
		"redirect_uri":  []string{redirectURI},
		"response_type": []string{"code"},
		"state":         []string{state},
		"scope":         []string{"read write"},
	}

	return linearAuthURL + "?" + params.Encode()
}

// GetAppAuthorizationURL generates the Linear OAuth authorization URL for app authentication
func (h *Handler) GetAppAuthorizationURL(redirectURI, state string) string {
	params := url.Values{
		"client_id":     []string{h.clientID},
		"redirect_uri":  []string{redirectURI},
		"response_type": []string{"code"},
		"state":         []string{state},
		"scope":         []string{"app:assignable app:mentionable read write"},
		"actor":         []string{"app"},
		"prompt":        []string{"consent"}, // Force consent screen for multi-workspace support
	}

	return linearAuthURL + "?" + params.Encode()
}

// exchangeCodeForToken exchanges authorization code for access token
func (h *Handler) exchangeCodeForToken(code, redirectURI string) (*TokenResponse, error) {
	// Prepare form data for token exchange
	data := url.Values{
		"grant_type":    []string{"authorization_code"},
		"client_id":     []string{h.clientID},
		"client_secret": []string{h.clientSecret},
		"code":          []string{code},
		"redirect_uri":  []string{redirectURI},
	}

	// Make request to Linear's token endpoint
	resp, err := h.httpClient.PostForm(linearTokenURL, data)
	if err != nil {
		return nil, fmt.Errorf("failed to request token: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("token request failed with status: %d", resp.StatusCode)
	}

	// Parse token response
	var tokenResp TokenResponse
	if err := json.NewDecoder(resp.Body).Decode(&tokenResp); err != nil {
		return nil, fmt.Errorf("failed to decode token response: %w", err)
	}

	if tokenResp.AccessToken == "" {
		return nil, fmt.Errorf("no access token in response")
	}

	return &tokenResp, nil
}

// loginTimeout is how long we wait for the user to finish in the browser
const loginTimeout = 5 * time.Minute

// HandleCallback waits until the browser comes back from Linear, and exchanges
// the code it brings for a token. A command line program has no address that
// Linear can call, so it runs a small web server for this one request.
func (h *Handler) HandleCallback(port, expectedState string) (*TokenResponse, error) {
	type result struct {
		code string
		err  error
	}
	results := make(chan result, 1)
	report := func(r result) {
		select {
		case results <- r:
		default: // only the first answer counts
		}
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/oauth-callback", func(w http.ResponseWriter, r *http.Request) {
		code, err := codeFromCallback(r.URL.Query(), expectedState)
		if err != nil {
			http.Error(w, "Authorization failed", http.StatusBadRequest)
		} else {
			w.Header().Set("Content-Type", "text/html")
			_, _ = io.WriteString(w, successPage)
		}
		report(result{code, err})
	})
	server := &http.Server{Addr: ":" + port, Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	go func() {
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			report(result{err: fmt.Errorf("failed to start callback server: %w", err)})
		}
	}()
	defer shutDown(server)

	select {
	case r := <-results:
		if r.err != nil {
			return nil, r.err
		}
		tokens, err := h.exchangeCodeForToken(r.code, fmt.Sprintf("http://localhost:%s/oauth-callback", port))
		if err != nil {
			return nil, fmt.Errorf("failed to exchange code for token: %w", err)
		}
		return tokens, nil
	case <-time.After(loginTimeout):
		return nil, fmt.Errorf("OAuth flow timed out")
	}
}

const successPage = `
<html>
	<body>
		<h1>Authorization Successful!</h1>
		<p>You can close this window and return to the terminal.</p>
	</body>
</html>
`

// codeFromCallback checks what the browser brought back. The state proves that
// it belongs to the login that we started.
func codeFromCallback(query url.Values, expectedState string) (string, error) {
	if reason := query.Get("error"); reason != "" {
		return "", fmt.Errorf("OAuth error: %s", reason)
	}
	if query.Get("state") != expectedState {
		return "", fmt.Errorf("state parameter mismatch")
	}
	if query.Get("code") == "" {
		return "", fmt.Errorf("no authorization code received")
	}
	return query.Get("code"), nil
}

// shutDown lets the browser receive its page before the server stops
func shutDown(server *http.Server) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = server.Shutdown(ctx)
}

// RefreshAccessToken uses a refresh token to obtain a new access token.
// This is called automatically when tokens expire for OAuth apps created after Oct 1, 2025.
func (h *Handler) RefreshAccessToken(refreshToken string) (*TokenResponse, error) {
	// Prepare form data for token refresh
	data := url.Values{
		"grant_type":    []string{"refresh_token"},
		"client_id":     []string{h.clientID},
		"client_secret": []string{h.clientSecret},
		"refresh_token": []string{refreshToken},
	}

	// Make request to Linear's token endpoint
	resp, err := h.httpClient.PostForm(linearTokenURL, data)
	if err != nil {
		return nil, fmt.Errorf("failed to request token refresh: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("token refresh failed with status: %d", resp.StatusCode)
	}

	// Parse token response
	var tokenResp TokenResponse
	if err := json.NewDecoder(resp.Body).Decode(&tokenResp); err != nil {
		return nil, fmt.Errorf("failed to decode token refresh response: %w", err)
	}

	if tokenResp.AccessToken == "" {
		return nil, fmt.Errorf("no access token in refresh response")
	}

	return &tokenResp, nil
}

// RefresherAdapter adapts the OAuth Handler to satisfy the token.OAuthRefresher interface.
// This avoids circular dependencies between oauth and token packages.
type RefresherAdapter struct {
	handler *Handler
}

// NewRefresherAdapter creates an adapter for the OAuth handler
func NewRefresherAdapter(handler *Handler) *RefresherAdapter {
	return &RefresherAdapter{handler: handler}
}

// RefreshAccessToken implements the token.OAuthRefresher interface
func (a *RefresherAdapter) RefreshAccessToken(refreshToken string) (*token.TokenData, error) {
	tokenResp, err := a.handler.RefreshAccessToken(refreshToken)
	if err != nil {
		return nil, err
	}
	return tokenResp.ToTokenData(), nil
}

// GenerateState generates a random state parameter for OAuth
func GenerateState() string {
	bytes := make([]byte, 16)
	rand.Read(bytes)
	return hex.EncodeToString(bytes)
}
