package deploy

import (
	"errors"
	"fmt"
	"io"

	"github.com/dibbla-agents/dibbla-cli/internal/apps"
	"github.com/dibbla-agents/dibbla-cli/internal/platform"
)

// profileChange is what `apps update` asks of the app profile (DIB-2060):
// the app name and the app icon.
type profileChange struct {
	setName    bool
	name       string
	icon       []byte // checked by apps.ReadIconFile; nil when not set
	removeIcon bool
}

func (p profileChange) any() bool { return p.setName || p.icon != nil || p.removeIcon }

// runProfileUpdate applies the change — name first, then icon — and prints
// the result. Returns the exit code: a field dibbla.yaml sets is the
// server's sentence ("…is set in dibbla.yaml…") and the conflict code 6.
func runProfileUpdate(stdout, stderr io.Writer, apiURL, apiToken, alias string, change profileChange) int {
	fail := func(what string, err error) int {
		var statusErr *apps.StatusError
		if errors.As(err, &statusErr) {
			switch statusErr.Code {
			case apps.CodeAppNameSetInManifest, apps.CodeAppIconSetInManifest:
				fmt.Fprintf(stderr, "%s %s\n", platform.Icon("🔒", "[LOCKED]"), statusErr.Message)
				return statusErr.ExitCode()
			}
			if statusErr.Message != "" {
				fmt.Fprintf(stderr, "%s Could not %s for '%s': %s\n", platform.Icon("❌", "[X]"), what, alias, statusErr.Message)
				if statusErr.Status == 404 && (statusErr.Code == "" || statusErr.Code == "NOT_FOUND") {
					fmt.Fprintln(stderr, "  hint: run 'dibbla apps list' to see available aliases.")
				}
				return statusErr.ExitCode()
			}
		}
		return reportAppError(stderr, what, alias, err)
	}

	var p *apps.AppProfile
	var err error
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

// printProfile is the card's name and icon lines (DIB-2060). The profile
// read adds the lock state; when it fails (an older server, a viewer's
// 403) the deployment's own fields are shown without it.
func printProfile(stdout io.Writer, apiURL, apiToken, alias string, dep *apps.Deployment) {
	name, icon := dep.DisplayName, dep.IconURL
	var nameLocked, iconLocked bool
	if p, err := apps.GetProfile(apiURL, apiToken, alias); err == nil {
		name, icon, nameLocked, iconLocked = p.DisplayName, p.IconURL, p.NameLocked, p.IconLocked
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
}
