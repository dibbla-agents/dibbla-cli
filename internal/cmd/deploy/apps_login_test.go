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
			email := map[string]map[string]string{}
			for k, v := range ls.login {
				if p := strings.SplitN(k, ".", 3); len(p) == 3 && p[0] == "email" {
					if email[p[1]] == nil {
						email[p[1]] = map[string]string{}
					}
					email[p[1]][p[2]] = v
					continue
				}
				login[k] = v
			}
			login["email"] = email
			if ls.login["primary_color"] != "" {
				login["button_text_color"] = "#FFFFFF"
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"alias": "myapp", "login": login})
		}
		switch r.Method + " " + r.URL.Path {
		case "GET /api/deploy/deployments/myapp/profile":
			writeProfile()
		case "PUT /api/deploy/deployments/myapp/profile/login":
			// The page's fields flat, the mail texts nested under email;
			// kept here as email.<mail>.<part>.
			var wire map[string]any
			_ = json.NewDecoder(r.Body).Decode(&wire)
			body := map[string]string{}
			for k, v := range wire {
				if k != "email" {
					body[k], _ = v.(string)
					continue
				}
				for mail, parts := range v.(map[string]any) {
					for part, pv := range parts.(map[string]any) {
						body["email."+mail+"."+part], _ = pv.(string)
					}
				}
			}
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
			var bad []map[string]string
			for _, f := range apps.LoginEmailFields {
				if v, ok := body[f]; ok && strings.HasSuffix(f, ".body") && v != "" && !strings.Contains(v, "{link}") {
					bad = append(bad, map[string]string{"field": f, "error": "must contain {link}, the link that confirms the address; on a line of its own it becomes the button."})
				}
				if v, ok := body[f]; ok && strings.Contains(v, "<") {
					bad = append(bad, map[string]string{"field": f, "error": "must be plain text, without HTML; the mail is laid out in the app's look for you."})
				}
			}
			if len(bad) > 0 {
				w.WriteHeader(http.StatusBadRequest)
				_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"code": "VALIDATION_FAILED", "message": "refused", "details": bad}})
				return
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
	if code := runAppsGetCore(&stdout, &stderr, srv.URL, "tok", "myapp", scanOutput{}, false); code != 0 {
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

// The app's own mail texts (DIB-2122): --login-email-* flags reach the PUT
// nested under email, and `apps get` shows them.
func TestRunProfileUpdate_SetsTheAppsMailText(t *testing.T) {
	ls := &loginServer{login: map[string]string{}}
	srv := httptest.NewServer(ls.handler(t))
	defer srv.Close()
	var out, errb bytes.Buffer
	code := runProfileUpdate(&out, &errb, srv.URL, "tok", "myapp", profileChange{login: map[string]string{
		"email.verify.subject": "Välkommen till {app_name}",
		"email.verify.body":    "Hej!\n\n{link}",
	}})
	if code != 0 {
		t.Fatalf("code %d: %s", code, errb.String())
	}
	want := map[string]string{"email.verify.subject": "Välkommen till {app_name}", "email.verify.body": "Hej!\n\n{link}"}
	if len(ls.bodies) != 1 || !reflect.DeepEqual(ls.bodies[0], want) {
		t.Errorf("server got %v, want %v", ls.bodies, want)
	}
	for _, w := range []string{"Verify mail:", "Subject: Välkommen till {app_name}", "Text:    Hej! … (3 lines)"} {
		if !strings.Contains(out.String(), w) {
			t.Errorf("output lacks %q:\n%s", w, out.String())
		}
	}
}

func TestRunProfileUpdate_MailTextRefusalsAllAtOnce(t *testing.T) {
	ls := &loginServer{login: map[string]string{}}
	srv := httptest.NewServer(ls.handler(t))
	defer srv.Close()
	var out, errb bytes.Buffer
	code := runProfileUpdate(&out, &errb, srv.URL, "tok", "myapp", profileChange{login: map[string]string{
		"email.verify.body": "Confirm your address.",
		"email.reset.body":  "<b>Reset</b> {link}",
	}})
	if code != 5 {
		t.Errorf("code = %d, want 5", code)
	}
	for _, w := range []string{"--login-email-verify-body: must contain {link}", "--login-email-reset-body: must be plain text"} {
		if !strings.Contains(errb.String(), w) {
			t.Errorf("stderr lacks %q:\n%s", w, errb.String())
		}
	}
	if len(ls.login) != 0 {
		t.Errorf("a refused change was stored: %v", ls.login)
	}
}

func TestRunProfileUpdate_MailTextLockedNamesTheManifestPath(t *testing.T) {
	ls := &loginServer{login: map[string]string{"email.verify.subject": "From yaml"}, locked: []string{"email.verify.subject"}}
	srv := httptest.NewServer(ls.handler(t))
	defer srv.Close()
	var out, errb bytes.Buffer
	code := runProfileUpdate(&out, &errb, srv.URL, "tok", "myapp", profileChange{login: map[string]string{"email.verify.subject": "Hi"}})
	if code != 6 {
		t.Errorf("code = %d, want 6", code)
	}
	for _, w := range []string{"(email.verify.subject) is set in dibbla.yaml (login:)", "In dibbla.yaml, change login.email.verify.subject and deploy."} {
		if !strings.Contains(errb.String(), w) {
			t.Errorf("stderr lacks %q:\n%s", w, errb.String())
		}
	}
}

func TestRunProfileUpdate_LoginResetIncludesMailTexts(t *testing.T) {
	ls := &loginServer{login: map[string]string{"title": "Acme", "email.verify.body": "Hi {link}", "email.reset.subject": "Locked"}, locked: []string{"email.reset.subject"}}
	srv := httptest.NewServer(ls.handler(t))
	defer srv.Close()
	var out, errb bytes.Buffer
	if code := runProfileUpdate(&out, &errb, srv.URL, "tok", "myapp", profileChange{loginReset: true}); code != 0 {
		t.Fatalf("code %d: %s", code, errb.String())
	}
	if want := map[string]string{"title": "", "email.verify.body": ""}; len(ls.bodies) != 1 || !reflect.DeepEqual(ls.bodies[0], want) {
		t.Errorf("server got %v, want %v", ls.bodies, want)
	}
	if !strings.Contains(out.String(), "Kept, because dibbla.yaml (login:) sets them: email.reset.subject") {
		t.Errorf("output:\n%s", out.String())
	}
}

func TestLoginWireBodyNestsTheMailTexts(t *testing.T) {
	got := apps.LoginWireBody(map[string]string{"title": "A", "email.reset.body": "x {link}"})
	want := map[string]any{"title": "A", "email": map[string]any{"reset": map[string]any{"body": "x {link}"}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v", got)
	}
}

// DIB-2125: --login-language sv reaches the API as language and reads back
// with its name.
func TestRunProfileUpdate_SetsTheLanguage(t *testing.T) {
	ls := &loginServer{login: map[string]string{}}
	srv := httptest.NewServer(ls.handler(t))
	defer srv.Close()
	var stdout, stderr bytes.Buffer
	change := profileChange{login: map[string]string{"language": "sv"}}
	if code := runProfileUpdate(&stdout, &stderr, srv.URL, "tok", "myapp", change); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	if len(ls.bodies) != 1 || !reflect.DeepEqual(ls.bodies[0], change.login) {
		t.Errorf("sent %v", ls.bodies)
	}
	if !strings.Contains(stdout.String(), "Language:   sv (Swedish)") {
		t.Errorf("stdout:\n%s", stdout.String())
	}
	found := false
	for _, f := range loginFlags {
		if f.flag == "login-language" && f.field == "language" {
			found = true
		}
	}
	if !found {
		t.Error("no --login-language flag")
	}
}
