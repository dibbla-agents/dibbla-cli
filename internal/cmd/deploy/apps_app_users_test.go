package deploy

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dibbla-agents/dibbla-cli/internal/apps"
)

// DIB-2153: the list and the card show App type and App users in customer
// words; an app with an older combination (no app_users) shows its type and
// sign-in setting as before.
func TestPrintAppsTable_AppUsersColumn(t *testing.T) {
	var out bytes.Buffer
	printAppsTable(&out, []apps.Deployment{
		{Alias: "shop", URL: "https://shop.dibbla.com", Status: "running", AppType: "external", AppUsers: "anyone_who_signs_in", RequireLogin: true},
		{Alias: "crm", URL: "https://crm.dibbla.com", Status: "running", AppType: "internal", AppUsers: "teams_and_people", RequireLogin: true},
		{Alias: "old", URL: "https://old.dibbla.com", Status: "running", AppType: "internal", RequireLogin: true, AppAccessPolicy: "email_domain"},
		{Alias: "older", URL: "https://older.dibbla.com", Status: "running"},
	})
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if !strings.Contains(lines[0], "APP USERS") {
		t.Fatalf("header: %q", lines[0])
	}
	for i, want := range []string{"External · Anyone who signs in", "Internal · Teams and people", "Internal · sign-in required (email_domain)", "no sign-in"} {
		if !strings.HasSuffix(lines[i+2], want) {
			t.Errorf("row %d = %q, want it to end with %q", i, lines[i+2], want)
		}
	}
}

func TestRunAppsGetCore_AppUsers(t *testing.T) {
	for _, c := range []struct {
		name, doc string
		want      []string
		notWant   []string
	}{
		{"choice", `"app_type":"external","app_users":"anyone_who_signs_in","require_login":true,"app_access_policy":"invite_only"`,
			[]string{"App users: External · Anyone who signs in"}, []string{"Login:"}},
		{"older combination", `"app_type":"internal","require_login":true,"app_access_policy":"email_domain"`,
			[]string{"App type: Internal", "Login:    required (email_domain)"}, []string{"App users:"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/api/deploy/deployments/myapp" {
					http.NotFound(w, r)
					return
				}
				_, _ = w.Write([]byte(`{"id":"dep_1","alias":"myapp","url":"https://myapp.dibbla.com","status":"running","updated_at":"2026-08-20T10:00:00Z",` + c.doc + `}`))
			}))
			defer srv.Close()
			var stdout, stderr bytes.Buffer
			if code := runAppsGetCore(&stdout, &stderr, srv.URL, "tok", "myapp", scanOutput{}, false); code != 0 {
				t.Fatalf("exit %d (stderr=%q)", code, stderr.String())
			}
			out := stdout.String()
			for _, w := range c.want {
				if !strings.Contains(out, w) {
					t.Errorf("missing %q in:\n%s", w, out)
				}
			}
			for _, w := range c.notWant {
				if strings.Contains(out, w) {
					t.Errorf("unexpected %q in:\n%s", w, out)
				}
			}
		})
	}
}

// A push deploys the commit with the app's stored settings, so the flags
// are refused on a linked folder like --require-login.
func TestGitModeRefusesAppTypeAndAppUsers(t *testing.T) {
	for _, f := range []string{"app-type", "app-users"} {
		found := false
		for _, g := range gitFlagsNotInGitMode {
			found = found || g == f
		}
		if !found {
			t.Errorf("--%s is not refused on a deploy from a linked folder", f)
		}
		if deployCmd.Flags().Lookup(f) == nil || appsUpdateCmd.Flags().Lookup(f) == nil {
			t.Errorf("--%s missing on deploy or apps update", f)
		}
	}
}
