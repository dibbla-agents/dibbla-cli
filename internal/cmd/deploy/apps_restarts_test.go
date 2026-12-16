package deploy

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// DIB-3312: a service OOM-killed once and recovered shows its restart counts
// and the command that raises the memory limit.
func TestRunAppsGetCore_RestartsAndOutOfMemory(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/deploy/deployments/shop" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"id":"dep_1","alias":"shop","url":"https://shop.dibbla.com","status":"running",
			"created_at":"2026-08-01T10:00:00Z","updated_at":"2026-08-20T10:00:00Z",
			"services":[
				{"name":"web","replicas":1,"ready_replicas":1,"status":"running",
				 "restarts":{"last_24h":1,"last_7d":1,
				   "last":{"service":"web","at":"2026-08-20T09:00:00Z","reason":"OOMKilled","exit_code":137,"oom_killed":true},
				   "last_oom":{"service":"web","at":"2026-08-20T09:00:00Z","reason":"OOMKilled","exit_code":137,"oom_killed":true},
				   "memory_limit_bytes":268435456,"memory_peak_24h_bytes":252706816}},
				{"name":"worker","replicas":1,"ready_replicas":1,"status":"running",
				 "restarts":{"last_24h":0,"last_7d":0}}
			]
		}`))
	}))
	defer srv.Close()

	var stdout, stderr bytes.Buffer
	if code := runAppsGetCore(&stdout, &stderr, srv.URL, "tok", "shop", scanOutput{}, false); code != 0 {
		t.Fatalf("exit %d (stderr=%q)", code, stderr.String())
	}
	out := stdout.String()
	for _, want := range []string{
		"restarts: 1 in 24 h, 1 in 7 days; last", "out of memory (OOMKilled)",
		"restarts: none in the last 7 days",
		"Out of memory: Service web was killed for exceeding its memory limit",
		"Memory limit 256Mi, highest use in the last 24 h 241Mi.",
		"Raise it: dibbla apps update shop --service web --memory-limit 512Mi",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in output:\n%s", want, out)
		}
	}
}
