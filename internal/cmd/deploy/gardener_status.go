package deploy

import (
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"time"

	"github.com/dibbla-agents/dibbla-cli/internal/apps"
)

// Status is an explicit read, also in CI. Never prompt, launch a browser
// or try a write. The API owns the quote and where to confirm it.
func printGardener(w io.Writer, g apps.GardenerStatus, enabled bool) {
	state := "off"
	switch {
	case g.Status == "ending":
		state = "on until the paid period ends (renewal off)"
		if t, err := time.Parse(time.RFC3339, g.ActiveUntil); err == nil {
			if loc, err := time.LoadLocation("Europe/Stockholm"); err == nil {
				state = "on through " + t.In(loc).Format("2 Jan 2006") + " (renewal off)"
			}
		}
	case enabled || g.Status == "on":
		state = "on"
	}
	fmt.Fprintf(w, "   Gardener:   %s\n", state)
	if g.Service != "" {
		fmt.Fprintf(w, "   %s\n", g.Service)
	}
	if g.Description != "" {
		fmt.Fprintf(w, "   %s\n", g.Description)
	}
	if g.InferenceIncluded {
		fmt.Fprintln(w, "   All AI inference is included.")
	}
	switch g.Offer {
	case "included":
		fmt.Fprintln(w, "   Included at no extra cost.")
	case "available":
		if g.PriceLine == "" {
			return
		}
		fmt.Fprintf(w, "   %s\n", g.PriceLine)
	case "unavailable":
		fmt.Fprintln(w, "   Pricing is currently unavailable.")
		return
	default:
		return
	}
	if state == "on" || (g.Status != "off" && g.Status != "ending") {
		return
	}
	u, err := url.Parse(g.ConfirmURL)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
		return
	}
	fmt.Fprintf(w, "   An owner or admin can confirm in Dibbla: %s\n", g.ConfirmURL)
}

// Old servers only supplied code and message. Only a verified app-off
// refusal can add a confirmation link. Never interpret a plain 404 as one.
func maintenanceStatusError(stdout, stderr io.Writer, alias string, raw []byte, err error, jsonOut bool) int {
	e, ok := err.(*apps.StatusError)
	if !ok || e.Status != 404 || e.Code != "MAINTENANCE_AGENT_NOT_FOUND" {
		return reportAppError(stderr, "maintenance status", alias, err)
	}
	var doc struct {
		Error struct {
			Reason   string               `json:"reason"`
			Gardener *apps.GardenerStatus `json:"gardener"`
			Offer    string               `json:"offer"`
			Price    string               `json:"upgrade_price"`
			Link     string               `json:"confirm_url"`
		} `json:"error"`
	}
	if json.Unmarshal(raw, &doc) != nil || doc.Error.Gardener == nil || doc.Error.Reason == "" {
		return reportAppError(stderr, "maintenance status", alias, err)
	}
	if jsonOut {
		fmt.Fprintln(stdout, string(raw))
		return e.ExitCode()
	}
	code := reportAppError(stderr, "maintenance status", alias, err)
	if doc.Error.Reason == "app_off" {
		g := doc.Error.Gardener
		g.Status, g.Offer, g.PriceLine, g.ConfirmURL = "off", doc.Error.Offer, doc.Error.Price, doc.Error.Link
		printGardener(stderr, *g, false)
	}
	return code
}
