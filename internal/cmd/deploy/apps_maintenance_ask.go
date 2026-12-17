package deploy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/dibbla-agents/dibbla-cli/internal/apiclient"
	"github.com/dibbla-agents/dibbla-cli/internal/apps"
	"github.com/dibbla-agents/dibbla-cli/internal/config"
	"github.com/spf13/cobra"
)

func init() {
	var alias, conversation string
	var jsonOut, quiet bool
	ask := &cobra.Command{
		Use:   "ask <question>",
		Short: "Ask Gardener about one app or all your apps with Gardener",
		Long: `Ask Gardener about apps you can access with Maintenance and Support
(AI) turned on. Quote the question. Omit --app for an overview. Gardener
looks things up itself and suggests next steps; it changes nothing, and a
change it suggests comes with a link to confirm it in Dibbla.

Every answer belongs to a conversation. To ask a follow-up, pass its id
with --conversation (shown after the answer, and as conversation_id with
--json); Gardener then answers from the whole conversation. Without it a
question starts a new conversation. Up to 10 questions per minute per
person across the CLI, API and connector.

Exit codes: 0 complete, 1 incomplete or unexpected response, 3 sign-in
or permission, 4 unavailable selection, 5 invalid input, 6 rate limit,
7 timeout, 130 interrupted.`,
		Example: `  dibbla apps maintenance ask "How are my apps?"
  dibbla apps maintenance ask "Which of them changed last?" --conversation gcv_…
  dibbla apps maintenance ask "Any recent errors?" --app myapp --json`,
		Run: func(cmd *cobra.Command, args []string) {
			cfg := config.Load()
			ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt)
			if cmd.Flags().Changed("app") && alias == "" {
				fmt.Fprintln(cmd.ErrOrStderr(), "--app requires an app alias.")
				os.Exit(5)
			}
			if cmd.Flags().Changed("conversation") && !apps.ConversationIDRe.MatchString(conversation) {
				fmt.Fprintln(cmd.ErrOrStderr(), "--conversation takes the conversation id from an earlier answer (gcv_…).")
				os.Exit(5)
			}
			code := runMaintenanceAsk(ctx, cmd.OutOrStdout(), cmd.ErrOrStderr(), cfg.APIURL, cfg.APIToken, args, alias, conversation, jsonOut, quiet)
			stop()
			os.Exit(code)
		},
	}
	ask.Flags().StringVar(&alias, "app", "", "Limit the question to this app alias")
	ask.Flags().StringVar(&conversation, "conversation", "", "Continue the conversation with this id (from an earlier answer)")
	ask.Flags().BoolVar(&jsonOut, "json", false, "Print one JSON object with the complete answer and available evidence")
	ask.Flags().BoolVar(&quiet, "quiet", false, "Suppress the answer and use the exit code")
	ask.MarkFlagsMutuallyExclusive("json", "quiet")
	appsMaintenanceCmd.AddCommand(ask)
}

func runMaintenanceAsk(ctx context.Context, out, stderr io.Writer, base, token string, args []string, alias, conversation string, jsonOut, quiet bool) int {
	if len(args) != 1 || strings.TrimSpace(args[0]) == "" || utf8.RuneCountInString(strings.TrimSpace(args[0])) > 8000 || (alias != "" && !apps.AliasRe.MatchString(alias)) {
		fmt.Fprintln(stderr, "Supply one quoted question of up to 8000 characters and, optionally, --app <alias>.")
		return 5
	}
	if token == "" {
		fmt.Fprintln(stderr, "Sign in with dibbla login or set DIBBLA_API_TOKEN.")
		return 3
	}
	answer, err := apps.AskGardener(ctx, base, token, alias, args[0], conversation)
	if err != nil {
		fmt.Fprintln(stderr, err)
		var api *apiclient.APIError
		switch {
		case errors.Is(err, context.Canceled):
			return 130
		case errors.Is(err, context.DeadlineExceeded):
			return 7
		case errors.As(err, &api):
			switch api.StatusCode {
			case 400:
				return 5
			case 429:
				return 6
			}
			return apiclient.ExitCodeForStatus(api.StatusCode)
		default:
			return 1
		}
	}
	if quiet {
		return 0
	}
	if jsonOut {
		err = json.NewEncoder(out).Encode(answer)
	} else {
		// Model text may contain terminal control sequences.
		clean := strings.Map(func(r rune) rune {
			if unicode.IsControl(r) && r != '\n' && r != '\t' {
				return -1
			}
			return r
		}, answer.Text)
		_, err = fmt.Fprintln(out, strings.TrimSpace(clean))
		if err == nil {
			// How to carry on, beside the answer rather than in it.
			follow := "dibbla apps maintenance ask \"…\" --conversation " + answer.ConversationID
			if alias != "" {
				follow += " --app " + alias
			}
			fmt.Fprintln(stderr, "\nFollow up: "+follow)
		}
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}
