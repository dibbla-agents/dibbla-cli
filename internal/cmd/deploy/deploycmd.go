package deploy

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"

	"github.com/dibbla-agents/dibbla-cli/internal/appusers"
	"github.com/dibbla-agents/dibbla-cli/internal/cmd/mcp"
	"github.com/dibbla-agents/dibbla-cli/internal/config"
	deploypkg "github.com/dibbla-agents/dibbla-cli/internal/deploy"
	"github.com/dibbla-agents/dibbla-cli/internal/deploy/render"
	"github.com/dibbla-agents/dibbla-cli/internal/gitlink"
	"github.com/dibbla-agents/dibbla-cli/internal/platform"
	"github.com/dibbla-agents/dibbla-cli/internal/vcs"
	isatty "github.com/mattn/go-isatty"
	"github.com/spf13/cobra"
)

var (
	deployForce          bool
	deployUpdate         bool
	deployAlias          string
	deployEnv            []string
	deployEnvFile        string
	deployAllowSecretEnv bool
	deployService        string
	deployCPU            string
	deployCPURequest     string
	deployCPULimit       string
	deployMemoryRequest  string
	deployMemoryLimit    string

	deployMemory          string
	deployPort            string
	deployFavicon         string
	deployRequireLogin    bool
	deployAccessPolicy    string
	deployAppType         string
	deployAppUsers        string
	deployGoogleScopes    []string
	deployMicrosoftScopes []string
	deployMessage         string
	deployQuiet           bool
	deployJSON            bool
	deployVerboseBuild    bool
	// Multi-service flags. --target-env (not --env, which is reserved for
	// KEY=value vars) selects the manifest env block; --profile activates a
	// profile in addition to the env name; --no-public allows worker-only
	// deploys (no service marked public:true).
	deployTargetEnv string
	deployProfiles  []string
	deployNoPublic  bool

	// --skip-review bypasses the pre-deploy gate that requires REVIEW.md
	// and a user handbook at the deploy root. Reserved for humans who
	// know what they're doing; coding agents should run the guardrails
	// workflow and emit REVIEW.md instead. The server applies the same
	// gate to every deploy (DIB-966), so the flag is sent along with the
	// archive; a linked folder deploys by git push, where nothing can
	// carry it, and the pushed commit has to hold the artifacts itself.
	deploySkipReview bool
	deployReplaceEnv bool
)

var deployCmd = &cobra.Command{
	Use:   "deploy [path]",
	Short: "Deploy an application to dibbla.com",
	Long: `Deploy a containerized application to the dibbla.com platform.

Your application will be available at https://<alias>.dibbla.com

Symlinks: symlinks inside the deploy directory are followed and their content is
included as regular files in the archive. Symlinks whose target escapes the deploy
root (including absolute symlinks such as /etc/passwd) are skipped to prevent
accidentally packaging host files.

Configuration:
  Run dibbla login to store credentials, or set DIBBLA_API_TOKEN (and optionally DIBBLA_API_URL) in your environment or .env file.

Upload scan:
  UPLOAD_SCAN_BLOCKED stops the build. Inspect the source or ask Dibbla support
  to review the reference. For UPLOAD_SCAN_INCOMPLETE, try the Deploy again.
  With --json, read api_error_code and attempt_id.

Output modes:
  When stdout is a TTY, dibbla streams a live build view with per-step
  progress. In CI or when piped, it switches to ISO-timestamped log lines
  (no cursor moves, grep-friendly). --quiet collapses success to one line;
  --json emits a single structured object that scripts can parse with jq.
  On build failure --verbose-build asks the server to ship the full build
  log instead of relying on parsed compile diagnostics alone.

Examples:
  dibbla deploy              # Deploy current directory
  dibbla deploy ./myapp      # Deploy specific directory
  dibbla deploy --alias my-api  # Deploy with custom alias name
  dibbla deploy -m "feat: add /healthz endpoint"   # Set VCS commit subject
  dibbla deploy --update     # Rolling update (zero downtime)
  dibbla deploy --force      # Recreate existing alias after a successful build (brief restart); variables and secrets are kept
  dibbla deploy --cpu 500m --memory 512Mi --port 3000
  dibbla deploy --service web --cpu-request 100m --cpu-limit 1 --memory-request 1Gi --memory-limit 2560Mi
  dibbla deploy -e NODE_ENV=production -e LOG_LEVEL=info
  dibbla deploy --env-file ../secrets/.env.prod              # Bulk-load env vars from a file
  dibbla deploy --env-file ../secrets/.env.prod -e LOG_LEVEL=debug  # File as base, -e overrides one key
  dibbla deploy --env-file .env.prod --replace-env           # The file becomes the app's whole set of variables
  dibbla deploy --favicon https://example.com/favicon.ico
  dibbla deploy --app-users anyone_who_signs_in            # External: anyone who signs in gets in
  dibbla deploy --app-users teams_and_people               # Internal: chosen teams and people
  dibbla deploy --quiet      # Single-line success/failure (script-friendly)
  dibbla deploy --json       # Structured JSON output for jq / agents

Variables:
  The app's variables are stored by Dibbla. -e, --env-file and dibbla.yaml
  environment: set them by name; every other variable stays as it is, also
  on --force, a dibbla.yaml deploy and a rollback. A name removed from
  dibbla.yaml is kept and named in the warnings. --replace-env makes this
  deploy's variables (-e, --env-file and dibbla.yaml environment:) the
  app's whole set and removes the rest. Secrets are never touched.

` + appusers.HelpSection + `
  Changing it on an app that exists needs an organization owner or admin,
  or the app's owner. dibbla.yaml can set it per public service
  (auth.app_type, auth.app_users).

Resource flags:
  One service is selected automatically. Apps with multiple services require
  --service; a missing or unknown selection lists valid service names and changes
  nothing. Resource flags also work with dibbla.yaml. A missing request or limit
  inherits organization defaults then platform defaults; request must not exceed
  limit. --cpu/--memory set both and cannot be mixed with separate fields for the
  same dimension. Low memory requests warn about eviction risk.

Linked folders:
  In a folder connected to its app (dibbla clone / dibbla link) a deploy is
  a commit and a push: everything tracked and untracked (.gitignore honoured)
  is committed with -m, pushed to main, and the deploy the push started is
  followed to the end. Nothing new since main → "nothing new to deploy"
  (--force -m "…" redeploys the same tree as a new commit). main at Dibbla
  ahead of the folder → refused (see Starting version). --update is the
  default there (a push is a rolling update); runtime flags such as --env,
  --port or --cpu are refused — use dibbla apps update or dibbla.yaml.
  Where you are not allowed to git push to the app, the same command uploads
  the folder instead (nothing is committed; .gitignore still holds).

Starting version:
  Dibbla refuses a deploy from a copy that is behind the app's latest version,
  so nobody replaces a colleague's newer code without knowing. The refusal says
  who deployed what and when; nothing is changed and the exit code is 22.
  A linked folder's git history says which version it started from. Any other
  folder is asked about once, at its first deploy of an app that already has a
  version ("Ada deployed this app on … Is your copy up to date?"); after that
  Dibbla compares by itself. Without a terminal there is nobody to ask, so that
  first deploy is refused.
  To catch up: dibbla clone <app> --into <new folder>, bring your changes over,
  test, and deploy from there.
  A CI job that deploys from its own checkout has nobody to ask and is refused
  too, unless it names the version its code started from:
  --starting-version <commit>. Use the version of that job's last successful
  deploy ("commit_sha" in its --json output). Do not look up the latest version
  right before the deploy and pass that: the check then checks nothing, and a
  colleague's newer code is replaced without a trace. Easiest is to make GitHub
  the app's code source.
  --force-overwrite is DANGEROUS: it replaces the newer version, and changes in
  it that your copy lacks stop running. It asks you to type the app's name and
  cannot be used without a terminal. --force is something else: it recreates
  the running app and never skips this check.`,
	Args: cobra.MaximumNArgs(1),
	Run:  runDeploy,
}

func init() {
	deployCmd.Flags().BoolVarP(&deployForce, "force", "f", false, "Recreate the deployment after a successful build if the alias already exists (brief restart; a failed build leaves the running app untouched)")
	deployCmd.Flags().BoolVarP(&deployUpdate, "update", "u", false, "Rolling update of existing deployment (zero downtime)")
	deployCmd.Flags().StringVarP(&deployAlias, "alias", "a", "", "Custom alias name (default: directory name)")
	deployCmd.Flags().StringArrayVarP(&deployEnv, "env", "e", nil, "Set env var KEY=value (repeatable; overrides --env-file)")
	deployCmd.Flags().StringVar(&deployEnvFile, "env-file", "", "Load env vars from a .env-style file (base layer; -e overrides individual keys)")
	deployCmd.Flags().BoolVar(&deployReplaceEnv, "replace-env", false, "Make this deploy's variables the app's whole set: every other variable is removed (secrets are not touched)")
	deployCmd.Flags().BoolVar(&deployAllowSecretEnv, "allow-secret-env", false, "Send env vars that look like secrets anyway, because they are not (a secret belongs in 'dibbla secrets set')")
	deployCmd.Flags().StringVar(&deployService, "service", "", "Select the service for resource flags; required for apps with multiple services")
	deployCmd.Flags().StringVar(&deployCPU, "cpu", "", "CPU request and limit (e.g. 500m)")
	deployCmd.Flags().StringVar(&deployMemory, "memory", "", "Memory request and limit (e.g. 512Mi)")
	deployCmd.Flags().StringVar(&deployCPURequest, "cpu-request", "", "cpu request per service; missing counterpart inherits organization/platform defaults")
	deployCmd.Flags().StringVar(&deployCPULimit, "cpu-limit", "", "cpu limit per service; missing counterpart inherits organization/platform defaults")
	deployCmd.Flags().StringVar(&deployMemoryRequest, "memory-request", "", "memory request per service; missing counterpart inherits organization/platform defaults")
	deployCmd.Flags().StringVar(&deployMemoryLimit, "memory-limit", "", "memory limit per service; missing counterpart inherits organization/platform defaults")
	deployCmd.Flags().StringVar(&deployPort, "port", "", "Container port (e.g. 3000)")
	deployCmd.Flags().StringVar(&deployFavicon, "favicon", "", "Favicon URL (e.g. https://example.com/favicon.ico)")
	deployCmd.Flags().StringVar(&deployAppType, "app-type", "", appusers.AppTypeFlagHelp)
	deployCmd.Flags().StringVar(&deployAppUsers, "app-users", "", appusers.AppUsersFlagHelp)
	deployCmd.Flags().BoolVar(&deployRequireLogin, "require-login", false, "Require authentication to access the app (older; --app-users is the newer way. Changing it on an existing app needs an org owner/admin or the app's owner)")
	deployCmd.Flags().StringVar(&deployAccessPolicy, "access-policy", "", "Access policy: all_members or invite_only (older; --app-users is the newer way. Changing it on an existing app needs an org owner/admin or the app's owner)")
	deployCmd.Flags().StringArrayVar(&deployGoogleScopes, "google-scopes", nil, "Google OAuth scope URL (repeatable)")
	deployCmd.Flags().StringArrayVar(&deployMicrosoftScopes, "microsoft-scopes", nil, "Microsoft Graph scope, e.g. Files.ReadWrite (repeatable)")
	deployCmd.Flags().StringVarP(&deployMessage, "message", "m", "", "Deploy message, used as the VCS commit subject (e.g. \"fix: handle null user\")")
	deployCmd.Flags().BoolVar(&deployQuiet, "quiet", false, "Suppress build progress; print one line on success/failure")
	deployCmd.Flags().BoolVar(&deployJSON, "json", false, "Emit a single structured JSON object on completion")
	deployCmd.Flags().BoolVar(&deployVerboseBuild, "verbose-build", false, "On build failure, request the full server build log instead of just the elided tail")
	deployCmd.Flags().StringVar(&deployTargetEnv, "target-env", "", "Manifest env name to resolve (e.g. prod, staging, dev). Defaults to 'prod' server-side.")
	deployCmd.Flags().StringArrayVar(&deployProfiles, "profile", nil, "Activate a manifest profile (repeatable)")
	deployCmd.Flags().BoolVar(&deployNoPublic, "no-public", false, "Allow deploy with no public:true service (worker-only)")
	deployCmd.Flags().BoolVar(&deploySkipReview, "skip-review", false, "Skip the REVIEW.md + handbook pre-deploy gate (use sparingly)")
	deployCmd.MarkFlagsMutuallyExclusive("force", "update")
	deployCmd.MarkFlagsMutuallyExclusive("quiet", "json")
	deployCmd.MarkFlagsMutuallyExclusive("cpu", "cpu-request")
	deployCmd.MarkFlagsMutuallyExclusive("cpu", "cpu-limit")
	deployCmd.MarkFlagsMutuallyExclusive("memory", "memory-request")
	deployCmd.MarkFlagsMutuallyExclusive("memory", "memory-limit")

}

func runDeploy(cmd *cobra.Command, args []string) {
	if cmd.Flags().Changed("from-github") {
		runDeployFromGitHubCmd(cmd, args)
		return
	}
	cfg := config.Load()
	requireToken(cfg)

	path := "."
	if len(args) > 0 {
		path = args[0]
	}

	absPath, err := filepath.Abs(path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "✗ invalid path: %v\n", err)
		os.Exit(1)
	}
	if _, err := os.Stat(absPath); os.IsNotExist(err) {
		fmt.Fprintf(os.Stderr, "✗ directory not found: %s\n", absPath)
		os.Exit(1)
	}

	if !deploySkipReview {
		if missing := checkReviewArtifacts(absPath); len(missing) > 0 {
			if deployJSON {
				writeReviewGateJSON(os.Stdout, missing)
			} else {
				writeReviewGateError(os.Stderr, missing)
			}
			os.Exit(1)
		}
	}

	// A folder linked to its app deploys the way git push does — one
	// history, the customer's own commit (DIB-906). See deploy_git.go.
	if top, remote, target, ok := linkedFolder(absPath); ok {
		if host := hostMismatch(cfg.APIURL, target, cloneHostOf(cfg.APIURL, cfg.APIToken)); host != "" {
			fmt.Fprintf(os.Stderr, "✗ this folder is linked to %s on %s, but you are logged in to %s.\n", target.App, target.Host, host)
			fmt.Fprintln(os.Stderr, "  hint: dibbla context use <name> to switch, or deploy from a folder that is not linked.")
			os.Exit(1)
		}
		latest := latestOnce(cfg, target.App)
		if uploadFromLinked(latest) {
			if !checkLinkedAlias(os.Stderr, target.App) {
				os.Exit(1)
			}
			os.Exit(runUpload(cmd, cfg, uploadSource{Path: absPath, App: target.App, Remote: remote, Latest: latest}))
		}
		if !checkGitModeFlags(cmd, os.Stderr, target.App) {
			os.Exit(1)
		}
		registerGitCredentialHelper(gitlink.RemoteURL(top, remote), cfg.APIURL, os.Stderr)
		// --json and --quiet promise stdout to one object / one line; the
		// commit and push narration then goes to stderr.
		progress := io.Writer(os.Stdout)
		if deployJSON || deployQuiet {
			progress = os.Stderr
		}
		os.Exit(runGitDeploy(gitDeployInput{
			Dir: top, Remote: remote, Branch: "main", App: target.App,
			Message: deployMessage, Force: deployForce,
			APIURL: cfg.APIURL, APIToken: cfg.APIToken, Refuse: refuseDeploy,
		}, progress, os.Stderr, followDeployOperation(cfg.APIURL, cfg.APIToken)))
	}

	app := deployAlias
	if app == "" {
		app = filepath.Base(absPath)
	}
	os.Exit(runUpload(cmd, cfg, uploadSource{Path: absPath, App: app, Latest: latestOnce(cfg, app)}))
}

// uploadSource is the folder one upload deploys.
type uploadSource struct {
	Path string
	App  string
	// Remote is the Dibbla remote of a linked folder, "" for any other.
	Remote string
	Latest func() (*vcs.Info, error)
}

// runUpload deploys a folder as an archive and returns the exit code.
func runUpload(cmd *cobra.Command, cfg *config.Config, src uploadSource) int {
	var legacyAccess []string
	for _, f := range []string{"require-login", "access-policy"} {
		if cmd.Flags().Changed(f) {
			legacyAccess = append(legacyAccess, "--"+f)
		}
	}
	appType, appUsers, err := appusers.CheckFlags(deployAppType, deployAppUsers, legacyAccess)
	if err != nil {
		fmt.Fprintf(os.Stderr, "✗ %v\n", err)
		return 5
	}

	folder := folderAppOf(cfg, src.App, src.Path)
	known := deployStartingVersion
	if cmd.Flags().Changed("starting-version") && !commitID.MatchString(known) {
		fmt.Fprintln(os.Stderr, "✗ --starting-version takes a commit: 7 to 40 characters, 0-9 and a-f.")
		return 1
	}
	if known == "" {
		known = folder.recorded()
	}
	var files []string
	update := deployUpdate
	if src.Remote != "" {
		if deployStartingVersion == "" {
			fetched := gitlink.Fetch(src.Path, src.Remote, io.Discard) == nil
			known = gitlink.StartingVersion(src.Path, src.Remote, "main", known, fetched)
		}
		if files, err = gitlink.Files(src.Path); err != nil {
			fmt.Fprintf(os.Stderr, "✗ %v\n", err)
			return 1
		}
		// The app exists; a rolling update is what a push does too.
		update = !deployForce
	}
	start, refusal := startingVersion{
		App: src.App, Known: known, Overwrite: deployForceOverwrite,
		Latest: src.Latest, Interactive: interactive(), In: os.Stdin, Out: os.Stderr,
	}.settle()
	if refusal != nil {
		return refuseDeploy(refusal)
	}

	r := selectRenderer()

	opts := deploypkg.Options{
		APIURL:          cfg.APIURL,
		APIToken:        cfg.APIToken,
		Path:            src.Path,
		Force:           deployForce,
		Update:          update,
		Alias:           src.App,
		Env:             deployEnv,
		EnvFile:         deployEnvFile,
		ReplaceEnv:      deployReplaceEnv,
		AllowSecretEnv:  deployAllowSecretEnv,
		Service:         deployService,
		CPU:             deployCPU,
		CPURequest:      deployCPURequest,
		CPULimit:        deployCPULimit,
		MemoryRequest:   deployMemoryRequest,
		MemoryLimit:     deployMemoryLimit,
		Memory:          deployMemory,
		Port:            deployPort,
		FaviconURL:      deployFavicon,
		RequireLogin:    deployRequireLogin,
		AccessPolicy:    deployAccessPolicy,
		AppType:         appType,
		AppUsers:        appUsers,
		GoogleScopes:    deployGoogleScopes,
		MicrosoftScopes: deployMicrosoftScopes,
		Message:         deployMessage,
		VerboseBuild:    deployVerboseBuild,
		TargetEnv:       deployTargetEnv,
		Profiles:        deployProfiles,
		NoPublic:        deployNoPublic,
		SkipReview:      deploySkipReview,
		MCPAddress:      mcp.ServerAddress,
		StartingVersion: start,
		ForceOverwrite:  deployForceOverwrite,
		Files:           files,
	}

	code, version := runWithRenderer(opts, r)
	if err := folder.record(version); err != nil {
		fmt.Fprintf(os.Stderr, "%s could not remember the version this folder was deployed as: %v\n", platform.Icon("⚠", "[!]"), err)
	}
	if code == 0 && src.Remote != "" && deployForceOverwrite {
		fmt.Fprintf(os.Stderr, "This folder's git history does not have the version you just deployed. Before the next deploy: git fetch %s && git reset %s/main (your files stay as they are).\n", src.Remote, src.Remote)
	}
	return code
}

// latestOnce asks the server for app's latest version, at most once.
func latestOnce(cfg *config.Config, app string) func() (*vcs.Info, error) {
	return sync.OnceValues(func() (*vcs.Info, error) {
		return vcs.GetInfo(cfg.APIURL, cfg.APIToken, app)
	})
}

// runWithRenderer executes the deploy and guarantees the renderer sees a
// terminal event. deploy.Run can fail before the server stream produces
// one — local manifest validation, archive creation, the 50 MB limit,
// network errors before NDJSON negotiation — and without this the error
// would never render and the process would exit 0.
//
// version is the version of the app's code the deploy left running, "" when it
// failed or the server does not say.
func runWithRenderer(opts deploypkg.Options, r render.Renderer) (code int, version string) {
	tr := &terminalTracking{Renderer: r}
	_, err := deploypkg.Run(opts, tr)
	var lost *deploypkg.StreamLostError
	if errors.As(err, &lost) && !tr.sawTerminal {
		tr.OnEvent(render.DeployEvent{
			Type: "error",
			Error: &render.DeployError{
				APIError: &render.APIError{Code: render.CodeConnectionLost, Message: lost.Message()},
			},
		})
	} else if err != nil && !tr.sawTerminal {
		tr.OnEvent(render.DeployEvent{
			Type: "error",
			Error: &render.DeployError{
				APIError: &render.APIError{Code: "CLI_ERROR", Message: err.Error()},
			},
		})
	}
	if d := tr.result; d != nil {
		if version = d.Deployment.CommitSHA; version == "" {
			version = d.VCSCommit
		}
	}
	return r.OnDone(), version
}

// terminalTracking wraps a Renderer and records whether a terminal event
// (result or error) ever reached it, so runWithRenderer can tell a
// stream-rendered failure apart from one that died before the stream.
type terminalTracking struct {
	render.Renderer
	sawTerminal bool
	result      *render.DeployResult
}

func (t *terminalTracking) OnEvent(ev render.DeployEvent) {
	if ev.Type == "result" || ev.Type == "error" {
		t.sawTerminal = true
	}
	if ev.Type == "result" {
		t.result = ev.Result
	}
	t.Renderer.OnEvent(ev)
}

// selectRenderer picks an output renderer based on flags and stdout type.
// Order: --json > --quiet > TTY (interactive) > log (CI / piped).
// platform.IsCI is used as a belt-and-braces fallback so that explicit CI
// env vars force the log renderer even if isatty is fooled by an
// allocated pty (some CI runners do this).
func selectRenderer() render.Renderer {
	switch {
	case deployJSON:
		return render.NewJSON(os.Stdout)
	case deployQuiet:
		return render.NewQuiet(os.Stdout)
	case isatty.IsTerminal(os.Stdout.Fd()) && !platform.IsCI():
		return render.NewTTY(os.Stdout, true)
	default:
		return render.NewLog(os.Stdout, os.Stderr)
	}
}
