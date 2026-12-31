package core

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestExecuteRequest_ShowsLinearsExplanation(t *testing.T) {
	tests := []struct {
		name, reply, want string
		status            int
	}{
		{"with explanation", `{"errors":[{"message":"Argument Validation Error","extensions":{"code":"INVALID_INPUT","userPresentableMessage":"description must be shorter."}}]}`,
			"GraphQL error: Argument Validation Error: description must be shorter. (code: INVALID_INPUT)", 200},
		{"without", `{"errors":[{"message":"Entity not found"}]}`, "GraphQL error: Entity not found", 200},
		{"unknown form", `{"errors":[{"message":"Broken","extensions":"text"}]}`, "GraphQL error: Broken", 200},
		{"refused with status 400", `{"errors":[{"message":"Unable to parse value"}]}`, "GraphQL error: Unable to parse value", 400},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tt.status)
				_, _ = io.WriteString(w, tt.reply)
			}))
			defer server.Close()
			err := NewTestBaseClient("t", server.URL, server.Client()).ExecuteRequest(`mutation { secret }`, nil, nil)
			if err == nil || err.Error() != tt.want || strings.Contains(err.Error(), "secret") {
				t.Errorf("error = %v\nwant    %s", err, tt.want)
			}
		})
	}
}
