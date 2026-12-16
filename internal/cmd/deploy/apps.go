package deploy

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/dibbla-agents/dibbla-cli/internal/apps"
	"github.com/dibbla-agents/dibbla-cli/internal/appusers"
	"github.com/dibbla-agents/dibbla-cli/internal/config"
	deploypkg "github.com/dibbla-agents/dibbla-cli/internal/deploy"
	"github.com/dibbla-agents/dibbla-cli/internal/orgs"
	"github.com/dibbla-agents/dibbla-cli/internal/platform"
	"github.com/dibbla-agents/dibbla-cli/internal/scope"
	"github.com/dibbla-agents/dibbla-cli/internal/spinner"
	"github.com/spf13/cobra"
)

var (
	updateService string

	updateCPURequest    string
	updateCPULimit      string
	updateMemoryRequest string
	updateMemoryLimit   string
)

var appsCmd = &cobra.Command{
	Use:   "apps",
	Short: "Manage Dibbla applications",
	Long:  `Provides commands to list and manage your Dibbla applications.`,
}

var appsListCmd = &cobra.Command{
	Use:   "list",
	Short: "List all deployed Dibbla applications",
	Long: `Fetches and displays a list of all applications deployed to the Dibbla platform.

APP USERS is the app's App type and who can open it, e.g.
"External · Anyone who signs in" or "Internal · Teams and people". An app
whose settings are an older combination that is none of the App users
choices (an email domain, say) shows its sign-in setting instead.
--json prints the server's document as it is (app_type, app_users,
require_login, app_access_policy, …).`,
	Run: runAppsList,
}

var appsDeleteCmd = &cobra.Command{
	Use:   "delete <alias>",
	Short: "Delete a Dibbla application",
	Long:  `Deletes a specific Dibbla application from the platform using its alias.`,
	Args:  cobra.ExactArgs(1),
	Run:   runAppsDelete,
}

var appsUpdateCmd = &cobra.Command{
	Use:   "update <alias>",
	Short: "Update a deployment",
	Long: `Updates an existing app (app name, app icon, App type and App users, env vars, replicas, CPU, memory, port).

The app name and app icon are what the app is called and shown with in the
Apps list, on the app card, in the app's header and on its sign-in page; the
alias stays the app's identity and address.
  dibbla apps update myapp --name "Team todo"
  dibbla apps update myapp --name ""            # remove the name; the alias is shown
  dibbla apps update myapp --icon ./icon.png    # PNG, JPEG or WebP, at most 1 MB, at least 64 x 64 px
  dibbla apps update myapp --remove-icon
When dibbla.yaml sets name: or icon:, that value can only be changed there:
the command says so and exits with code 6.

The Sign-in appearance is how a login-protected app's sign-in page looks to
visitors who are not signed in. Each --login-* flag changes one field and
leaves the others as they are; "" sets a field back to the default.
  --login-title             heading, up to 80 characters (default: the app name)
  --login-welcome           one line under it, up to 200 characters
  --login-primary-color     main button colour, #RRGGBB; its text turns black or white by itself
  --login-background-color  page background, #RRGGBB
  --login-text-color        text colour, #RRGGBB; at least 4.5:1 contrast against the background
  --login-button-style      rounded, square or pill
  --login-terms-url         link to the app's terms, https://
  --login-privacy-url       link to the app's privacy policy, https://
  --login-language          en or sv: the sign-in pages and the account mails in
                            English (default) or Swedish; your own texts stay as written
  --login-reset             every field back to the default, mail texts included,
                            except those dibbla.yaml sets
  dibbla apps update myapp --login-primary-color "#1A73E8" --login-welcome "Sign in with your work account"
  dibbla apps update myapp --login-background-color "#FFFFFF" --login-text-color "#1F1F1F" --login-button-style pill
  dibbla apps update myapp --login-terms-url https://example.com/terms --login-privacy-url https://example.com/privacy
  dibbla apps update myapp --login-language sv
  dibbla apps update myapp --login-reset
Quote colours: most shells read # as a comment. A refused value names the
field and why (not a colour, too little contrast, not https) and changes
nothing; exit code 5. A field dibbla.yaml (login:) sets can only be changed
there: the command says so and exits with code 6. 'dibbla apps get' shows it.

The app's own mail texts: the account mails the app's sign-in sends can have
the app's own subject and text. The mails are verify (confirm the address
after signing up), existing (someone signed up with an address that already
has an account) and reset (forgot password).
  --login-email-<mail>-subject  one line, up to 120 characters; may use {app_name}
  --login-email-<mail>-body     plain text, up to 2000 characters, never HTML;
                                must contain {link} (on a line of its own it is
                                the mail's button); may use {app_name}, and
                                {expires_at} (verify, reset) or {sign_in_methods}
                                (existing)
  dibbla apps update myapp --login-email-verify-subject "Welcome to {app_name}" \
    --login-email-verify-body $'Confirm your address to get started.\n\n{link}'
  dibbla apps update myapp --login-email-verify-body ""   # back to the standard words
The mail is laid out in the app's name, icon and colours for you. Every wrong
text is reported at once with its flag and reason; nothing is changed. A text
dibbla.yaml sets (login.email.verify.subject) is changed there instead.

` + appusers.HelpSection + `
  dibbla apps update myapp --app-users anyone_who_signs_in
  dibbla apps update myapp --app-type internal --app-users teams_and_people
Changing who can open an app that exists needs an organization owner or
admin, or the app's owner.

Variables are changed by name: -e and --env-file set the ones they name,
--unset removes one, and every other variable and every secret stays as it
is. --replace-env makes -e/--env-file the app's whole set of variables.
  dibbla apps update myapp -e LOG_LEVEL=debug
  dibbla apps update myapp --unset LOG_LEVEL
  dibbla apps update myapp --env-file .env.prod --replace-env

CPU and memory can be set as separate requests and limits:
  dibbla apps update myapp --service web --cpu-request 100m --cpu-limit 1 --memory-request 1Gi --memory-limit 2560Mi

One service is selected automatically. With multiple services --service is required;
an unknown or missing selection lists the valid names and changes nothing.
Resource changes preserve other settings. A missing half inherits organization
resource defaults then platform defaults. Request must not exceed limit.
--cpu/--memory set request and limit together and cannot be mixed with separate
fields for the same dimension. Low memory requests warn about eviction risk.`,
	Args: cobra.ExactArgs(1),
	Run:  runAppsUpdate,
}

var appsRestartCmd = &cobra.Command{
	Use:   "restart <alias>",
	Short: "Trigger a rolling restart of a single service",
	Long: `Restart one service in a multi-service deployment.

Triggers a K8s rolling restart of the named service — its Deployment, or for a
stateful: true service its StatefulSet, whose pods that are not ready are
replaced too. Idempotent — calling twice in a row produces two pod rollouts.
The deployment alias plus --service together identify exactly one workload.

For single-service / legacy deployments, the conventional service name is
'app'. For manifest-based deployments, use the service name as it appears in
dibbla.yaml.

Examples:
  dibbla apps restart myapp --service worker
  dibbla apps restart myapp -s web
  dibbla apps restart myapp --service worker --quiet`,
	Args: cobra.ExactArgs(1),
	Run:  runAppsRestart,
}

var (
	deleteYes             bool
	updateEnv             []string
	updateEnvFile         string
	updateAllowSecretEnv  bool
	updateUnset           []string
	updateReplaceEnv      bool
	updateReplicas        int
	updateCPU             string
	updateMemory          string
	updatePort            int
	updateFavicon         string
	updateName            string
	updateIcon            string
	updateRemoveIcon      bool
	updateLogin           = map[string]*string{}
	updateLoginReset      bool
	updateRequireLogin    string
	updateAccessPolicy    string
	updateAppType         string
	updateAppUsers        string
	appsListJSON          bool
	updateGoogleScopes    []string
	updateMicrosoftScopes []string
	restartService        string
	restartQuiet          bool
	restartJSON           bool
)

func init() {
	appsCmd.AddCommand(appsListCmd)
	appsCmd.AddCommand(appsGetCmd)
	appsCmd.AddCommand(appsDeleteCmd)
	appsCmd.AddCommand(appsUpdateCmd)
	appsCmd.AddCommand(appsRestartCmd)
	appsCmd.AddCommand(appsChecksCmd)
	appsCmd.AddCommand(appsMaintenanceCmd)
	appsCmd.AddCommand(appsProposalsCmd)
	appsCmd.AddCommand(appsMirrorCmd)
	appsCmd.AddCommand(appsSourceCmd)
	appsDeleteCmd.Flags().BoolVarP(&deleteYes, "yes", "y", false, "Skip confirmation prompt")
	appsRestartCmd.Flags().StringVarP(&restartService, "service", "s", "",
		"Service to restart (required); regex ^[a-z][a-z0-9-]{0,29}$")
	appsRestartCmd.Flags().BoolVarP(&restartQuiet, "quiet", "q", false,
		"Print only the alias on success (script-friendly)")
	appsRestartCmd.Flags().BoolVar(&restartJSON, "json", false,
		"Print the JSON response body")
	_ = appsRestartCmd.MarkFlagRequired("service")
	appsRestartCmd.MarkFlagsMutuallyExclusive("quiet", "json")
	appsUpdateCmd.Flags().StringArrayVarP(&updateEnv, "env", "e", nil, "Set env var KEY=value (repeatable; overrides --env-file)")
	appsUpdateCmd.Flags().StringVar(&updateEnvFile, "env-file", "", "Load env vars from a .env-style file (base layer; -e overrides individual keys)")
	appsUpdateCmd.Flags().StringArrayVar(&updateUnset, "unset", nil, "Remove a variable by name (repeatable)")
	appsUpdateCmd.Flags().BoolVar(&updateReplaceEnv, "replace-env", false, "Make -e/--env-file the app's whole set of variables: every other variable is removed (secrets are not touched)")
	appsUpdateCmd.Flags().BoolVar(&updateAllowSecretEnv, "allow-secret-env", false, "Send env vars that look like secrets anyway, because they are not (a secret belongs in 'dibbla secrets set')")
	appsUpdateCmd.Flags().IntVar(&updateReplicas, "replicas", -1, "Desired number of replicas")
	appsUpdateCmd.Flags().StringVar(&updateService, "service", "", "Select the service for resource or replica changes; required for apps with multiple services")
	appsUpdateCmd.Flags().StringVar(&updateCPU, "cpu", "", "CPU request and limit (e.g. 500m, 1)")
	appsUpdateCmd.Flags().StringVar(&updateMemory, "memory", "", "Memory request and limit (e.g. 256Mi, 512Mi)")
	appsUpdateCmd.Flags().StringVar(&updateCPURequest, "cpu-request", "", "cpu request; missing counterpart inherits organization/platform defaults")
	appsUpdateCmd.Flags().StringVar(&updateCPULimit, "cpu-limit", "", "cpu limit; missing counterpart inherits organization/platform defaults")
	appsUpdateCmd.Flags().StringVar(&updateMemoryRequest, "memory-request", "", "memory request; missing counterpart inherits organization/platform defaults")
	appsUpdateCmd.Flags().StringVar(&updateMemoryLimit, "memory-limit", "", "memory limit; missing counterpart inherits organization/platform defaults")
	appsUpdateCmd.MarkFlagsMutuallyExclusive("cpu", "cpu-request")
	appsUpdateCmd.MarkFlagsMutuallyExclusive("cpu", "cpu-limit")
	appsUpdateCmd.MarkFlagsMutuallyExclusive("memory", "memory-request")
	appsUpdateCmd.MarkFlagsMutuallyExclusive("memory", "memory-limit")
	appsUpdateCmd.Flags().IntVar(&updatePort, "port", -1, "Container port (1-65535)")
	appsUpdateCmd.Flags().StringVar(&updateName, "name", "", "App name shown instead of the alias (at most 80 characters; use \"\" to remove it)")
	appsUpdateCmd.Flags().StringVar(&updateIcon, "icon", "", "Upload a picture as the app icon: PNG, JPEG or WebP, at most 1 MB, at least 64 x 64 px (no SVG)")
	appsUpdateCmd.Flags().BoolVar(&updateRemoveIcon, "remove-icon", false, "Remove the app icon")
	appsUpdateCmd.MarkFlagsMutuallyExclusive("icon", "remove-icon")
	appsUpdateCmd.Flags().BoolVar(&updateLoginReset, "login-reset", false, "Set the Sign-in appearance back to the default (fields dibbla.yaml sets are kept)")
	for _, f := range loginFlags {
		v := new(string)
		updateLogin[f.field] = v
		appsUpdateCmd.Flags().StringVar(v, f.flag, "", f.help)
		appsUpdateCmd.MarkFlagsMutuallyExclusive(f.flag, "login-reset")
	}
	appsUpdateCmd.Flags().StringVar(&updateFavicon, "favicon", "", "Favicon URL (use \"\" to clear)")
	appsUpdateCmd.Flags().StringVar(&updateAppType, "app-type", "", appusers.AppTypeFlagHelp)
	appsUpdateCmd.Flags().StringVar(&updateAppUsers, "app-users", "", appusers.AppUsersFlagHelp)
	appsUpdateCmd.Flags().StringVar(&updateRequireLogin, "require-login", "", "Require login: true or false (older; --app-users is the newer way)")
	appsUpdateCmd.Flags().StringVar(&updateAccessPolicy, "access-policy", "", "Access policy: all_members, invite_only, or \"\" to clear (older; --app-users is the newer way)")
	appsListCmd.Flags().BoolVar(&appsListJSON, "json", false, "Print the raw API document")
	appsUpdateCmd.Flags().StringArrayVar(&updateGoogleScopes, "google-scopes", nil, "Google OAuth scope URL (repeatable, use \"\" to clear)")
	appsUpdateCmd.Flags().StringArrayVar(&updateMicrosoftScopes, "microsoft-scopes", nil, "Microsoft Graph scope, e.g. Files.ReadWrite (repeatable, use \"\" to clear)")
}

func runAppsList(cmd *cobra.Command, args []string) {
	if appsListJSON {
		cfg := config.Load()
		requireToken(cfg)
		_, raw, err := apps.ListAppsRaw(cfg.APIURL, cfg.APIToken)
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s Failed to list applications: %v\n", platform.Icon("❌", "[X]"), err)
			os.Exit(1)
		}
		fmt.Println(string(raw))
		return
	}
	fmt.Printf("%s Retrieving Dibbla applications...\n", platform.Icon("🌱", "[>]"))
	fmt.Println()

	cfg := config.Load()
	requireToken(cfg)

	deployments, err := apps.ListApps(cfg.APIURL, cfg.APIToken)
	if err != nil {
		fmt.Printf("%s Failed to list applications: %v\n", platform.Icon("❌", "[X]"), err)
		os.Exit(1)
	}

	printAppsList(os.Stdout, listScope(cfg), deployments)
}

// listScope is the configuration the list header names. An org selected with
// --org or DIBBLA_ORG_ID carries only an id; look its name up so the header
// says "Fernwood Labs" rather than an opaque id. Best effort: on any failure
// the header names the id, which is still the right answer.
func listScope(cfg *config.Config) *config.Config {
	if cfg.OrgID == "" || cfg.OrgName != "" {
		return cfg
	}
	list, err := orgs.List(cfg.APIURL, cfg.APIToken, false)
	if err != nil {
		return cfg
	}
	for _, o := range list {
		if strings.EqualFold(o.ID, cfg.OrgID) && o.Name != "" {
			named := *cfg
			named.OrgName = o.Name
			return &named
		}
	}
	return cfg
}

// printAppsList is the human view of `apps list`: where it looked, the
// table, and where else the app may be (DIB-3113). --json never comes here.
func printAppsList(w io.Writer, cfg *config.Config, deployments *apps.DeploymentsListResponse) {
	fmt.Fprintln(w, scope.ListHeader(cfg))
	fmt.Fprintln(w)
	if len(deployments.Deployments) == 0 {
		fmt.Fprintln(w, scope.EmptyList(cfg))
	} else {
		fmt.Fprintf(w, "Found %d applications:\n", deployments.Total)
		fmt.Fprintln(w)
		printAppsTable(w, deployments.Deployments)
	}
	fmt.Fprintln(w)
	scope.WriteListFooter(w)
}

// appsListNameWidth bounds the NAME column; a longer app name is cut with "…".
const appsListNameWidth = 24

// printAppsTable is the list's table. NAME is the app name (DIB-2060), and
// the alias for an app without one — the way every surface shows it.
func printAppsTable(w io.Writer, deps []apps.Deployment) {
	row := "%-20s %-" + fmt.Sprint(appsListNameWidth) + "s %-40s %-15s %-20s %s\n"
	fmt.Fprintf(w, row, "ALIAS", "NAME", "URL", "STATUS", "LAST DEPLOYED", "APP USERS")
	fmt.Fprintf(w, row, "-----", "----", "---", "------", "-------------", "---------")
	for _, dep := range deps {
		deployedAt := "N/A"
		if dep.DeployedAt != nil {
			deployedAt = dep.DeployedAt.Local().Format("2006-01-02 15:04:05")
		}
		fmt.Fprintf(w, row, dep.Alias, padRunes(appNameOrAlias(dep.DisplayName, dep.Alias), appsListNameWidth), dep.URL, dep.Status, deployedAt, appUsersSummary(dep))
	}
}

// appUsersSummary is an app's App type and App users in customer words
// ("External · Anyone who signs in"). An app whose settings are none of the
// App users choices (the server then omits app_users) shows its type, if
// known, and its sign-in setting as before.
func appUsersSummary(dep apps.Deployment) string {
	if dep.AppUsers != "" {
		return appusers.Summary(dep.AppType, dep.AppUsers)
	}
	login := "no sign-in"
	if dep.RequireLogin {
		login = "sign-in required"
		if dep.AppAccessPolicy != "" {
			login += " (" + dep.AppAccessPolicy + ")"
		}
	}
	if dep.AppType == "" {
		return login
	}
	return appusers.TypeName(dep.AppType) + " · " + login
}

// appNameOrAlias is what an app is called: its app name, else its alias.
func appNameOrAlias(name, alias string) string {
	if strings.TrimSpace(name) == "" {
		return alias
	}
	return name
}

// padRunes cuts s to width characters (with "…") and pads it to width, by
// runes rather than bytes so "Att göra" lines up like "Todo".
func padRunes(s string, width int) string {
	r := []rune(s)
	if len(r) > width {
		r = append(r[:width-1], '…')
	}
	return string(r) + strings.Repeat(" ", width-len(r))
}

func runAppsDelete(cmd *cobra.Command, args []string) {
	alias := args[0]
	fmt.Printf("%s Attempting to delete application '%s'...\n", platform.Icon("🗑️", "[DEL]"), alias)
	fmt.Println()

	cfg := config.Load()
	requireToken(cfg)

	if !deleteYes {
		ok, err := askConfirm(fmt.Sprintf("Are you sure you want to delete '%s'? This action cannot be undone.", alias))
		if err != nil {
			os.Exit(refuseUnconfirmable(os.Stderr, fmt.Sprintf("deleting application '%s'", alias)))
		}
		if !ok {
			fmt.Println("Deletion cancelled.")
			os.Exit(0)
		}
	}

	stop := spinner.Start("Deleting", "\033[31m")

	deleteResponse, err := apps.DeleteApp(cfg.APIURL, cfg.APIToken, alias)
	stop()
	if err != nil {
		fmt.Printf("\r%s Failed to delete application '%s': %v\n", platform.Icon("❌", "[X]"), alias, err)
		os.Exit(1)
	}

	fmt.Printf("\r%s %s\n", platform.Icon("✅", "[OK]"), deleteResponse.Message)
	if notice := apps.RetainedResourcesNotice(deleteResponse); notice != "" {
		fmt.Printf("%s %s\n", platform.Icon("ℹ️", "[i]"), notice)
	}
}

func runAppsUpdate(cmd *cobra.Command, args []string) {
	alias := args[0]
	cfg := config.Load()
	requireToken(cfg)

	profile := profileChange{
		setName:    cmd.Flags().Changed("name"),
		name:       updateName,
		removeIcon: updateRemoveIcon,
		loginReset: updateLoginReset,
	}
	for _, f := range loginFlags {
		if cmd.Flags().Changed(f.flag) {
			if profile.login == nil {
				profile.login = map[string]string{}
			}
			profile.login[f.field] = strings.TrimSpace(*updateLogin[f.field])
		}
	}
	if cmd.Flags().Changed("icon") {
		// Refused here, before anything is sent or changed: a wrong file
		// type (SVG) or a file over 1 MB.
		data, err := apps.ReadIconFile(updateIcon)
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s %v\n", platform.Icon("❌", "[X]"), err)
			os.Exit(5)
		}
		profile.icon = data
	}

	envMap, err := deploypkg.MergeEnvFileAndFlags(updateEnvFile, updateEnv)
	if err != nil {
		fmt.Printf("%s %v\n", platform.Icon("❌", "[X]"), err)
		os.Exit(1)
	}
	var replicas *int32
	if updateReplicas >= 0 {
		r := int32(updateReplicas)
		replicas = &r
	}
	var port *int
	if updatePort >= 1 && updatePort <= 65535 {
		port = &updatePort
	} else if updatePort >= 0 {
		fmt.Printf("%s Error: --port must be between 1 and 65535\n", platform.Icon("❌", "[X]"))
		os.Exit(1)
	}

	var faviconURL *string
	if cmd.Flags().Changed("favicon") {
		faviconURL = &updateFavicon
	}

	var requireLogin *bool
	if cmd.Flags().Changed("require-login") {
		val := updateRequireLogin == "true"
		requireLogin = &val
	}

	var accessPolicy *string
	if cmd.Flags().Changed("access-policy") {
		accessPolicy = &updateAccessPolicy
	}

	var legacyAccess []string
	for _, f := range []string{"require-login", "access-policy"} {
		if cmd.Flags().Changed(f) {
			legacyAccess = append(legacyAccess, "--"+f)
		}
	}
	appType, appUsers, err := appusers.CheckFlags(updateAppType, updateAppUsers, legacyAccess)
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s %v\n", platform.Icon("❌", "[X]"), err)
		os.Exit(5)
	}

	var googleScopes []string
	if cmd.Flags().Changed("google-scopes") {
		googleScopes = updateGoogleScopes
	}

	var microsoftScopes []string
	if cmd.Flags().Changed("microsoft-scopes") {
		microsoftScopes = updateMicrosoftScopes
	}

	hasDeploymentUpdate := updateCPURequest != "" || updateCPULimit != "" || updateMemoryRequest != "" || updateMemoryLimit != "" || len(envMap) > 0 || len(updateUnset) > 0 || updateReplaceEnv || replicas != nil || updateCPU != "" || updateMemory != "" || port != nil || faviconURL != nil || requireLogin != nil || accessPolicy != nil || appType != "" || appUsers != "" || googleScopes != nil || microsoftScopes != nil
	if !hasDeploymentUpdate && !profile.any() {
		fmt.Printf("%s Error: specify at least one of --name, --icon, --remove-icon, --login-* (see --help), --login-reset, --env (-e), --env-file, --unset, --replace-env, --replicas, --cpu, --cpu-request, --cpu-limit, --memory, --memory-request, --memory-limit, --port, --favicon, --app-type, --app-users, --require-login, --access-policy, --google-scopes, or --microsoft-scopes\n", platform.Icon("❌", "[X]"))
		fmt.Println()
		fmt.Println("Examples:")
		fmt.Println("  dibbla apps update myapp --name \"Team todo\"")
		fmt.Println("  dibbla apps update myapp --icon ./icon.png")
		fmt.Println("  dibbla apps update myapp --login-primary-color \"#1A73E8\" --login-welcome \"Welcome\"")
		fmt.Println("  dibbla apps update myapp -e NODE_ENV=production")
		fmt.Println("  dibbla apps update myapp --env-file ../secrets/.env.prod")
		fmt.Println("  dibbla apps update myapp --unset LOG_LEVEL")
		fmt.Println("  dibbla apps update myapp --replicas 3")
		fmt.Println("  dibbla apps update myapp --cpu 500m --memory 512Mi --port 3000")
		fmt.Println("  dibbla apps update myapp --favicon https://example.com/favicon.ico")
		fmt.Println("  dibbla apps update myapp --app-users anyone_who_signs_in")
		fmt.Println("  dibbla apps update myapp --app-type internal --app-users teams_and_people")
		fmt.Println("  dibbla apps update myapp --google-scopes https://www.googleapis.com/auth/drive.readonly")
		fmt.Println("  dibbla apps update myapp --microsoft-scopes Files.ReadWrite")
		os.Exit(1)
	}

	if profile.any() {
		// The profile first (Sign-in appearance, name, icon): a refused
		// value or a field dibbla.yaml locks stops the command before any
		// other setting is changed.
		if code := runProfileUpdate(os.Stdout, os.Stderr, cfg.APIURL, cfg.APIToken, alias, profile); code != 0 {
			os.Exit(code)
		}
		if !hasDeploymentUpdate {
			return
		}
		fmt.Println()
	}

	req := apps.UpdateDeploymentRequest{
		EnvironmentVariables: envMap,
		EnvironmentUnset:     updateUnset,
		ReplaceEnv:           updateReplaceEnv,
		Replicas:             replicas,
		Service:              updateService,
		CPU:                  updateCPU,
		CPURequest:           updateCPURequest,
		CPULimit:             updateCPULimit,
		MemoryRequest:        updateMemoryRequest,
		MemoryLimit:          updateMemoryLimit,
		Memory:               updateMemory,
		Port:                 port,
		FaviconURL:           faviconURL,
		RequireLogin:         requireLogin,
		AppAccessPolicy:      accessPolicy,
		AppType:              appType,
		AppUsers:             appUsers,
		GoogleScopes:         googleScopes,
		MicrosoftScopes:      microsoftScopes,
		AllowSecretShapedEnv: updateAllowSecretEnv && len(envMap) > 0,
	}
	if len(envMap) > 0 || len(updateUnset) > 0 || updateReplaceEnv {
		req.EnvOrigin = "cli"
	}

	fmt.Printf("%s Updating deployment '%s'...\n", platform.Icon("✏️", "[UPDATE]"), alias)
	fmt.Println()

	dep, err := apps.UpdateApp(cfg.APIURL, cfg.APIToken, alias, req)
	if err != nil {
		fmt.Printf("%s Update failed: %v\n", platform.Icon("❌", "[X]"), err)
		os.Exit(1)
	}

	fmt.Printf("%s Deployment updated successfully.\n", platform.Icon("✅", "[OK]"))
	fmt.Println()
	for _, w := range dep.Warnings {
		fmt.Fprintf(os.Stderr, "Warning: %s\n", w)
	}
	fmt.Printf("   Alias:  %s\n", dep.Alias)
	fmt.Printf("   URL:    %s\n", dep.URL)
	fmt.Printf("   Status: %s\n", dep.Status)
	if dep.HealthCheck != nil {
		fmt.Printf("   Health: %s (%dms)\n", dep.HealthCheck.Status, dep.HealthCheck.ResponseTimeMs)
	}
	if dep.AppType != "" || dep.AppUsers != "" {
		fmt.Printf("   App users: %s\n", appUsersSummary(*dep))
	}
}

func runAppsRestart(cmd *cobra.Command, args []string) {
	cfg := config.Load()
	requireToken(cfg)
	os.Exit(runAppsRestartCore(os.Stdout, os.Stderr, cfg.APIURL, cfg.APIToken, args[0], restartService, restartQuiet, restartJSON))
}

// runAppsRestartCore is the testable inner implementation of `apps restart`.
// Returns the exit code. Side-effect-free apart from writing to the given
// writers and one HTTP POST.
func runAppsRestartCore(stdout, stderr io.Writer, apiURL, apiToken, alias, service string, quiet, jsonOut bool) int {
	if !apps.ServiceNameRe.MatchString(service) {
		fmt.Fprintf(stderr, "%s service name %q does not match %s\n",
			platform.Icon("❌", "[X]"), service, apps.ServiceNameRe.String())
		return 1
	}

	out, err := apps.RestartService(apiURL, apiToken, alias, service)
	if err != nil {
		// Distinguish 404 from generic failures so users get a focused hint.
		if strings.Contains(err.Error(), "NOT_FOUND") || strings.Contains(strings.ToLower(err.Error()), "not found") {
			fmt.Fprintf(stderr, "%s service not found: %s/%s\n", platform.Icon("❌", "[X]"), alias, service)
			scope.WriteAppNotFoundHint(stderr)
			return 1
		}
		fmt.Fprintf(stderr, "%s restart failed: %v\n", platform.Icon("❌", "[X]"), err)
		return 1
	}

	switch {
	case jsonOut:
		_ = json.NewEncoder(stdout).Encode(out)
	case quiet:
		fmt.Fprintln(stdout, out.Alias)
	default:
		fmt.Fprintf(stdout, "%s rolling restart triggered for %s/%s\n",
			platform.Icon("✓", "[OK]"), out.Alias, out.Service)
	}
	return 0
}
