package apps

import (
	"fmt"
	"net/http"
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
	return lines
}
