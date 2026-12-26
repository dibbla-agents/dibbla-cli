package deploy

import (
	"encoding/json"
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

// The GitHub mirror (DIB-3314): where an app's code lives and the one-way
// copy of it to GitHub. deploy-api's /deployments/{alias}/vcs/mirror routes;
// owners and admins change it, everyone who sees the app reads it.

var appsMirrorCmd = &cobra.Command{
	Use:   "mirror",
	Short: "Show or change where the app's code is mirrored on GitHub",
	Long: `Every deploy is a commit in the app's own Git history at Dibbla (Dibbla Git),
and Dibbla Git is the source of truth. A GitHub mirror copies each new commit
one way, Dibbla → GitHub, to a repository and branch you choose.

Pushing to the mirrored branch on GitHub deploys nothing, and a commit made
there blocks the next copy. To deploy code from GitHub, deploy a ref with
'dibbla deploy' or your assistant's deployment tool; to edit the app, clone
it with 'dibbla clone' and push to Dibbla.

GitHub must be connected to your organization first: an owner or admin does
it once in the console under Organization settings → Integrations, choosing
which repositories Dibbla may reach. Linking, unlinking, pausing and
retrying are for owners and admins.

Examples:
  dibbla apps mirror show myapp
  dibbla apps mirror link myapp acme/myapp --branch main
  dibbla apps mirror retry myapp
  dibbla apps mirror unlink myapp`,
}

var appsMirrorShowCmd = &cobra.Command{
	Use:   "show <alias>",
	Short: "Show where the app's code lives and when it was last copied to GitHub",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		cfg := config.Load()
		requireToken(cfg)
		os.Exit(runMirrorShowCore(os.Stdout, os.Stderr, cfg.APIURL, cfg.APIToken, args[0], mirrorJSON))
	},
}

var appsMirrorLinkCmd = &cobra.Command{
	Use:   "link <alias> <owner/name>",
	Short: "Mirror the app's new commits to a GitHub repository",
	Long: `Copies every new deploy of the app, one way, to the GitHub repository
owner/name on --branch (default main). The branch is created by the first
copy when it does not exist. The repository must exist and Dibbla's GitHub
App must have access to it. Linking an app that already mirrors moves the
mirror to the new repository.`,
	Args: cobra.ExactArgs(2),
	Run: func(cmd *cobra.Command, args []string) {
		cfg := config.Load()
		requireToken(cfg)
		os.Exit(runMirrorLinkCore(os.Stdout, os.Stderr, cfg.APIURL, cfg.APIToken, args[0], args[1], mirrorBranch))
	},
}

var appsMirrorUnlinkCmd = &cobra.Command{
	Use:   "unlink <alias>",
	Short: "Stop mirroring the app to GitHub (the GitHub repository is kept)",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		cfg := config.Load()
		requireToken(cfg)
		if !mirrorYes {
			ok, err := askConfirm(fmt.Sprintf("Stop mirroring '%s' to GitHub? The GitHub repository and its history are kept.", args[0]))
			if err != nil {
				os.Exit(refuseUnconfirmable(os.Stderr, "unlinking the GitHub mirror"))
			}
			if !ok {
				fmt.Println("Cancelled.")
				os.Exit(0)
			}
		}
		os.Exit(runMirrorActionCore(os.Stdout, os.Stderr, cfg.APIURL, cfg.APIToken, args[0], "unlink"))
	},
}

func mirrorActionCmd(action, short string) *cobra.Command {
	return &cobra.Command{
		Use:   action + " <alias>",
		Short: short,
		Args:  cobra.ExactArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			cfg := config.Load()
			requireToken(cfg)
			os.Exit(runMirrorActionCore(os.Stdout, os.Stderr, cfg.APIURL, cfg.APIToken, args[0], action))
		},
	}
}

var (
	mirrorJSON   bool
	mirrorBranch string
	mirrorYes    bool
)

func init() {
	appsMirrorCmd.AddCommand(appsMirrorShowCmd)
	appsMirrorCmd.AddCommand(appsMirrorLinkCmd)
	appsMirrorCmd.AddCommand(appsMirrorUnlinkCmd)
	appsMirrorCmd.AddCommand(mirrorActionCmd("pause", "Stop copying new deploys to GitHub for now"))
	appsMirrorCmd.AddCommand(mirrorActionCmd("resume", "Copy new deploys to GitHub again"))
	appsMirrorCmd.AddCommand(mirrorActionCmd("retry", "Copy the last commit to GitHub again after a failed copy"))
	appsMirrorShowCmd.Flags().BoolVar(&mirrorJSON, "json", false, "Print the app's source as JSON")
	appsMirrorLinkCmd.Flags().StringVar(&mirrorBranch, "branch", "main", "GitHub branch to copy to")
	appsMirrorUnlinkCmd.Flags().BoolVarP(&mirrorYes, "yes", "y", false, "Skip confirmation prompt")
}

func checkMirrorAlias(stderr io.Writer, alias string) int {
	if !apps.AliasRe.MatchString(alias) {
		fmt.Fprintf(stderr, "%s alias %q does not match %s\n", platform.Icon("❌", "[X]"), alias, apps.AliasRe.String())
		return 5
	}
	return 0
}

// runMirrorShowCore reads the app and prints its source.
func runMirrorShowCore(stdout, stderr io.Writer, apiURL, apiToken, alias string, jsonOut bool) int {
	if code := checkMirrorAlias(stderr, alias); code != 0 {
		return code
	}
	dep, _, err := apps.GetApp(apiURL, apiToken, alias)
	if err != nil {
		return reportAppError(stderr, "mirror show", alias, err)
	}
	if jsonOut {
		out, _ := json.MarshalIndent(dep.Source, "", "  ")
		fmt.Fprintln(stdout, string(out))
		return 0
	}
	if dep.Source == nil {
		fmt.Fprintf(stdout, "%s This installation keeps no Git history for '%s', so there is nothing to mirror.\n", platform.Icon("ℹ️", "[i]"), alias)
		return 0
	}
	fmt.Fprintf(stdout, "%s Code of '%s':\n", platform.Icon("📦", "[APP]"), alias)
	for _, line := range dep.Source.Lines() {
		fmt.Fprintf(stdout, "   %s\n", line)
	}
	if g := dep.Source.GitHub; g != nil {
		fmt.Fprintf(stdout, "   %s\n", g.URL)
		if g.SourceIsGitHub {
			fmt.Fprintf(stdout, "\n   Make Dibbla Git the source again with: dibbla apps source set %s dibbla\n", alias)
		} else if g.State == "failed" {
			fmt.Fprintf(stdout, "\n   A commit made directly on GitHub blocks the copy. Move the branch back on GitHub,\n   then: dibbla apps mirror retry %s\n", alias)
		}
		if !g.SourceIsGitHub {
			fmt.Fprintf(stdout, "   To deploy on every push to GitHub instead: dibbla apps source set %s github\n", alias)
		}
	} else {
		fmt.Fprintf(stdout, "\n   Mirror it with: dibbla apps mirror link %s owner/name\n", alias)
	}
	return 0
}

// runMirrorLinkCore links the app to repo on branch and prints the result.
func runMirrorLinkCore(stdout, stderr io.Writer, apiURL, apiToken, alias, repo, branch string) int {
	if code := checkMirrorAlias(stderr, alias); code != 0 {
		return code
	}
	repo = apps.NormalizeGitHubRepo(repo)
	if !apps.GitHubRepoRe.MatchString(repo) {
		fmt.Fprintf(stderr, "%s %q is not a GitHub repository — expected owner/name, e.g. acme/myapp\n", platform.Icon("❌", "[X]"), repo)
		return 5
	}
	if err := apps.LinkGitHubMirror(apiURL, apiToken, alias, repo, strings.TrimSpace(branch)); err != nil {
		return reportMirrorError(stderr, "mirror link", alias, err)
	}
	fmt.Fprintf(stdout, "%s '%s' now mirrors to GitHub %s. Every new deploy is copied there, one way.\n", platform.Icon("✅", "[OK]"), alias, repo)
	fmt.Fprintln(stdout, "   Dibbla Git stays the source of truth: pushing to GitHub deploys nothing.")
	return 0
}

// runMirrorActionCore runs unlink, pause, resume or retry.
func runMirrorActionCore(stdout, stderr io.Writer, apiURL, apiToken, alias, action string) int {
	if code := checkMirrorAlias(stderr, alias); code != 0 {
		return code
	}
	var err error
	if action == "unlink" {
		err = apps.UnlinkGitHubMirror(apiURL, apiToken, alias)
	} else {
		err = apps.GitHubMirrorAction(apiURL, apiToken, alias, action)
	}
	if err != nil {
		return reportMirrorError(stderr, "mirror "+action, alias, err)
	}
	ok := platform.Icon("✅", "[OK]")
	switch action {
	case "unlink":
		fmt.Fprintf(stdout, "%s '%s' no longer mirrors to GitHub. The GitHub repository is kept as it is.\n", ok, alias)
	case "pause":
		fmt.Fprintf(stdout, "%s The GitHub mirror of '%s' is paused: new deploys are not copied.\n", ok, alias)
	case "resume":
		fmt.Fprintf(stdout, "%s The GitHub mirror of '%s' copies again from the next deploy.\n", ok, alias)
	case "retry":
		fmt.Fprintf(stdout, "%s The last commit of '%s' is queued to be copied to GitHub again. Check with: dibbla apps mirror show %s\n", ok, alias, alias)
	}
	return 0
}

// reportMirrorError says the mirror's refusals in words a person acts on;
// deploy-api's own message is kept for the two that name a way forward.
func reportMirrorError(stderr io.Writer, verb, alias string, err error) int {
	var se *apps.StatusError
	if errors.As(err, &se) {
		x := platform.Icon("❌", "[X]")
		switch {
		case se.Code == "GITHUB_NOT_CONNECTED" || se.Code == "GITHUB_REPO_UNREACHABLE" || se.Code == "CODE_SOURCE_IS_GITHUB":
			fmt.Fprintf(stderr, "%s %s\n", x, se.Message)
			return se.ExitCode()
		case se.Code == "ALIAS_EXISTS":
			fmt.Fprintf(stderr, "%s Another app already mirrors to that repository and branch. Choose another branch with --branch.\n", x)
			return se.ExitCode()
		case se.Code == accountpaused.Code:
			fmt.Fprintf(stderr, "%s %s\n", x, accountpaused.Message(se.Message))
			return se.ExitCode()
		case se.Status == 403:
			fmt.Fprintf(stderr, "%s Only the organization's owners and admins change an app's GitHub mirror.\n", x)
			return se.ExitCode()
		case se.Status == 404 && strings.Contains(se.Message, "not enabled"):
			fmt.Fprintf(stderr, "%s GitHub mirroring is not available on this installation.\n", x)
			return se.ExitCode()
		case se.Status == 404 && verb == "mirror retry":
			fmt.Fprintf(stderr, "%s There is no failed copy to retry, or '%s' does not mirror to GitHub.\n", x, alias)
			return se.ExitCode()
		case se.Status == 404 && strings.Contains(se.Message, "mirror not configured"):
			fmt.Fprintf(stderr, "%s '%s' does not mirror to GitHub. Link it with: dibbla apps mirror link %s owner/name\n", x, alias, alias)
			return se.ExitCode()
		}
	}
	return reportAppError(stderr, verb, alias, err)
}
