package deploy

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/dibbla-agents/dibbla-cli/internal/apps"
	"github.com/dibbla-agents/dibbla-cli/internal/platform"
	"github.com/dibbla-agents/dibbla-cli/internal/scope"
)

// profileChange is what `apps update` asks of the app profile (DIB-2060):
// the app name and the app icon.
type profileChange struct {
	setName    bool
	name       string
	icon       []byte // checked by apps.ReadIconFile; nil when not set
	removeIcon bool
	// login is the Sign-in appearance fields to change, by API name ("" =
	// default); loginReset puts every field dibbla.yaml does not set back.
	login      map[string]string
	loginReset bool
}

func (p profileChange) any() bool {
	return p.setName || p.icon != nil || p.removeIcon || len(p.login) > 0 || p.loginReset
}

// loginFlags maps each --login-* flag to its Sign-in appearance field.
var loginFlags = []struct{ flag, field, help string }{
	{"login-title", "title", "Sign-in page heading, up to 80 characters (\"\" = default: the app name)"},
	{"login-welcome", "welcome_text", "Sign-in page welcome line, up to 200 characters (\"\" = none)"},
	{"login-primary-color", "primary_color", "Sign-in page main button colour, #RRGGBB (\"\" = default)"},
	{"login-background-color", "background_color", "Sign-in page background colour, #RRGGBB (\"\" = default)"},
	{"login-text-color", "text_color", "Sign-in page text colour, #RRGGBB, at least 4.5:1 against the background (\"\" = default)"},
	{"login-button-style", "button_style", "Sign-in page buttons: rounded, square or pill (\"\" = default)"},
	{"login-terms-url", "terms_url", "Link to the app's terms on the sign-in page, https:// (\"\" = none)"},
	{"login-privacy-url", "privacy_url", "Link to the app's privacy policy on the sign-in page, https:// (\"\" = none)"},
	{"login-language", "language", "Language of the sign-in pages and the account mails: en or sv (\"\" = default: English)"},
	// The app's own mail texts (DIB-2122).
	{"login-email-verify-subject", "email.verify.subject", "Subject of the email verification mail, one line, up to 120 characters; may use {app_name} (\"\" = standard words)"},
	{"login-email-verify-body", "email.verify.body", "Text of the email verification mail, plain text up to 2000 characters; must contain {link}; may use {app_name}, {expires_at} (\"\" = standard words)"},
	{"login-email-existing-subject", "email.existing.subject", "Subject of the 'you already have an account' mail; may use {app_name} (\"\" = standard words)"},
	{"login-email-existing-body", "email.existing.body", "Text of the 'you already have an account' mail; must contain {link}; may use {app_name}, {sign_in_methods} (\"\" = standard words)"},
	{"login-email-reset-subject", "email.reset.subject", "Subject of the password reset mail; may use {app_name} (\"\" = standard words)"},
	{"login-email-reset-body", "email.reset.body", "Text of the password reset mail; must contain {link}; may use {app_name}, {expires_at} (\"\" = standard words)"},
}

// loginFlagFor names a field the way the person typed it.
func loginFlagFor(field string) string {
	for _, f := range loginFlags {
		if f.field == field {
			return "--" + f.flag
		}
	}
	return field
}

// loginLockedReason is deploy-api's reason for a field dibbla.yaml sets.
const loginLockedReason = "is set in dibbla.yaml (login:)"

// runProfileUpdate applies the change — name first, then icon — and prints
// the result. Returns the exit code: a field dibbla.yaml sets is the
// server's sentence ("…is set in dibbla.yaml…") and the conflict code 6.
func runProfileUpdate(stdout, stderr io.Writer, apiURL, apiToken, alias string, change profileChange) int {
	fail := func(what string, err error) int {
		var statusErr *apps.StatusError
		if errors.As(err, &statusErr) {
			switch statusErr.Code {
			case apps.CodeAppNameSetInManifest, apps.CodeAppIconSetInManifest, apps.CodeAppLoginSetInManifest:
				fmt.Fprintf(stderr, "%s %s\n", platform.Icon("🔒", "[LOCKED]"), statusErr.Message)
				if statusErr.Code == apps.CodeAppLoginSetInManifest {
					var paths []string
					for _, d := range statusErr.Details {
						if d.Error == "" || d.Error == loginLockedReason {
							paths = append(paths, "login."+d.Field)
						}
					}
					if len(paths) > 0 {
						fmt.Fprintf(stderr, "   Nothing was changed. In dibbla.yaml, change %s and deploy.\n", strings.Join(paths, ", "))
					}
				}
				return statusErr.ExitCode()
			}
			if statusErr.Code == "VALIDATION_FAILED" && len(statusErr.Details) > 0 {
				fmt.Fprintf(stderr, "%s Could not %s for '%s'; nothing was changed:\n", platform.Icon("❌", "[X]"), what, alias)
				for _, d := range statusErr.Details {
					fmt.Fprintf(stderr, "  %s: %s\n", loginFlagFor(d.Field), d.Error)
				}
				return statusErr.ExitCode()
			}
			if statusErr.Message != "" {
				fmt.Fprintf(stderr, "%s Could not %s for '%s': %s\n", platform.Icon("❌", "[X]"), what, alias, statusErr.Message)
				if statusErr.Status == 404 && (statusErr.Code == "" || statusErr.Code == "NOT_FOUND") {
					scope.WriteAppNotFoundHint(stderr)
				}
				return statusErr.ExitCode()
			}
		}
		return reportAppError(stderr, what, alias, err)
	}

	var p *apps.AppProfile
	var err error
	if len(change.login) > 0 || change.loginReset {
		if code := runLoginUpdate(stdout, stderr, apiURL, apiToken, alias, change, fail); code != 0 {
			return code
		}
	}
	if change.setName {
		if p, err = apps.SetAppName(apiURL, apiToken, alias, change.name); err != nil {
			return fail("set the app name", err)
		}
		if p.DisplayName == "" {
			fmt.Fprintf(stdout, "%s App name removed — '%s' is shown by its alias.\n", platform.Icon("✅", "[OK]"), alias)
		} else {
			fmt.Fprintf(stdout, "%s App name set: %s\n", platform.Icon("✅", "[OK]"), p.DisplayName)
		}
	}
	switch {
	case change.icon != nil:
		if p, err = apps.SetAppIcon(apiURL, apiToken, alias, change.icon); err != nil {
			return fail("upload the app icon", err)
		}
		fmt.Fprintf(stdout, "%s App icon uploaded: %s\n", platform.Icon("✅", "[OK]"), p.IconURL)
	case change.removeIcon:
		if _, err = apps.RemoveAppIcon(apiURL, apiToken, alias); err != nil {
			return fail("remove the app icon", err)
		}
		fmt.Fprintf(stdout, "%s App icon removed.\n", platform.Icon("✅", "[OK]"))
	}
	return 0
}

// runLoginUpdate changes the Sign-in appearance (DIB-2084). --login-reset
// reads it first and sends "" for every field that is set and not locked by
// dibbla.yaml, so the reset never trips the lock.
func runLoginUpdate(stdout, stderr io.Writer, apiURL, apiToken, alias string, change profileChange, fail func(string, error) int) int {
	changes := change.login
	var kept []string
	if change.loginReset {
		cur, err := apps.GetProfile(apiURL, apiToken, alias)
		if err != nil {
			return fail("read the sign-in appearance", err)
		}
		changes = map[string]string{}
		for _, f := range apps.AllLoginFields {
			if cur.Login.Get(f) == "" {
				continue
			}
			if cur.Login.Locked(f) {
				kept = append(kept, f)
				continue
			}
			changes[f] = ""
		}
		if len(changes) == 0 {
			if len(kept) > 0 {
				fmt.Fprintf(stdout, "%s Nothing to reset: the sign-in appearance fields that are set (%s) are set in dibbla.yaml (login:). Change them there and deploy.\n", platform.Icon("🔒", "[LOCKED]"), strings.Join(kept, ", "))
			} else {
				fmt.Fprintf(stdout, "%s The sign-in appearance is already the default.\n", platform.Icon("✅", "[OK]"))
			}
			return 0
		}
	}
	p, err := apps.SetLoginAppearance(apiURL, apiToken, alias, changes)
	if err != nil {
		return fail("change the sign-in appearance", err)
	}
	if change.loginReset {
		fmt.Fprintf(stdout, "%s Sign-in appearance reset to the default.\n", platform.Icon("✅", "[OK]"))
		if len(kept) > 0 {
			fmt.Fprintf(stdout, "   Kept, because dibbla.yaml (login:) sets them: %s\n", strings.Join(kept, ", "))
		}
	} else {
		fmt.Fprintf(stdout, "%s Sign-in appearance updated.\n", platform.Icon("✅", "[OK]"))
	}
	printLogin(stdout, p.Login)
	return 0
}

// printLogin is the Sign-in appearance as `apps get` shows it: one line per
// field that is set, or "default".
func printLogin(stdout io.Writer, l apps.LoginAppearance) {
	if l.Empty() {
		fmt.Fprintf(stdout, "   Sign-in:  default\n")
		return
	}
	fmt.Fprintf(stdout, "   Sign-in:\n")
	labels := map[string]string{
		"title": "Title", "welcome_text": "Welcome", "primary_color": "Primary",
		"background_color": "Background", "text_color": "Text", "button_style": "Buttons",
		"terms_url": "Terms", "privacy_url": "Privacy", "language": "Language",
	}
	for _, f := range apps.LoginFields {
		v := l.Get(f)
		if v == "" {
			continue
		}
		if f == "language" {
			v = languageName(v)
		}
		line := fmt.Sprintf("     %-11s %s", labels[f]+":", v)
		if f == "primary_color" && l.ButtonTextColor != "" {
			line += fmt.Sprintf(" (button text %s)", l.ButtonTextColor)
		}
		if l.Locked(f) {
			line += " (set in dibbla.yaml)"
		}
		fmt.Fprintln(stdout, line)
	}
	// The app's own mail texts (DIB-2122): the subject, and the text's first
	// line with how long it is.
	mailLabels := map[string]string{"verify": "Verify mail", "existing": "Account-exists mail", "reset": "Reset mail"}
	for _, m := range apps.LoginMails {
		t := l.Email[m]
		if t.Subject == "" && t.Body == "" {
			continue
		}
		fmt.Fprintf(stdout, "     %s:\n", mailLabels[m])
		for _, part := range []struct{ name, v, field string }{
			{"Subject", t.Subject, "email." + m + ".subject"},
			{"Text", t.Body, "email." + m + ".body"},
		} {
			if part.v == "" {
				fmt.Fprintf(stdout, "       %-8s (standard words)\n", part.name+":")
				continue
			}
			v := part.v
			if lines := strings.Split(v, "\n"); len(lines) > 1 {
				v = fmt.Sprintf("%s … (%d lines)", lines[0], len(lines))
			}
			if l.Locked(part.field) {
				v += " (set in dibbla.yaml)"
			}
			fmt.Fprintf(stdout, "       %-8s %s\n", part.name+":", v)
		}
	}
}

// printProfile is the card's name and icon lines (DIB-2060). The profile
// read adds the lock state; when it fails (an older server, a viewer's
// 403) the deployment's own fields are shown without it.
func printProfile(stdout io.Writer, apiURL, apiToken, alias string, dep *apps.Deployment) {
	name, icon := dep.DisplayName, dep.IconURL
	var nameLocked, iconLocked bool
	var login *apps.LoginAppearance
	if p, err := apps.GetProfile(apiURL, apiToken, alias); err == nil {
		name, icon, nameLocked, iconLocked = p.DisplayName, p.IconURL, p.NameLocked, p.IconLocked
		login = &p.Login
	}
	lockNote := func(locked bool) string {
		if locked {
			return " (set in dibbla.yaml)"
		}
		return ""
	}
	if name == "" {
		fmt.Fprintf(stdout, "   Name:     - (none; shown by its alias)\n")
	} else {
		fmt.Fprintf(stdout, "   Name:     %s%s\n", name, lockNote(nameLocked))
	}
	if icon == "" {
		fmt.Fprintf(stdout, "   Icon:     - (none)\n")
	} else {
		fmt.Fprintf(stdout, "   Icon:     %s%s\n", icon, lockNote(iconLocked))
	}
	if login != nil {
		printLogin(stdout, *login)
	}
}

// languageName is a Sign-in appearance language as apps get shows it
// (DIB-2125): the code and its name.
func languageName(code string) string {
	switch code {
	case "en":
		return "en (English)"
	case "sv":
		return "sv (Swedish)"
	}
	return code
}
