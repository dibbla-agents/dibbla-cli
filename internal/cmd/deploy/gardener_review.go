package deploy

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode"

	"github.com/dibbla-agents/dibbla-cli/internal/apps"
	"github.com/dibbla-agents/dibbla-cli/internal/platform"
	"github.com/mattn/go-isatty"
)

// Proposal text and patches are untrusted application content. A terminal
// escape must not overwrite the action or the revision being reviewed.
func reviewText(s string) string {
	return strings.Map(func(r rune) rune {
		if r != '\n' && r != '\t' && (unicode.IsControl(r) || unicode.In(r, unicode.Cf)) {
			return '�'
		}
		return r
	}, s)
}

func printGardenerReview(out io.Writer, p *apps.Proposal) {
	g := p.Review
	fmt.Fprintf(out, "   Gardener · %s (%s) · %s\n", reviewText(g.Name), g.Alias, p.Status)
	fmt.Fprintf(out, "   %s\n", reviewText(p.Description))
	if p.Status == "ready" {
		fmt.Fprintf(out, "   Waiting for an owner or admin other than the author. %s\n", g.Decision.Message)
		if g.URL != "" {
			fmt.Fprintln(out, "   Review in Dibbla:", g.URL)
		}
	}
}

func interactiveReview() bool {
	return !platform.IsCI() && isatty.IsTerminal(os.Stdin.Fd()) && isatty.IsTerminal(os.Stdout.Fd())
}

// No default, no piped answers, no blanket --yes. The server independently
// checks the reviewer, current app generation and both revisions on POST.
func reviewGardener(in io.Reader, out, errOut io.Writer, apiURL, token, alias, id, action string, p *apps.ProposalReadModel, interactive bool) (*apps.ReviewAnswer, int) {
	g := p.Review
	if !interactive || action == "retry" {
		fmt.Fprintln(errOut, "Review this Deployment proposal in Dibbla or run approve or deny interactively without --yes, --quiet or --json.", g.URL)
		return nil, 5
	}
	if p.ID != id || g.Alias != alias || g.Generation == "" || g.Actor == "" || p.OrganizationID == "" || p.BaseSHA == "" || p.HeadSHA == "" || p.Status != "ready" {
		fmt.Fprintln(errOut, "No decision made. Check the current proposal in Dibbla.")
		return nil, 6
	}
	if !g.Decision.CanDecide {
		fmt.Fprintln(errOut, g.Decision.Message)
		return nil, 3
	}
	d, _, err := apps.GetProposalDiff(apiURL, token, alias, id)
	if err != nil {
		return nil, reportAppError(errOut, "proposal diff", alias, err)
	}
	if d.Diff.BaseSHA != p.BaseSHA || d.Diff.HeadSHA != p.HeadSHA || !completeReview(d.Diff) {
		fmt.Fprintln(errOut, "No decision made. The complete matching diff is unavailable. Review in Dibbla.", g.URL)
		return nil, 6
	}
	fmt.Fprintln(out, reviewText(p.Title))
	printGardenerReview(out, &p.Proposal)
	fmt.Fprintf(out, "   %s → %s\n", p.BaseSHA, p.HeadSHA)
	var patch strings.Builder
	renderProposalDiff(&patch, d)
	fmt.Fprint(out, reviewText(patch.String()))
	expected := action + " " + id
	fmt.Fprintf(out, "\nType %q for %s or press Enter to cancel: ", expected, alias)
	line, err := bufio.NewReader(in).ReadString('\n')
	if err != nil || strings.TrimSpace(line) != expected {
		fmt.Fprintln(out, "No decision made.")
		return nil, 0
	}
	return &apps.ReviewAnswer{ID: id, Org: p.OrganizationID, Actor: g.Actor, Generation: g.Generation, Base: p.BaseSHA, Head: p.HeadSHA, Decision: action}, 0
}

func completeReview(d apps.ProposalDiff) bool {
	if d.Truncated || d.TotalFiles == 0 || d.TotalFiles != len(d.Files) {
		return false
	}
	for _, f := range d.Files {
		if f.Binary || f.Truncated || f.Patch == "" {
			return false
		}
	}
	return true
}
