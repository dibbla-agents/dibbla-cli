package gardenertips

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/dibbla-agents/dibbla-cli/internal/apps"
	"github.com/dibbla-agents/dibbla-cli/internal/cfgdir"
)

func findingPage(at time.Time) apps.SecurityFindingsView {
	return apps.SecurityFindingsView{
		Alias: "shop", Status: "completed", Running: true, ScanID: "scan",
		DeploymentID: "rev", RunningDeploymentID: "rev", CompletedAt: &at,
		Total: 1, Findings: []apps.AgentFinding{{
			Kind: "vulnerability", ID: "advisory", Package: "lib", Version: "1.0.0",
			FixState: "fixed", FixedIn: "2.0.0",
		}},
	}
}

func TestOnlyCurrentUpdates(t *testing.T) {
	now := time.Now()
	good := findingPage(now)
	if !relevant("shop", &good, now) {
		t.Fatal("expected an update")
	}
	for name, edit := range map[string]func(*apps.SecurityFindingsView){
		"wrong app":    func(p *apps.SecurityFindingsView) { p.Alias = "other" },
		"missing scan": func(p *apps.SecurityFindingsView) { p.ScanID = "" },
		"partial":      func(p *apps.SecurityFindingsView) { p.Status = "partial" },
		"errors":       func(p *apps.SecurityFindingsView) { p.Errors = []string{"scanner failed"} },
		"old revision": func(p *apps.SecurityFindingsView) { p.Running = false },
		"new rollout":  func(p *apps.SecurityFindingsView) { p.RunningDeploymentID = "next" },
		"stale":        func(p *apps.SecurityFindingsView) { *p.CompletedAt = now.Add(-48 * time.Hour) },
		"undated":      func(p *apps.SecurityFindingsView) { p.CompletedAt = nil },
		"future":       func(p *apps.SecurityFindingsView) { *p.CompletedAt = now.Add(time.Second) },
		"secret":       func(p *apps.SecurityFindingsView) { p.Findings[0].Kind = "secret" },
		"no update":    func(p *apps.SecurityFindingsView) { p.Findings[0].FixedIn = "" },
		"same version": func(p *apps.SecurityFindingsView) { p.Findings[0].FixedIn = "1.0.0" },
		"unknown":      func(p *apps.SecurityFindingsView) { p.Findings[0].FixState = "unknown" },
		"empty page":   func(p *apps.SecurityFindingsView) { p.Findings = nil },
	} {
		p := findingPage(now)
		edit(&p)
		if relevant("shop", &p, now) {
			t.Errorf("would show a tip for %s", name)
		}
	}
}

const off = `{"alias":"shop","settings":{"enabled":false},"gardener":{"offer":"available","status":"off","price_line":"€30 per app per month, VAT included"}}`

func TestOnlyConfirmedPriceWhenOff(t *testing.T) {
	for _, line := range []string{"€30 per app per month, VAT included", "300 kr per app per month, VAT included", "$30 per app per month"} {
		var s statusView
		raw := strings.Replace(off, "€30 per app per month, VAT included", line, 1)
		if err := json.Unmarshal([]byte(raw), &s); err != nil || s.price("shop") != line {
			t.Errorf("missing price %q", line)
		}
	}
	for _, raw := range []string{
		`{"alias":"shop","settings":{"enabled":false}}`,
		strings.Replace(off, "shop", "other", 1),
		strings.Replace(off, "false", "true", 1),
		strings.Replace(off, "false", "null", 1),
		strings.Replace(off, "off\"", "on\"", 1),
		strings.Replace(off, "off\"", "ending\"", 1),
		strings.Replace(off, `"off"`, `"off","active_until":"2050-06-01T00:00:00Z"`, 1),
		strings.Replace(off, "available", "unavailable", 1),
		strings.Replace(off, "available", "included", 1),
		strings.Replace(off, "price_line", "total_after_line", 1),
		strings.Replace(off, "month", "year", 1),
		strings.Replace(off, "€30", "unknown", 1),
		strings.Replace(off, "€30", "€0", 1),
		strings.Replace(off, "€", `\n€`, 1),
	} {
		var s statusView
		if err := json.Unmarshal([]byte(raw), &s); err != nil {
			t.Fatal(err)
		}
		if price := s.price("shop"); price != "" {
			t.Errorf("unexpected price %q for %s", price, raw)
		}
	}
}

func TestSharedAcrossCommandsPagesAndTokens(t *testing.T) {
	t.Cleanup(cfgdir.SetForTest(t.TempDir()))
	p := findingPage(time.Now().Add(-time.Hour))
	card := &apps.Deployment{Alias: "shop", Status: apps.DeploymentStatusRunning, Security: &apps.Security{Scan: &apps.SecurityScan{
		DeploymentID: "rev", Status: "completed", CompletedAt: p.CompletedAt, Vulnerabilities: apps.SecuritySeverityCounts{High: 1, Total: 1},
	}}}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/auth/v1/tokens/validate":
			if r.Method != "POST" {
				t.Errorf("wrong method %s", r.Method)
			}
			user := "alice"
			if r.Header.Get("Authorization") == "Bearer bob" {
				user = "bob"
			}
			fmt.Fprintf(w, `{"user_id":%q,"organization_id":"org"}`, user)
		case "/api/deploy/deployments/shop/security-scan/findings":
			if r.Method != "GET" || r.URL.Query().Get("fixable_only") != "true" || r.URL.Query().Get("kind") != "vulnerability" {
				t.Errorf("unexpected findings request %s %s", r.Method, r.URL)
			}
			json.NewEncoder(w).Encode(p)
		case "/api/deploy/deployments/shop/maintenance-agent":
			if r.Method != "GET" {
				t.Errorf("wrong method %s", r.Method)
			}
			fmt.Fprint(w, off)
		default:
			t.Errorf("unexpected request %s", r.URL)
			http.NotFound(w, r)
		}
	}))
	defer s.Close()
	var out bytes.Buffer
	card.Security.Scan.DeploymentID = "old"
	PrepareCard(s.URL, "alice", "shop", card).Print(&out)
	card.Security.Scan.DeploymentID = "rev"
	earlier := p.CompletedAt.Add(-time.Hour)
	card.Security.Scan.CompletedAt = &earlier
	PrepareCard(s.URL, "alice", "shop", card).Print(&out)
	if out.Len() != 0 {
		t.Fatal("mismatched scan got tip")
	}
	card.Security.Scan.CompletedAt = p.CompletedAt
	PrepareCard(s.URL, "alice", "shop", card).Print(&out)
	first := out.String()
	if strings.Count(first, "\n") != 1 || !strings.Contains(first, "€30 per app per month, VAT included") || !strings.Contains(first, "--no-gardener-tips") {
		t.Fatalf("unexpected notice %q", first)
	}
	second := findingPage(*p.CompletedAt)
	second.Offset, second.Total = 1, 2
	AfterFindings(&out, s.URL, "new-token", "shop", &second)
	if out.String() != first {
		t.Fatal("second notice")
	}
	if !Disable(s.URL, "alice") {
		t.Fatal("opt-out failed")
	}
	AfterFindings(&out, s.URL, "bob", "shop", &p)
	PrepareCard(s.URL, "bob", "shop", card).Print(&out)
	if out.String() != first+first {
		t.Fatal("other person did not get exactly one notice")
	}
}

func TestReadFailureAndDeadline(t *testing.T) {
	t.Cleanup(cfgdir.SetForTest(t.TempDir()))
	p := findingPage(time.Now())
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/auth/v1/tokens/validate" {
			fmt.Fprint(w, `{"user_id":"alice","organization_id":"org"}`)
			return
		}
		switch r.Header.Get("Authorization") {
		case "Bearer slow":
			<-r.Context().Done()
		case "Bearer error":
			http.Error(w, off, 503)
		case "Bearer bad":
			fmt.Fprint(w, off+"truncated")
		case "Bearer ok":
			// A successful price lookup can exceed the old 250 ms budget.
			time.Sleep(350 * time.Millisecond)
			fmt.Fprint(w, off)
		}
	}))
	defer s.Close()
	var out bytes.Buffer
	start := time.Now()
	for _, token := range []string{"error", "bad", "slow"} {
		AfterFindings(&out, s.URL, token, "shop", &p)
	}
	if out.Len() != 0 || time.Since(start) > 1200*time.Millisecond {
		t.Fatal("failed lookup printed a tip or delayed the command")
	}
	AfterFindings(&out, s.URL, "ok", "shop", &p)
	if out.Len() == 0 {
		t.Fatal("valid delayed price missing after failed reads")
	}
}
