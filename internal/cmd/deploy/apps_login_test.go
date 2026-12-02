package deploy

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/dibbla-agents/dibbla-cli/internal/apps"
)

// The Sign-in appearance (DIB-2084): --login-* on `apps update`, the
// lines in `apps get`. loginServer fakes deploy-api's profile route with
// its located refusals and the dibbla.yaml lock.
type loginServer struct {
	login  map[string]string
	locked []string
	bodies []map[string]string
}

func (ls *loginServer) handler(t *testing.T) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		writeProfile := func() {
			login := map[string]any{"locked_fields": ls.locked}
			for k, v := range ls.login {
				login[k] = v
			}
			if ls.login["primary_color"] != "" {
				login["button_text_color"] = "#FFFFFF"
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"alias": "myapp", "login": login})
		}
		switch r.Method + " " + r.URL.Path {
		case "GET /api/deploy/deployments/myapp/profile":
			writeProfile()
		case "PUT /api/deploy/deployments/myapp/profile/login":
			var body map[string]string
			_ = json.NewDecoder(r.Body).Decode(&body)
			ls.bodies = append(ls.bodies, body)
			for _, f := range ls.locked {
				if _, ok := body[f]; ok {
					w.WriteHeader(http.StatusConflict)
					_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{
						"code":    "APP_LOGIN_SET_IN_MANIFEST",
						"message": "The sign-in appearance (" + f + ") is set in dibbla.yaml (login:). Change it there and deploy, or remove it from login: in dibbla.yaml to change it here.",
						"details": []map[string]string{{"field": f, "error": "is set in dibbla.yaml (login:)"}},
					}})
					return
				}
			}
			if v, ok := body["primary_color"]; ok && v == "blue" {
				w.WriteHeader(http.StatusBadRequest)
				_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{
					"code":    "VALIDATION_FAILED",
					"message": `primary_color: "blue" is not a colour`,
					"details": []map[string]string{{"field": "primary_color", "error": `"blue" is not a colour; use #RRGGBB, for example #1A73E8.`}},
				}})
				return
			}
			for k, v := range body {
				if v == "" {
					delete(ls.login, k)
				} else {
					ls.login[k] = v
				}
			}
			writeProfile()
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
		}
	}
}

func TestRunProfileUpdate_SetsTheSignInAppearance(t *testing.T) {
	ls := &loginServer{login: map[string]string{}}
	srv := httptest.NewServer(ls.handler(t))
	defer srv.Close()
	var stdout, stderr bytes.Buffer
	change := profileChange{login: map[string]string{"primary_color": "#1A73E8", "welcome_text": "Welcome to Acme"}}
	if code := runProfileUpdate(&stdout, &stderr, srv.URL, "tok", "myapp", change); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	if len(ls.bodies) != 1 || !reflect.DeepEqual(ls.bodies[0], change.login) {
		t.Errorf("sent %v", ls.bodies)
	}
	for _, want := range []string{"Sign-in appearance updated", "Primary:    #1A73E8 (button text #FFFFFF)", "Welcome:    Welcome to Acme"} {
		if !strings.Contains(stdout.String(), want) {
			t.Errorf("missing %q in:\n%s", want, stdout.String())
		}
	}
}

func TestRunProfileUpdate_SignInRefusalNamesTheFlag(t *testing.T) {
	ls := &loginServer{login: map[string]string{}}
	srv := httptest.NewServer(ls.handler(t))
	defer srv.Close()
	var stdout, stderr bytes.Buffer
	code := runProfileUpdate(&stdout, &stderr, srv.URL, "tok", "myapp", profileChange{login: map[string]string{"primary_color": "blue"}, setName: true, name: "X"})
	if code != 5 {
		t.Errorf("exit %d, want 5", code)
	}
	if !strings.Contains(stderr.String(), `--login-primary-color: "blue" is not a colour`) || !strings.Contains(stderr.String(), "nothing was changed") {
		t.Errorf("stderr: %s", stderr.String())
	}
}

func TestRunProfileUpdate_SignInLockedSaysDibblaYaml(t *testing.T) {
	ls := &loginServer{login: map[string]string{"primary_color": "#112233"}, locked: []string{"primary_color"}}
	srv := httptest.NewServer(ls.handler(t))
	defer srv.Close()
	var stdout, stderr bytes.Buffer
	code := runProfileUpdate(&stdout, &stderr, srv.URL, "tok", "myapp", profileChange{login: map[string]string{"primary_color": "#1A73E8"}})
	if code != 6 || !strings.Contains(stderr.String(), "is set in dibbla.yaml (login:)") {
		t.Errorf("exit %d, stderr %s", code, stderr.String())
	}
}

func TestRunProfileUpdate_LoginResetKeepsTheManifestsFields(t *testing.T) {
	ls := &loginServer{login: map[string]string{"primary_color": "#112233", "title": "Acme", "button_style": "pill"}, locked: []string{"primary_color"}}
	srv := httptest.NewServer(ls.handler(t))
	defer srv.Close()
	var stdout, stderr bytes.Buffer
	if code := runProfileUpdate(&stdout, &stderr, srv.URL, "tok", "myapp", profileChange{loginReset: true}); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	if want := map[string]string{"title": "", "button_style": ""}; len(ls.bodies) != 1 || !reflect.DeepEqual(ls.bodies[0], want) {
		t.Errorf("sent %v, want %v", ls.bodies, want)
	}
	if !strings.Contains(stdout.String(), "Kept, because dibbla.yaml (login:) sets them: primary_color") {
		t.Errorf("stdout: %s", stdout.String())
	}
	stdout.Reset()
	if code := runProfileUpdate(&stdout, &stderr, srv.URL, "tok", "myapp", profileChange{loginReset: true}); code != 0 || len(ls.bodies) != 1 || !strings.Contains(stdout.String(), "Nothing to reset") {
		t.Errorf("second reset: exit %d, bodies %v, %s", code, ls.bodies, stdout.String())
	}
}

func TestRunAppsGetCore_ShowsTheSignInAppearance(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/deploy/deployments/myapp":
			_, _ = w.Write([]byte(`{"id":"dep_1","alias":"myapp","url":"https://myapp.dibbla.com","status":"running","require_login":true,"updated_at":"2026-08-20T10:00:00Z"}`))
		case "/api/deploy/deployments/myapp/profile":
			_, _ = w.Write([]byte(`{"alias":"myapp","login":{"title":"Acme","primary_color":"#1A73E8","button_text_color":"#FFFFFF","button_style":"pill","terms_url":"https://example.com/terms","locked_fields":["button_style"]}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	var stdout, stderr bytes.Buffer
	if code := runAppsGetCore(&stdout, &stderr, srv.URL, "tok", "myapp", false, false); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	for _, want := range []string{"   Sign-in:\n", "Title:      Acme", "Primary:    #1A73E8 (button text #FFFFFF)", "Buttons:    pill (set in dibbla.yaml)", "Terms:      https://example.com/terms"} {
		if !strings.Contains(stdout.String(), want) {
			t.Errorf("missing %q in:\n%s", want, stdout.String())
		}
	}
}

func TestPrintLogin_DefaultIsOneLine(t *testing.T) {
	var out bytes.Buffer
	printLogin(&out, apps.LoginAppearance{})
	if out.String() != "   Sign-in:  default\n" {
		t.Errorf("%q", out.String())
	}
}
