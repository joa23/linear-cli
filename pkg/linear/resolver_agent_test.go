package linear

import (
	"encoding/json"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

const builderID = "11111111-1111-1111-1111-111111111111"

// userServer answers every user query with the given user nodes.
func userServer(t *testing.T, nodes string) (*Client, *int) {
	t.Helper()
	calls := 0
	server, client := setupMockServer(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		body, _ := io.ReadAll(r.Body)
		var req struct {
			Query string `json:"query"`
		}
		_ = json.Unmarshal(body, &req)
		if !strings.Contains(req.Query, " app\n") && !strings.Contains(req.Query, "\tapp\n") {
			t.Errorf("query does not ask for the app field: %s", req.Query)
		}
		first := strings.SplitN(nodes, "|", 2)[0]
		switch {
		case strings.Contains(req.Query, "viewer"):
			_, _ = io.WriteString(w, `{"data":{"viewer":`+first+`}}`)
		case strings.Contains(req.Query, "user(id:"):
			_, _ = io.WriteString(w, `{"data":{"user":`+first+`}}`)
		default:
			_, _ = io.WriteString(w, `{"data":{"users":{"nodes":[`+strings.ReplaceAll(nodes, "|", ",")+`]}}}`)
		}
	})
	t.Cleanup(server.Close)
	client.resolver = NewResolver(client)
	return client, &calls
}

func TestResolveUser_DetectsAgentsByAppField(t *testing.T) {
	agent := `{"id":"` + builderID + `","name":"Builder","displayName":"builder","email":"builder@example.com","app":true}`
	person := `{"id":"` + builderID + `","name":"Anna","displayName":"anna","email":"anna@example.com","app":false}`

	tests := []struct {
		name, node, input string
		wantAgent         bool
	}{
		{"agent by name", agent, "builder", true},
		{"agent by email", agent, "builder@example.com", true},
		{"agent by ID", agent, builderID, true},
		{"agent by me", agent, "me", true},
		{"person by name", person, "anna", false},
		{"person by email", person, "anna@example.com", false},
		{"person by ID", person, builderID, false},
		{"person by me", person, "me", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client, _ := userServer(t, tt.node)
			// The second lookup may come from the cache and must agree.
			for i := 0; i < 2; i++ {
				got, err := client.resolver.ResolveUser(tt.input)
				if err != nil {
					t.Fatalf("lookup %d: %v", i, err)
				}
				if got.ID != builderID || got.IsApplication != tt.wantAgent {
					t.Errorf("lookup %d: got %+v, want agent=%v", i, got, tt.wantAgent)
				}
			}
		})
	}
}

func TestResolveUser_CachesNameLookups(t *testing.T) {
	client, calls := userServer(t, `{"id":"`+builderID+`","name":"Builder","displayName":"builder","email":"b@example.com","app":true}`)
	for i := 0; i < 2; i++ {
		if _, err := client.resolver.ResolveUser("builder"); err != nil {
			t.Fatal(err)
		}
	}
	if *calls != 1 {
		t.Errorf("made %d API calls, want 1", *calls)
	}
}

func TestResolveUser_ExactNameBeatsPartialName(t *testing.T) {
	client, _ := userServer(t, `{"id":"other","name":"Builder Two","displayName":"builder-two","email":"b2@example.com","app":true}|{"id":"`+builderID+`","name":"Builder","displayName":"builder","email":"b@example.com","app":true}`)
	got, err := client.resolver.ResolveUser("builder")
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != builderID {
		t.Errorf("got %s, want the exact match", got.ID)
	}
}

func TestResolveUser_SearchesNameAndHandle(t *testing.T) {
	var filter map[string]interface{}
	server, client := setupMockServer(t, func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Variables map[string]interface{} `json:"variables"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		filter, _ = req.Variables["filter"].(map[string]interface{})
		_, _ = io.WriteString(w, `{"data":{"users":{"nodes":[{"id":"1","name":"Jo's Claude","displayName":"josclaude","app":true}]}}}`)
	})
	defer server.Close()
	client.resolver = NewResolver(client)

	if _, err := client.resolver.ResolveUser("jo's claude"); err != nil {
		t.Fatal(err)
	}
	contains := map[string]interface{}{"containsIgnoreCase": "jo's claude"}
	want := []interface{}{
		map[string]interface{}{"name": contains},
		map[string]interface{}{"displayName": contains},
	}
	if !reflect.DeepEqual(filter["or"], want) {
		t.Errorf("filter = %v, want a search in name and displayName", filter)
	}
}
