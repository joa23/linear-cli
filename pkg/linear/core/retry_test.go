package core

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/joa23/linear-cli/internal/token"
)

// fakeTokens hands out "old" until a refresh, then "new"
type fakeTokens struct {
	current    string
	refreshErr error
}

func (f *fakeTokens) GetToken() (string, error) { return f.current, nil }
func (f *fakeTokens) RefreshIfNeeded(string) (string, error) {
	if f.refreshErr != nil {
		return "", f.refreshErr
	}
	f.current = "new"
	return f.current, nil
}

type reply struct {
	status     int // 0 drops the connection
	retryAfter string
}

func TestExecuteRequest_Retries(t *testing.T) {
	ms := time.Millisecond
	repeat := func(r reply, n int) []reply {
		var all []reply
		for i := 0; i < n; i++ {
			all = append(all, r)
		}
		return all
	}
	tests := []struct {
		name       string
		replies    []reply
		refreshErr error
		wantWaits  []time.Duration
		wantCalls  int
		wantErr    string
	}{
		{name: "success", replies: []reply{{status: 200}}, wantCalls: 1},
		{name: "server error, then success", replies: []reply{{status: 500}, {status: 502}, {status: 200}}, wantCalls: 3, wantWaits: []time.Duration{100 * ms, 200 * ms}},
		{name: "server error that stays", replies: repeat(reply{status: 503}, 6), wantCalls: 6, wantErr: "503",
			wantWaits: []time.Duration{100 * ms, 200 * ms, 400 * ms, 800 * ms, 1600 * ms}},
		{name: "rate limit with a wait time", replies: []reply{{429, "7"}, {status: 200}}, wantCalls: 2, wantWaits: []time.Duration{7 * time.Second}},
		{name: "rate limit without a wait time", replies: []reply{{status: 429}, {status: 200}}, wantCalls: 2, wantWaits: []time.Duration{time.Second}},
		{name: "rate limit that stays", replies: repeat(reply{status: 429}, 6), wantCalls: 6, wantErr: "429",
			wantWaits: []time.Duration{1000 * ms, 2000 * ms, 4000 * ms, 8000 * ms, 16000 * ms}},
		{name: "dropped connection, then success", replies: []reply{{}, {status: 200}}, wantCalls: 2, wantWaits: []time.Duration{100 * ms}},
		{name: "client error", replies: []reply{{status: 400}}, wantCalls: 1, wantErr: "400"},
		{name: "expired token", replies: []reply{{status: 401}, {status: 200}}, wantCalls: 2},
		{name: "new token refused too", replies: []reply{{status: 401}, {status: 401}}, wantCalls: 2, wantErr: "401"},
		{name: "refresh fails", replies: []reply{{status: 401}}, refreshErr: errors.New("boom"), wantCalls: 1, wantErr: "token refresh failed: boom"},
		{name: "no refresh possible", replies: []reply{{status: 401}}, refreshErr: &token.NoRefreshTokenError{}, wantCalls: 1, wantErr: "unauthorized"},
		{name: "session over", replies: []reply{{status: 401}}, refreshErr: &token.SessionExpiredError{}, wantCalls: 1, wantErr: "session expired"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var waits []time.Duration
			sleep = func(d time.Duration) { waits = append(waits, d) }
			defer func() { sleep = time.Sleep }()

			calls := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if body, _ := io.ReadAll(r.Body); !strings.Contains(string(body), "query Q") {
					t.Errorf("attempt %d lost the body: %q", calls+1, body)
				}
				if calls >= len(tt.replies) {
					t.Errorf("unexpected attempt %d", calls+1)
					return
				}
				next := tt.replies[calls]
				calls++
				if next.status == 0 {
					conn, _, err := w.(http.Hijacker).Hijack()
					if err != nil {
						t.Error(err)
						return
					}
					_ = conn.Close()
					return
				}
				if next.retryAfter != "" {
					w.Header().Set("Retry-After", next.retryAfter)
				}
				w.WriteHeader(next.status)
				_, _ = io.WriteString(w, `{"data":{}}`)
			}))
			defer server.Close()

			client := &BaseClient{tokenProvider: &fakeTokens{current: "old", refreshErr: tt.refreshErr}, HTTPClient: server.Client(), baseURL: server.URL}
			// Go resends a request by itself when a reused connection drops
			client.HTTPClient.Transport.(*http.Transport).DisableKeepAlives = true
			err := client.ExecuteRequest("query Q { x }", nil, nil)

			if tt.wantErr == "" && err != nil || tt.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tt.wantErr)) {
				t.Errorf("error = %v, want %q", err, tt.wantErr)
			}
			if calls != tt.wantCalls {
				t.Errorf("calls = %d, want %d", calls, tt.wantCalls)
			}
			if !reflect.DeepEqual(waits, tt.wantWaits) {
				t.Errorf("waits = %v, want %v", waits, tt.wantWaits)
			}
		})
	}
}
