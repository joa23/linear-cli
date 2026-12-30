package oauth

import (
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"
)

type tokenServer struct{}

func (tokenServer) RoundTrip(*http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"access_token":"tok","refresh_token":"ref"}`))}, nil
}

func TestHandleCallback(t *testing.T) {
	tests := []struct{ name, query, wantErr string }{
		{"success", "code=abc&state=mine", ""},
		{"wrong state", "code=abc&state=other", "state parameter mismatch"},
		{"refused", "error=access_denied&state=mine", "access_denied"},
		{"no code", "state=mine", "no authorization code"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			listener, err := net.Listen("tcp", ":0")
			if err != nil {
				t.Fatal(err)
			}
			_, port, _ := net.SplitHostPort(listener.Addr().String())
			_ = listener.Close()

			go func() { // the browser; it retries until our server is up
				for i := 0; i < 100; i++ {
					response, err := http.Get("http://localhost:" + port + "/oauth-callback?" + tt.query)
					if err == nil {
						_ = response.Body.Close()
						return
					}
					time.Sleep(20 * time.Millisecond)
				}
			}()

			handler := NewHandlerWithClient("id", "secret", &http.Client{Transport: tokenServer{}})
			tokens, err := handler.HandleCallback(port, "mine")
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("error = %v, want %q", err, tt.wantErr)
				}
				return
			}
			if err != nil || tokens.AccessToken != "tok" || tokens.RefreshToken != "ref" {
				t.Fatalf("tokens = %+v, error = %v", tokens, err)
			}
		})
	}
}
