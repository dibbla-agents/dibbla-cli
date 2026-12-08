package apps

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

// DIB-2153: `apps update --app-type/--app-users` sends app_type and
// app_users on PUT /deployments/{alias}, and nothing of the older sign-in
// fields with them; the answer's app_type and app_users are read back.
func TestUpdateAppSendsAppTypeAndAppUsers(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body["app_type"] != "external" || body["app_users"] != "anyone_who_signs_in" {
			t.Errorf("body = %v", body)
		}
		for _, k := range []string{"require_login", "app_access_policy"} {
			if _, ok := body[k]; ok {
				t.Errorf("%s sent with app_users", k)
			}
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"alias":"shop","app_type":"external","app_users":"anyone_who_signs_in","require_login":true}`)
	}))
	defer server.Close()
	dep, err := UpdateApp(server.URL, "test", "shop", UpdateDeploymentRequest{AppType: "external", AppUsers: "anyone_who_signs_in"})
	if err != nil {
		t.Fatal(err)
	}
	if dep.AppType != "external" || dep.AppUsers != "anyone_who_signs_in" {
		t.Errorf("deployment = %+v", dep)
	}
}

func TestUpdateAppOmitsAppUsersWhenNotGiven(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		for _, k := range []string{"app_type", "app_users"} {
			if _, ok := body[k]; ok {
				t.Errorf("%s sent though not given", k)
			}
		}
		fmt.Fprint(w, `{"alias":"shop"}`)
	}))
	defer server.Close()
	yes := true
	if _, err := UpdateApp(server.URL, "test", "shop", UpdateDeploymentRequest{RequireLogin: &yes}); err != nil {
		t.Fatal(err)
	}
}

func TestListAppsRawKeepsTheDocument(t *testing.T) {
	doc := `{"deployments":[{"alias":"shop","app_type":"external","app_users":"anyone","future":1}],"total":1}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, doc)
	}))
	defer server.Close()
	list, raw, err := ListAppsRaw(server.URL, "test")
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != doc {
		t.Errorf("raw = %s", raw)
	}
	if list.Deployments[0].AppUsers != "anyone" || list.Deployments[0].AppType != "external" {
		t.Errorf("parsed = %+v", list.Deployments[0])
	}
}
