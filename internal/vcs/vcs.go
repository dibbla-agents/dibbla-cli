// Package vcs is a thin client for the deploy-api Version Control endpoints.
package vcs

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Info mirrors vcsInfoResponse on the server.
type Info struct {
	DefaultBranch        string  `json:"default_branch"`
	LatestSHA            string  `json:"latest_sha,omitempty"`
	LatestCommit         *Commit `json:"latest_commit,omitempty"`
	CommitCount          int     `json:"commit_count"`
	CloneURL             string  `json:"clone_url"`
	CloneURLWithEnvToken string  `json:"clone_url_with_env_token"`
	CLICommand           string  `json:"cli_command"`
	RunningSHA           string  `json:"running_sha,omitempty"`
	// CanPush is whether this login may git push to the app at all; nil from
	// a server too old to say.
	CanPush *bool `json:"can_push,omitempty"`
	// StartingVersionCheck is whether the server refuses an upload to this
	// app whose starting version is not the latest version (DIB-3497). False
	// from a server without the check.
	StartingVersionCheck bool `json:"starting_version_check,omitempty"`
	// MainDeploy is the deploy a push to main started for LatestSHA
	// (DIB-903): its phase and, when it failed, why.
	MainDeploy *MainDeploy `json:"main_deploy,omitempty"`
}

// MainDeploy mirrors deployments.MainDeploy on the server.
type MainDeploy struct {
	OperationID    string `json:"operation_id"`
	Phase          string `json:"phase"`
	FailureCode    string `json:"failure_code,omitempty"`
	FailureSummary string `json:"failure_summary,omitempty"`
}

// Commit mirrors gitlog.Commit.
type Commit struct {
	SHA         string    `json:"sha"`
	ShortSHA    string    `json:"short_sha"`
	AuthorName  string    `json:"author_name"`
	AuthorEmail string    `json:"author_email"`
	CommittedAt time.Time `json:"committed_at"`
	Subject     string    `json:"subject"`
	DeployID    string    `json:"deploy_id,omitempty"`
}

// APIError surfaces non-2xx responses from deploy-api.
type APIError struct {
	StatusCode int
	Body       string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("API error %d: %s", e.StatusCode, e.Body)
}

// GetInfo fetches /api/deploy/deployments/<alias>/vcs/info.
func GetInfo(apiURL, apiToken, alias string) (*Info, error) {
	base := strings.TrimSuffix(apiURL, "/")
	endpoint := fmt.Sprintf("%s/api/deploy/deployments/%s/vcs/info", base, url.PathEscape(alias))

	req, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+apiToken)
	req.Header.Set("Accept", "application/json")

	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read body: %w", err)
	}
	if resp.StatusCode >= 400 {
		return nil, &APIError{StatusCode: resp.StatusCode, Body: strings.TrimSpace(string(body))}
	}
	var info Info
	if err := json.Unmarshal(body, &info); err != nil {
		return nil, fmt.Errorf("parse response: %w", err)
	}
	return &info, nil
}
