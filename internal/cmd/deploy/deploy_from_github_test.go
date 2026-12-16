package deploy

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDeployFromGitHub(t *testing.T) {
	var got map[string]string
	var key string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/deploy/deployments/shop/deploy-from-github":
			key = r.Header.Get("Idempotency-Key")
			_ = json.NewDecoder(r.Body).Decode(&got)
			w.WriteHeader(http.StatusAccepted)
			_, _ = w.Write([]byte(`{"operation_id":"deployment:op-1","phase":"queued"}`))
		case "/api/deploy/deployments/other/deploy-from-github":
			w.WriteHeader(http.StatusConflict)
			_, _ = w.Write([]byte(`{"error":{"code":"GITHUB_NOT_LINKED","message":"This app is not linked to a GitHub repository."}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	var followed string
	follow := func(id string) int { followed = id; return 0 }
	var stderr bytes.Buffer
	if code := runDeployFromGitHub(&stderr, srv.URL, "tok", "shop", "main", "ship it", nil, nil, follow); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	if got["ref"] != "main" || got["commit_message"] != "ship it" || !strings.HasPrefix(key, "cli-") || followed != "deployment:op-1" {
		t.Fatalf("body %v key %q followed %q", got, key, followed)
	}

	stderr.Reset()
	if code := runDeployFromGitHub(&stderr, srv.URL, "tok", "other", "main", "", nil, nil, follow); code == 0 || !strings.Contains(stderr.String(), "not linked to a GitHub repository") {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	for _, c := range []struct {
		alias, ref  string
		args, flags []string
		want        string
	}{
		{"", "main", nil, nil, "needs the app"},
		{"shop", "", nil, nil, "needs a branch"},
		{"shop", "main", []string{"."}, nil, "not from a folder"},
		{"shop", "main", nil, []string{"--env"}, "--env cannot be used with --from-github"},
	} {
		stderr.Reset()
		if code := runDeployFromGitHub(&stderr, srv.URL, "tok", c.alias, c.ref, "", c.args, c.flags, follow); code != 5 || !strings.Contains(stderr.String(), c.want) {
			t.Errorf("%+v: exit %d: %s", c, code, stderr.String())
		}
	}
}

func TestFromGitHubFailureHintOnlyForTheReviewGate(t *testing.T) {
	var b bytes.Buffer
	printFromGitHubFailureHint(&b, "BUILD_FAILED", "main")
	if b.Len() != 0 {
		t.Fatalf("hint for another failure: %q", b.String())
	}
	printFromGitHubFailureHint(&b, "REVIEW_INCOMPLETE", "feature/x")
	out := b.String()
	for _, want := range []string{"feature/x", "--skip-review does not apply", "branch on GitHub", "dibbla deploy --skip-review"} {
		if !strings.Contains(out, want) {
			t.Errorf("hint lacks %q:\n%s", want, out)
		}
	}
}
