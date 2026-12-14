package gardenertips

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/dibbla-agents/dibbla-cli/internal/apps"
)

// The nightly rematch refreshes completed_at. Allow a missed sweep, but
// never advertise an update on the strength of an old or undated result.
func current(status string, completed *time.Time, errs []string, now time.Time) bool {
	return status == "completed" && len(errs) == 0 && completed != nil &&
		!completed.After(now) && now.Sub(*completed) < 48*time.Hour
}

func relevant(alias string, page *apps.SecurityFindingsView, now time.Time) bool {
	if page.Alias != alias || page.ScanID == "" || !page.Running || page.DeploymentID == "" ||
		page.DeploymentID != page.RunningDeploymentID || !current(page.Status, page.CompletedAt, page.Errors, now) {
		return false
	}
	for _, f := range page.Findings {
		if f.Kind == "vulnerability" && f.ID != "" && f.Package != "" && f.Version != "" &&
			f.FixState == "fixed" && strings.TrimSpace(f.FixedIn) != "" && f.FixedIn != f.Version {
			return true
		}
	}
	return false
}

// Only the affirmative, priced offer is usable. A legacy fallback amount,
// missing settings, or a paid app still running out its term is never enough.
type statusView struct {
	Alias    string `json:"alias"`
	Settings struct {
		Enabled *bool `json:"enabled"`
	} `json:"settings"`
	Gardener struct {
		Offer       string     `json:"offer"`
		Status      string     `json:"status"`
		ActiveUntil *time.Time `json:"active_until"`
		PriceLine   string     `json:"price_line"`
	} `json:"gardener"`
}

// Match only the single-line monthly amounts the service displays. Preserve
// its exact currency, amount and VAT wording.
var monthlyPrice = regexp.MustCompile(`^(?:[0-9][0-9,\x{a0}]* kr|[€$][0-9][0-9,.]*) per app per month(?:, VAT included)?$`)

func (s statusView) price(alias string) string {
	g := s.Gardener
	if s.Alias != alias || s.Settings.Enabled == nil || *s.Settings.Enabled ||
		g.Offer != "available" || g.Status != "off" || g.ActiveUntil != nil ||
		!monthlyPrice.MatchString(g.PriceLine) || !strings.ContainsAny(g.PriceLine, "123456789") {
		return ""
	}
	return g.PriceLine
}

// These ancillary reads share one short deadline instead of the ordinary
// command's request timeouts. Never follow redirects or print API errors.
type client struct {
	server, token string
}

func (c client) read(ctx context.Context, method, path string, out any) bool {
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(c.server, "/")+path, nil)
	if err != nil {
		return false
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/json")
	resp, err := http.DefaultTransport.RoundTrip(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return false
	}
	const limit = 1 << 20
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	return err == nil && len(data) <= limit && json.Unmarshal(data, out) == nil
}

func (c client) profile(ctx context.Context) (profile, bool) {
	var who struct {
		User       string `json:"user_id"`
		Org        string `json:"organization_id"`
		Deployment string `json:"deployment"`
	}
	if !c.read(ctx, http.MethodPost, "/api/auth/v1/tokens/validate", &who) ||
		who.User == "" || who.Org == "" || who.Deployment != "" {
		return profile{}, false
	}
	return forUser(c.server, who.User, who.Org), true
}

// Disable is an explicit preference change, independent of the app, scan,
// and offer. It does not change the app's maintenance settings.
func Disable(server, token string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	p, ok := (client{server, token}).profile(ctx)
	return ok && p.disable() == nil
}

// AfterCard checks the summary first. A tally alone cannot show whether
// a package update exists, so verify it against the same running scan.
func AfterCard(w io.Writer, server, token, alias string, dep *apps.Deployment) {
	if dep.Alias != alias || dep.Status != apps.DeploymentStatusRunning ||
		dep.Security == nil || dep.Security.Scan == nil ||
		(dep.Security.Maintenance != nil && dep.Security.Maintenance.Enabled) {
		return
	}
	scan := dep.Security.Scan
	if scan.DeploymentID == "" || scan.Vulnerabilities.Total <= 0 ||
		!current(scan.Status, scan.CompletedAt, scan.Errors, time.Now()) {
		return
	}
	client{server, token}.show(w, alias, scan)
}

// AfterFindings considers only the page (or --all result) just printed.
func AfterFindings(w io.Writer, server, token, alias string, page *apps.SecurityFindingsView) {
	if relevant(alias, page, time.Now()) {
		client{server, token}.show(w, alias, nil)
	}
}

func (c client) show(w io.Writer, alias string, scan *apps.SecurityScan) {
	ctx, cancel := context.WithTimeout(context.Background(), 250*time.Millisecond)
	defer cancel()
	p, ok := c.profile(ctx)
	if !ok || !p.due(alias, time.Now()) {
		return
	}
	base := "/api/deploy/deployments/" + alias
	if scan != nil {
		var page apps.SecurityFindingsView
		if !c.read(ctx, http.MethodGet, base+"/security-scan/findings?kind=vulnerability&fixable_only=true&limit=50", &page) ||
			!relevant(alias, &page, time.Now()) || page.DeploymentID != scan.DeploymentID ||
			!page.CompletedAt.Equal(*scan.CompletedAt) {
			return
		}
	}
	var status statusView
	if !c.read(ctx, http.MethodGet, base+"/maintenance-agent", &status) {
		return
	}
	if price := status.price(alias); price != "" && ctx.Err() == nil && p.claim(alias, time.Now()) {
		fmt.Fprintf(w, "Gardener can suggest a package update (%s). Stop tips with --no-gardener-tips.\n", price)
	}
}
