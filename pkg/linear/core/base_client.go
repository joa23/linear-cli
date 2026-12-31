package core

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/joa23/linear-cli/internal/token"
)

const linearAPIURL = "https://api.linear.app/graphql"

const (
	maxRetries = 5
	baseDelay  = 100 * time.Millisecond
)

// sleep waits between attempts; tests replace it
var sleep = time.Sleep

// BaseClient contains the shared HTTP client and common request functionality
// that all sub-clients will use. This ensures we have a single HTTP client
// instance and consistent request handling across all Linear API operations.
type BaseClient struct {
	tokenProvider token.TokenProvider
	HTTPClient    *http.Client // Exported for access from linear package
	baseURL       string
}

// NewBaseClient creates a new base client with a shared HTTP client.
// For backward compatibility, this wraps the API token in a StaticProvider.
func NewBaseClient(apiToken string) *BaseClient {
	// Create a single HTTP client instance that will be reused
	// for all requests. This improves performance by reusing
	// TCP connections through HTTP keep-alive.
	httpClient := NewOptimizedHTTPClient()

	return &BaseClient{
		tokenProvider: token.NewStaticProvider(apiToken),
		HTTPClient:    httpClient,
		baseURL:       linearAPIURL,
	}
}

// NewBaseClientWithProvider creates a new base client with a custom token provider.
// This enables automatic token refresh for OAuth apps with expiring tokens.
func NewBaseClientWithProvider(provider token.TokenProvider) *BaseClient {
	return &BaseClient{
		tokenProvider: provider,
		HTTPClient:    NewOptimizedHTTPClient(),
		baseURL:       linearAPIURL,
	}
}

// SetHTTPClient sets a custom HTTP client for testing purposes
func (bc *BaseClient) SetHTTPClient(client *http.Client) {
	bc.HTTPClient = client
}

// GetToken returns the current access token for use in non-GraphQL authenticated requests.
func (bc *BaseClient) GetToken() (string, error) {
	return bc.tokenProvider.GetToken()
}

// makeRequestWithRetry sends a request and tries again, with growing waits, on
// dropped connections, rate limits and server errors. It replaces a refused
// token once. The caller must handle any other status code.
//
// A change (mutation) is not sent again after a dropped connection or a server
// error: Linear may have saved it, and a repeat could create a duplicate. If the
// connection was never made, a repeat is safe.
func (bc *BaseClient) makeRequestWithRetry(req *http.Request, isChange bool) (*http.Response, error) {
	// A request body can be read only once, so keep a copy for each attempt
	var body []byte
	if req.Body != nil {
		var err error
		if body, err = io.ReadAll(req.Body); err != nil {
			return nil, fmt.Errorf("failed to read request body: %w", err)
		}
		_ = req.Body.Close()
	}
	req.Header.Set("Content-Type", "application/json")

	refreshed := false
	for attempt := 0; ; attempt++ {
		accessToken, err := bc.tokenProvider.GetToken()
		if err != nil {
			return nil, fmt.Errorf("failed to get valid token: %w", err)
		}
		req.Header.Set("Authorization", token.FormatAuthHeader(accessToken))
		if body != nil {
			req.Body = io.NopCloser(bytes.NewReader(body))
		}

		resp, err := bc.HTTPClient.Do(req)
		if err != nil {
			if isChange && !neverSent(err) {
				return nil, &UncertainChangeError{Err: err}
			}
			if isTemporary(err) && attempt < maxRetries {
				sleep(backoff(attempt))
				continue
			}
			return nil, fmt.Errorf("network error: %w", err)
		}

		if resp.StatusCode == http.StatusUnauthorized && !refreshed {
			_ = resp.Body.Close()
			if err := bc.replaceToken(accessToken); err != nil {
				return nil, err
			}
			refreshed = true
			continue
		}

		if isChange && resp.StatusCode >= http.StatusInternalServerError {
			_ = resp.Body.Close()
			return nil, &UncertainChangeError{Err: fmt.Errorf("server error %d", resp.StatusCode)}
		}

		wait, retry := retryWait(resp, attempt)
		if !retry || attempt >= maxRetries {
			return resp, nil
		}
		_ = resp.Body.Close()
		sleep(wait)
	}
}

// isMutation reports whether a GraphQL request changes data
func isMutation(query string) bool {
	return strings.HasPrefix(strings.TrimSpace(query), "mutation")
}

// replaceToken gets a new token after Linear refused the current one
func (bc *BaseClient) replaceToken(refused string) error {
	_, err := bc.tokenProvider.RefreshIfNeeded(refused)

	var sessionExpired *token.SessionExpiredError
	var noRefreshToken *token.NoRefreshTokenError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &sessionExpired):
		return fmt.Errorf("session expired - please re-authenticate: linear auth login")
	case errors.As(err, &noRefreshToken):
		return fmt.Errorf("unauthorized - token may be expired or invalid: linear auth login")
	default:
		return fmt.Errorf("token refresh failed: %w - please re-authenticate: linear auth login", err)
	}
}

// neverSent reports whether a request failed before it reached Linear, because
// there was no connection
func neverSent(err error) bool {
	var opErr *net.OpError
	return errors.As(err, &opErr) && opErr.Op == "dial"
}

// isTemporary reports whether a network error may go away on the next attempt
func isTemporary(err error) bool {
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Temporary() { //nolint:staticcheck // no replacement covers these cases
		return true
	}
	for _, text := range []string{"EOF", "connection reset", "broken pipe"} {
		if strings.Contains(err.Error(), text) {
			return true
		}
	}
	return false
}

// retryWait returns how long to wait before the next attempt, and whether the
// status code is worth another attempt at all
func retryWait(resp *http.Response, attempt int) (time.Duration, bool) {
	switch {
	case resp.StatusCode == http.StatusTooManyRequests:
		if seconds, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil {
			return time.Duration(seconds) * time.Second, true
		}
		return 10 * backoff(attempt), true
	case resp.StatusCode >= http.StatusInternalServerError:
		return backoff(attempt), true
	default:
		return 0, false
	}
}

// backoff doubles the wait with each attempt
func backoff(attempt int) time.Duration {
	return baseDelay << attempt
}

// executeRequest is a helper method to execute GraphQL requests
// Why: All Linear API calls follow the same pattern - send GraphQL query,
// handle errors, decode response. This method centralizes that logic to
// avoid duplication and ensure consistent error handling.
func (bc *BaseClient) ExecuteRequest(query string, variables map[string]interface{}, result interface{}) error {
	// Prepare the GraphQL request payload
	// Why: Linear uses GraphQL which requires a specific JSON structure
	// with "query" and optional "variables" fields.
	payload := map[string]interface{}{
		"query": query,
	}
	if variables != nil {
		payload["variables"] = variables
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("failed to marshal request: %w", err)
	}

	// Create the HTTP request
	// Why: We need to construct a proper HTTP POST request with the
	// GraphQL payload to send to Linear's API endpoint.
	req, err := http.NewRequest("POST", bc.baseURL, bytes.NewBuffer(body))
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}

	// Execute the request with retry logic
	// Why: We delegate to our retry-aware method to handle transient
	// failures gracefully without failing the entire operation.
	resp, err := bc.makeRequestWithRetry(req, isMutation(query))
	if err != nil {
		return fmt.Errorf("failed to execute request: %w", err)
	}
	defer resp.Body.Close()

	// Read the response body
	// Why: We need to consume the entire response to check for errors
	// and decode the result, even if the status code indicates failure.
	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		if isMutation(query) {
			return &UncertainChangeError{Err: fmt.Errorf("failed to read response: %w", err)}
		}
		return fmt.Errorf("failed to read response: %w", err)
	}

	// Check for non-2xx status codes
	// Why: Even though makeRequestWithRetry handles retries, it still
	// returns error responses that we need to handle appropriately.
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		// Linear refuses a malformed value with status 400 and the usual errors
		var refused graphQLReply
		if resp.StatusCode == http.StatusBadRequest && json.Unmarshal(respBody, &refused) == nil && len(refused.Errors) > 0 {
			return newGraphQLError(refused.Errors[0].Message, refused.Errors[0].Extensions)
		}
		return &HTTPError{
			StatusCode: resp.StatusCode,
			Body:       string(respBody),
		}
	}

	// Decode the GraphQL response
	// Why: GraphQL responses have a standard structure with "data" and
	// "errors" fields. We need to decode this to extract the actual result.
	var graphQLResp graphQLReply

	if err := json.Unmarshal(respBody, &graphQLResp); err != nil {
		return fmt.Errorf("failed to decode response: %w", err)
	}

	// Check for GraphQL errors
	// Why: GraphQL can return a 200 OK status but still contain errors
	// in the response. We need to check for these and surface them.
	if len(graphQLResp.Errors) > 0 {
		return newGraphQLError(graphQLResp.Errors[0].Message, graphQLResp.Errors[0].Extensions)
	}

	// Decode the data portion into the result
	// Why: The actual query result is nested under the "data" field.
	// We decode this into the caller's provided result structure.
	if result != nil && graphQLResp.Data != nil {
		if err := json.Unmarshal(graphQLResp.Data, result); err != nil {
			return fmt.Errorf("failed to decode response data: %w", err)
		}
	}

	return nil
}

// NewTestBaseClient creates a new base client for testing with custom URL
func NewTestBaseClient(apiToken string, baseURL string, httpClient *http.Client) *BaseClient {
	return &BaseClient{
		tokenProvider: token.NewStaticProvider(apiToken),
		HTTPClient:    httpClient,
		baseURL:       baseURL,
	}
}

// graphQLReply is the form of every reply from Linear
type graphQLReply struct {
	Data   json.RawMessage `json:"data"`
	Errors []struct {
		Message    string          `json:"message"`
		Extensions json.RawMessage `json:"extensions"`
	} `json:"errors"`
}
