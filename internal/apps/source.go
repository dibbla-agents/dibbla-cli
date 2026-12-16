package apps

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// Source is where an app's code lives and which way it is copied
// (DIB-3314), as GET /deployments/{alias} carries it. Every deploy is a
// commit in the app's Git history at Dibbla (Dibbla Git), the source of
// truth; a GitHub mirror copies each new commit one way to GitHub. Nil
// from a server that predates it or keeps no Git history.
type Source struct {
	Kind          string        `json:"kind"`
	SourceOfTruth string        `json:"source_of_truth"`
	Sync          string        `json:"sync"`
	GitHub        *GitHubMirror `json:"github,omitempty"`
}

// GitHubMirror is the GitHub repository an app's commits are copied to.
type GitHubMirror struct {
	Repo                string     `json:"repo"`
	Branch              string     `json:"branch"`
	URL                 string     `json:"url"`
	State               string     `json:"state"` // active | paused | failed
	LastSyncedAt        *time.Time `json:"last_synced_at,omitempty"`
	LastSyncedCommitSHA string     `json:"last_synced_commit_sha,omitempty"`
	LastError           string     `json:"last_error,omitempty"`
	PendingCommitSHA    string     `json:"pending_commit_sha,omitempty"`
	// NextStep is the server's words for what to do about a failed or paused mirror.
	NextStep string `json:"next_step,omitempty"`
	// SourceIsGitHub is true while this branch is the app's code source
	// (DIB-3317): each push to it deploys, and Dibbla refuses code changes.
	SourceIsGitHub bool `json:"source_is_github,omitempty"`
	// SourceSetBy is who made GitHub the code source; push deploys run as them.
	SourceSetBy string `json:"source_set_by,omitempty"`
	// LastDeployedCommitSHA is the newest branch head a deploy was started for.
	LastDeployedCommitSHA string `json:"last_deployed_commit_sha,omitempty"`
}

// GitHubIsSource reports whether GitHub is the app's code source.
func (s *Source) GitHubIsSource() bool {
	return s != nil && s.GitHub != nil && s.GitHub.SourceIsGitHub
}

// SetCodeSource makes GitHub (the linked repository and branch) or Dibbla
// Git the app's code source (DIB-3317). Owners and admins; the app must be
// linked to GitHub first. Recorded in the organization's Audit log.
func SetCodeSource(apiURL, apiToken, alias, source string) error {
	endpoint := fmt.Sprintf("%s/api/deploy/deployments/%s/vcs/source", strings.TrimSuffix(apiURL, "/"), alias)
	status, body, err := doChecksRequest(http.MethodPut, endpoint, apiToken, map[string]string{"source": source})
	if err != nil {
		return err
	}
	if status != http.StatusOK {
		return statusError(status, body)
	}
	return nil
}

// GitHubRepoRe is owner/name as GitHub allows it; deploy-api checks again.
var GitHubRepoRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,99}/[A-Za-z0-9][A-Za-z0-9._-]{0,99}$`)

// NormalizeGitHubRepo accepts owner/name, a github.com URL or a clone URL.
func NormalizeGitHubRepo(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "https://github.com/")
	s = strings.TrimPrefix(s, "git@github.com:")
	s = strings.TrimSuffix(strings.TrimSuffix(s, "/"), ".git")
	return s
}

func mirrorURL(apiURL, alias string) string {
	return fmt.Sprintf("%s/api/deploy/deployments/%s/vcs/mirror", strings.TrimSuffix(apiURL, "/"), alias)
}

// LinkGitHubMirror points the app's mirror at repo (owner/name) and branch
// (empty = main). Owners and admins; GitHub must be connected to the
// organization in the console first.
func LinkGitHubMirror(apiURL, apiToken, alias, repo, branch string) error {
	status, body, err := doChecksRequest(http.MethodPut, mirrorURL(apiURL, alias), apiToken,
		map[string]string{"repo": repo, "branch": branch})
	if err != nil {
		return err
	}
	if status != http.StatusOK {
		return statusError(status, body)
	}
	return nil
}

// UnlinkGitHubMirror stops mirroring; the GitHub repository is untouched.
func UnlinkGitHubMirror(apiURL, apiToken, alias string) error {
	status, body, err := doChecksRequest(http.MethodDelete, mirrorURL(apiURL, alias), apiToken, nil)
	if err != nil {
		return err
	}
	if status != http.StatusNoContent && status != http.StatusOK {
		return statusError(status, body)
	}
	return nil
}

// GitHubMirrorAction is pause, resume or retry.
func GitHubMirrorAction(apiURL, apiToken, alias, action string) error {
	status, body, err := doChecksRequest(http.MethodPost, mirrorURL(apiURL, alias)+"/"+action, apiToken, nil)
	if err != nil {
		return err
	}
	if status != http.StatusOK {
		return statusError(status, body)
	}
	return nil
}

// Lines renders the source as the lines `apps get` and `apps mirror show`
// print, without indentation.
func (s *Source) Lines() []string {
	if s == nil {
		return nil
	}
	if s.GitHub == nil {
		return []string{"Dibbla Git (source of truth) — not mirrored to GitHub"}
	}
	g := s.GitHub
	if g.SourceIsGitHub {
		return g.sourceLines()
	}
	lines := []string{
		"Dibbla Git (source of truth) → GitHub " + g.Repo + " (" + g.Branch + "), one way",
	}
	switch g.State {
	case "paused":
		lines = append(lines, "Mirror paused: new deploys are not copied")
	case "failed":
		msg := "Last copy to GitHub failed"
		if g.LastError != "" {
			e := strings.TrimSpace(g.LastError)
			if len(e) > 200 {
				e = e[:200] + "…"
			}
			msg += ": " + e
		}
		lines = append(lines, msg)
	}
	if g.LastSyncedAt != nil {
		synced := "Last synced " + g.LastSyncedAt.Local().Format("2006-01-02 15:04:05")
		if g.LastSyncedCommitSHA != "" {
			sha := g.LastSyncedCommitSHA
			if len(sha) > 7 {
				sha = sha[:7]
			}
			synced += " (" + sha + ")"
		}
		lines = append(lines, synced)
	} else {
		lines = append(lines, "Not synced yet — the next deploy is copied")
	}
	if g.PendingCommitSHA != "" {
		sha := g.PendingCommitSHA
		if len(sha) > 7 {
			sha = sha[:7]
		}
		lines = append(lines, "Waiting to copy "+sha)
	}
	if g.NextStep != "" {
		lines = append(lines, "Next step: "+g.NextStep)
	}
	return lines
}

// sourceLines are Lines while GitHub is the code source.
func (g *GitHubMirror) sourceLines() []string {
	lines := []string{
		"GitHub " + g.Repo + " (" + g.Branch + ") is the source — each push to " + g.Branch + " deploys the app",
		"Code changes through Dibbla (dibbla deploy, git push to Dibbla) are refused; push to GitHub",
	}
	if g.State == "failed" && g.LastError != "" {
		e := strings.TrimSpace(g.LastError)
		if len(e) > 200 {
			e = e[:200] + "…"
		}
		lines = append(lines, "Dibbla cannot read the branch: "+e)
	}
	if g.LastDeployedCommitSHA != "" {
		sha := g.LastDeployedCommitSHA
		if len(sha) > 7 {
			sha = sha[:7]
		}
		lines = append(lines, "Last push deployed: "+sha)
	}
	if g.SourceSetBy != "" {
		lines = append(lines, "Push deploys run as "+g.SourceSetBy)
	}
	if g.NextStep != "" {
		lines = append(lines, "Next step: "+g.NextStep)
	}
	return lines
}

// DeployFromGitHub starts a deploy of ref from the GitHub repository the app
// is linked to (`dibbla deploy --from-github`, DIB-3314). An empty ref is the
// linked branch. The answer is the deploy operation `deploy status` follows.
func DeployFromGitHub(apiURL, apiToken, alias, ref, message, idempotencyKey string) (*Operation, error) {
	body, _ := json.Marshal(map[string]string{"ref": ref, "commit_message": message})
	endpoint := strings.TrimSuffix(apiURL, "/") + "/api/deploy/deployments/" + url.PathEscape(alias) + "/deploy-from-github"
	req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+apiToken)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", idempotencyKey)
	resp, err := (&http.Client{Timeout: 60 * time.Second}).Do(req)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}
	if resp.StatusCode != http.StatusAccepted && resp.StatusCode != http.StatusOK {
		return nil, statusError(resp.StatusCode, raw)
	}
	var op Operation
	if err := json.Unmarshal(raw, &op); err != nil || op.OperationID == "" {
		return nil, fmt.Errorf("unexpected answer from the server")
	}
	return &op, nil
}
