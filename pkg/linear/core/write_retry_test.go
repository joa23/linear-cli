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

const (
	testQuery    = `query { viewer { id } }`
	testMutation = `
		mutation CreateIssue($input: IssueCreateInput!) { issueCreate(input: $input) { success } }`
)

// The first request fails after the server has received it. A query is safe to
// send again. A mutation is not, because the server may have applied it.
func TestExecuteRequest_RetriesQueriesButNotUnconfirmedWrites(t *testing.T) {
	failures := map[string]http.HandlerFunc{
		"server error": func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusBadGateway)
		},
		"dropped connection": func(w http.ResponseWriter, _ *http.Request) {
			conn, _, _ := w.(http.Hijacker).Hijack()
			conn.Close()
		},
		"timeout": func(_ http.ResponseWriter, _ *http.Request) {
			time.Sleep(300 * time.Millisecond)
		},
	}

	for name, fail := range failures {
		t.Run(name, func(t *testing.T) {
			if err, requests := runWithFirstReply(t, testQuery, fail); err != nil || requests != 2 {
				t.Errorf("query: got %d requests, err %v; want 2 requests, no error", requests, err)
			}

			err, requests := runWithFirstReply(t, testMutation, fail)
			var unconfirmed *UnconfirmedWriteError
			if requests != 1 || !errors.As(err, &unconfirmed) {
				t.Errorf("mutation: got %d requests, err %v; want 1 request, UnconfirmedWriteError", requests, err)
			}
		})
	}
}

func TestExecuteRequest_RetriesRateLimitedWrite(t *testing.T) {
	err, requests := runWithFirstReply(t, testMutation, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Retry-After", "0")
		w.WriteHeader(http.StatusTooManyRequests)
	})
	if err != nil || requests != 2 {
		t.Errorf("got %d requests, err %v; want 2 requests, no error", requests, err)
	}
}

func TestIsDialError(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	url := "http://" + ln.Addr().String()
	ln.Close()

	if _, err := http.Get(url); !isDialError(err) {
		t.Errorf("refused connection should be a dial error, got %v", err)
	}
	if isDialError(io.EOF) {
		t.Error("EOF is not a dial error")
	}
}

func runWithFirstReply(t *testing.T, query string, first http.HandlerFunc) (error, int32) {
	t.Helper()
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if requests.Add(1) == 1 {
			first(w, r)
			return
		}
		io.Copy(w, strings.NewReader(`{"data":{}}`))
	}))
	defer srv.Close()

	client := NewTestBaseClient("test-token", srv.URL, &http.Client{Timeout: 100 * time.Millisecond})
	err := client.ExecuteRequest(query, nil, nil)
	return err, requests.Load()
}
