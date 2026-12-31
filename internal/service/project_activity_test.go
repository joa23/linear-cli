package service

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/joa23/linear-cli/internal/format"
	"github.com/joa23/linear-cli/pkg/linear"
	"github.com/joa23/linear-cli/pkg/linear/milestones"
)

// recordingServer is a real client. It finds team "QA", project "Launch" and
// milestones by name, and records the variables of each change.
func recordingServer(t *testing.T) (*linear.Client, *[]map[string]interface{}) {
	t.Helper()
	var sent []map[string]interface{}
	const (
		beta    = `{"id":"beta-id","name":"Beta","status":"next","progress":0.4,"targetDate":"2027-02-01","project":{"id":"launch-id","name":"Launch"}}`
		same    = `{"id":"beta-2","name":"beta","project":{"id":"p2","name":"Other"}}`
		longer  = `{"id":"beta-3","name":"Beta two","project":{"id":"launch-id","name":"Launch"}}`
		link    = `{"id":"link-id","url":"https://example.com","label":"Design","creator":{"id":"u","name":"Anna"}}`
		update  = `{"id":"update-id","body":"All good","health":"atRisk","url":"https://linear.app/u","createdAt":"2027-01-01T00:00:00Z","user":{"id":"u","name":"Anna"}}`
		comment = `{"id":"comment-id","body":"Hi","user":{"id":"u","name":"Anna"}}`
	)
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Query     string                 `json:"query"`
			Variables map[string]interface{} `json:"variables"`
		}
		_ = json.NewDecoder(r.Body).Decode(&request)
		found := beta + "," + longer
		if filter, _ := json.Marshal(request.Variables["filter"]); !strings.Contains(string(filter), "launch-id") {
			found += "," + same
		}
		reply := `{"data":{}}`
		for _, answer := range []struct{ part, reply string }{
			{"teams(", `"teams":{"nodes":[{"id":"qa-id","key":"QA","name":"QA"}]}`},
			{"projectMilestones(", `"projectMilestones":{"nodes":[` + found + `]}`},
			{"projectMilestone(", `"projectMilestone":` + beta},
			{"projectMilestoneCreate(", `"projectMilestoneCreate":{"success":true,"projectMilestone":` + beta + `}`},
			{"projectMilestoneUpdate(", `"projectMilestoneUpdate":{"success":true,"projectMilestone":` + beta + `}`},
			{"projectMilestoneDelete(", `"projectMilestoneDelete":{"success":true}`},
			{"externalLinks(", `"project":{"externalLinks":{"nodes":[` + link + `]}}`},
			{"entityExternalLinkCreate(", `"entityExternalLinkCreate":{"success":true,"entityExternalLink":` + link + `}`},
			{"entityExternalLinkDelete(", `"entityExternalLinkDelete":{"success":true}`},
			{"projectUpdates(", `"project":{"projectUpdates":{"nodes":[` + update + `],"pageInfo":{"hasNextPage":true,"endCursor":"next"}}}`},
			{"projectUpdateCreate(", `"projectUpdateCreate":{"success":true,"projectUpdate":` + update + `}`},
			{"GetProjectComments(", `"comments":{"nodes":[` + comment + `]}`},
			{"commentCreate(", `"commentCreate":{"success":true,"comment":` + comment + `}`},
			{"projects(", `"projects":{"nodes":[{"id":"launch-id","name":"Launch"}]}`},
		} {
			if strings.Contains(request.Query, answer.part) {
				reply = `{"data":{` + answer.reply + `}}`
				break
			}
		}
		if strings.Contains(request.Query, "mutation") {
			sent = append(sent, request.Variables)
		}
		_, _ = io.WriteString(w, reply)
	})
	client := linear.NewClient("t")
	client.GetBase().SetHTTPClient(&http.Client{Transport: localTransport{handler}})
	return client, &sent
}

// localTransport answers requests without a network
type localTransport struct{ handler http.Handler }

func (l localTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	recorder := httptest.NewRecorder()
	l.handler.ServeHTTP(recorder, r)
	return recorder.Result(), nil
}

var launch = ProjectRef{Project: "Launch", Team: "QA"}

func TestMilestones(t *testing.T) {
	client, sent := recordingServer(t)
	service := NewMilestoneService(client, format.New())
	type object = map[string]interface{}
	last := func(want object) {
		t.Helper()
		if got := (*sent)[len(*sent)-1]; !reflect.DeepEqual(got, want) {
			t.Errorf("sent %v, want %v", got, want)
		}
	}

	list, err := service.List(launch, format.OutputText)
	if err != nil || !strings.Contains(list, "Beta [next] 40% due 2027-02-01") {
		t.Errorf("list = %q, %v", list, err)
	}
	asJSON, err := service.Get("beta", launch, format.OutputJSON)
	if err != nil || !strings.Contains(asJSON, `"id": "beta-id"`) {
		t.Errorf("get = %q, %v", asJSON, err)
	}
	if _, err := service.Create(launch, milestones.Fields{Name: str("Beta"), TargetDate: str("2027-02-01")}, format.OutputText); err != nil {
		t.Fatal(err)
	}
	last(object{"input": object{"name": "Beta", "targetDate": "2027-02-01", "projectId": "launch-id"}})
	if _, err := service.Update("BETA", launch, milestones.Fields{TargetDate: str("none")}, format.OutputText); err != nil {
		t.Fatal(err)
	}
	last(object{"id": "beta-id", "input": object{"targetDate": nil}})
	if err := service.Delete("Beta", launch); err != nil {
		t.Fatal(err)
	}
	last(object{"id": "beta-id"})

	changes := len(*sent)
	if err := service.Delete("Beta", ProjectRef{}); err == nil || !strings.Contains(err.Error(), "add --project") {
		t.Errorf("a name used in two projects: %v", err)
	}
	if err := service.Delete("Bet", launch); err == nil {
		t.Error("a part of a name must not match")
	}
	if _, err := service.List(ProjectRef{}, format.OutputText); err == nil {
		t.Error("a list needs a project")
	}
	if len(*sent) != changes {
		t.Error("an error must change nothing")
	}
}

func TestProjectActivity(t *testing.T) {
	client, sent := recordingServer(t)
	service := NewProjectService(client, format.New())
	notices := &strings.Builder{}
	service.formatter.Notices = notices
	check := func(what, got string, err error, want string) {
		t.Helper()
		if err != nil || !strings.Contains(got, want) {
			t.Errorf("%s = %q, %v", what, got, err)
		}
	}

	out, err := service.ListLinks(launch, format.OutputText)
	check("links", out, err, "Design\n  https://example.com")
	out, err = service.ListUpdates(launch, 1, "", format.OutputText)
	check("updates", out, err, "Anna (2027-01-01) [atRisk]:\n  All good")
	out, err = service.ListUpdates(launch, 1, "", format.OutputJSON)
	check("updates", out, err, `"health": "atRisk"`)
	check("notice", notices.String(), nil, "--after next")
	comments, err := service.ListComments(launch)
	if err != nil || len(comments) != 1 {
		t.Errorf("comments = %v, %v", comments, err)
	}

	if _, err := service.AddLink(launch, "https://example.com", ""); err != nil {
		t.Error(err)
	}
	if _, err := service.PostUpdate(launch, "x", "At risk"); err != nil {
		t.Error(err)
	}
	if _, err := service.AddComment(launch, "Hi"); err != nil {
		t.Error(err)
	}
	if err := service.DeleteLink("link-id"); err != nil {
		t.Error(err)
	}
	if _, err := service.PostUpdate(launch, "x", "bad"); err == nil {
		t.Error("an unknown health must be an error")
	}
	got, _ := json.Marshal(sent)
	want := `[{"input":{"label":"https://example.com","projectId":"launch-id","url":"https://example.com"}},` +
		`{"input":{"body":"x","health":"atRisk","projectId":"launch-id"}},{"input":{"body":"Hi","projectId":"launch-id"}},{"id":"link-id"}]`
	if string(got) != want {
		t.Errorf("sent %s", got)
	}
}
