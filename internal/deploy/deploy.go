package deploy

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	pathpkg "path"
	"path/filepath"
	"strings"
	"time"

	"github.com/dibbla-agents/dibbla-cli/internal/deploy/render"
)

// DeployResponse represents a successful deployment response
type DeployResponse struct {
	Warnings   []string   `json:"warnings,omitempty"`
	Status     string     `json:"status"`
	Deployment Deployment `json:"deployment"`
	VCSCommit  string     `json:"vcs_commit,omitempty"`
	// The MCP answer of a deploy (DIB-1225), on the legacy single-JSON path
	// too, so it is never dropped between the server and the renderer.
	MCPPublished []string `json:"mcp_published,omitempty"`
	MCPNotice    string   `json:"mcp_notice,omitempty"`
	MCPWithdrawn []string `json:"mcp_withdrawn,omitempty"`
	// ConnectorSkills: the skills from skills/ the app's Connectors now
	// carry (DIB-3293).
	ConnectorSkills []string `json:"connector_skills,omitempty"`
	// EnvWarnings, likewise: secret-looking dibbla.yaml environment: entries
	// a person's deploy went ahead with (DIB-1339).
	EnvWarnings []string `json:"env_warnings,omitempty"`
	// AccessChanges: what the deploy changed in who may open the app
	// (DIB-2165); their sentences are in Warnings too.
	AccessChanges []render.AccessChange `json:"access_changes,omitempty"`
}

// Deployment contains deployment details
type Deployment struct {
	ID          string       `json:"id"`
	Alias       string       `json:"alias"`
	URL         string       `json:"url"`
	Status      string       `json:"status"`
	ContainerID string       `json:"container_id"`
	ImageID     string       `json:"image_id"`
	CreatedAt   string       `json:"created_at"`
	DeployedAt  string       `json:"deployed_at"`
	HealthCheck *HealthCheck `json:"health_check,omitempty"`
	// Services is the per-service breakdown for multi-service deployments.
	// Empty for legacy single-container deployments.
	Services []ServiceView `json:"services,omitempty"`
	// CommitSHA is the version the app now runs.
	CommitSHA string `json:"commit_sha,omitempty"`
}

// ServiceView is the per-service entry returned in API responses.
type ServiceView struct {
	Name          string      `json:"name"`
	Image         string      `json:"image,omitempty"`
	Port          *int        `json:"port,omitempty"`
	Replicas      int         `json:"replicas"`
	ReadyReplicas int         `json:"ready_replicas"`
	CPU           string      `json:"cpu,omitempty"`
	Memory        string      `json:"memory,omitempty"`
	IsPublic      bool        `json:"is_public"`
	IsBuilt       bool        `json:"is_built"`
	Status        string      `json:"status,omitempty"`
	Stateful      bool        `json:"stateful,omitempty"`
	Routes        []RouteView `json:"routes,omitempty"`
}

// RouteView is one externally-routable endpoint surfaced from the server.
// Hostname is the resolved FQDN (`<label>.<base-domain>`); the CLI uses it
// directly to print copy-pasteable connection strings.
type RouteView struct {
	Type     string `json:"type"`
	Port     int    `json:"port"`
	TLS      string `json:"tls,omitempty"`
	Hostname string `json:"hostname"`
}

// HealthCheck contains health check details
type HealthCheck struct {
	Status         string `json:"status"`
	CheckedAt      string `json:"checked_at"`
	ResponseTimeMs int    `json:"response_time_ms"`
}

// ErrorResponse represents an error response from the API
type ErrorResponse struct {
	Status string      `json:"status"`
	Error  ErrorDetail `json:"error"`
}

// ErrorDetail contains error details
type ErrorDetail struct {
	AttemptID     string            `json:"attempt_id,omitempty"`
	Code          string            `json:"code"`
	Message       string            `json:"message"`
	Details       []ValidationError `json:"details,omitempty"`
	RequestID     string            `json:"request_id,omitempty"`
	Documentation string            `json:"documentation,omitempty"`
	Logs          string            `json:"logs,omitempty"`
	UpgradeURL    string            `json:"upgrade_url,omitempty"`
	// LatestVersion comes with STARTING_VERSION_OUTDATED (DIB-3496).
	LatestVersion *render.LatestVersion `json:"latest_version,omitempty"`
}

// ValidationError represents a validation error detail
type ValidationError struct {
	Field      string `json:"field"`
	Error      string `json:"error"`
	Suggestion string `json:"suggestion,omitempty"`
}

// Options configures the deployment
type Options struct {
	APIURL   string
	APIToken string
	Path     string
	Force    bool
	Update   bool   // Rolling update with zero downtime (mutually exclusive with Force)
	Alias    string // Custom alias; when empty, derived from directory name
	// Optional deploy API params
	Env []string // KEY=value pairs (Docker-style), e.g. NODE_ENV=production
	// EnvFile, if non-empty, is a .env-style file read client-side as the base
	// layer for env vars; Env entries override individual keys. See
	// MergeEnvFileAndFlags for the precedence (identical to `dibbla run`).
	EnvFile string
	// ReplaceEnv makes this deploy's variables the app's whole set: the
	// server removes every other stored variable (DIB-1835).
	ReplaceEnv bool
	// AllowSecretEnv is the person's "these are not secrets" for env vars the
	// server flags by their look (DIB-1339). It never covers a name that is
	// one of the app's secrets, and the server ignores it from an agent.
	AllowSecretEnv bool
	Service        string
	CPU            string // e.g. 500m
	CPURequest     string
	CPULimit       string
	MemoryRequest  string
	MemoryLimit    string
	Memory         string // e.g. 512Mi
	Port           string // e.g. 3000
	FaviconURL     string // e.g. https://example.com/favicon.ico
	// Login guard settings
	RequireLogin bool   // Require authentication to access the app
	AccessPolicy string // "all_members" or "invite_only"
	// AppType (internal | external) and AppUsers, who can open the app
	// (DIB-2153). Sent only when set; AppUsers sets the type too and is
	// never combined with RequireLogin/AccessPolicy (checked by the caller).
	AppType         string
	AppUsers        string
	GoogleScopes    []string // Google OAuth scopes to request
	MicrosoftScopes []string // Microsoft Graph scopes to request (e.g. Files.ReadWrite)
	// Deploy message, used as the VCS commit subject on the server side.
	// Empty means the server falls back to its autogenerated "Deploy <id>".
	Message string
	// VerboseBuild asks the server to include the full build log in
	// failure events (instead of relying on parsed compile diagnostics
	// alone). Surfaced as `?verbose=1` on the upload URL.
	VerboseBuild bool

	// Multi-service deploy fields. TargetEnv selects which env block in the
	// manifest's env-aware fields gets resolved (defaults to "prod" server-
	// side). Profiles activates additional service profiles beyond the env
	// name. NoPublic skips the "exactly one public service" enforcement —
	// useful for worker-only deploys.
	TargetEnv string
	Profiles  []string
	NoPublic  bool

	// MCPAddress returns the MCP address of a published tool server on the
	// installation the CLI is signed in to, or "" when it cannot be derived.
	// Optional; the deploy output then names the server without its address.
	MCPAddress func(server string) string

	// SkipReview asks the server to bypass its pre-deploy review gate
	// (REVIEW.md + handbook), the same gate the CLI checks locally before
	// uploading. The server applies it to every deploy path (DIB-966), so
	// --skip-review has to travel with the request or the upload would be
	// refused by the check the flag was meant to skip.
	SkipReview bool

	// StartingVersion is the version of the app's code this copy started
	// from; the server refuses the deploy when it is not the latest one
	// (DIB-3497). Empty when nobody knows.
	StartingVersion string
	// ForceOverwrite skips that check and replaces the newer version. Only
	// after a person confirmed it (checked by the caller).
	ForceOverwrite bool
	// Files, when non-nil, is the whole list of files to archive, relative to
	// Path with forward slashes: a linked folder sends what git would commit,
	// so .gitignore holds for an upload too.
	Files []string
}

// excludedPaths are paths that should not be included in the archive
var excludedPaths = []string{
	".git",
	"node_modules",
	".env.production",
	".env.prod",
	"id_rsa",
	"id_ed25519",
	"id_ecdsa",
	"id_dsa",
	"credentials.json",
	"service-account.json",
}

// excludedExtensions are file extensions that should not be included
var excludedExtensions = []string{
	".pem",
	".key",
	".exe",
	".dll",
	".so",
	".dylib",
	".bat",
	".cmd",
	".com",
	".msi",
	".scr",
	".pif",
}

// Run executes the deployment. When r is non-nil, the server is asked to
// stream NDJSON DeployEvent values and r.OnEvent is called for each one;
// when r is nil, the legacy single-JSON response path is used and the
// returned *DeployResponse / error are the only signal.
func Run(opts Options, r render.Renderer) (*DeployResponse, error) {
	path := opts.Path
	if path == "" {
		path = "."
	}

	absPath, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("invalid path: %w", err)
	}

	// Multi-service: detect dibbla.yaml/dibbla.yml at the project root and
	// validate locally so common mistakes fail before the archive upload.
	// The server is authoritative; this is a best-effort fast path.
	localManifest, err := localManifest(absPath)
	if err != nil {
		return nil, err
	}
	// DIB-1225: what the manifest publishes, so the output can never stay
	// silent about it, whatever the server answers.
	complete := func(res *render.DeployResult) {
		completeMCPAnswer(res, localManifest.MCPServers(), opts.MCPAddress)
	}

	// Validate the env-file + -e flags up front so a missing/malformed file
	// fails before we spend time archiving or hit the network (no partial
	// deploy). upload re-merges to produce the wire bytes.
	if _, err := MergeEnvFileAndFlags(opts.EnvFile, opts.Env); err != nil {
		return nil, err
	}

	archive, err := createArchive(absPath, opts.Files)
	if err != nil {
		return nil, fmt.Errorf("failed to create archive: %w", err)
	}

	if len(archive) > 50*1024*1024 {
		return nil, fmt.Errorf("archive size (%d MB) exceeds 50 MB limit", len(archive)/(1024*1024))
	}

	appName := filepath.Base(absPath)
	if opts.Alias != "" {
		appName = opts.Alias
	}

	return upload(opts, archive, appName, r, complete)
}

// createArchive creates a tar.gz archive from the given directory.
//
// Symlink handling: a symlink whose resolved target is inside the archive root
// is dereferenced — its content (file or directory tree) is emitted as regular
// tar entries under the symlink's path. A symlink whose target escapes the
// archive root (including absolute symlinks such as /etc/passwd) is skipped
// entirely, never written to the archive. This prevents accidental packaging
// of host files and also avoids tripping the backend's archive-safety check,
// which rejects any symlink target containing "..".
//
// A non-nil files limits the archive to those paths and their folders.
func createArchive(dir string, files []string) ([]byte, error) {
	var buf bytes.Buffer
	gzw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gzw)

	rootAbs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	// Resolve symlinks in the archive root itself so containment checks against
	// EvalSymlinks-resolved targets are on the same footing. Important on macOS
	// where /var is a symlink to /private/var.
	if resolved, rerr := filepath.EvalSymlinks(rootAbs); rerr == nil {
		rootAbs = resolved
	}

	only := pathsAndParents(files)
	var skipped []string

	walkErr := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		// Get relative path
		relPath, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}

		// Skip root directory
		if relPath == "." {
			return nil
		}

		if only != nil && !only[filepath.ToSlash(relPath)] {
			if info.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}

		// Check if path should be excluded
		if shouldExclude(relPath, info) {
			if info.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}

		// Symlink: dereference-if-within-root, skip-if-outside.
		if info.Mode()&os.ModeSymlink != 0 {
			visited := make(map[string]bool)
			didSkip, serr := archiveSymlink(tw, path, relPath, rootAbs, visited)
			if serr != nil {
				fmt.Fprintf(os.Stderr, "warning: skipping symlink %s: %v\n", relPath, serr)
				return nil
			}
			if didSkip {
				skipped = append(skipped, relPath)
			}
			return nil
		}

		// Regular file or directory: write a standard header and content.
		header, err := tar.FileInfoHeader(info, "")
		if err != nil {
			return err
		}

		// Use relative path in archive with POSIX separators.
		// filepath.Rel returns OS-native separators (backslashes on Windows),
		// but tar archives must use forward slashes for Linux/BuildKit compatibility.
		header.Name = filepath.ToSlash(relPath)
		if info.IsDir() {
			header.Name += "/"
		}

		// Shell ${VAR} substitution for the root-level manifest file.
		// We only intercept dibbla.yaml / dibbla.yml at the deploy root —
		// subdirectory files with the same name pass through unchanged,
		// matching the manifest discovery rule. Substitution is text-level
		// so YAML formatting and comments are preserved byte-for-byte
		// except where placeholders are replaced. The substituted bytes
		// (which differ in length) require an updated header.Size before
		// WriteHeader.
		var substituted []byte
		if info.Mode().IsRegular() && isRootManifestFile(relPath) {
			raw, rerr := os.ReadFile(path)
			if rerr != nil {
				return rerr
			}
			subbed, serr := SubstituteShellVarsFromOSEnv(raw)
			if serr != nil {
				return fmt.Errorf("dibbla.yaml shell-var substitution: %w", serr)
			}
			substituted = subbed
			header.Size = int64(len(substituted))
		}

		if err := tw.WriteHeader(header); err != nil {
			return err
		}

		if info.Mode().IsRegular() {
			if substituted != nil {
				if _, err := tw.Write(substituted); err != nil {
					return err
				}
			} else {
				file, err := os.Open(path)
				if err != nil {
					return err
				}
				defer file.Close()
				if _, err := io.Copy(tw, file); err != nil {
					return err
				}
			}
		}

		return nil
	})

	if walkErr != nil {
		return nil, walkErr
	}

	if err := tw.Close(); err != nil {
		return nil, err
	}

	if err := gzw.Close(); err != nil {
		return nil, err
	}

	if len(skipped) > 0 {
		fmt.Fprintf(os.Stderr, "Skipped %d symlink(s) pointing outside the deploy root: %s\n",
			len(skipped), strings.Join(skipped, ", "))
	}

	return buf.Bytes(), nil
}

// pathsAndParents is the set of files and every folder above them; nil for
// nil, meaning no limit.
func pathsAndParents(files []string) map[string]bool {
	if files == nil {
		return nil
	}
	set := make(map[string]bool, len(files))
	for _, f := range files {
		for p := f; p != "." && p != "/" && !set[p]; p = pathpkg.Dir(p) {
			set[p] = true
		}
	}
	return set
}

// archiveSymlink handles a single symlink encountered during the walk.
// Returns skipped=true when nothing was written (target escaped root, broken
// link, unsupported mode) so the caller can count it for the summary line.
// A visited map is threaded through recursion so a self-referential directory
// loop terminates; sibling symlinks to the same target each get a fresh map
// from the top-level walker and are not de-duplicated across independent
// dereference chains.
func archiveSymlink(tw *tar.Writer, path, logicalPath, rootAbs string, visited map[string]bool) (skipped bool, err error) {
	target, err := filepath.EvalSymlinks(path)
	if err != nil {
		// Broken, dangling, or cycle detected by Go's resolver — skip quietly.
		return true, nil
	}
	targetAbs, err := filepath.Abs(target)
	if err != nil {
		return true, err
	}
	if !isWithinRoot(targetAbs, rootAbs) {
		return true, nil
	}
	if visited[targetAbs] {
		// Already expanded in this dereference chain — prevents self-loop
		// recursion. Not counted as "skipped" because the content is already
		// in the archive under a parent logical path.
		return false, nil
	}
	visited[targetAbs] = true

	targetInfo, err := os.Stat(target)
	if err != nil {
		return true, nil
	}

	if targetInfo.Mode().IsRegular() {
		return false, writeSymlinkedFile(tw, targetAbs, targetInfo, logicalPath)
	}
	if targetInfo.IsDir() {
		return false, archiveSymlinkedDir(tw, targetAbs, logicalPath, rootAbs, visited)
	}
	// Sockets, devices, named pipes, etc.
	return true, nil
}

// writeSymlinkedFile emits a single regular-file tar entry at logicalPath,
// containing the content and mode of the resolved target file.
func writeSymlinkedFile(tw *tar.Writer, targetAbs string, targetInfo os.FileInfo, logicalPath string) error {
	header, err := tar.FileInfoHeader(targetInfo, "")
	if err != nil {
		return err
	}
	header.Name = filepath.ToSlash(logicalPath)
	if err := tw.WriteHeader(header); err != nil {
		return err
	}
	f, err := os.Open(targetAbs)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err := io.Copy(tw, f); err != nil {
		return err
	}
	return nil
}

// archiveSymlinkedDir walks a directory reached through a symlink and emits
// tar entries under logicalPrefix. Sub-entries pass through shouldExclude and
// the same in-root check; sub-symlinks recurse via archiveSymlink so an
// escaping or cyclic link inside a dereferenced tree is handled safely.
func archiveSymlinkedDir(tw *tar.Writer, realRoot, logicalPrefix, archiveRootAbs string, visited map[string]bool) error {
	topInfo, err := os.Stat(realRoot)
	if err != nil {
		return err
	}
	topHeader, err := tar.FileInfoHeader(topInfo, "")
	if err != nil {
		return err
	}
	topHeader.Name = filepath.ToSlash(logicalPrefix) + "/"
	if err := tw.WriteHeader(topHeader); err != nil {
		return err
	}

	return filepath.Walk(realRoot, func(p string, info os.FileInfo, werr error) error {
		if werr != nil {
			return werr
		}
		rel, rerr := filepath.Rel(realRoot, p)
		if rerr != nil {
			return rerr
		}
		if rel == "." {
			return nil // top dir already emitted above
		}

		logical := filepath.Join(logicalPrefix, rel)

		if shouldExclude(logical, info) {
			if info.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}

		if info.Mode()&os.ModeSymlink != 0 {
			if _, serr := archiveSymlink(tw, p, logical, archiveRootAbs, visited); serr != nil {
				fmt.Fprintf(os.Stderr, "warning: skipping symlink %s: %v\n", logical, serr)
			}
			return nil
		}

		header, herr := tar.FileInfoHeader(info, "")
		if herr != nil {
			return herr
		}
		header.Name = filepath.ToSlash(logical)
		if info.IsDir() {
			header.Name += "/"
		}
		if err := tw.WriteHeader(header); err != nil {
			return err
		}

		if info.Mode().IsRegular() {
			f, oerr := os.Open(p)
			if oerr != nil {
				return oerr
			}
			defer f.Close()
			if _, cerr := io.Copy(tw, f); cerr != nil {
				return cerr
			}
		}
		return nil
	})
}

// isWithinRoot reports whether targetAbs is equal to or a descendant of rootAbs.
// Both paths must already be absolute and cleaned.
func isWithinRoot(targetAbs, rootAbs string) bool {
	rel, err := filepath.Rel(rootAbs, targetAbs)
	if err != nil {
		return false
	}
	if rel == "." {
		return true
	}
	if strings.HasPrefix(rel, "..") {
		return false
	}
	if filepath.IsAbs(rel) {
		return false
	}
	return true
}

// shouldExclude checks if a path should be excluded from the archive
func shouldExclude(relPath string, info os.FileInfo) bool {
	// Check excluded paths
	baseName := filepath.Base(relPath)
	for _, excluded := range excludedPaths {
		if baseName == excluded || strings.HasPrefix(filepath.ToSlash(relPath), excluded+"/") {
			return true
		}
	}

	// Check excluded extensions
	ext := strings.ToLower(filepath.Ext(relPath))
	for _, excluded := range excludedExtensions {
		if ext == excluded {
			return true
		}
	}

	return false
}

// upload sends the archive to the API. When r is non-nil it negotiates an
// NDJSON streaming response by setting Accept: application/x-ndjson;
// otherwise it reads the response as a single JSON object (legacy path).
func upload(opts Options, archive []byte, appName string, r render.Renderer, complete func(*render.DeployResult)) (*DeployResponse, error) {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)

	part, err := writer.CreateFormFile("archive", "app.tar.gz")
	if err != nil {
		return nil, fmt.Errorf("failed to create form file: %w", err)
	}
	if _, err := part.Write(archive); err != nil {
		return nil, fmt.Errorf("failed to write archive: %w", err)
	}

	writeField := func(name, val string) error {
		if val == "" {
			return nil
		}
		return writer.WriteField(name, val)
	}
	if opts.Force {
		_ = writeField("force", "true")
	}
	if opts.Update {
		_ = writeField("update", "true")
	}
	_ = writeField("app_name", appName)
	_ = writeField("commit_message", opts.Message)
	_ = writeField("base_sha", opts.StartingVersion)
	if opts.ForceOverwrite {
		_ = writeField("force_overwrite", "true")
	}
	// Env file is the base layer; -e flags override individual keys. Already
	// validated in Run, so an error here is not expected, but handle it.
	envMap, err := MergeEnvFileAndFlags(opts.EnvFile, opts.Env)
	if err != nil {
		return nil, err
	}
	if len(envMap) > 0 {
		envJSON, _ := json.Marshal(envMap)
		_ = writeField("env_vars", string(envJSON))
		if opts.AllowSecretEnv {
			_ = writeField("allow_secret_shaped_env", "true")
		}
	}
	if opts.ReplaceEnv {
		_ = writeField("replace_env", "true")
	}
	_ = writeField("service", opts.Service)
	_ = writeField("cpu", opts.CPU)
	_ = writeField("cpu_request", opts.CPURequest)
	_ = writeField("cpu_limit", opts.CPULimit)
	_ = writeField("memory_request", opts.MemoryRequest)
	_ = writeField("memory_limit", opts.MemoryLimit)

	_ = writeField("memory", opts.Memory)
	_ = writeField("port", opts.Port)
	_ = writeField("favicon_url", opts.FaviconURL)
	if opts.RequireLogin {
		_ = writeField("require_login", "true")
	}
	_ = writeField("app_access_policy", opts.AccessPolicy)
	_ = writeField("app_type", opts.AppType)
	_ = writeField("app_users", opts.AppUsers)
	if len(opts.GoogleScopes) > 0 {
		scopesJSON, _ := json.Marshal(opts.GoogleScopes)
		_ = writeField("google_scopes", string(scopesJSON))
	}
	if len(opts.MicrosoftScopes) > 0 {
		scopesJSON, _ := json.Marshal(opts.MicrosoftScopes)
		_ = writeField("microsoft_scopes", string(scopesJSON))
	}

	// Multi-service fields: only sent when explicitly set so the wire shape
	// stays byte-identical for legacy callers (no manifest, no flags).
	if opts.TargetEnv != "" {
		_ = writeField("env", opts.TargetEnv)
	}
	if len(opts.Profiles) > 0 {
		profilesJSON, _ := json.Marshal(opts.Profiles)
		_ = writeField("profiles", string(profilesJSON))
	}
	if opts.NoPublic {
		_ = writeField("no_public", "true")
	}
	if opts.SkipReview {
		_ = writeField("skip_review", "true")
	}

	if err := writer.Close(); err != nil {
		return nil, fmt.Errorf("failed to close multipart writer: %w", err)
	}

	url := strings.TrimSuffix(opts.APIURL, "/") + "/api/deploy/deployments"
	if opts.VerboseBuild {
		url += "?verbose=1"
	}
	req, err := http.NewRequest("POST", url, &body)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+opts.APIToken)
	if r != nil {
		req.Header.Set("Accept", "application/x-ndjson")
	}

	client := &http.Client{Timeout: 10 * time.Minute}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	if r != nil && strings.Contains(resp.Header.Get("Content-Type"), "application/x-ndjson") {
		out, err := readStream(resp.Body, r, complete)
		var lost *StreamLostError
		if errors.As(err, &lost) {
			lost.Alias = appName
		}
		return out, err
	}

	// Legacy single-JSON path. Used when r == nil (old callers), when the
	// server didn't negotiate streaming (older deploy-api), or when the
	// server failed early (before priming the stream) and returned a
	// standard HTTP error. In the third case we still want the renderer
	// to display the error, so we synthesize an event from the parsed
	// ErrorResponse and feed it in before returning.
	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}
	if resp.StatusCode == http.StatusCreated || resp.StatusCode == http.StatusOK {
		var deployResp DeployResponse
		if err := json.Unmarshal(respBody, &deployResp); err != nil {
			return nil, fmt.Errorf("failed to parse response: %w", err)
		}
		if r != nil {
			// Synthesize a result event so the renderer can show the
			// success summary even on the legacy code path.
			res := &render.DeployResult{
				Status: deployResp.Status,
				Deployment: render.ResultDeployment{
					ID:        deployResp.Deployment.ID,
					Alias:     deployResp.Deployment.Alias,
					URL:       deployResp.Deployment.URL,
					Status:    deployResp.Deployment.Status,
					CommitSHA: deployResp.Deployment.CommitSHA,
				},
				VCSCommit:       deployResp.VCSCommit,
				MCPPublished:    deployResp.MCPPublished,
				MCPNotice:       deployResp.MCPNotice,
				MCPWithdrawn:    deployResp.MCPWithdrawn,
				ConnectorSkills: deployResp.ConnectorSkills,
				EnvWarnings:     deployResp.EnvWarnings,
				Warnings:        deployResp.Warnings,
				AccessChanges:   deployResp.AccessChanges,
			}
			complete(res)
			r.OnEvent(render.DeployEvent{Type: "result", Result: res})
		}
		return &deployResp, nil
	}
	var errResp ErrorResponse
	if err := json.Unmarshal(respBody, &errResp); err != nil {
		// Even the JSON error couldn't be parsed — still surface to the
		// renderer with a synthetic generic error so the user sees
		// something rendered instead of a silent exit.
		if r != nil {
			r.OnEvent(render.DeployEvent{
				Type: "error",
				Error: &render.DeployError{
					APIError: &render.APIError{
						Code:    fmt.Sprintf("HTTP_%d", resp.StatusCode),
						Message: string(respBody),
					},
					StatusCode: resp.StatusCode,
				},
			})
		}
		return nil, fmt.Errorf("API error (status %d): %s", resp.StatusCode, string(respBody))
	}
	if stop := render.UploadStop(errResp.Error.Code, errResp.Error.AttemptID, false); stop != nil {
		if r != nil {
			r.OnEvent(render.DeployEvent{Type: "error", Error: &render.DeployError{APIError: stop, StatusCode: resp.StatusCode}})
		}
		return nil, fmt.Errorf("%s: %s", stop.Code, stop.Message)
	}
	if r != nil {
		r.OnEvent(render.DeployEvent{
			Type: "error",
			Error: &render.DeployError{
				APIError: &render.APIError{
					Code:          errResp.Error.Code,
					Message:       errResp.Error.Message,
					RequestID:     errResp.Error.RequestID,
					Logs:          errResp.Error.Logs,
					Documentation: errResp.Error.Documentation,
					UpgradeURL:    errResp.Error.UpgradeURL,
					LatestVersion: errResp.Error.LatestVersion,
				},
				StatusCode: resp.StatusCode,
			},
		})
	}
	return nil, formatAPIError(&errResp)
}

// readStream consumes the NDJSON deploy event stream, calls r.OnEvent for
// each event, and returns the final result/error. Long log lines (full
// stacktraces) require a buffer larger than bufio's default 64KiB.
func readStream(body io.Reader, r render.Renderer, complete func(*render.DeployResult)) (*DeployResponse, error) {
	scanner := bufio.NewScanner(body)
	scanner.Buffer(make([]byte, 0, 1024*1024), 1024*1024)

	var (
		finalResult  *render.DeployResult
		finalErr     *render.DeployError
		deploymentID string
	)
	for scanner.Scan() {
		line := scanner.Bytes()
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		var ev render.DeployEvent
		if err := json.Unmarshal(line, &ev); err != nil {
			// Don't kill the deploy on a single malformed event — the
			// stream may still emit a terminal result we can use. Log a
			// synthetic warning event and continue.
			r.OnEvent(render.DeployEvent{Type: "build", State: "log", Log: "warning: malformed event line: " + err.Error()})
			continue
		}
		if ev.Type == "deploy" && ev.State == "started" {
			deploymentID = strings.TrimPrefix(ev.Source, "deployment_id=")
		}
		if ev.Type == "result" && ev.Result != nil && complete != nil {
			complete(ev.Result)
		}
		if ev.Type == "error" && ev.Error != nil && ev.Error.APIError != nil {
			e := ev.Error.APIError
			if stop := render.UploadStop(e.Code, e.AttemptID, false); stop != nil {
				ev.Error = &render.DeployError{APIError: stop, StatusCode: ev.Error.StatusCode}
			}
		}
		r.OnEvent(ev)
		if ev.Type == "result" {
			finalResult = ev.Result
		} else if ev.Type == "error" {
			finalErr = ev.Error
		}
	}
	if err := scanner.Err(); err != nil && finalErr == nil && finalResult == nil {
		return nil, &StreamLostError{DeploymentID: deploymentID, Err: err}
	}

	if finalErr != nil {
		// Synthesize the same error type the legacy path returns so
		// callers (and existing error formatting in deploycmd) keep
		// working. The renderer has already shown the rich UI; this is
		// just the programmatic fallback.
		if finalErr.APIError != nil {
			return nil, fmt.Errorf("%s: %s", finalErr.APIError.Code, finalErr.APIError.Message)
		}
		return nil, fmt.Errorf("deploy failed")
	}
	if finalResult != nil {
		return &DeployResponse{
			Status: finalResult.Status,
			Deployment: Deployment{
				ID:     finalResult.Deployment.ID,
				Alias:  finalResult.Deployment.Alias,
				URL:    finalResult.Deployment.URL,
				Status: finalResult.Deployment.Status,
			},
		}, nil
	}
	return nil, &StreamLostError{DeploymentID: deploymentID, Err: errors.New("stream ended without a terminal event")}
}

// StreamLostError is a deploy stream that ended before the deploy did
// (DIB-1616): the connection dropped, or the client's own timeout cut it.
// It is not a failed deploy — the server carries on, holding the app's deploy
// lock until the deploy ends — so it must never be reported as one.
type StreamLostError struct {
	DeploymentID string
	Alias        string
	Err          error
}

func (e *StreamLostError) Error() string {
	return "lost the connection to the deploy: " + e.Err.Error()
}

func (e *StreamLostError) Unwrap() error { return e.Err }

// Message is what a person reads: what is known, and the two commands that
// tell them more or end it.
func (e *StreamLostError) Message() string {
	who := "The deploy"
	if e.DeploymentID != "" {
		who = "Deploy " + e.DeploymentID
	}
	msg := "The connection to the deploy was lost before it finished (" + e.Err.Error() + "). " +
		who + " may still be running on the server; this is not a deploy failure."
	if e.Alias != "" {
		msg += " See where it stands with `dibbla apps get " + e.Alias + "`, or stop it with `dibbla deploy cancel " + e.Alias + "`."
	}
	return msg
}

// formatAPIError creates a user-friendly error message from the API error response
func formatAPIError(errResp *ErrorResponse) error {
	msg := fmt.Sprintf("%s: %s", errResp.Error.Code, errResp.Error.Message)

	// Add validation details if present
	if len(errResp.Error.Details) > 0 {
		msg += "\n\nDetails:"
		for _, detail := range errResp.Error.Details {
			msg += fmt.Sprintf("\n  - %s: %s", detail.Field, detail.Error)
			if detail.Suggestion != "" {
				msg += fmt.Sprintf("\n    Suggestion: %s", detail.Suggestion)
			}
		}
	}

	if errResp.Error.Logs != "" {
		msg += "\n\nBuild logs:\n" + errResp.Error.Logs
	}

	if errResp.Error.Documentation != "" {
		msg += "\n\nDocs: " + errResp.Error.Documentation
	}

	return fmt.Errorf("%s", msg)
}
