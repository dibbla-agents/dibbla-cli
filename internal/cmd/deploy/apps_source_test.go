package deploy

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

const appWithGitHubSource = `{"alias":"myapp","url":"https://myapp.example","status":"running",
	"created_at":"2026-12-01T10:00:00Z","updated_at":"2026-12-16T10:00:00Z",
	"source":{"kind":"github","source_of_truth":"github","sync":"github_to_dibbla",
	"github":{"repo":"acme/myapp","branch":"main","url":"https://github.com/acme/myapp/tree/main","state":"active",
	"source_is_github":true,"source_set_by":"owner@acme.test","last_deployed_commit_sha":"fedcba9876543210"}}}`

func TestSourceSetSendsTheSourceAndSaysWhatChanged(t *testing.T) {
	var got []map[string]string
	srv := domainsServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPut && r.URL.Path == "/api/deploy/deployments/myapp/vcs/source":
			var body map[string]string
			_ = json.NewDecoder(r.Body).Decode(&body)
			got = append(got, body)
			_, _ = w.Write([]byte(`{"source":"` + body["source"] + `"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/deploy/deployments/myapp":
			_, _ = w.Write([]byte(appWithGitHubSource))
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
	})
	var out, errOut bytes.Buffer
	if code := runSourceSetCore(&out, &errOut, srv.URL, "tok", "myapp", "GitHub"); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	if len(got) != 1 || got[0]["source"] != "github" {
		t.Fatalf("bodies: %v", got)
	}
	if !strings.Contains(out.String(), "GitHub acme/myapp (main) is now the code source of 'myapp'") {
		t.Errorf("set github:\n%s", out.String())
	}
	out.Reset()
	if code := runSourceSetCore(&out, &errOut, srv.URL, "tok", "myapp", "dibbla"); code != 0 || !strings.Contains(out.String(), "Dibbla Git is the code source of 'myapp' again") {
		t.Errorf("set dibbla: %d\n%s", code, out.String())
	}
	if code := runSourceSetCore(&out, &errOut, srv.URL, "tok", "myapp", "gitlab"); code == 0 {
		t.Error("gitlab accepted")
	}
}

func TestSourceSetRefusals(t *testing.T) {
	status, body := 409, `{"error":{"code":"GITHUB_NOT_LINKED","message":"x"}}`
	srv := domainsServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	})
	var out, errOut bytes.Buffer
	if code := runSourceSetCore(&out, &errOut, srv.URL, "tok", "myapp", "github"); code == 0 || !strings.Contains(errOut.String(), "dibbla apps mirror link myapp owner/name") {
		t.Errorf("not linked: %d %s", code, errOut.String())
	}
	status, body = 403, `{"error":{"code":"FORBIDDEN","message":"x"}}`
	errOut.Reset()
	if code := runSourceSetCore(&out, &errOut, srv.URL, "tok", "myapp", "github"); code == 0 || !strings.Contains(errOut.String(), "owners and admins") {
		t.Errorf("forbidden: %d %s", code, errOut.String())
	}
}

func TestSourceShowWhenGitHubIsTheSource(t *testing.T) {
	srv := domainsServer(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(appWithGitHubSource))
	})
	var out, errOut bytes.Buffer
	if code := runMirrorShowCore(&out, &errOut, srv.URL, "tok", "myapp", false); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	for _, want := range []string{
		"GitHub acme/myapp (main) is the source — each push to main deploys the app",
		"Code changes through Dibbla (dibbla deploy, git push to Dibbla) are refused; push to GitHub",
		"Last push deployed: fedcba9",
		"Push deploys run as owner@acme.test",
		"dibbla apps source set myapp dibbla",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("show lacks %q:\n%s", want, out.String())
		}
	}
	if strings.Contains(out.String(), "source set myapp github") {
		t.Errorf("offers github while it is the source:\n%s", out.String())
	}
}
