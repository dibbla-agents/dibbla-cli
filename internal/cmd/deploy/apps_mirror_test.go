package deploy

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

const appWithMirror = `{"alias":"myapp","url":"https://myapp.example","status":"running",
	"created_at":"2026-12-01T10:00:00Z","updated_at":"2026-12-16T10:00:00Z",
	"source":{"kind":"dibbla_git","source_of_truth":"dibbla","sync":"dibbla_to_github",
	"github":{"repo":"acme/myapp","branch":"main","url":"https://github.com/acme/myapp/tree/main","state":"failed",
	"last_synced_at":"2026-12-16T09:00:00Z","last_synced_commit_sha":"0123456789abcdef","last_error":"rejected: non-fast-forward"}}}`

const appWithoutMirror = `{"alias":"myapp","url":"https://myapp.example","status":"running",
	"created_at":"2026-12-01T10:00:00Z","updated_at":"2026-12-16T10:00:00Z",
	"source":{"kind":"dibbla_git","source_of_truth":"dibbla","sync":"none"}}`

func TestMirrorShow(t *testing.T) {
	body := appWithMirror
	srv := domainsServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/deploy/deployments/myapp" {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(body))
	})
	var out, errOut bytes.Buffer
	if code := runMirrorShowCore(&out, &errOut, srv.URL, "tok", "myapp", false); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	for _, want := range []string{
		"Dibbla Git (source of truth) → GitHub acme/myapp (main), one way",
		"Last copy to GitHub failed: rejected: non-fast-forward",
		"(0123456)",
		"https://github.com/acme/myapp/tree/main",
		"dibbla apps mirror retry myapp",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("show lacks %q:\n%s", want, out.String())
		}
	}

	body = appWithoutMirror
	out.Reset()
	runMirrorShowCore(&out, &errOut, srv.URL, "tok", "myapp", false)
	if !strings.Contains(out.String(), "not mirrored to GitHub") || !strings.Contains(out.String(), "dibbla apps mirror link myapp owner/name") {
		t.Errorf("unlinked show:\n%s", out.String())
	}
}

func TestAppsGetPrintsSource(t *testing.T) {
	srv := domainsServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/deploy/deployments/myapp" {
			_, _ = w.Write([]byte(appWithMirror))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	})
	var out, errOut bytes.Buffer
	runAppsGetCore(&out, &errOut, srv.URL, "tok", "myapp", scanOutput{}, false)
	if !strings.Contains(out.String(), "   Code:     Dibbla Git (source of truth) → GitHub acme/myapp (main), one way") {
		t.Errorf("apps get lacks the source:\n%s", out.String())
	}
}

func TestMirrorLinkSendsRepoAndBranch(t *testing.T) {
	var got map[string]string
	srv := domainsServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut || r.URL.Path != "/api/deploy/deployments/myapp/vcs/mirror" {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
		_ = json.NewDecoder(r.Body).Decode(&got)
		_, _ = w.Write([]byte(`{"id":1,"state":"active"}`))
	})
	var out, errOut bytes.Buffer
	if code := runMirrorLinkCore(&out, &errOut, srv.URL, "tok", "myapp", "https://github.com/acme/myapp.git", "release"); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	if got["repo"] != "acme/myapp" || got["branch"] != "release" {
		t.Errorf("sent %v", got)
	}
	if !strings.Contains(out.String(), "now mirrors to GitHub acme/myapp") {
		t.Errorf("out: %s", out.String())
	}

	if code := runMirrorLinkCore(&out, &errOut, srv.URL, "tok", "myapp", "myapp", ""); code != 5 {
		t.Errorf("a repo without owner should be refused locally, exit %d", code)
	}
}

func TestMirrorRefusals(t *testing.T) {
	cases := []struct {
		status int
		body   string
		want   string
	}{
		{409, `{"error":{"code":"GITHUB_NOT_CONNECTED","message":"GitHub is not connected to this organization. An owner or admin connects it in the console under https://console.example/org-settings/integrations"}}`, "console.example/org-settings/integrations"},
		{422, `{"error":{"code":"GITHUB_REPO_UNREACHABLE","message":"Dibbla's GitHub App cannot reach acme/myapp"}}`, "cannot reach acme/myapp"},
		{403, `{"error":{"code":"FORBIDDEN_CONFIG","message":"Admin role required for this action"}}`, "owners and admins"},
		{404, `{"error":{"code":"NOT_FOUND","message":"github mirror is not enabled"}}`, "not available on this installation"},
	}
	for _, c := range cases {
		srv := domainsServer(t, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(c.status)
			_, _ = w.Write([]byte(c.body))
		})
		var out, errOut bytes.Buffer
		if code := runMirrorLinkCore(&out, &errOut, srv.URL, "tok", "myapp", "acme/myapp", "main"); code == 0 {
			t.Errorf("%d: exit 0", c.status)
		}
		if !strings.Contains(errOut.String(), c.want) {
			t.Errorf("%d: stderr lacks %q: %s", c.status, c.want, errOut.String())
		}
	}
}

func TestMirrorActionsHitTheirRoutes(t *testing.T) {
	var calls []string
	srv := domainsServer(t, func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, r.Method+" "+r.URL.Path)
		if r.Method == http.MethodDelete {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		_, _ = w.Write([]byte(`{"ok":true}`))
	})
	for _, a := range []string{"pause", "resume", "retry", "unlink"} {
		var out, errOut bytes.Buffer
		if code := runMirrorActionCore(&out, &errOut, srv.URL, "tok", "myapp", a); code != 0 {
			t.Fatalf("%s: exit %d %s", a, code, errOut.String())
		}
	}
	want := "POST /api/deploy/deployments/myapp/vcs/mirror/pause,POST /api/deploy/deployments/myapp/vcs/mirror/resume,POST /api/deploy/deployments/myapp/vcs/mirror/retry,DELETE /api/deploy/deployments/myapp/vcs/mirror"
	if strings.Join(calls, ",") != want {
		t.Errorf("calls = %v", calls)
	}
}
