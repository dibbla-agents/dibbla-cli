// Package render renders dibbla deploy progress to the terminal. The
// server streams NDJSON DeployEvent values and the CLI picks one of four
// renderers (TTY, log, quiet, JSON) based on flags and stdout type. The
// design language is documented in the design handoff bundle (Anthropic
// Design — "Dibbla TUI" project, cli-output.jsx, deploy variants 4a–4d).
package render

import (
	"fmt"
	"io"
	"strings"
	"time"
)

// DeployEvent mirrors the server's discriminated-union event line. Field
// names and types must stay in sync with
// app-hosting-service/deploy-api/internal/handler/deployments/events.go —
// when a field is added there it should be added here too.
type DeployEvent struct {
	Type string    `json:"type"`
	Ts   time.Time `json:"ts"`

	Step      string `json:"step,omitempty"`
	StepIndex int    `json:"step_index,omitempty"`
	StepCount int    `json:"step_count,omitempty"`
	State     string `json:"state,omitempty"`
	Name      string `json:"name,omitempty"`
	Cached    bool   `json:"cached,omitempty"`
	ElapsedMs int64  `json:"elapsed_ms,omitempty"`
	Source    string `json:"source,omitempty"`

	Log string `json:"log,omitempty"`

	Result *DeployResult `json:"result,omitempty"`
	Error  *DeployError  `json:"error,omitempty"`
}

// DeployResult is the success payload. We keep only the fields the
// renderers actually use — extra fields the server may add are ignored on
// decode (json.Unmarshal default).
type DeployResult struct {
	Warnings []string `json:"warnings,omitempty"`
	// AccessChanges are the App users settings the deploy changed on a
	// running app, dibbla.yaml's auth winning over the console (DIB-2165).
	// Each one's Text is in Warnings too; Notices labels it "access".
	AccessChanges []AccessChange   `json:"access_changes,omitempty"`
	Status        string           `json:"status"`
	Deployment    ResultDeployment `json:"deployment"`
	VCSCommit     string           `json:"vcs_commit,omitempty"`
	// SupportNotice is set when the manifest's support: block overrode a
	// live console-set support setting (P-0024 Part J) — rendered so the
	// console switch never appears to have silently stopped working.
	SupportNotice string `json:"support_notice,omitempty"`
	// ChecksNotice is set when the deploy is live but Application Checks
	// could not be promoted onto the new revision (SLC-0129). The server
	// used to report this as a failed deploy; it is a notice on a success.
	ChecksNotice string `json:"checks_notice,omitempty"`
	// RemovedServices names the services this deploy stopped because they
	// are no longer in dibbla.yaml; ServicesNotice is the server's sentence
	// for it, including the volumes it kept (DIB-1617).
	RemovedServices []string `json:"removed_services,omitempty"`
	ServicesNotice  string   `json:"services_notice,omitempty"`
	// VCSError and VCSFiltered have been on the server's success response
	// since P-0021, but had no field here — so the CLI silently dropped a
	// failed version-control commit and the list of paths excluded from it.
	VCSError    string   `json:"vcs_error,omitempty"`
	VCSFiltered []string `json:"vcs_filtered,omitempty"`
	// EnvWarnings are the server's sentences about dibbla.yaml environment:
	// entries that look like secrets (DIB-1339): a person's deploy goes ahead
	// and is told, an agent's is refused. Each names a variable and a reason,
	// never a value. The server has sent them since DIB-1339; without this
	// field the CLI dropped them, and the deploy looked clean.
	EnvWarnings []string `json:"env_warnings,omitempty"`
	// MCPPublished names the tool servers this deploy published as MCPs of
	// their own (`mcp:` on a service, DIB-1222). Drawn with the command that
	// connects a client, so the deploy output is where the address is found.
	MCPPublished []string `json:"mcp_published,omitempty"`
	// MCPNotice is set when an `mcp:` line could not be published: the name
	// belongs to another app, or the workflow engine could not be reached.
	// The app is live; like the other notices it is a caveat on a success.
	MCPNotice string `json:"mcp_notice,omitempty"`
	// MCPWithdrawn names the tool servers this deploy stopped publishing:
	// their `mcp:` line left the manifest (DIB-1225).
	MCPWithdrawn []string `json:"mcp_withdrawn,omitempty"`
	// ConnectorSkills names the skills from skills/ that the app's
	// Connectors now carry on their Connector MCP address (DIB-3293).
	ConnectorSkills []string `json:"connector_skills,omitempty"`
	// MCPAddresses maps a published server to its MCP address, filled in by
	// the CLI from the installation it is signed in to; the server only
	// sends names. Absent when the address cannot be derived.
	MCPAddresses map[string]string `json:"-"`
}

type ResultDeployment struct {
	ID       string        `json:"id"`
	Alias    string        `json:"alias"`
	URL      string        `json:"url"`
	Status   string        `json:"status"`
	Services []ServiceView `json:"services,omitempty"`
	// CommitSHA is the version the app now runs, also when the deploy changed
	// no code and VCSCommit is empty.
	CommitSHA string `json:"commit_sha,omitempty"`
}

// ServiceView is the per-service entry the renderers display. Mirrors the
// server-side models.DeploymentServiceView.
type ServiceView struct {
	Name          string       `json:"name"`
	Image         string       `json:"image,omitempty"`
	Port          *int         `json:"port,omitempty"`
	Replicas      int          `json:"replicas"`
	ReadyReplicas int          `json:"ready_replicas"`
	IsPublic      bool         `json:"is_public"`
	IsBuilt       bool         `json:"is_built"`
	Status        string       `json:"status,omitempty"`
	Stateful      bool         `json:"stateful,omitempty"`
	Routes        []RouteView  `json:"routes,omitempty"`
	Volumes       []VolumeView `json:"volumes,omitempty"`
}

// VolumeView mirrors models.ServiceVolumeView. Surviving across GETs/LISTs
// requires the deploy-api to read the per-workload service-spec annotation;
// legacy deployments without the annotation will have this nil.
type VolumeView struct {
	Path   string `json:"path"`
	Size   string `json:"size"`
	Access string `json:"access,omitempty"`
}

// RouteView is one externally-routable endpoint surfaced from the server.
// Hostname is the resolved FQDN; the renderer prints copy-pasteable
// connection info from this directly.
type RouteView struct {
	Type string `json:"type"`
	// Port is the backend container port from the manifest (e.g. 27017 for
	// Mongo). Not the port a client should dial — that's ExternalPort.
	Port         int    `json:"port"`
	TLS          string `json:"tls,omitempty"`
	Hostname     string `json:"hostname"`
	ExternalPort int    `json:"external_port,omitempty"`
}

// ConnectionURL returns a copy-pasteable connection string for one route.
// Engine-agnostic: we infer a scheme from type+tls and let the user fill in
// credentials. Returns "" for the http/https types since those already show
// up as the deployment's primary URL.
func (r RouteView) ConnectionURL() string {
	if r.Type != "tcp" {
		return ""
	}
	// type=tcp + tls: edge|passthrough → external connection through
	// tcpproxy's SNI listener. ExternalPort is the public port (typically
	// 443); fall back to the manifest port when the server didn't supply
	// one (older deploy-api).
	port := r.ExternalPort
	if port == 0 {
		port = r.Port
	}
	return fmt.Sprintf("tcp+tls://%s:%d", r.Hostname, port)
}

// DeployError is the failure payload. Mirrors the server's
// DeployErrorEvent.
type DeployError struct {
	APIError    *APIError          `json:"api_error"`
	StatusCode  int                `json:"status_code"`
	FailedStep  string             `json:"failed_step,omitempty"`
	StepIndex   int                `json:"step_index,omitempty"`
	StepCount   int                `json:"step_count,omitempty"`
	BuildLogs   string             `json:"build_logs,omitempty"`
	ParsedItems []ParsedBuildError `json:"parsed_errors,omitempty"`
	RetryCmd    string             `json:"retry_cmd,omitempty"`
}

type APIError struct {
	AttemptID    string `json:"attempt_id,omitempty"`
	Code         string `json:"code"`
	Message      string `json:"message"`
	RequestID    string `json:"request_id,omitempty"`
	DeploymentID string `json:"deployment_id,omitempty"`
	Logs         string `json:"logs,omitempty"`
	// Documentation is an optional docs URL the server attaches to the error
	// (first real producer: the plan-limit errors, P-0027).
	Documentation string `json:"documentation,omitempty"`
	// UpgradeURL is the console page that lifts a plan refusal
	// (PLAN_LIMIT_EXCEEDED, or TRIAL_EXPIRED from an older server — DIB-1045,
	// DIB-1519). The server's message
	// already names it; renderers use the field to tell a plan refusal
	// apart and to make the link clickable.
	UpgradeURL string `json:"upgrade_url,omitempty"`
	// LatestVersion is the newer version a STARTING_VERSION_OUTDATED refusal
	// protected (DIB-3496).
	LatestVersion *LatestVersion `json:"latest_version,omitempty"`
}

// LatestVersion mirrors models.LatestVersion on the server: who deployed the
// app's latest version and when.
type LatestVersion struct {
	SHA             string     `json:"sha"`
	ShortSHA        string     `json:"short_sha,omitempty"`
	AuthorName      string     `json:"author_name,omitempty"`
	AuthorEmail     string     `json:"author_email,omitempty"`
	DeployedAt      *time.Time `json:"deployed_at,omitempty"`
	DeployID        string     `json:"deploy_id,omitempty"`
	StartingVersion string     `json:"starting_version,omitempty"`
}

// IsPlanRefusal reports whether the error is a plan refusal that names its
// way forward. Those are not faults — the plan is full —
// and are drawn as a calm note rather than a red failure.
func IsPlanRefusal(e *DeployError) bool {
	return e != nil && e.APIError != nil && e.APIError.UpgradeURL != ""
}

type ParsedBuildError struct {
	File    string `json:"file"`
	Line    int    `json:"line"`
	Col     int    `json:"col"`
	Message string `json:"message"`
}

// AccessChange is one App users setting a deploy changed (DIB-2165): field
// access or email_domains, the live and new values, the source (dibbla.yaml
// or deploy) and the server's sentence for it.
type AccessChange struct {
	Field  string `json:"field"`
	Live   string `json:"live"`
	New    string `json:"new"`
	Source string `json:"source"`
	Text   string `json:"text"`
}

// Renderer consumes a stream of DeployEvent values from the server and
// terminates with OnDone, returning the process exit code the CLI should
// use. Renderers are stateful — one instance per deploy invocation.
type Renderer interface {
	OnEvent(ev DeployEvent)
	OnDone() int
}

// Notices returns the post-deploy caveats attached to a SUCCESSFUL deploy,
// in a stable order, skipping the ones that are absent. They exist because
// the work they describe runs after the workload is already live: failing
// the deploy over them would misreport the cluster, and dropping them would
// hide a real problem. SLC-0129 fixed both halves at once.
func (r *DeployResult) Notices() []struct{ Label, Text string } {
	if r == nil {
		return nil
	}
	var out []struct{ Label, Text string }
	add := func(label, text string) {
		if text != "" {
			out = append(out, struct{ Label, Text string }{label, text})
		}
	}
	add("support", r.SupportNotice)
	add("checks", r.ChecksNotice)
	add("services", r.ServicesNotice)
	add("mcp", r.MCPNotice)
	add("vcs", r.VCSError)
	if len(r.VCSFiltered) > 0 {
		add("vcs", fmt.Sprintf("%d path(s) excluded from version control: %s",
			len(r.VCSFiltered), strings.Join(r.VCSFiltered, ", ")))
	}
	access := map[string]bool{}
	for _, c := range r.AccessChanges {
		access[c.Text] = true
	}
	for _, w := range r.Warnings {
		if access[w] {
			add("access", w)
		} else {
			add("resources", w)
		}
	}
	for _, w := range r.EnvWarnings {
		add("env", w)
	}
	if len(r.EnvWarnings) > 0 {
		add("env", envWarningsHint(r.Deployment.Alias))
	}
	return out
}

// envWarningsHint is the line under the env warnings: how an entry becomes a
// secret. Not 'dibbla env promote', which refuses a dibbla.yaml entry because
// the next deploy would put it back — the line goes, and the value is entered
// through a secret entry request, a new one since the old was readable.
func envWarningsHint(alias string) string {
	if alias == "" {
		alias = "<alias>"
	}
	return "to move one into secrets: remove its line from dibbla.yaml, run dibbla secrets request NAME -d " + alias +
		" for a new value (the old one was readable), and deploy again"
}

// mcpConnectCommand is what a person runs to connect a client to a published
// tool server. Every renderer prints it next to the name.
func mcpConnectCommand(server string) string {
	return "dibbla mcp server " + server
}

// mcpPublishedLine is the plain-text statement every renderer makes for a
// published server: the name, its address when known, and how to connect.
func (r *DeployResult) mcpPublishedLine(server string) string {
	line := "published as MCP: " + server
	if addr := r.MCPAddresses[server]; addr != "" {
		line += "  ·  " + addr
	}
	return line + "  ·  connect: " + mcpConnectCommand(server)
}

// connectorSkillsLine is the statement for the skills a deploy delivered
// with its Connectors (DIB-3293).
func connectorSkillsLine(skills []string) string {
	return "Connector skills: " + strings.Join(skills, ", ") + " (served to the Connector's users with its tools)"
}

// mcpWithdrawnLine is the statement for a server the deploy stopped
// publishing.
func mcpWithdrawnLine(server string) string {
	return "withdrawn as MCP: " + server + " (its mcp: line left the manifest; the address no longer answers and the name is free)"
}

// formatElapsed renders a duration with the same shape the design uses
// (e.g. "0.4s", "14.7s", "1m 28s"). Compact and stable in the right-
// aligned elapsed column.
func formatElapsed(ms int64) string {
	if ms <= 0 {
		return ""
	}
	d := time.Duration(ms) * time.Millisecond
	if d < time.Second {
		return fmt.Sprintf("%dms", ms)
	}
	if d < time.Minute {
		return fmt.Sprintf("%.1fs", d.Seconds())
	}
	mins := int(d / time.Minute)
	secs := int((d % time.Minute) / time.Second)
	return fmt.Sprintf("%dm %ds", mins, secs)
}

// printlnTo is a small helper that ignores Write errors — matches the
// pattern Go CLIs typically use for terminal output (errors writing to
// stdout are non-recoverable from the CLI's perspective).
func printlnTo(w io.Writer, s string) {
	_, _ = fmt.Fprintln(w, s)
}
