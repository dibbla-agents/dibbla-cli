package render

import (
	"encoding/json"
	"io"
	"time"
)

// JSONRenderer buffers events and emits a single structured JSON object
// on completion — success or failure. Mirrors the `dibbla deploy --json`
// output in the design (cli-output.jsx:532-541 and 504-505).
type JSONRenderer struct {
	out       io.Writer
	startedAt time.Time

	prevRevision string // best-effort, populated from rollout-start source
	result       *DeployResult
	errEv        *DeployError
}

func NewJSON(out io.Writer) *JSONRenderer {
	return &JSONRenderer{out: out, startedAt: time.Now()}
}

func (j *JSONRenderer) OnEvent(ev DeployEvent) {
	switch ev.Type {
	case "result":
		j.result = ev.Result
	case "error":
		j.errEv = ev.Error
	}
}

func (j *JSONRenderer) OnDone() int {
	enc := json.NewEncoder(j.out)
	switch {
	case j.errEv != nil:
		_ = enc.Encode(structuredFailure(j.errEv))
		return exitCodeFor(j.errEv)
	case j.result != nil:
		out := map[string]any{
			"ok":         true,
			"alias":      j.result.Deployment.Alias,
			"url":        j.result.Deployment.URL,
			"status":     j.result.Deployment.Status,
			"deploy_id":  j.result.Deployment.ID,
			"vcs_commit": j.result.VCSCommit,
			"elapsed_ms": time.Since(j.startedAt).Milliseconds(),
		}
		if j.result.Deployment.CommitSHA != "" {
			out["commit_sha"] = j.result.Deployment.CommitSHA
		}
		if j.result.SupportNotice != "" {
			out["support_notice"] = j.result.SupportNotice
		}
		if j.result.ChecksNotice != "" {
			out["checks_notice"] = j.result.ChecksNotice
		}
		if j.result.ServicesNotice != "" {
			out["services_notice"] = j.result.ServicesNotice
		}
		if len(j.result.RemovedServices) > 0 {
			out["removed_services"] = j.result.RemovedServices
		}
		if j.result.VCSError != "" {
			out["vcs_error"] = j.result.VCSError
		}
		if len(j.result.VCSFiltered) > 0 {
			out["vcs_filtered"] = j.result.VCSFiltered
		}
		if len(j.result.Warnings) > 0 {
			out["warnings"] = j.result.Warnings
		}
		if len(j.result.AccessChanges) > 0 {
			out["access_changes"] = j.result.AccessChanges
		}
		if len(j.result.EnvWarnings) > 0 {
			out["env_warnings"] = j.result.EnvWarnings
		}
		if len(j.result.MCPPublished) > 0 {
			out["mcp_published"] = j.result.MCPPublished
		}
		if j.result.MCPNotice != "" {
			out["mcp_notice"] = j.result.MCPNotice
		}
		if len(j.result.MCPWithdrawn) > 0 {
			out["mcp_withdrawn"] = j.result.MCPWithdrawn
		}
		if len(j.result.ConnectorSkills) > 0 {
			out["connector_skills"] = j.result.ConnectorSkills
		}
		_ = enc.Encode(out)
	}
	return 0
}
