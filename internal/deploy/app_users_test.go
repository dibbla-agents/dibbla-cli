package deploy

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// DIB-2153: --app-type and --app-users travel as app_type and app_users,
// and only when given, so an older deploy's form stays as it was.
func TestRun_AppTypeAndAppUsersTravelOnlyWhenGiven(t *testing.T) {
	for _, c := range []struct {
		name                string
		opts                Options
		wantType, wantUsers string
	}{
		{"both", Options{AppType: "external", AppUsers: "anyone_who_signs_in"}, "external", "anyone_who_signs_in"},
		{"users alone", Options{AppUsers: "teams_and_people"}, "", "teams_and_people"},
		{"neither", Options{RequireLogin: true, AccessPolicy: "invite_only"}, "", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			_ = os.WriteFile(filepath.Join(dir, "Dockerfile"), []byte("FROM scratch\n"), 0o644)
			var gotType, gotUsers string
			var hasType, hasUsers bool
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_ = r.ParseMultipartForm(50 << 20)
				_, hasType = r.MultipartForm.Value["app_type"]
				_, hasUsers = r.MultipartForm.Value["app_users"]
				gotType, gotUsers = r.FormValue("app_type"), r.FormValue("app_users")
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusCreated)
				_, _ = w.Write([]byte(`{"status":"success","deployment":{"id":"x","alias":"x","url":"x","status":"running","created_at":"2024-01-01T00:00:00Z","deployed_at":"2024-01-01T00:00:00Z"}}`))
			}))
			defer srv.Close()
			opts := c.opts
			opts.APIURL, opts.APIToken, opts.Path, opts.Alias = srv.URL, "tok", dir, "x"
			if _, err := Run(opts, nil); err != nil {
				t.Fatalf("run: %v", err)
			}
			if gotType != c.wantType || gotUsers != c.wantUsers {
				t.Errorf("app_type=%q app_users=%q, want %q %q", gotType, gotUsers, c.wantType, c.wantUsers)
			}
			if hasType != (c.wantType != "") || hasUsers != (c.wantUsers != "") {
				t.Errorf("field sent when not given: app_type=%v app_users=%v", hasType, hasUsers)
			}
		})
	}
}
