package deploy

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/dibbla-agents/dibbla-cli/internal/accountpaused"
	"github.com/dibbla-agents/dibbla-cli/internal/apps"
	"github.com/dibbla-agents/dibbla-cli/internal/config"
	"github.com/dibbla-agents/dibbla-cli/internal/platform"
	"github.com/spf13/cobra"
)

// The app's code source (DIB-3317): Dibbla Git (the default) or the GitHub
// repository and branch the app's mirror is linked to. deploy-api's
// PUT /deployments/{alias}/vcs/source; owners and admins, Audit log.

var appsSourceCmd = &cobra.Command{
	Use:   "source",
	Short: "Show or choose where the app's code source is: Dibbla Git or GitHub",
	Long: `An app has one code source.

  dibbla  Dibbla Git is the source (the default). Every deploy is a commit
          in the app's Git history at Dibbla; a GitHub mirror, if linked,
          copies each new commit one way to GitHub.
  github  The GitHub repository and branch the app's mirror is linked to is
          the source. Each push to that branch deploys exactly that commit,
          through your organization's deployment rules. Changing the code
          through Dibbla ('dibbla deploy', git push to Dibbla, an assistant's
          deploy) is refused with a message naming the branch to push to.
          Restart, rollback and settings work as usual.

Link the mirror first ('dibbla apps mirror link'). Switching is for owners
and admins and is recorded in the organization's Audit log.

Examples:
  dibbla apps source show myapp
  dibbla apps source set myapp github
  dibbla apps source set myapp dibbla`,
}

var appsSourceShowCmd = &cobra.Command{
	Use:   "show <alias>",
	Short: "Show the app's code source",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		cfg := config.Load()
		requireToken(cfg)
		os.Exit(runMirrorShowCore(os.Stdout, os.Stderr, cfg.APIURL, cfg.APIToken, args[0], sourceJSON))
	},
}

var appsSourceSetCmd = &cobra.Command{
	Use:       "set <alias> github|dibbla",
	Short:     "Make GitHub or Dibbla Git the app's code source",
	Args:      cobra.ExactArgs(2),
	ValidArgs: []string{"github", "dibbla"},
	Run: func(cmd *cobra.Command, args []string) {
		cfg := config.Load()
		requireToken(cfg)
		os.Exit(runSourceSetCore(os.Stdout, os.Stderr, cfg.APIURL, cfg.APIToken, args[0], args[1]))
	},
}

var sourceJSON bool

func init() {
	appsSourceCmd.AddCommand(appsSourceShowCmd)
	appsSourceCmd.AddCommand(appsSourceSetCmd)
	appsSourceShowCmd.Flags().BoolVar(&sourceJSON, "json", false, "Print the app's source as JSON")
}

func runSourceSetCore(stdout, stderr io.Writer, apiURL, apiToken, alias, source string) int {
	if code := checkMirrorAlias(stderr, alias); code != 0 {
		return code
	}
	source = strings.ToLower(strings.TrimSpace(source))
	if source != "github" && source != "dibbla" {
		fmt.Fprintf(stderr, "%s the code source is github or dibbla, not %q\n", platform.Icon("❌", "[X]"), source)
		return 5
	}
	if err := apps.SetCodeSource(apiURL, apiToken, alias, source); err != nil {
		return reportSourceError(stderr, alias, err)
	}
	ok := platform.Icon("✅", "[OK]")
	if source == "dibbla" {
		fmt.Fprintf(stdout, "%s Dibbla Git is the code source of '%s' again. Pushes to GitHub no longer deploy;\n   each new deploy is copied to GitHub one way.\n", ok, alias)
		return 0
	}
	where := "its GitHub branch"
	if dep, _, err := apps.GetApp(apiURL, apiToken, alias); err == nil && dep.Source != nil && dep.Source.GitHub != nil {
		where = "GitHub " + dep.Source.GitHub.Repo + " (" + dep.Source.GitHub.Branch + ")"
	}
	fmt.Fprintf(stdout, "%s %s is now the code source of '%s'. Each push there deploys the app.\n", ok, where, alias)
	fmt.Fprintln(stdout, "   'dibbla deploy' and git push to Dibbla are refused from now on; push to GitHub instead.")
	return 0
}

func reportSourceError(stderr io.Writer, alias string, err error) int {
	var se *apps.StatusError
	if errors.As(err, &se) {
		x := platform.Icon("❌", "[X]")
		switch {
		case se.Code == "GITHUB_NOT_LINKED":
			fmt.Fprintf(stderr, "%s '%s' is not linked to GitHub. Link it first: dibbla apps mirror link %s owner/name --branch main\n", x, alias, alias)
			return se.ExitCode()
		case se.Code == "GITHUB_REPO_UNREACHABLE" || se.Code == "CODE_SOURCE_UNAVAILABLE":
			fmt.Fprintf(stderr, "%s %s\n", x, se.Message)
			return se.ExitCode()
		case se.Code == accountpaused.Code:
			fmt.Fprintf(stderr, "%s %s\n", x, accountpaused.Message(se.Message))
			return se.ExitCode()
		case se.Status == 403:
			fmt.Fprintf(stderr, "%s Only the organization's owners and admins change an app's code source.\n", x)
			return se.ExitCode()
		case se.Status == 404 && se.Code != "NOT_FOUND" && se.Code != "":
			fmt.Fprintf(stderr, "%s GitHub as code source is not available on this installation.\n", x)
			return se.ExitCode()
		}
	}
	return reportAppError(stderr, "source set", alias, err)
}
