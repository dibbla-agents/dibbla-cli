package cmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/AlecAivazis/survey/v2"
	"github.com/mattn/go-isatty"
	"github.com/spf13/cobra"

	"github.com/dibbla-agents/dibbla-cli/internal/apiclient"
	"github.com/dibbla-agents/dibbla-cli/internal/auth"
	"github.com/dibbla-agents/dibbla-cli/internal/config"
	"github.com/dibbla-agents/dibbla-cli/internal/contextcfg"
	"github.com/dibbla-agents/dibbla-cli/internal/credential"
	"github.com/dibbla-agents/dibbla-cli/internal/env"
	"github.com/dibbla-agents/dibbla-cli/internal/platform"
)

// acquiredCredential is what a login attempt yields. SessionID is set only by
// the browser flow — a pasted --api-key is a user API token, which has no
// server-side session to record or later end.
type acquiredCredential struct {
	Token     string
	SessionID string
}

var (
	loginAPIKey     string
	loginBrowser    bool
	loginDevice     bool
	loginAPIURL     string
	loginWriteEnv   bool
	loginNoKeychain bool
	loginContext    string
	loginNoSwitch   bool
	loginNewToken   bool
)

// apiKeysPath is the page in the dibbla web app where users mint API tokens,
// relative to that instance's app URL. Displayed whenever we direct the user to
// --api-key. The route is "/api-keys" (defined in auth-ui/src/App.tsx) —
// earlier copies of this CLI pointed at /settings/api-tokens, which has never
// existed.
const apiKeysPath = "/api-keys"

// apiKeysURLFor returns the token page on the instance being logged in to,
// rather than always Dibbla's production portal.
//
// Telling someone logging in to api.haja.fatshark.se to mint their token at
// app.dibbla.com is not a cosmetic wrong link: it sends them to a different
// company's product to create a credential that would not work. auth.DeriveAppURL
// is the same api.->app. rewrite the browser flow already uses, so the two
// cannot disagree about where an instance's UI lives.
func apiKeysURLFor(apiBaseURL string) string {
	if apiBaseURL == "" || apiBaseURL == config.DefaultAPIURL {
		return config.DefaultAppURL + apiKeysPath
	}
	if derived, err := auth.DeriveAppURL(apiBaseURL); err == nil && derived != "" {
		return derived + apiKeysPath
	}
	// An instance whose app URL cannot be derived gets no guess: a wrong URL
	// is worse than none, and the surrounding messages still name --api-key.
	return ""
}

// mintTokenAt renders "create one at <url>" only when there is a URL worth
// naming, so a non-derivable instance does not print a dangling sentence.
func mintTokenAt(apiBaseURL string) string {
	if u := apiKeysURLFor(apiBaseURL); u != "" {
		return "create one at " + u
	}
	return "create one in that instance's web UI, under API keys"
}

var loginCmd = &cobra.Command{
	Use:   "login [api_url]",
	Short: "Log in and store API credentials securely",
	Long: `Authenticate with the Dibbla API and store your token in the OS credential store.

By default uses https://api.dibbla.com. To target a different endpoint:
  dibbla login api.dibbla.net                  # positional arg
  dibbla login --api-url https://api.dibbla.net  # --api-url flag (mutually exclusive with positional)

Ways to log in:
  (interactive)        Run in a real terminal and pick "Log in with browser",
                       "Log in with a code" or "Paste an API token".
  --browser            Skip the menu and go straight to browser login. Works in non-TTY
                       contexts (Claude Code ! prefix, scripted shells, agentic tooling)
                       when this machine has a local browser. Not over SSH: the login
                       returns to a localhost server on this host, which the browser on
                       your laptop cannot reach.
  --device             Log in with a code: the CLI prints a short code and an address.
                       Open the address on any device where you are signed in (your
                       laptop, your phone), check the code and approve. For SSH sessions,
                       containers and remote machines without a browser. Chosen
                       automatically over SSH and when no browser can be opened.
  --api-key <token>    Provide an API token you created in the web UI; works anywhere.

CI and other automation (no person to approve a login):
  Create an API token in the web UI under API keys and set it as DIBBLA_API_TOKEN
  (and DIBBLA_API_URL for another instance) in the job's environment or ./.env.
  Every dibbla command reads it; no login step is needed. Or run
  dibbla login --api-key "$DIBBLA_API_TOKEN" --no-keychain to check it.

Persistence:
  (default)            Token + URL stored in the OS keyring (macOS Keychain, Windows
                       Credential Manager, libsecret/pass on Linux).
  --write-env          Also write DIBBLA_API_TOKEN + DIBBLA_API_URL to ./.env in the
                       current directory (atomic, preserves existing keys/comments) and
                       ensure .env is listed in ./.gitignore.
  --no-keychain        Skip all machine-wide persistence — validate only. Useful on cloud
                       VMs / SSH / Docker where libsecret/gnome-keyring isn't
                       installed. Combine with --write-env to persist credentials
                       to the project's .env instead.

Device login and browser login open a CLI session that lasts while you use it (it ends
after 30 days unused, or 90 days at most); dibbla logout ends it.`,
	Args: cobra.MaximumNArgs(1),
	Run:  runLogin,
}

func init() {
	loginCmd.Flags().StringVar(&loginAPIKey, "api-key", "", "API token (if omitted, you will be prompted)")
	loginCmd.Flags().BoolVar(&loginBrowser, "browser", false, "Use browser-based OAuth directly; works in non-TTY contexts (Claude Code, agentic tools)")
	loginCmd.Flags().BoolVar(&loginDevice, "device", false, "Log in with a code you approve on another device (SSH, containers, machines without a browser)")
	loginCmd.Flags().StringVar(&loginAPIURL, "api-url", "", "API endpoint URL (alternative to the positional arg; mutually exclusive with it)")
	loginCmd.Flags().BoolVar(&loginWriteEnv, "write-env", false, "After validation, write DIBBLA_API_TOKEN + DIBBLA_API_URL to ./.env and ensure .env is in ./.gitignore")
	loginCmd.Flags().BoolVar(&loginNoKeychain, "no-keychain", false, "Do not persist credentials to the OS keyring — useful on cloud VMs / SSH where keyring services are not installed")
	// NOTE: this shadows the root persistent --context flag, deliberately.
	// Theirs names the context to READ; this one names the context to WRITE.
	// So `dibbla login --context x` adds or refreshes context x — it does not
	// set a read override for this invocation.
	loginCmd.Flags().BoolVar(&loginNewToken, "new-token", false, "Start a fresh session even if the stored one still works")
	loginCmd.Flags().StringVar(&loginContext, "context", "", "Name the context to create or refresh (default: derived from the API URL, or the existing context with that URL)")
	loginCmd.Flags().BoolVar(&loginNoSwitch, "no-switch", false, "Store the login without making it the context in use")
}

func runLogin(cmd *cobra.Command, args []string) {
	// A mistyped $DIBBLA_CREDENTIAL_STORE is refused here rather than silently
	// read as "auto": this is the one command where the user is choosing where
	// the token goes, and believing you have pinned the store when you have
	// not is exactly the confusion the override exists to remove.
	if err := credential.ValidateStorePreference(); err != nil {
		fmt.Printf("%s Error: %v\n", platform.Icon("❌", "[X]"), err)
		os.Exit(1)
	}

	baseURL, err := resolveLoginBaseURL(args)
	if err != nil {
		fmt.Printf("%s Error: %v\n", platform.Icon("❌", "[X]"), err)
		os.Exit(1)
	}
	if baseURL == "" {
		fmt.Printf("%s Error: Invalid API URL\n", platform.Icon("❌", "[X]"))
		os.Exit(1)
	}

	cred := acquiredCredential{Token: strings.TrimSpace(loginAPIKey)}

	// Reuse before minting. Re-running `dibbla login` against a context whose
	// credential still works used to open another server-side session every
	// time, and nothing ever closed the old ones — the accumulation DIB-416
	// exists to stop. Someone who genuinely wants a fresh one asks for it.
	if cred.Token == "" && canReuseExistingLogin() {
		if name, ok := reusableContextCredential(baseURL); ok {
			fmt.Printf("%s Already logged in to %s as context %s — the stored credential still works.\n"+
				"  Nothing was created. Use --new-token to start a fresh session anyway.\n",
				platform.Icon("✅", "[OK]"), baseURL, name)
			return
		}
	}

	token := cred.Token
	if token == "" && loginBrowser && loginDevice {
		fmt.Printf("%s Error: choose one of --browser and --device\n", platform.Icon("❌", "[X]"))
		os.Exit(1)
	}
	if token == "" && loginDevice {
		session, err := deviceLogin(baseURL)
		if err != nil {
			fmt.Printf("%s Error: %v\n", platform.Icon("❌", "[X]"), err)
			os.Exit(1)
		}
		cred = acquiredCredential{Token: strings.TrimSpace(session.Token), SessionID: session.ID}
		token = cred.Token
	}
	if token == "" && loginBrowser {
		// Over SSH the localhost-callback browser flow can't complete —
		// the callback URL points at this host's loopback, not the
		// user's laptop. Refuse with a useful pointer instead of
		// hanging for 5 minutes on a callback that will never arrive.
		if auth.IsSSHSession() {
			fmt.Printf("%s --browser cannot complete login over SSH.\n"+
				"  The login returns to a localhost server on this host,\n"+
				"  which your laptop's browser cannot reach. Use either:\n\n"+
				"    dibbla login --device               (approve a code on your laptop or phone)\n"+
				"    dibbla login --api-key <token>      (%s)\n"+
				"    DIBBLA_API_TOKEN=<token> dibbla ... (CI and automation)\n",
				platform.Icon("❌", "[X]"), mintTokenAt(baseURL))
			os.Exit(1)
		}
		// Skip the interactive survey menu — go directly to browser OAuth.
		// Safe in non-TTY contexts because the browser flow uses a localhost
		// callback server for token delivery, not stdin.
		session, err := browserLogin(baseURL)
		if err != nil {
			fmt.Printf("%s Error: %v\n", platform.Icon("❌", "[X]"), err)
			os.Exit(1)
		}
		cred = acquiredCredential{Token: strings.TrimSpace(session.Token), SessionID: session.ID}
		token = cred.Token
	}
	if token == "" {
		var err error
		cred, err = acquireToken(baseURL)
		if err != nil {
			fmt.Printf("%s Error: %v\n", platform.Icon("❌", "[X]"), err)
			os.Exit(1)
		}
		token = strings.TrimSpace(cred.Token)
		if token == "" {
			fmt.Printf("%s Error: API token is required\n", platform.Icon("❌", "[X]"))
			os.Exit(1)
		}
	}

	if err := apiclient.ValidateToken(baseURL, token); err != nil {
		if apiErr, ok := err.(*apiclient.APIError); ok {
			fmt.Printf("%s Error: %s\n", platform.Icon("❌", "[X]"), apiErr.Message)
			os.Exit(apiclient.ExitCodeForStatus(apiErr.StatusCode))
		}
		fmt.Printf("%s Error: %v\n", platform.Icon("❌", "[X]"), err)
		os.Exit(1)
	}

	var stored loginStorage
	if !loginNoKeychain {
		var err error
		stored, err = storeLoginAsContext(baseURL, token, cred.SessionID)
		if err != nil {
			fmt.Printf("%s Error: %v\n", platform.Icon("❌", "[X]"), err)
			os.Exit(1)
		}
		if stored.Store == credential.StoreFile {
			fmt.Printf("%s No OS keyring on this host: %v\n"+
				"  Stored credentials in %s — %s\n",
				platform.Icon("⚠", "[!]"), stored.FallbackReason,
				credential.ContextTokenFilePath(stored.Context), credential.PlaintextWarning)
		}
	}
	usedFileFallback := stored.Store == credential.StoreFile
	ctxName := stored.Context
	switched := stored.Switched

	// git push/pull/clone against this instance read the login through the
	// credential helper; register it now so "logged in" means git works too.
	// --no-keychain leaves nothing for the helper to read, so nothing is
	// registered either.
	if !loginNoKeychain {
		setupGitCredentialHelper(baseURL)
	}

	if loginWriteEnv {
		if err := writeEnvAndGitignore(token, baseURL); err != nil {
			fmt.Printf("%s Error: %v\n", platform.Icon("❌", "[X]"), err)
			os.Exit(1)
		}
	}

	switch {
	case loginNoKeychain && loginWriteEnv:
		fmt.Printf("%s Validated %s (keychain skipped, credentials in .env)\n", platform.Icon("✅", "[OK]"), baseURL)
	case loginNoKeychain:
		fmt.Printf("%s Validated %s (keychain skipped — re-run with --write-env to persist, or re-run without --no-keychain)\n", platform.Icon("✅", "[OK]"), baseURL)
	case usedFileFallback && loginWriteEnv:
		fmt.Printf("%s Logged in to %s as context %s (credentials in %s and .env)\n",
			platform.Icon("✅", "[OK]"), baseURL, ctxName, credential.ContextTokenFilePath(ctxName))
	case usedFileFallback:
		fmt.Printf("%s Logged in to %s as context %s (credentials in %s)\n",
			platform.Icon("✅", "[OK]"), baseURL, ctxName, credential.ContextTokenFilePath(ctxName))
	case loginWriteEnv:
		fmt.Printf("%s Logged in to %s as context %s (credentials also written to .env)\n",
			platform.Icon("✅", "[OK]"), baseURL, ctxName)
	default:
		fmt.Printf("%s Logged in to %s as context %s\n", platform.Icon("✅", "[OK]"), baseURL, ctxName)
	}
	if ctxName != "" && !switched {
		fmt.Printf("%s Left in place: the context in use is unchanged. Switch with `dibbla context use %s`.\n",
			platform.Icon("ℹ", "[i]"), ctxName)
	}

	// If env vars are shadowing the just-saved credentials (the classic
	// stale-tmux-env footgun), warn now — at the moment of creation —
	// rather than letting the user discover it on the next 401. We
	// suppress when --no-keychain was used without --write-env: in that
	// case nothing was actually persisted to be shadowed and the hint's
	// "saved credentials" wording would be misleading.
	if !(loginNoKeychain && !loginWriteEnv) {
		if hint := apiclient.AuthShadowHint(); hint != "" {
			fmt.Printf("%s %s\n", platform.Icon("⚠", "[!]"), hint)
		}
	}
}

// writeEnvAndGitignore persists DIBBLA_API_TOKEN + DIBBLA_API_URL into
// ./.env and ensures ./.gitignore lists .env. A failure to patch .gitignore
// is warned about but does not fail the command — the .env is already
// safely written and the command's primary job (materializing credentials)
// has succeeded.
func writeEnvAndGitignore(token, baseURL string) error {
	wd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("get working directory: %w", err)
	}
	envPath := filepath.Join(wd, ".env")
	gitignorePath := filepath.Join(wd, ".gitignore")

	written, err := env.MergeEnvFile(envPath, map[string]string{
		"DIBBLA_API_TOKEN": token,
		"DIBBLA_API_URL":   baseURL,
	})
	if err != nil {
		return fmt.Errorf("write %s: %w", envPath, err)
	}
	fmt.Printf("%s Wrote %s to %s\n", platform.Icon("✅", "[OK]"), strings.Join(written, ", "), envPath)

	modified, gerr := env.EnsureGitignoreEntry(gitignorePath)
	if gerr != nil {
		fmt.Printf("%s Warning: failed to update %s: %v\n", platform.Icon("⚠️", "[!]"), gitignorePath, gerr)
		return nil
	}
	if modified {
		fmt.Printf("%s Added .env to %s\n", platform.Icon("✅", "[OK]"), gitignorePath)
	}
	return nil
}

// acquireToken presents the user with a choice of login methods and returns an API token.
func acquireToken(baseURL string) (acquiredCredential, error) {
	interactive := isatty.IsTerminal(os.Stdin.Fd()) || isatty.IsCygwinTerminal(os.Stdin.Fd())

	// No browser can reach this machine's loopback — an SSH session, or a
	// Linux box without a desktop. Log in with a code instead (DIB-3315): it
	// needs no stdin and no browser here, so it suits a remote terminal and an
	// agent's shell alike. Before device login this branch could only ask for
	// a pasted API token, or refuse outright when non-interactive.
	if reason := noLocalBrowser(); reason != "" {
		fmt.Printf("%s %s — logging in with a code instead.\n"+
			"  (In CI, set DIBBLA_API_TOKEN instead; or use --api-key <token>.)\n\n",
			platform.Icon("ℹ", "[i]"), reason)
		session, err := runDeviceLogin(baseURL)
		if err != nil {
			return acquiredCredential{}, err
		}
		return acquiredCredential{Token: session.Token, SessionID: session.ID}, nil
	}

	if !interactive {
		return acquiredCredential{}, fmt.Errorf("non-interactive terminal detected. Use one of:\n"+
			"  --browser         opens your browser (works in Claude Code, agentic shells)\n"+
			"  --device          prints a code to approve on any device where you are signed in\n"+
			"  --api-key TOK     pass a token (%s)\n"+
			"  env DIBBLA_API_TOKEN=...   for CI and automation", mintTokenAt(baseURL))
	}

	const (
		optBrowser  = "Log in with browser"
		optDevice   = "Log in with a code (approve on another device)"
		optAPIToken = "Paste an API token"
	)

	var method string
	prompt := &survey.Select{
		Message: "How would you like to log in?",
		Options: []string{optBrowser, optDevice, optAPIToken},
	}
	if err := survey.AskOne(prompt, &method); err != nil {
		return acquiredCredential{}, err
	}

	switch method {
	case optBrowser:
		session, err := browserLogin(baseURL)
		if err != nil {
			return acquiredCredential{}, err
		}
		return acquiredCredential{Token: session.Token, SessionID: session.ID}, nil
	case optDevice:
		session, err := deviceLogin(baseURL)
		if err != nil {
			return acquiredCredential{}, err
		}
		return acquiredCredential{Token: session.Token, SessionID: session.ID}, nil
	default:
		return pastedCredential(baseURL)
	}
}

// pastedCredential wraps promptAPIToken. A pasted token carries no session id:
// it is a user API token the person minted themselves, and logout must not try
// to revoke something it did not issue.
func pastedCredential(baseURL string) (acquiredCredential, error) {
	tok, err := promptAPIToken(baseURL)
	if err != nil {
		return acquiredCredential{}, err
	}
	return acquiredCredential{Token: tok}, nil
}

// canReuseExistingLogin reports whether reuse is even on the table.
//
// Reuse means this command does nothing, which is only the right answer when
// the user asked for nothing beyond "log me in". Every flag below is a request
// to perform work that a short-circuit would silently skip:
//
//   - --new-token is an explicit request for a fresh session;
//   - --context names a context to create or refresh, which may not be the one
//     already holding a credential for this URL;
//   - --write-env has to write .env even when the credential is unchanged;
//   - --no-keychain changes where the credential is stored.
//
// Getting this wrong would be quiet: the command would print success and not
// do the thing that was asked.
func canReuseExistingLogin() bool {
	return !loginNewToken &&
		strings.TrimSpace(loginContext) == "" &&
		!loginWriteEnv &&
		!loginNoKeychain
}

// reusableContextCredential reports whether this API URL already has a context
// holding a credential the server still accepts.
//
// Read-only and deliberately silent about why it says no: an expired token, an
// empty keyring and a context that was never created should all simply lead to
// a normal login, not to three different diagnostics for something the user did
// not ask about.
func reusableContextCredential(baseURL string) (string, bool) {
	store, err := contextcfg.Load()
	if err != nil {
		return "", false
	}
	name := store.FindByURL(baseURL)
	if name == "" {
		return "", false
	}

	tok, err := credential.GetContextToken(name)
	if err != nil || strings.TrimSpace(tok) == "" {
		// Keyring miss is not decisive — this host may be using the file
		// fallback (Linux without libsecret, see storeLoginAsContext).
		tok, _, err = credential.GetContextTokenFile(name)
		if err != nil || strings.TrimSpace(tok) == "" {
			return "", false
		}
	}

	if err := apiclient.ValidateToken(baseURL, strings.TrimSpace(tok)); err != nil {
		return "", false
	}
	return name, true
}

// noLocalBrowserReason says why the browser flow cannot work on this machine,
// or "" when it can. Over SSH the browser is on the other side of the
// connection; on Linux without $DISPLAY/$WAYLAND_DISPLAY there is none.
// Seams for tests: which machine this is, and the device flow itself.
var (
	noLocalBrowser = noLocalBrowserReason
	runDeviceLogin = deviceLogin
)

func noLocalBrowserReason() string {
	if auth.IsSSHSession() {
		return "SSH session detected, so a browser cannot reach this machine"
	}
	if !auth.HasGraphicalSession() {
		return "No browser available on this machine"
	}
	return ""
}

// deviceLogin is `dibbla login --device` (DIB-3315): print a code and an
// address, wait for the person to approve it on another device.
func deviceLogin(apiBaseURL string) (*auth.CLISession, error) {
	flow := &auth.DeviceFlow{APIBaseURL: apiBaseURL}
	ctx := context.Background()
	dc, err := flow.Start(ctx, auth.DeviceName())
	if errors.Is(err, auth.ErrDeviceUnsupported) {
		return nil, fmt.Errorf("%s does not support logging in with a code yet.\n"+
			"  Use dibbla login --api-key <token> (%s),\n"+
			"  or set DIBBLA_API_TOKEN", apiBaseURL, mintTokenAt(apiBaseURL))
	}
	if err != nil {
		return nil, err
	}

	fmt.Printf("%s To log in, open this address on any device where you are signed in:\n\n"+
		"    %s\n\n"+
		"  and enter the code:\n\n"+
		"    %s\n\n",
		platform.Icon("🔑", "[>]"), dc.VerificationURI, dc.UserCode)
	if dc.VerificationURIComplete != "" {
		fmt.Printf("  Or open %s\n  and check that it shows the same code.\n\n", dc.VerificationURIComplete)
	}
	fmt.Printf("Waiting for approval... the code is valid for %d minutes (press Ctrl+C to cancel)\n",
		(dc.ExpiresIn+59)/60)

	session, err := flow.Poll(ctx, dc)
	if err != nil {
		return nil, err
	}
	fmt.Printf("%s Approved.\n", platform.Icon("✅", "[OK]"))
	return session, nil
}

// browserLogin performs the browser-based OAuth login flow.
func browserLogin(apiBaseURL string) (*auth.CLISession, error) {
	// Derive the app URL for the auth UI.
	appURL := config.DefaultAppURL
	if apiBaseURL != config.DefaultAPIURL {
		derived, err := auth.DeriveAppURL(apiBaseURL)
		if err != nil {
			return nil, fmt.Errorf("cannot determine app URL for %s: %w\nUse 'Paste an API token' instead", apiBaseURL, err)
		}
		appURL = derived
	}

	state, err := auth.GenerateState()
	if err != nil {
		return nil, err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	port, resultCh, shutdown := auth.StartCallbackServer(ctx, state)
	defer shutdown()

	loginURL := auth.BuildLoginURL(appURL, port, state)

	if auth.HasGraphicalSession() {
		fmt.Printf("%s Opening browser for login...\n", platform.Icon("🌐", "[>]"))
		if err := auth.OpenBrowser(loginURL); err != nil {
			// Browser didn't open — try clipboard, then print URL.
			if clipErr := auth.CopyToClipboard(loginURL); clipErr == nil {
				fmt.Printf("  %s Login URL copied to clipboard!\n", platform.Icon("📋", "[*]"))
			}
			fmt.Printf("  If the browser didn't open, visit:\n  %s\n", loginURL)
		}
	} else {
		// No $DISPLAY / $WAYLAND_DISPLAY: xdg-open would silently fail
		// (cmd.Start returns nil but the child dies after fork). Print
		// the URL as the primary instruction. Note this still won't
		// work over SSH — the localhost callback at port %d is on
		// this host, not the laptop — but the SSH gate upstream
		// already refuses that case, so reaching here implies a
		// non-SSH headless context where the user knows what they're
		// doing (e.g. a desktop session that lost its display).
		fmt.Printf("%s No graphical session detected. Open this URL in a browser\n"+
			"  on a machine that can reach 127.0.0.1:%d :\n\n  %s\n",
			platform.Icon("🌐", "[>]"), port, loginURL)
	}

	fmt.Println()
	fmt.Println("Waiting for browser login... (press Ctrl+C to cancel)")

	result := <-resultCh
	if result.Err != nil {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("login timed out after 5 minutes; try again or use --api-key")
		}
		return nil, result.Err
	}

	fmt.Printf("%s Browser login successful! Opening a CLI session...\n", platform.Icon("✅", "[OK]"))

	session, err := auth.ExchangeJWTForCLISession(apiBaseURL, result.Token)
	if err != nil {
		return nil, fmt.Errorf("failed to open a CLI session: %w", err)
	}

	// Linger briefly so the browser can finish loading the success page
	// (favicon, reflexive reload) before defer shutdown() above tears
	// down the listener. The grace timer inside StartCallbackServer
	// alone is bypassed: defer shutdown() runs as soon as this function
	// returns — right after token exchange, ~1s — well before the
	// timer fires. Machines where the callback cannot work at all use
	// device login instead (deviceLogin, DIB-3315).
	time.Sleep(auth.CallbackGracePeriod)

	return session, nil
}

// resolveLoginBaseURL picks the API URL to validate against, in order:
//  1. --api-url flag OR positional arg (explicit; mutually exclusive — error if both).
//  2. DIBBLA_API_URL env var.
//  3. DIBBLA_AUTH_SERVICE_URL env var (the name used by the dibbla-tasks
//     steprunner when injecting env into subprocesses — ensures `dibbla
//     login` invoked from inside a task file targets the same service
//     the parent CLI is logged into).
//  4. the ACTIVE CONTEXT's API URL, when there is one.
//  5. config.DefaultAPIURL.
//
// Step 4 is new with named contexts and fixes a sharp edge that predates them:
// a bare `dibbla login` while working against a customer instance used to fall
// straight through to production, silently re-targeting the user mid-session
// and — before contexts — destroying the credential they were using. Preferring
// the context they are actually on is what a re-login means.
//
// This is not circular the way reading back the token would be. --api-url and
// the positional argument still win, so setting a new target is unaffected;
// this only decides what "no target given" means, and "the one I am on" is a
// better answer than "production".
func resolveLoginBaseURL(args []string) (string, error) {
	flagURL := strings.TrimSpace(loginAPIURL)
	var posURL string
	if len(args) > 0 {
		posURL = strings.TrimSpace(args[0])
	}
	if flagURL != "" && posURL != "" {
		return "", fmt.Errorf("cannot specify both positional api_url and --api-url flag")
	}
	if flagURL != "" {
		return normalizeAPIURL(flagURL), nil
	}
	if posURL != "" {
		return normalizeAPIURL(posURL), nil
	}
	if u := strings.TrimSpace(os.Getenv("DIBBLA_API_URL")); u != "" {
		return normalizeAPIURL(u), nil
	}
	if u := strings.TrimSpace(os.Getenv("DIBBLA_AUTH_SERVICE_URL")); u != "" {
		return normalizeAPIURL(u), nil
	}
	if r := config.ResolveContext(); r.Err == nil && r.APIURL != "" {
		return normalizeAPIURL(r.APIURL), nil
	}
	return config.DefaultAPIURL, nil
}

// normalizeAPIURL returns a full https URL. Accepts "api.dibbla.net" or "https://api.dibbla.net".
func normalizeAPIURL(input string) string {
	input = strings.TrimSpace(input)
	if input == "" {
		return ""
	}
	if !strings.HasPrefix(input, "http://") && !strings.HasPrefix(input, "https://") {
		return "https://" + input
	}
	return strings.TrimSuffix(input, "/")
}

func promptAPIToken(apiBaseURL string) (string, error) {
	var token string
	help := "Get your token in that instance's web UI, under API keys"
	if u := apiKeysURLFor(apiBaseURL); u != "" {
		help = "Get your token at " + u
	}
	prompt := &survey.Password{
		Message: "API token:",
		Help:    help,
	}
	err := survey.AskOne(prompt, &token)
	return token, err
}

// loginStorage is what storeLoginAsContext managed to do: which context the
// login landed in, which of the two credential stores actually took the token,
// why the keyring was passed over if it was, and whether this login became the
// context in use.
//
// A struct rather than four return values because the third one is new and
// four unnamed bools and strings at a call site is how the wrong one gets
// printed.
type loginStorage struct {
	Context        string
	Store          credential.Store
	FallbackReason error
	Switched       bool
}

// storeLoginAsContext persists a successful login as a named context instead of
// overwriting the CLI's single credential slot. This is the change P-0011
// exists to make: logging in to a second server no longer destroys the first.
//
// Naming, in order:
//   - --context <name>, when given. The name is validated, because it becomes
//     both a keyring key and a filename.
//   - the existing context with this API URL, if there is one. Keying on URL is
//     what makes a re-login a refresh rather than a second entry for the same
//     server.
//   - a name derived from the host (api.haja.fatshark.se -> "haja", the default
//     endpoint -> "prod"), disambiguated if taken. Names are renameable, so a
//     slightly ugly derived name is never a trap.
//
// Returns the context name, whether the keyring-less file fallback was used,
// and whether this login became the context in use.
func storeLoginAsContext(baseURL, token, sessionID string) (res loginStorage, err error) {
	store, err := contextcfg.Load()
	if err != nil {
		return res, err
	}

	var name string
	switch {
	case strings.TrimSpace(loginContext) != "":
		name = strings.TrimSpace(loginContext)
		if !contextcfg.ValidName(name) {
			return res, fmt.Errorf("%q is not a usable context name: use letters, digits, dot, dash or underscore (it becomes a filename and a keyring key)", name)
		}
	case store.FindByURL(baseURL) != "":
		name = store.FindByURL(baseURL)
	default:
		name = contextcfg.UniqueName(contextcfg.DeriveName(baseURL, config.DefaultAPIURL), store.Contexts)
	}
	res.Context = name
	res.Store = credential.StoreKeyring

	// The token first, so config.yaml never names a context whose credential
	// has not landed.
	if serr := credential.SetContextToken(name, token); serr != nil {
		if !credential.IsKeyringUnavailable(serr) {
			return res, fmt.Errorf("token validated but could not be stored: %w", serr)
		}
		// No keyring on this host — a headless Linux box, or one where the
		// probe in internal/credential found no session bus. Fall back to this
		// context's own credentials file, which mirrors keychain semantics
		// (machine-wide, persists across `cd`) rather than the cwd-bound
		// --write-env behaviour.
		//
		// The reason is carried out rather than restated: this branch used to
		// print "no org.freedesktop.secrets" whatever had actually gone wrong,
		// which on the most common headless failure was simply untrue.
		if ferr := credential.SetContextTokenFile(name, token, baseURL); ferr != nil {
			return res, fmt.Errorf("OS keyring unavailable on this host AND the file fallback failed: %w", ferr)
		}
		res.Store = credential.StoreFile
		res.FallbackReason = serr
	}

	existing, existed := store.Get(name)
	ctx := contextcfg.Context{APIURL: baseURL, SessionID: sessionID, Store: string(res.Store)}
	if existed && strings.TrimSuffix(existing.APIURL, "/") == strings.TrimSuffix(baseURL, "/") {
		// A refresh of the same server keeps that context's organization pin:
		// re-authenticating is not a request to change which org you act as.
		ctx.Org, ctx.OrgName = existing.Org, existing.OrgName
	}
	// A context being re-pointed at a DIFFERENT server drops its pin, because
	// an organization id from the old server means nothing on the new one.
	store.Set(name, ctx)

	if !loginNoSwitch {
		store.Current = name
		res.Switched = true
	}
	if serr := store.Save(); serr != nil {
		return res, serr
	}
	if res.Switched {
		// Repoint the legacy single-slot storage, so a dibbla binary older than
		// contexts — and every script that sources credentials.env — follows
		// this login rather than staying on the previous server.
		config.SyncLegacyMirror()
	}
	return res, nil
}
