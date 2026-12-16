package deploy

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/dibbla-agents/dibbla-cli/internal/apps"
	"github.com/dibbla-agents/dibbla-cli/internal/config"
	"github.com/dibbla-agents/dibbla-cli/internal/platform"
)

// --from-github (DIB-3314): deploy a branch, tag or commit of the GitHub
// repository the app is mirrored to, instead of a folder. It is the
// connector's deploy-from-repository path under the person's own login:
// the server pins the ref to a commit, refuses a repository the app is not
// linked to, and runs the same deploy; this command follows it.
var deployFromGitHub string

func init() {
	deployCmd.Flags().StringVar(&deployFromGitHub, "from-github", "", "Deploy a branch, tag or commit of the GitHub repository the app is mirrored to (needs --alias; nothing is uploaded)")
}

// fromGitHubFlags are the flags a deploy from GitHub takes; the rest describe
// a folder or the app's settings, which this deploy does not change.
var fromGitHubFlags = map[string]bool{"from-github": true, "alias": true, "message": true, "json": true, "quiet": true, "update": true}

func runDeployFromGitHubCmd(cmd *cobra.Command, args []string) {
	cfg := config.Load()
	requireToken(cfg)
	var other []string
	cmd.Flags().Visit(func(f *pflag.Flag) {
		if !fromGitHubFlags[f.Name] {
			other = append(other, "--"+f.Name)
		}
	})
	os.Exit(runDeployFromGitHub(os.Stderr, cfg.APIURL, cfg.APIToken, deployAlias, deployFromGitHub, deployMessage, args, other,
		followDeployOperation(cfg.APIURL, cfg.APIToken)))
}

func runDeployFromGitHub(stderr io.Writer, apiURL, apiToken, alias, ref, message string, args, otherFlags []string, follow func(string) int) int {
	x := platform.Icon("❌", "[X]")
	alias = strings.TrimSpace(alias)
	ref = strings.TrimSpace(ref)
	switch {
	case len(args) > 0:
		fmt.Fprintf(stderr, "%s --from-github deploys from GitHub, not from a folder; drop the path %q.\n", x, args[0])
		return 5
	case len(otherFlags) > 0:
		fmt.Fprintf(stderr, "%s %s cannot be used with --from-github: it deploys the code on GitHub with the app's current settings.\n", x, strings.Join(otherFlags, ", "))
		return 5
	case alias == "":
		fmt.Fprintf(stderr, "%s --from-github needs the app: dibbla deploy --from-github %s --alias <app>\n", x, ref)
		return 5
	case ref == "":
		fmt.Fprintf(stderr, "%s --from-github needs a branch, tag or commit, e.g. --from-github main\n", x)
		return 5
	}
	op, err := apps.DeployFromGitHub(apiURL, apiToken, alias, ref, message, idempotencyKey())
	if err != nil {
		var se *apps.StatusError
		if errors.As(err, &se) {
			// The server's own words name the missing link, the ref it could
			// not find or the repository it could not read. Role and
			// visibility refusals keep the CLI's shared sentences.
			if se.Message != "" && se.Status != 401 && se.Status != 403 && se.Status != 404 {
				fmt.Fprintf(stderr, "%s %s\n", x, se.Message)
				return se.ExitCode()
			}
		}
		return reportAppError(stderr, "deploy from GitHub", alias, err)
	}
	fmt.Fprintf(stderr, "Deploying %s from GitHub (%s) — operation %s\n", alias, ref, op.OperationID)
	return follow(op.OperationID)
}

func idempotencyKey() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return "cli-" + hex.EncodeToString(b)
}
