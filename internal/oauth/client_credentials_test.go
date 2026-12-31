package oauth

import (
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func respond(status int, body string, form *url.Values) *http.Client {
	return &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		data, _ := io.ReadAll(r.Body)
		*form, _ = url.ParseQuery(string(data))
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}}, nil
	})}
}

func TestRequestAgentToken(t *testing.T) {
	var form url.Values
	client := respond(200, `{"access_token":"tok","token_type":"Bearer","expires_in":2591999}`, &form)

	data, err := NewHandlerWithClient("id", "secret", client).RequestAgentToken()
	if err != nil {
		t.Fatal(err)
	}
	if data.AccessToken != "tok" || time.Until(data.ExpiresAt) < 29*24*time.Hour {
		t.Errorf("token = %+v", data)
	}
	want := map[string]string{"grant_type": "client_credentials", "client_id": "id", "client_secret": "secret",
		"scope": "read,write,app:assignable,app:mentionable"}
	for key, value := range want {
		if form.Get(key) != value {
			t.Errorf("%s = %q, want %q", key, form.Get(key), value)
		}
	}
}

func TestRequestAgentToken_ExplainsRefusal(t *testing.T) {
	var form url.Values
	client := respond(400, `{"error":"unauthorized_client","error_description":"client credentials not enabled"}`, &form)

	_, err := NewHandlerWithClient("id", "top-secret", client).RequestAgentToken()
	if err == nil || !strings.Contains(err.Error(), "client credentials not enabled") {
		t.Fatalf("error should carry Linear's reason, got %v", err)
	}
	if strings.Contains(err.Error(), "top-secret") {
		t.Error("the error shows the secret")
	}
}
