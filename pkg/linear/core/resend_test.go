package core

import (
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// A change that got a server error may have been saved, so it must not be sent
// again: the second copy would, for example, create a second issue.
func TestExecuteRequest_DoesNotRepeatChanges(t *testing.T) {
	tests := []struct {
		name      string
		query     string
		failure   int // 0 drops the connection
		wantCalls int
	}{
		{"change, server error", "\n\tmutation M { x }", 502, 1},
		{"change, dropped connection", "mutation M { x }", 0, 1},
		{"change, rate limit", "mutation M { x }", 429, 2},
		{"change, expired token", "mutation M { x }", 401, 2},
		{"read, server error", "query Q { x }", 502, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sleep = func(time.Duration) {}
			defer func() { sleep = time.Sleep }()
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				first := calls.Add(1) == 1
				if first && tt.failure == 0 {
					conn, _, _ := w.(http.Hijacker).Hijack()
					_ = conn.Close()
					return
				}
				if first {
					w.WriteHeader(tt.failure)
				}
				_, _ = io.WriteString(w, `{"data":{}}`)
			}))
			defer server.Close()
			client := &BaseClient{tokenProvider: &fakeTokens{current: "old"}, HTTPClient: server.Client(), baseURL: server.URL}
			err := client.ExecuteRequest(tt.query, nil, nil)
			if got := int(calls.Load()); got != tt.wantCalls {
				t.Errorf("sent %d times, want %d", got, tt.wantCalls)
			}
			var uncertain *UncertainChangeError
			if wantUncertain := tt.wantCalls == 1; errors.As(err, &uncertain) != wantUncertain || (err != nil) != wantUncertain {
				t.Errorf("error = %v", err)
			} else if wantUncertain && !strings.Contains(err.Error(), "may have been saved") {
				t.Errorf("the error does not warn about the change: %v", err)
			}
		})
	}
}

type failingTransport struct {
	err  error
	body io.ReadCloser
}

func (f failingTransport) RoundTrip(*http.Request) (*http.Response, error) {
	if f.err != nil {
		return nil, f.err
	}
	return &http.Response{StatusCode: http.StatusOK, Body: f.body}, nil
}

type cutBody struct{}

func (cutBody) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }
func (cutBody) Close() error             { return nil }

func TestExecuteRequest_WarnsAboutEveryLostChange(t *testing.T) {
	sleep = func(time.Duration) {}
	defer func() { sleep = time.Sleep }()
	tests := []struct {
		name      string
		transport failingTransport
		uncertain bool
	}{
		{"HTTP/2 connection lost", failingTransport{err: errors.New("http2: client connection lost")}, true},
		{"timeout", failingTransport{err: errors.New("context deadline exceeded")}, true},
		{"reply cut", failingTransport{body: cutBody{}}, true},
		{"no connection at all", failingTransport{err: &net.OpError{Op: "dial", Err: errors.New("refused")}}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := &BaseClient{tokenProvider: &fakeTokens{current: "t"}, HTTPClient: &http.Client{Transport: tt.transport}, baseURL: "http://linear.test"}
			err := client.ExecuteRequest("mutation M { x }", nil, nil)
			var uncertain *UncertainChangeError
			if err == nil || errors.As(err, &uncertain) != tt.uncertain {
				t.Errorf("error = %v, want uncertain = %t", err, tt.uncertain)
			}
		})
	}
}

// connectLate fails to connect once, so the first request never leaves
type connectLate struct{ calls int }

func (c *connectLate) RoundTrip(*http.Request) (*http.Response, error) {
	if c.calls++; c.calls == 1 {
		return nil, &net.OpError{Op: "dial", Err: &net.DNSError{IsTimeout: true, IsTemporary: true}}
	}
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"data":{}}`))}, nil
}

func TestExecuteRequest_RepeatsAChangeThatWasNeverSent(t *testing.T) {
	sleep = func(time.Duration) {}
	defer func() { sleep = time.Sleep }()
	transport := &connectLate{}
	client := &BaseClient{tokenProvider: &fakeTokens{current: "t"}, HTTPClient: &http.Client{Transport: transport}, baseURL: "http://linear.test"}
	if err := client.ExecuteRequest("mutation M { x }", nil, nil); err != nil || transport.calls != 2 {
		t.Errorf("error = %v after %d calls", err, transport.calls)
	}
}
