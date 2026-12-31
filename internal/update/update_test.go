package update

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestNotice(t *testing.T) {
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		name, current, latest string
		lastCheck             time.Duration // age of the last check; 0 means never
		status                int
		disabled              bool
		wantNotice            bool
		wantRequests          int
	}{
		{name: "newer version", current: "1.11.0", latest: "v1.12.0", wantNotice: true, wantRequests: 1},
		{name: "numbers, not text", current: "1.9.0", latest: "v1.10.0", wantNotice: true, wantRequests: 1},
		{name: "same version", current: "1.12.0", latest: "v1.12.0", wantRequests: 1},
		{name: "installed is newer", current: "1.13.0", latest: "v1.12.0", wantRequests: 1},
		{name: "already checked today", current: "1.11.0", latest: "v1.12.0", lastCheck: 23 * time.Hour},
		{name: "checked yesterday", current: "1.11.0", latest: "v1.12.0", lastCheck: 25 * time.Hour, wantNotice: true, wantRequests: 1},
		{name: "test build", current: "dev", latest: "v1.12.0"},
		{name: "local build", current: "v1.11.0-3-gabc123", latest: "v1.12.0"},
		{name: "disabled", current: "1.11.0", latest: "v1.12.0", disabled: true},
		{name: "server error", current: "1.11.0", latest: "v1.12.0", status: 500, wantRequests: 1},
		{name: "odd version text", current: "1.11.0", latest: "\u001b[31mbad", wantRequests: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			requests := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests++
				if tt.status != 0 {
					w.WriteHeader(tt.status)
				}
				_, _ = w.Write([]byte(`{"tag_name":"` + tt.latest + `"}`))
			}))
			defer server.Close()
			checker := &Checker{Current: tt.current, URL: server.URL, Disabled: tt.disabled,
				StatePath: filepath.Join(t.TempDir(), "linear", "update-check.json"), Now: func() time.Time { return now }}
			if tt.lastCheck != 0 {
				if err := checker.saveCheck(now.Add(-tt.lastCheck)); err != nil {
					t.Fatal(err)
				}
			}

			notice := checker.Notice()
			if (notice != "") != tt.wantNotice || requests != tt.wantRequests {
				t.Errorf("notice = %q after %d requests, want notice=%v after %d", notice, requests, tt.wantNotice, tt.wantRequests)
			}
			// The next command on the same day is always quiet and offline
			before := requests
			if again := checker.Notice(); again != "" || requests != before {
				t.Errorf("second call: notice = %q, requests = %d", again, requests-before)
			}
		})
	}
}

func TestNotice_NeverWaitsLong(t *testing.T) {
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-release }))
	defer server.Close()
	defer close(release)

	checker := &Checker{Current: "1.0.0", URL: server.URL, StatePath: filepath.Join(t.TempDir(), "s"), Now: time.Now}
	start := time.Now()
	if notice := checker.Notice(); notice != "" || time.Since(start) > 2*time.Second {
		t.Errorf("notice = %q after %v", notice, time.Since(start))
	}
}

func TestNotice_StaysQuietWhenItCannotRemember(t *testing.T) {
	// Without a saved check, the notice would show on every command
	file := filepath.Join(t.TempDir(), "file")
	_ = os.WriteFile(file, nil, 0600)
	checker := &Checker{Current: "1.0.0", URL: "http://127.0.0.1:0", StatePath: filepath.Join(file, "s"), Now: time.Now}
	if notice := checker.Notice(); notice != "" {
		t.Errorf("notice = %q", notice)
	}
}
