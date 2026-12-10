// Package scope says where the CLI is looking: which organization, which
// context and which server a command acted in, and where each came from.
//
// The API answers "not found" for an app in another organization on purpose
// (no existence leak across orgs). From the CLI that makes a wrong org or a
// wrong context look exactly like a missing app, and a coding agent will draw
// that conclusion unless the output says where it looked (DIB-3113). Every
// human-facing "app not found" and the apps list therefore name the scope and
// point at the other places the app may be, through this one package rather
// than copied text.
//
// Machine output (--json, --quiet) never carries any of this.
package scope

import (
	"fmt"
	"io"
	"strings"

	"github.com/dibbla-agents/dibbla-cli/internal/config"
)

// Current returns the configuration a command acted with. Indirected so tests
// do not read the developer's keyring or contexts.
var Current = config.Load

// DefaultOrg is how an unselected organization is named: no X-Org-ID is sent
// and the API acts in the account's default organization.
const DefaultOrg = "your account's default organization"

// OrgLabel names the organization the way the user recognises it: the name
// recorded when it was pinned, else the id, else the account default.
func OrgLabel(cfg *config.Config) string {
	switch {
	case cfg == nil || cfg.OrgID == "":
		return DefaultOrg
	case cfg.OrgName != "":
		return cfg.OrgName
	default:
		return "organization " + cfg.OrgID
	}
}

// Where is the organization followed by the context, the server and any
// override in play, e.g.
//
//	Fernwood Labs (context prod, https://api.dibbla.com)
//	organization org_123 (context prod, https://api.dibbla.com; org from --org)
func Where(cfg *config.Config) string {
	return OrgLabel(cfg) + " (" + strings.Join(details(cfg), "; ") + ")"
}

func details(cfg *config.Config) []string {
	if cfg == nil {
		return []string{config.DefaultAPIURL}
	}
	place := cfg.APIURL
	if cfg.Context != "" {
		place = "context " + cfg.Context + ", " + cfg.APIURL
	}
	out := []string{place}
	if notes := sources(cfg); len(notes) > 0 {
		out = append(out, strings.Join(notes, ", "))
	}
	return out
}

// sources lists the overrides that decided the scope. The ordinary case — the
// selected context and the org pinned on it — says nothing, because that is
// what `dibbla context use` and `dibbla org use` set and the user expects.
func sources(cfg *config.Config) []string {
	var out []string
	if cfg.EnvToken {
		out = append(out, "token from DIBBLA_API_TOKEN")
	}
	switch cfg.ContextSource {
	case config.ContextFromFlag, config.ContextFromEnv:
		out = append(out, "context from "+cfg.ContextSource)
	}
	switch cfg.OrgSource {
	case config.OrgFromFlag, config.OrgFromEnv:
		out = append(out, "org from "+cfg.OrgSource)
	}
	return out
}

// ElsewhereCommands are the three commands that find an app outside the
// current scope. --org takes an id; `dibbla org list` shows them.
const ElsewhereCommands = "dibbla org list · dibbla apps list --org <id> · dibbla context list"

// ListHeader is the line above the apps table.
func ListHeader(cfg *config.Config) string {
	return "Showing apps in " + Where(cfg) + "."
}

// EmptyList replaces the old "No applications deployed yet.", which read as
// "you have no apps" when the user was simply looking in the wrong place.
func EmptyList(cfg *config.Config) string {
	return "No applications in " + OrgLabel(cfg) + " yet."
}

// WriteListFooter prints the pointer to other organizations and contexts
// under the apps table (and under an empty list).
func WriteListFooter(w io.Writer) {
	fmt.Fprintln(w, "Not finding the app you're looking for? It may be in another organization or context:")
	fmt.Fprintln(w, "  "+ElsewhereCommands)
}

// WriteAppNotFoundHint prints the hint for an app alias the server did not
// find. It replaces "run 'dibbla apps list'", which sent the reader back to
// the same organization that had just answered "not found".
func WriteAppNotFoundHint(w io.Writer) {
	writeNotFoundHint(w, Current(), "the app")
}

// WriteOperationNotFoundHint is the same hint for a deployment operation id,
// which also belongs to one organization on one server.
func WriteOperationNotFoundHint(w io.Writer) {
	writeNotFoundHint(w, Current(), "the operation")
}

func writeNotFoundHint(w io.Writer, cfg *config.Config, what string) {
	fmt.Fprintf(w, "  hint: looked in %s.\n", Where(cfg))
	fmt.Fprintf(w, "        %s may be in another organization (one you were just invited to, for example) or context:\n", capitalize(what))
	fmt.Fprintln(w, "        "+ElsewhereCommands)
}

func capitalize(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
