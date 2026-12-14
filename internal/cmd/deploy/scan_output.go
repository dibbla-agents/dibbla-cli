package deploy

import (
	"fmt"
	"io"
	"os"

	"github.com/dibbla-agents/dibbla-cli/internal/gardenertips"
	"github.com/dibbla-agents/dibbla-cli/internal/platform"
	"github.com/mattn/go-isatty"
	"github.com/spf13/cobra"
)

type scanOutput struct {
	json, quiet, noTips bool
}

func (o *scanOutput) flags(cmd *cobra.Command, jsonHelp string) {
	cmd.Flags().BoolVar(&o.json, "json", false, jsonHelp)
	cmd.Flags().BoolVarP(&o.quiet, "quiet", "q", false, "Show the result without tips this time")
	cmd.Flags().BoolVar(&o.noTips, "no-gardener-tips", false, "Stop Gardener tips for your account across all apps on this computer")
}

func terminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	return ok && (isatty.IsTerminal(f.Fd()) || isatty.IsCygwinTerminal(f.Fd()))
}

// An explicit opt-out is a separate user action. A plain read in a script
// never looks up an identity or spends the weekly notice.
func (o scanOutput) tips(stdout, stderr io.Writer, server, token string) bool {
	if o.noTips {
		if !gardenertips.Disable(server, token) {
			fmt.Fprintln(stderr, "Could not save your preference for Gardener tips. Please try again.")
		}
		return false
	}
	return !o.json && !o.quiet && !platform.IsCI() && terminal(os.Stdin) && terminal(stdout) && terminal(stderr)
}
