package deploy

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/dibbla-agents/dibbla-cli/internal/apps"
	"github.com/dibbla-agents/dibbla-cli/internal/config"
	"github.com/dibbla-agents/dibbla-cli/internal/platform"
	"github.com/dibbla-agents/dibbla-cli/internal/scope"
	"github.com/spf13/cobra"
)

// Customer users (DIB-2090): the organization's own customers — people it
// lets into its apps without making them members — and an app's Let people
// sign up setting, from the terminal. Thin clients of the same REST as the
// web interface's Organization → Customer users and the app's Users tab, so
// every refusal (the plan's, the role's) is the server's.

var customerUsersCmd = &cobra.Command{
	Use:   "customer-users",
	Short: "Manage the people you let into your apps without making them members",
	Long: `Customer users are your organization's own customers: people you let into
your apps without making them members of the organization. They sign in on the
app's sign-in page and go straight into the app — no Dibbla organization of
their own, no seat, and they cannot open your other apps or the Dibbla console.

Access is per app. Invite an email address to one or more apps; someone with
an account gets access at once, anyone else on their first sign-in. With
'dibbla apps update <alias> --app-users anyone_who_signs_in', people can also
sign up to an app themselves.

Customer users are part of every plan, Hobby included. Owners and admins of
the organization manage them.

Examples:
  dibbla customer-users list
  dibbla customer-users list --app shop
  dibbla customer-users invite anna@example.com --app shop
  dibbla customer-users grant anna@example.com --app booking
  dibbla customer-users revoke anna@example.com --app booking
  dibbla customer-users remove anna@example.com`,
}

var customerUsersListCmd = &cobra.Command{
	Use:   "list",
	Short: "List customer users with their apps, and pending invitations",
	Args:  cobra.NoArgs,
	Run:   runCustomerUsersList,
}

var customerUsersInviteCmd = &cobra.Command{
	Use:   "invite <email>",
	Short: "Invite an email address to one or more apps",
	Long: `Invites an email address to the apps named with --app. Someone who already
has a Dibbla account gets access at once; anyone else gets access on their
first sign-in on the app's sign-in page. They become one of your customer
users, never a member. Members of the organization are given app access on
the app's Users tab instead.

Dibbla does not email app invitations. Share the app link yourself.
To limit access to invited people, set App users to Invited people only.`,
	Args: cobra.ExactArgs(1),
	Run:  runCustomerUsersInvite,
}

var customerUsersGrantCmd = &cobra.Command{
	Use:   "grant <email>",
	Short: "Give a customer user access to one more app",
	Args:  cobra.ExactArgs(1),
	Run:   runCustomerUsersGrant,
}

var customerUsersRevokeCmd = &cobra.Command{
	Use:   "revoke <email>",
	Short: "Take a customer user's access to one app away",
	Long: `Takes access to the app named with --app away. They stay a customer user
with their other apps. For someone who has not signed in yet, the invitation
to that app is withdrawn.`,
	Args: cobra.ExactArgs(1),
	Run:  runCustomerUsersRevoke,
}

var customerUsersRemoveCmd = &cobra.Command{
	Use:   "remove <email>",
	Short: "Remove a customer user and all their app access",
	Long: `Removes the person from your customer users: access to every app of the
organization and every pending invitation goes. Their Dibbla account is kept.
You can invite them again later.`,
	Args: cobra.ExactArgs(1),
	Run:  runCustomerUsersRemove,
}

var appsSignUpCmd = &cobra.Command{
	Use:   "sign-up <alias> [on|off]",
	Short: "Show or change whether people can sign up to the app themselves",
	Long: `Let people sign up: anyone who signs in on the app's sign-in page (Google,
Microsoft or a new email and password account) gets access to the app as a
user without an invitation, and becomes one of your customer users — not a
member, not a seat, and only this app.

The newer way is App users: 'dibbla apps update <alias> --app-users
anyone_who_signs_in' makes the app External with Anyone who signs in, on every
plan, Hobby included; --app-users invited_people_only turns sign-up off again.
This command stays for scripts that use it.

Without on/off the current setting is shown. It works only for an app set to
invited people only. Turning it off keeps everyone who already signed up.
Changed by the organization's owners and admins and the app's owner.

Examples:
  dibbla apps sign-up shop
  dibbla apps sign-up shop on
  dibbla apps sign-up shop off`,
	Args: cobra.RangeArgs(1, 2),
	Run:  runAppsSignUp,
}

var (
	cuListApp    string
	cuListJSON   bool
	cuInviteApps []string
	cuInviteRole string
	cuInviteJSON bool
	cuGrantApp   string
	cuGrantRole  string
	cuRevokeApp  string
	cuRemoveYes  bool
	signUpJSON   bool
)

func init() {
	customerUsersCmd.AddCommand(customerUsersListCmd, customerUsersInviteCmd, customerUsersGrantCmd, customerUsersRevokeCmd, customerUsersRemoveCmd)
	customerUsersListCmd.Flags().StringVar(&cuListApp, "app", "", "Only the people who have, or are invited to, this app")
	customerUsersListCmd.Flags().BoolVar(&cuListJSON, "json", false, "Print the raw API document")
	customerUsersInviteCmd.Flags().StringArrayVar(&cuInviteApps, "app", nil, "App to invite to (repeat for several)")
	customerUsersInviteCmd.Flags().StringVar(&cuInviteRole, "role", "", "Role in the apps: user (default) or admin")
	customerUsersInviteCmd.Flags().BoolVar(&cuInviteJSON, "json", false, "Print the raw API document")
	customerUsersGrantCmd.Flags().StringVar(&cuGrantApp, "app", "", "App to give access to")
	customerUsersGrantCmd.Flags().StringVar(&cuGrantRole, "role", "", "Role in the app: user (default) or admin")
	customerUsersRevokeCmd.Flags().StringVar(&cuRevokeApp, "app", "", "App to take access away from")
	customerUsersRemoveCmd.Flags().BoolVarP(&cuRemoveYes, "yes", "y", false, "Skip confirmation prompt")
	appsSignUpCmd.Flags().BoolVar(&signUpJSON, "json", false, "Print the raw API document")
	appsCmd.AddCommand(appsSignUpCmd)
}

// customerUsersPlanLine is said only when a server refuses customer users
// for the plan (an older server: they are on every plan since DIB-2150).
const customerUsersPlanLine = "Customer users are part of Business. Upgrade to Business to let people into your apps without making them members."

// reportCustomerUsersError prints a refusal in the server's words, with the
// way forward for the plan and the role.
func reportCustomerUsersError(stderr io.Writer, verb string, err error) int {
	var se *apps.StatusError
	if errors.As(err, &se) {
		switch {
		case se.Code == "PLAN_FEATURE_UNAVAILABLE":
			msg := se.Message
			if msg == "" {
				msg = customerUsersPlanLine
			}
			fmt.Fprintf(stderr, "%s %s\n", platform.Icon("🔒", "[PLAN]"), msg)
			fmt.Fprintln(stderr, "  Get the payment link right here: dibbla upgrade")
			return se.ExitCode()
		case se.Status == 403 && (se.Code == "FORBIDDEN" || se.Code == ""):
			msg := se.Message
			if msg == "" || msg == "Insufficient role" {
				msg = "Only owners and admins of the organization manage customer users."
			}
			fmt.Fprintf(stderr, "%s %s failed: %s\n", platform.Icon("❌", "[X]"), verb, msg)
			return se.ExitCode()
		case se.Message != "":
			fmt.Fprintf(stderr, "%s %s failed: %s\n", platform.Icon("❌", "[X]"), verb, se.Message)
			if se.Code == "NOT_FOUND" && strings.HasPrefix(se.Message, "App not found") {
				scope.WriteAppNotFoundHint(stderr)
			}
			return se.ExitCode()
		}
		fmt.Fprintf(stderr, "%s %s failed: %v\n", platform.Icon("❌", "[X]"), verb, se)
		return se.ExitCode()
	}
	fmt.Fprintf(stderr, "%s %s failed: %v\n", platform.Icon("❌", "[X]"), verb, err)
	return 1
}

func checkEmail(stderr io.Writer, email string) (string, int) {
	e := strings.ToLower(strings.TrimSpace(email))
	if !strings.Contains(e, "@") || strings.ContainsAny(e, " \t") {
		fmt.Fprintf(stderr, "%s %q is not an email address\n", platform.Icon("❌", "[X]"), email)
		return "", 5
	}
	return e, 0
}

func checkAppFlag(stderr io.Writer, alias string) int {
	if alias == "" {
		fmt.Fprintf(stderr, "%s --app <alias> is required\n", platform.Icon("❌", "[X]"))
		return 5
	}
	if !apps.AliasRe.MatchString(alias) {
		fmt.Fprintf(stderr, "%s alias %q does not match %s\n", platform.Icon("❌", "[X]"), alias, apps.AliasRe.String())
		return 5
	}
	return 0
}

func appAliases(list []apps.CustomerUserApp) string {
	if len(list) == 0 {
		return "-"
	}
	names := make([]string, 0, len(list))
	for _, a := range list {
		n := a.Alias
		if a.Role == "admin" {
			n += " (admin)"
		}
		names = append(names, n)
	}
	return strings.Join(names, ", ")
}

func lastSignIn(t *time.Time) string {
	if t == nil {
		return "never"
	}
	return t.Format("2006-01-02")
}

func runCustomerUsersList(cmd *cobra.Command, args []string) {
	cfg := config.Load()
	requireToken(cfg)
	os.Exit(runCustomerUsersListCore(os.Stdout, os.Stderr, cfg.APIURL, cfg.APIToken, cuListApp, cuListJSON))
}

func runCustomerUsersListCore(stdout, stderr io.Writer, apiURL, token, app string, jsonOut bool) int {
	if app != "" {
		if code := checkAppFlag(stderr, app); code != 0 {
			return code
		}
	}
	list, raw, err := apps.ListCustomerUsers(apiURL, token)
	if err != nil {
		return reportCustomerUsersError(stderr, "customer-users list", err)
	}
	if app != "" {
		list = list.ForApp(app)
	}
	if jsonOut {
		if app == "" {
			fmt.Fprintln(stdout, string(raw))
		} else {
			printJSON(stdout, list)
		}
		return 0
	}
	if !list.Available {
		fmt.Fprintf(stdout, "%s %s\n", platform.Icon("🔒", "[PLAN]"), customerUsersPlanLine)
		fmt.Fprintln(stdout, "  Get the payment link right here: dibbla upgrade")
		return 0
	}
	scope := ""
	if app != "" {
		scope = fmt.Sprintf(" with '%s'", app)
	}
	if len(list.CustomerUsers) == 0 && len(list.Invitations) == 0 {
		fmt.Fprintf(stdout, "%s No customer users%s yet.\n", platform.Icon("👥", "[USERS]"), scope)
		fmt.Fprintln(stdout, "  Invite one with: dibbla customer-users invite <email> --app <alias>")
		return 0
	}
	fmt.Fprintf(stdout, "%s Customer users%s (%d)\n", platform.Icon("👥", "[USERS]"), scope, len(list.CustomerUsers))
	if len(list.CustomerUsers) > 0 {
		fmt.Fprintln(stdout)
		// HOW is "invited" or "signed up", and "already had access" for a
		// backfilled customer user (DIB-2114); the column fits the longest.
		howW := 10
		for _, c := range list.CustomerUsers {
			howW = max(howW, len(c.HowTheyCame()))
		}
		fmt.Fprintf(stdout, "  %-32s %-24s %-11s %-*s %s\n", "EMAIL", "NAME", "SIGNED IN", howW, "HOW", "APPS")
		for _, c := range list.CustomerUsers {
			fmt.Fprintf(stdout, "  %-32s %-24s %-11s %-*s %s\n", c.Email, orDash(c.Name), lastSignIn(c.LastLoginAt), howW, c.HowTheyCame(), appAliases(c.Apps))
		}
	}
	if len(list.Invitations) > 0 {
		fmt.Fprintf(stdout, "\n  Invited, not signed in yet (%d):\n", len(list.Invitations))
		for _, p := range list.Invitations {
			fmt.Fprintf(stdout, "  %-32s invited %s  %s\n", p.Email, p.InvitedAt.Format("2006-01-02"), appAliases(p.Apps))
		}
	}
	return 0
}

func runCustomerUsersInvite(cmd *cobra.Command, args []string) {
	cfg := config.Load()
	requireToken(cfg)
	os.Exit(runCustomerUsersInviteCore(os.Stdout, os.Stderr, cfg.APIURL, cfg.APIToken, args[0], cuInviteApps, cuInviteRole, cuInviteJSON))
}

func checkRole(stderr io.Writer, role string) int {
	if role != "" && role != "user" && role != "admin" {
		fmt.Fprintf(stderr, "%s --role must be user or admin\n", platform.Icon("❌", "[X]"))
		return 5
	}
	return 0
}

func runCustomerUsersInviteCore(stdout, stderr io.Writer, apiURL, token, email string, aliases []string, role string, jsonOut bool) int {
	e, code := checkEmail(stderr, email)
	if code != 0 {
		return code
	}
	if len(aliases) == 0 {
		fmt.Fprintf(stderr, "%s --app <alias> is required (repeat it for several apps)\n", platform.Icon("❌", "[X]"))
		return 5
	}
	for _, a := range aliases {
		if code := checkAppFlag(stderr, a); code != 0 {
			return code
		}
	}
	if code := checkRole(stderr, role); code != 0 {
		return code
	}
	results, raw, err := apps.InviteCustomerUser(apiURL, token, e, aliases, role)
	if err != nil {
		return reportCustomerUsersError(stderr, "customer-users invite", err)
	}
	if jsonOut {
		fmt.Fprintln(stdout, string(raw))
		return 0
	}
	fmt.Fprintf(stdout, "%s Invited %s:\n", platform.Icon("✅", "[OK]"), e)
	for _, r := range results {
		switch r.Status {
		case "granted":
			fmt.Fprintf(stdout, "  %s: access now (they already have an account)\n", r.App)
		case "pending":
			fmt.Fprintf(stdout, "  %s: invited — access on their first sign-in\n", r.App)
		case "already_invited":
			fmt.Fprintf(stdout, "  %s: already invited\n", r.App)
		default:
			fmt.Fprintf(stdout, "  %s: %s\n", r.App, r.Status)
		}
	}
	if len(results) > 1 {
		fmt.Fprintln(stdout, "No email was sent. Share the app links yourself.")
	} else {
		fmt.Fprintln(stdout, "No email was sent. Share the app link yourself.")
	}
	return 0
}

// findCustomerUser reads the list and finds the address on it.
func findCustomerUser(stderr io.Writer, verb, apiURL, token, email string) (*apps.CustomerUser, *apps.PendingCustomerUser, int) {
	list, _, err := apps.ListCustomerUsers(apiURL, token)
	if err != nil {
		return nil, nil, reportCustomerUsersError(stderr, verb, err)
	}
	if !list.Available {
		fmt.Fprintf(stderr, "%s %s\n", platform.Icon("🔒", "[PLAN]"), customerUsersPlanLine)
		fmt.Fprintln(stderr, "  Get the payment link right here: dibbla upgrade")
		return nil, nil, 3
	}
	user, pending := list.FindByEmail(email)
	if user == nil && pending == nil {
		fmt.Fprintf(stderr, "%s %s is not one of your customer users.\n", platform.Icon("❌", "[X]"), email)
		fmt.Fprintln(stderr, "  hint: run 'dibbla customer-users list' to see them.")
		return nil, nil, 4
	}
	return user, pending, 0
}

func runCustomerUsersGrant(cmd *cobra.Command, args []string) {
	cfg := config.Load()
	requireToken(cfg)
	os.Exit(runCustomerUsersGrantCore(os.Stdout, os.Stderr, cfg.APIURL, cfg.APIToken, args[0], cuGrantApp, cuGrantRole))
}

func runCustomerUsersGrantCore(stdout, stderr io.Writer, apiURL, token, email, alias, role string) int {
	e, code := checkEmail(stderr, email)
	if code != 0 {
		return code
	}
	if code := checkAppFlag(stderr, alias); code != 0 {
		return code
	}
	if code := checkRole(stderr, role); code != 0 {
		return code
	}
	user, _, code := findCustomerUser(stderr, "customer-users grant", apiURL, token, e)
	if code != 0 {
		return code
	}
	if user == nil {
		// Not signed in yet: the offer is an invitation to one more app.
		return runCustomerUsersInviteCore(stdout, stderr, apiURL, token, e, []string{alias}, role, false)
	}
	if _, err := apps.GrantCustomerUserApp(apiURL, token, user.ID, alias, role); err != nil {
		return reportCustomerUsersError(stderr, "customer-users grant", err)
	}
	fmt.Fprintf(stdout, "%s %s can now open '%s'.\n", platform.Icon("✅", "[OK]"), e, alias)
	return 0
}

func runCustomerUsersRevoke(cmd *cobra.Command, args []string) {
	cfg := config.Load()
	requireToken(cfg)
	os.Exit(runCustomerUsersRevokeCore(os.Stdout, os.Stderr, cfg.APIURL, cfg.APIToken, args[0], cuRevokeApp))
}

func runCustomerUsersRevokeCore(stdout, stderr io.Writer, apiURL, token, email, alias string) int {
	e, code := checkEmail(stderr, email)
	if code != 0 {
		return code
	}
	if code := checkAppFlag(stderr, alias); code != 0 {
		return code
	}
	user, pending, code := findCustomerUser(stderr, "customer-users revoke", apiURL, token, e)
	if code != 0 {
		return code
	}
	if user != nil {
		if !user.HasApp(alias) {
			fmt.Fprintf(stderr, "%s %s does not have '%s'.\n", platform.Icon("❌", "[X]"), e, alias)
			return 4
		}
		if err := apps.RemoveCustomerUserApp(apiURL, token, user.ID, alias); err != nil {
			return reportCustomerUsersError(stderr, "customer-users revoke", err)
		}
		fmt.Fprintf(stdout, "%s %s can no longer open '%s'. They stay a customer user.\n", platform.Icon("✅", "[OK]"), e, alias)
		return 0
	}
	inv := pending.AppInvitation(alias)
	if inv == nil || inv.InvitationID == "" {
		fmt.Fprintf(stderr, "%s %s is not invited to '%s'.\n", platform.Icon("❌", "[X]"), e, alias)
		return 4
	}
	if err := apps.WithdrawAppInvitation(apiURL, token, alias, inv.InvitationID); err != nil {
		return reportCustomerUsersError(stderr, "customer-users revoke", err)
	}
	fmt.Fprintf(stdout, "%s The invitation for %s to '%s' is withdrawn.\n", platform.Icon("✅", "[OK]"), e, alias)
	return 0
}

func runCustomerUsersRemove(cmd *cobra.Command, args []string) {
	cfg := config.Load()
	requireToken(cfg)
	e, code := checkEmail(os.Stderr, args[0])
	if code != 0 {
		os.Exit(code)
	}
	if !cuRemoveYes {
		ok, err := askConfirm(fmt.Sprintf("Remove %s from your customer users? Access to every app of the organization goes; their Dibbla account is kept.", e))
		if err != nil {
			os.Exit(refuseUnconfirmable(os.Stderr, fmt.Sprintf("removing customer user %s", e)))
		}
		if !ok {
			fmt.Println("Cancelled.")
			os.Exit(0)
		}
	}
	os.Exit(runCustomerUsersRemoveCore(os.Stdout, os.Stderr, cfg.APIURL, cfg.APIToken, e))
}

func runCustomerUsersRemoveCore(stdout, stderr io.Writer, apiURL, token, email string) int {
	user, _, code := findCustomerUser(stderr, "customer-users remove", apiURL, token, email)
	if code != 0 {
		return code
	}
	if user == nil {
		if err := apps.WithdrawCustomerUserInvitations(apiURL, token, email); err != nil {
			return reportCustomerUsersError(stderr, "customer-users remove", err)
		}
		fmt.Fprintf(stdout, "%s Every invitation to %s is withdrawn.\n", platform.Icon("✅", "[OK]"), email)
		return 0
	}
	lost, err := apps.RemoveCustomerUser(apiURL, token, user.ID)
	if err != nil {
		return reportCustomerUsersError(stderr, "customer-users remove", err)
	}
	fmt.Fprintf(stdout, "%s %s is no longer a customer user. Their Dibbla account is kept.\n", platform.Icon("✅", "[OK]"), email)
	if len(lost) > 0 {
		fmt.Fprintf(stdout, "  Access removed: %s\n", strings.Join(lost, ", "))
	}
	return 0
}

func runAppsSignUp(cmd *cobra.Command, args []string) {
	cfg := config.Load()
	requireToken(cfg)
	change := ""
	if len(args) == 2 {
		change = args[1]
	}
	os.Exit(runAppsSignUpCore(os.Stdout, os.Stderr, cfg.APIURL, cfg.APIToken, args[0], change, signUpJSON))
}

func runAppsSignUpCore(stdout, stderr io.Writer, apiURL, token, alias, change string, jsonOut bool) int {
	if !apps.AliasRe.MatchString(alias) {
		fmt.Fprintf(stderr, "%s alias %q does not match %s\n", platform.Icon("❌", "[X]"), alias, apps.AliasRe.String())
		return 5
	}
	var (
		s   *apps.SignUpSetting
		raw []byte
		err error
	)
	switch strings.ToLower(change) {
	case "":
		s, raw, err = apps.GetSignUp(apiURL, token, alias)
	case "on", "true", "yes":
		s, raw, err = apps.SetSignUp(apiURL, token, alias, true)
	case "off", "false", "no":
		s, raw, err = apps.SetSignUp(apiURL, token, alias, false)
	default:
		fmt.Fprintf(stderr, "%s expected on or off, got %q\n", platform.Icon("❌", "[X]"), change)
		return 5
	}
	if err != nil {
		var se *apps.StatusError
		if errors.As(err, &se) && se.Code == "ACCESS_POLICY_NOT_INVITE_ONLY" {
			fmt.Fprintf(stderr, "%s %s\n", platform.Icon("❌", "[X]"), se.Message)
			fmt.Fprintf(stderr, "  Let anyone who signs in get in with: dibbla apps update %s --app-users anyone_who_signs_in\n", alias)
			fmt.Fprintf(stderr, "  (or set the app to its list first: dibbla apps update %s --access-policy invite_only --require-login true)\n", alias)
			return se.ExitCode()
		}
		return reportCustomerUsersError(stderr, "apps sign-up", err)
	}
	if jsonOut {
		fmt.Fprintln(stdout, string(raw))
		return 0
	}
	printSignUp(stdout, alias, s, change != "")
	return 0
}

func printSignUp(w io.Writer, alias string, s *apps.SignUpSetting, changed bool) {
	state := "off"
	if s.Enabled {
		state = "on"
	}
	icon := platform.Icon("ℹ️", "[i]")
	if changed {
		icon = platform.Icon("✅", "[OK]")
	}
	fmt.Fprintf(w, "%s Let people sign up on '%s': %s\n", icon, alias, state)
	switch {
	case !s.Available:
		fmt.Fprintf(w, "  %s\n  Get the payment link right here: dibbla upgrade\n", customerUsersPlanLine)
	case s.Enabled && !s.Applies:
		fmt.Fprintln(w, "  It lets nobody in until the app is set to invited people and teams only.")
	case s.Enabled:
		fmt.Fprintln(w, "  Anyone who signs in on the app's sign-in page gets access to this app and becomes one of your customer users.")
	case changed:
		fmt.Fprintln(w, "  Everyone who already signed up keeps their access.")
	}
	if !s.CanManage && !changed && s.Available {
		fmt.Fprintln(w, "  Changed by the organization's owners and admins and the app's owner.")
	}
}

func printJSON(w io.Writer, v any) {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}
