package deploy

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/dibbla-agents/dibbla-cli/internal/accountpaused"
	"github.com/dibbla-agents/dibbla-cli/internal/cfgdir"
	"github.com/dibbla-agents/dibbla-cli/internal/config"
	"github.com/dibbla-agents/dibbla-cli/internal/deploy/render"
	"github.com/dibbla-agents/dibbla-cli/internal/platform"
	"github.com/dibbla-agents/dibbla-cli/internal/vcs"
	isatty "github.com/mattn/go-isatty"
)

// The starting version (DIB-3497): which version of the app's code this
// folder's copy was taken from. The server refuses a deploy whose starting
// version is no longer the latest one, so nobody replaces a colleague's newer
// code without knowing. A linked folder's git history says it. Any other
// folder says it from its second deploy on: after a deploy the CLI remembers
// the version that folder became. Before that nobody knows, and the person is
// asked; with nobody to ask, the deploy is refused.

var (
	deployForceOverwrite  bool
	deployStartingVersion string
)

func init() {
	deployCmd.Flags().BoolVar(&deployForceOverwrite, "force-overwrite", false, "DANGEROUS: deploy even though someone deployed a newer version, and replace their code with yours. Asks you to type the app's name; needs a terminal. Not the same as --force")
	deployCmd.Flags().StringVar(&deployStartingVersion, "starting-version", "", "Commit of the app's version this code started from, for a CI job that deploys from its own checkout: the version of its last successful deploy, never the latest one looked up just before. Refused if it is not the latest version")
}

var commitID = regexp.MustCompile(`^[0-9a-f]{7,40}$`)

// startingVersion settles what one upload says about its starting version.
type startingVersion struct {
	App string
	// Known is the version the folder is known to be based on, "" when
	// nobody knows.
	Known string
	// Overwrite is --force-overwrite.
	Overwrite bool

	Latest      func() (*vcs.Info, error)
	Interactive bool
	In          io.Reader
	Out         io.Writer
}

// settle returns the starting version to send, or the refusal that stops the
// deploy before anything is uploaded.
func (s startingVersion) settle() (string, *render.APIError) {
	if s.Overwrite {
		return s.confirmOverwrite()
	}
	if s.Known != "" {
		return s.Known, nil // the server compares it
	}
	info, err := s.Latest()
	if err != nil {
		var apiErr *vcs.APIError
		if errors.As(err, &apiErr) && (apiErr.StatusCode == http.StatusNotFound || apiErr.StatusCode == http.StatusUnauthorized) {
			// No such app yet, or a login the upload is refused for too, in
			// better words.
			return "", nil
		}
		if refusal := pausedRefusal(err); refusal != nil {
			return "", refusal
		}
		return "", &render.APIError{Code: render.CodeStartingVersionUnknown, Message: fmt.Sprintf(
			"Could not check whether someone has deployed %s since your copy was taken (%v), so nothing was deployed. Try again.", s.App, err)}
	}
	// An installation without the check deploys as it always has, and an app
	// without a version has nothing to lose.
	if !info.StartingVersionCheck || info.LatestSHA == "" {
		return "", nil
	}
	who, when := deployedBy(info)
	if !s.Interactive {
		return "", s.unknown(info)
	}
	fmt.Fprintf(s.Out, "This is the first deploy of %s from this folder, so Dibbla cannot tell which version your copy started from.\n", s.App)
	fmt.Fprintf(s.Out, "%s deployed this app%s. Is your copy up to date? [y/N]: ", who, when)
	switch strings.ToLower(readLine(s.In)) {
	case "y", "yes":
		// What was confirmed is this version; a deploy that lands meanwhile
		// is still caught.
		return info.LatestSHA, nil
	}
	return "", s.unknown(info)
}

// pausedRefusal is the refusal for an account Dibbla has paused, nil for any
// other error. Trying again does not help there, so it keeps its own code.
func pausedRefusal(err error) *render.APIError {
	var apiErr *vcs.APIError
	if !errors.As(err, &apiErr) {
		return nil
	}
	msg, paused := accountpaused.Explain([]byte(apiErr.Body))
	if !paused {
		return nil
	}
	return &render.APIError{Code: accountpaused.Code, Message: msg + " Nothing was deployed."}
}

func (s startingVersion) unknown(info *vcs.Info) *render.APIError {
	who, when := deployedBy(info)
	msg := fmt.Sprintf("Dibbla cannot tell that your copy of %s is up to date, so nothing was deployed and %s keeps running unchanged. "+
		"%s deployed the latest version, %s%s.\n%s", s.App, s.App, who, short(info.LatestSHA), when, catchUp(s.App))
	if platform.IsCI() {
		msg += "\nIn a CI job that deploys from its own checkout, pass the version of its last successful deploy with --starting-version (see dibbla deploy --help)."
	}
	return &render.APIError{Code: render.CodeStartingVersionUnknown, Message: msg, LatestVersion: latestVersion(info, "")}
}

// confirmOverwrite is the break glass: a person types the app's name.
func (s startingVersion) confirmOverwrite() (string, *render.APIError) {
	if !s.Interactive {
		return "", &render.APIError{Code: render.CodeOverwriteNotConfirmed, Message: "--force-overwrite replaces newer code, so a person has to confirm it in a terminal. Nothing was deployed.\n" + catchUp(s.App)}
	}
	fmt.Fprintf(s.Out, "%s DANGEROUS: --force-overwrite replaces the latest version of %s with the code in this folder.\n", platform.Icon("⚠", "[!]"), s.App)
	if info, err := s.Latest(); err == nil && info.LatestSHA != "" {
		who, when := deployedBy(info)
		fmt.Fprintf(s.Out, "  %s deployed that version, %s%s. Changes in it that your copy lacks stop running.\n", who, short(info.LatestSHA), when)
	}
	fmt.Fprintln(s.Out, "  The overwrite is recorded in the app's version history with your name.")
	fmt.Fprintf(s.Out, "Type the app's name (%s) to continue: ", s.App)
	if readLine(s.In) != s.App {
		return "", &render.APIError{Code: render.CodeOverwriteNotConfirmed, Message: "The name did not match. Nothing was deployed."}
	}
	return s.Known, nil
}

// outdated is the refusal of a linked folder that is behind, in the words the
// server uses for the same thing.
func outdated(app, start string, info *vcs.Info, inPlace string) *render.APIError {
	msg := fmt.Sprintf("Your copy of %s is behind the latest version, so nothing was deployed and %s keeps running unchanged.", app, app)
	if info != nil && info.LatestSHA != "" {
		who, when := deployedBy(info)
		msg += fmt.Sprintf(" %s deployed the latest version, %s%s.", who, short(info.LatestSHA), when)
	}
	msg += "\n" + catchUp(app)
	if inPlace != "" {
		msg += "\nOr catch up in this folder: " + inPlace + ", test, and deploy again."
	}
	return &render.APIError{Code: render.CodeStartingVersionOutdated, Message: msg, LatestVersion: latestVersion(info, start)}
}

func catchUp(app string) string {
	return fmt.Sprintf("To deploy your changes: run dibbla clone %s --into <new folder> to get the latest version, bring your changes over, test, and deploy again from there.", app)
}

func deployedBy(info *vcs.Info) (who, when string) {
	who = "Someone"
	if c := info.LatestCommit; c != nil {
		if c.AuthorName != "" {
			who = c.AuthorName
		} else if c.AuthorEmail != "" {
			who = c.AuthorEmail
		}
		if !c.CommittedAt.IsZero() {
			when = " on " + c.CommittedAt.UTC().Format("2 Jan 2006 at 15:04 UTC")
		}
	}
	return who, when
}

func latestVersion(info *vcs.Info, start string) *render.LatestVersion {
	if info == nil || info.LatestSHA == "" {
		return nil
	}
	v := &render.LatestVersion{SHA: info.LatestSHA, ShortSHA: short(info.LatestSHA), StartingVersion: start}
	if c := info.LatestCommit; c != nil {
		v.AuthorName, v.AuthorEmail, v.DeployID = c.AuthorName, c.AuthorEmail, c.DeployID
		if !c.CommittedAt.IsZero() {
			t := c.CommittedAt.UTC()
			v.DeployedAt = &t
		}
	}
	return v
}

// refuseDeploy shows a deploy stopped on this side the way the chosen output
// mode shows one the server refused, and returns the exit code.
func refuseDeploy(e *render.APIError) int {
	r := selectRenderer()
	r.OnEvent(render.DeployEvent{Type: "error", Error: &render.DeployError{APIError: e}})
	return r.OnDone()
}

// interactive reports whether a person can answer a question. A CI runner
// that allocates a terminal still has nobody at it.
func interactive() bool {
	fd := os.Stdin.Fd()
	return (isatty.IsTerminal(fd) || isatty.IsCygwinTerminal(fd)) && !platform.IsCI()
}

func readLine(r io.Reader) string {
	line, _ := bufio.NewReader(r).ReadString('\n')
	return strings.TrimSpace(line)
}

// ── What each folder was last deployed as ───────────────────────────────

const startingVersionsFile = "starting-versions.json"

// folderApp is one folder's copy of one app on one installation.
type folderApp struct {
	API    string `json:"api"`
	Org    string `json:"org,omitempty"`
	App    string `json:"app"`
	Folder string `json:"folder"`
}

type folderVersion struct {
	folderApp
	SHA string `json:"sha"`
}

func folderAppOf(cfg *config.Config, app, folder string) folderApp {
	if real, err := filepath.EvalSymlinks(folder); err == nil {
		folder = real
	}
	return folderApp{API: strings.TrimSuffix(cfg.APIURL, "/"), Org: cfg.OrgID, App: app, Folder: folder}
}

func readFolderVersions() []folderVersion {
	path := cfgdir.Join(startingVersionsFile)
	if path == "" {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var all []folderVersion
	if json.Unmarshal(data, &all) != nil {
		return nil // unreadable is the same as unknown: the person is asked
	}
	return all
}

func (f folderApp) recorded() string {
	for _, v := range readFolderVersions() {
		if v.folderApp == f && commitID.MatchString(v.SHA) {
			return v.SHA
		}
	}
	return ""
}

// record remembers the version the folder became. Folders that are gone are
// dropped on the way.
func (f folderApp) record(sha string) error {
	path := cfgdir.Join(startingVersionsFile)
	if path == "" || !commitID.MatchString(sha) {
		return nil
	}
	keep := []folderVersion{{folderApp: f, SHA: sha}}
	for _, v := range readFolderVersions() {
		if v.folderApp == f {
			continue
		}
		if _, err := os.Stat(v.Folder); err == nil {
			keep = append(keep, v)
		}
	}
	data, err := json.MarshalIndent(keep, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), startingVersionsFile+".tmp-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(data)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
