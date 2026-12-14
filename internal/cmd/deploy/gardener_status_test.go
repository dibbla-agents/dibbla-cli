package deploy

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestMaintenanceStatusGardener(t *testing.T) {
	const link = "https://app.dibbla.com/apps/myapp?turn_on=gardener"
	const line = "€30 per app per month, VAT included"
	t.Setenv("CI", "1")
	for _, tc := range []struct {
		name, status, offer string
		want, omit          []string
	}{
		{"off", "off", "available", []string{"Gardener:   off", line, "owner or admin", link}, nil},
		{"on", "on", "available", []string{"Gardener:   on", line}, []string{link}},
		{"ending", "ending", "available", []string{"on through 10 Jan 2027 (renewal off)", link}, nil},
		{"included", "off", "included", []string{"Included at no extra cost", link}, []string{line}},
		{"unavailable", "off", "unavailable", []string{"Pricing is currently unavailable"}, []string{line, link}},
		{"old offer", "off", "", []string{"Gardener:   off"}, []string{line, link}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc := maintenanceStatusDoc()
			doc["settings"].(map[string]any)["enabled"] = tc.status != "off"
			doc["gardener"] = map[string]any{"service": "Maintenance and Support (AI)", "description": "Gardener checks this app.", "inference_included": true,
				"status": tc.status, "offer": tc.offer, "price_line": line, "confirm_url": link, "active_until": "2027-01-09T23:30:00Z", "future_field": true}
			api := newFakeChecksAPI(t, map[string]http.HandlerFunc{
				"GET /api/deploy/deployments/myapp/maintenance-agent": func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, 200, doc) },
			})
			var out, errs bytes.Buffer
			if code := runAppsMaintenanceStatusCore(&out, &errs, api.url(), "tok", "myapp", false); code != 0 || errs.Len() != 0 {
				t.Fatalf("%d: %s", code, errs.String())
			}
			for _, w := range append(tc.want, "Maintenance and Support (AI)", "Gardener checks this app.", "All AI inference is included.") {
				if !strings.Contains(out.String(), w) {
					t.Errorf("missing %q in %s", w, out.String())
				}
			}
			for _, w := range tc.omit {
				if strings.Contains(out.String(), w) {
					t.Errorf("unexpected %q in %s", w, out.String())
				}
			}
			out.Reset()
			if code := runAppsMaintenanceStatusCore(&out, &errs, api.url(), "tok", "myapp", true); code != 0 || !json.Valid(out.Bytes()) || !strings.Contains(out.String(), `"future_field":true`) || errs.Len() != 0 {
				t.Fatalf("json %d: %s %s", code, out.String(), errs.String())
			}
		})
	}
}

func TestMaintenanceStatusGardenerRefusal(t *testing.T) {
	for _, tc := range []struct {
		code         string
		status, exit int
		show         bool
	}{
		{"MAINTENANCE_AGENT_NOT_FOUND", 404, 4, true}, {"NOT_FOUND", 404, 4, false}, {"FORBIDDEN", 403, 3, false}, {"MAINTENANCE_AGENT_UNAVAILABLE", 503, 1, false},
	} {
		api := newFakeChecksAPI(t, map[string]http.HandlerFunc{
			"GET /api/deploy/deployments/myapp/maintenance-agent": func(w http.ResponseWriter, _ *http.Request) {
				writeJSON(w, tc.status, map[string]any{"error": map[string]any{"code": tc.code, "message": "unavailable", "reason": "app_off", "offer": "available", "gardener": map[string]any{"description": "Gardener checks this app."}, "upgrade_price": "300 kr per app per month, VAT included", "confirm_url": "https://app.dibbla.com/apps/myapp?turn_on=gardener"}})
			},
		})
		var out, errs bytes.Buffer
		if code := runAppsMaintenanceStatusCore(&out, &errs, api.url(), "tok", "myapp", false); code != tc.exit || out.Len() != 0 {
			t.Fatalf("%s exit %d: %s", tc.code, code, errs.String())
		}
		for _, w := range []string{"Gardener checks", "300 kr", "turn_on=gardener"} {
			if strings.Contains(errs.String(), w) != tc.show {
				t.Errorf("%s unexpected output %s", tc.code, errs.String())
			}
		}
		if tc.show {
			errs.Reset()
			if code := runAppsMaintenanceStatusCore(&out, &errs, api.url(), "tok", "myapp", true); code != 4 || !json.Valid(out.Bytes()) || errs.Len() != 0 {
				t.Fatalf("json %d: %s %s", code, out.String(), errs.String())
			}
		}
	}
}
