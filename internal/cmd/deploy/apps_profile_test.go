package deploy

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dibbla-agents/dibbla-cli/internal/apps"
)

var pngHeader = []byte("\x89PNG\r\n\x1a\n" + "rest-of-picture")

func TestPrintAppsTable_NameColumnFallsBackToAlias(t *testing.T) {
	at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	var out bytes.Buffer
	printAppsTable(&out, []apps.Deployment{
		{Alias: "todo-b4687da9", DisplayName: "Att göra", URL: "https://todo.dibbla.com", Status: "running", DeployedAt: &at},
		{Alias: "crm", URL: "https://crm.dibbla.com", Status: "running"},
		{Alias: "long", DisplayName: strings.Repeat("x", 40), URL: "https://long.dibbla.com", Status: "running"},
	})
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if !strings.Contains(lines[0], "NAME") {
		t.Fatalf("header has no NAME column: %q", lines[0])
	}
	if !strings.Contains(lines[2], "Att göra") {
		t.Errorf("named app shows its name: %q", lines[2])
	}
	if fields := strings.Fields(lines[3]); len(fields) < 2 || fields[0] != "crm" || fields[1] != "crm" {
		t.Errorf("unnamed app shows its alias as NAME: %q", lines[3])
	}
	if !strings.Contains(lines[4], strings.Repeat("x", appsListNameWidth-1)+"…") {
		t.Errorf("long name is cut with …: %q", lines[4])
	}
	// Columns line up by characters, not bytes ("ö" is two bytes).
	runeIndex := func(line string) int { return len([]rune(line[:strings.Index(line, "https://")])) }
	if runeIndex(lines[2]) != runeIndex(lines[3]) || runeIndex(lines[3]) != runeIndex(lines[4]) {
		t.Errorf("URL column misaligned:\n%s", out.String())
	}
}

func TestReadIconFile_RefusesBeforeUpload(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, data []byte) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, data, 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	if _, err := apps.ReadIconFile(write("ok.png", pngHeader)); err != nil {
		t.Errorf("PNG refused: %v", err)
	}
	// A JPEG named .png is still a JPEG: the bytes decide.
	if _, err := apps.ReadIconFile(write("photo.png", []byte{0xFF, 0xD8, 0xFF, 0xE0, 0, 0})); err != nil {
		t.Errorf("JPEG refused: %v", err)
	}
	if _, err := apps.ReadIconFile(write("w.webp", []byte("RIFF\x00\x00\x00\x00WEBPVP8 "))); err != nil {
		t.Errorf("WebP refused: %v", err)
	}
	cases := map[string]struct {
		path string
		want string
	}{
		"svg":        {write("logo.svg", []byte(`<?xml version="1.0"?><svg xmlns="http://www.w3.org/2000/svg"></svg>`)), "SVG"},
		"svg as png": {write("logo.png", []byte(`<svg xmlns="http://www.w3.org/2000/svg"></svg>`)), "SVG"},
		"gif":        {write("a.gif", []byte("GIF89a....")), "not a PNG, JPEG or WebP"},
		"too large":  {write("big.png", append(pngHeader, make([]byte, apps.MaxIconBytes)...)), "at most 1 MB"},
		"empty":      {write("empty.png", nil), "empty"},
		"missing":    {filepath.Join(dir, "nope.png"), "no such file"},
		"directory":  {dir, "directory"},
	}
	for name, c := range cases {
		_, err := apps.ReadIconFile(c.path)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v, want it to mention %q", name, err, c.want)
		}
	}
}

// profileServer fakes the profile endpoints and records what was asked.
type profileServer struct {
	calls    []string
	lastName string
	lastIcon []byte
	locked   bool
}

func (ps *profileServer) handler(t *testing.T) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ps.calls = append(ps.calls, r.Method+" "+r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		if ps.locked && r.Method != http.MethodGet {
			code, field := "APP_NAME_SET_IN_MANIFEST", "name"
			if strings.HasSuffix(r.URL.Path, "/icon") {
				code, field = "APP_ICON_SET_IN_MANIFEST", "icon"
			}
			w.WriteHeader(http.StatusConflict)
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "error", "error": map[string]string{
				"code": code, "message": "The app " + field + " is set in dibbla.yaml (" + field + ":). Change it there and deploy, or remove " + field + ": from dibbla.yaml to change it here."}})
			return
		}
		switch r.Method + " " + r.URL.Path {
		case "PUT /api/deploy/deployments/myapp/profile/name":
			var body map[string]string
			_ = json.NewDecoder(r.Body).Decode(&body)
			ps.lastName = body["display_name"]
			_, _ = w.Write([]byte(`{"alias":"myapp","display_name":` + mustJSON(body["display_name"]) + `,"name_locked":false,"icon_locked":false}`))
		case "PUT /api/deploy/deployments/myapp/profile/icon":
			ps.lastIcon, _ = io.ReadAll(r.Body)
			_, _ = w.Write([]byte(`{"alias":"myapp","display_name":"","icon_url":"https://console.dibbla.com/api/deploy/public/app-icons/org/myapp/128.png?v=abc","name_locked":false,"icon_locked":false}`))
		case "DELETE /api/deploy/deployments/myapp/profile/icon":
			_, _ = w.Write([]byte(`{"alias":"myapp","display_name":"","name_locked":false,"icon_locked":false}`))
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
		}
	}
}

func mustJSON(s string) string { b, _ := json.Marshal(s); return string(b) }

func TestRunProfileUpdate_SetsAndRemoves(t *testing.T) {
	ps := &profileServer{}
	srv := httptest.NewServer(ps.handler(t))
	defer srv.Close()

	var stdout, stderr bytes.Buffer
	if code := runProfileUpdate(&stdout, &stderr, srv.URL, "tok", "myapp", profileChange{setName: true, name: "Att göra", icon: pngHeader}); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	if ps.lastName != "Att göra" || !bytes.Equal(ps.lastIcon, pngHeader) {
		t.Errorf("sent name %q, icon %d bytes", ps.lastName, len(ps.lastIcon))
	}
	if !strings.Contains(stdout.String(), "App name set: Att göra") || !strings.Contains(stdout.String(), "128.png?v=abc") {
		t.Errorf("output: %s", stdout.String())
	}

	stdout.Reset()
	if code := runProfileUpdate(&stdout, &stderr, srv.URL, "tok", "myapp", profileChange{setName: true, name: "", removeIcon: true}); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	if ps.lastName != "" {
		t.Errorf("--name \"\" must send an empty name, sent %q", ps.lastName)
	}
	if !strings.Contains(stdout.String(), "App name removed") || !strings.Contains(stdout.String(), "App icon removed") {
		t.Errorf("output: %s", stdout.String())
	}
	if got := ps.calls[len(ps.calls)-1]; got != "DELETE /api/deploy/deployments/myapp/profile/icon" {
		t.Errorf("last call %q", got)
	}
}

func TestRunProfileUpdate_LockedFieldSaysDibblaYamlAndFails(t *testing.T) {
	ps := &profileServer{locked: true}
	srv := httptest.NewServer(ps.handler(t))
	defer srv.Close()

	for _, change := range []profileChange{{setName: true, name: "X"}, {icon: pngHeader}, {removeIcon: true}} {
		var stdout, stderr bytes.Buffer
		code := runProfileUpdate(&stdout, &stderr, srv.URL, "tok", "myapp", change)
		if code == 0 {
			t.Fatalf("%+v: a locked field must fail", change)
		}
		if code != 6 {
			t.Errorf("%+v: exit %d, want 6 (conflict)", change, code)
		}
		if !strings.Contains(stderr.String(), "is set in dibbla.yaml") {
			t.Errorf("%+v: stderr %q", change, stderr.String())
		}
	}
	// A locked name stops before the icon is touched.
	ps.calls = nil
	var stdout, stderr bytes.Buffer
	runProfileUpdate(&stdout, &stderr, srv.URL, "tok", "myapp", profileChange{setName: true, name: "X", icon: pngHeader})
	if len(ps.calls) != 1 {
		t.Errorf("calls after a locked name: %v", ps.calls)
	}
}

func TestRunAppsGetCore_ShowsNameAndIcon(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/deploy/deployments/myapp":
			_, _ = w.Write([]byte(`{"id":"dep_1","alias":"myapp","display_name":"Att göra","icon_url":"https://console.dibbla.com/i/128.png?v=1","url":"https://myapp.dibbla.com","status":"running","updated_at":"2026-08-20T10:00:00Z"}`))
		case "/api/deploy/deployments/myapp/profile":
			_, _ = w.Write([]byte(`{"alias":"myapp","display_name":"Att göra","display_name_source":"manifest","name_locked":true,"icon_url":"https://console.dibbla.com/i/128.png?v=1","icon_locked":false}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	var stdout, stderr bytes.Buffer
	if code := runAppsGetCore(&stdout, &stderr, srv.URL, "tok", "myapp", scanOutput{}, false); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	out := stdout.String()
	for _, want := range []string{"Name:     Att göra (set in dibbla.yaml)", "Icon:     https://console.dibbla.com/i/128.png?v=1\n"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}

func TestRunAppsGetCore_NoNameNoIcon(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/deploy/deployments/myapp" {
			http.NotFound(w, r) // an older server without the profile endpoint
			return
		}
		_, _ = w.Write([]byte(`{"id":"dep_1","alias":"myapp","url":"https://myapp.dibbla.com","status":"running","updated_at":"2026-08-20T10:00:00Z"}`))
	}))
	defer srv.Close()
	var stdout, stderr bytes.Buffer
	if code := runAppsGetCore(&stdout, &stderr, srv.URL, "tok", "myapp", scanOutput{}, false); code != 0 {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(stdout.String(), "Name:     - (none; shown by its alias)") || !strings.Contains(stdout.String(), "Icon:     - (none)") {
		t.Errorf("output:\n%s", stdout.String())
	}
}
