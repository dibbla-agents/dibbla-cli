package deploy

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dibbla-agents/dibbla-cli/internal/cfgdir"
	"github.com/dibbla-agents/dibbla-cli/internal/config"
	"github.com/dibbla-agents/dibbla-cli/internal/deploy/render"
	"github.com/dibbla-agents/dibbla-cli/internal/gitlink"
	"github.com/dibbla-agents/dibbla-cli/internal/vcs"
)

const (
	shaA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	shaB = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
)

func deployedInfo() *vcs.Info {
	return &vcs.Info{StartingVersionCheck: true, LatestSHA: shaB, LatestCommit: &vcs.Commit{
		SHA: shaB, AuthorName: "Ada Lovelace", CommittedAt: time.Date(2026, 12, 21, 14, 3, 0, 0, time.UTC)}}
}

func TestSettleStartingVersion(t *testing.T) {
	t.Setenv("CI", "")
	t.Setenv("GITHUB_ACTIONS", "")
	older := deployedInfo()
	older.StartingVersionCheck = false
	tests := []struct {
		name        string
		in          startingVersion
		info        *vcs.Info
		err         error
		answer      string
		want, code  string
		shows, hide string
	}{
		{name: "known version is sent without asking", in: startingVersion{Known: shaA}, info: deployedInfo(), want: shaA, hide: "up to date"},
		{name: "person confirms", in: startingVersion{Interactive: true}, info: deployedInfo(), answer: "yes\n", want: shaB,
			shows: "Ada Lovelace deployed this app on 21 Dec 2026 at 14:03 UTC. Is your copy up to date?"},
		{name: "plain enter is no", in: startingVersion{Interactive: true}, info: deployedInfo(), answer: "\n", code: render.CodeStartingVersionUnknown},
		{name: "end of input is no", in: startingVersion{Interactive: true}, info: deployedInfo(), code: render.CodeStartingVersionUnknown},
		{name: "nobody to ask", info: deployedInfo(), answer: "yes\n", code: render.CodeStartingVersionUnknown},
		{name: "older server deploys as today", info: older},
		{name: "app without a version", info: &vcs.Info{StartingVersionCheck: true}},
		{name: "no such app", err: &vcs.APIError{StatusCode: 404}},
		{name: "check fails", err: errors.New("timeout"), code: render.CodeStartingVersionUnknown},
		{name: "check forbidden", err: &vcs.APIError{StatusCode: 403}, code: render.CodeStartingVersionUnknown},
		{name: "paused account", err: &vcs.APIError{StatusCode: 403, Body: `{"error":{"code":"ACCOUNT_PAUSED","message":"Paused. Appeal: https://app.example/account-paused"}}`}, code: "ACCOUNT_PAUSED"},
		{name: "overwrite with the name", in: startingVersion{Overwrite: true, Interactive: true, Known: shaA}, info: deployedInfo(), answer: "shop\n", want: shaA, shows: "DANGEROUS"},
		{name: "overwrite with yes", in: startingVersion{Overwrite: true, Interactive: true}, info: deployedInfo(), answer: "yes\n", code: render.CodeOverwriteNotConfirmed, shows: "Ada Lovelace"},
		{name: "overwrite with nobody there", in: startingVersion{Overwrite: true}, info: deployedInfo(), answer: "shop\n", code: render.CodeOverwriteNotConfirmed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out bytes.Buffer
			tt.in.App, tt.in.Out, tt.in.In = "shop", &out, strings.NewReader(tt.answer)
			tt.in.Latest = func() (*vcs.Info, error) { return tt.info, tt.err }
			got, refusal := tt.in.settle()
			code := ""
			if refusal != nil {
				code = refusal.Code
				if !strings.Contains(refusal.Message, "othing was deployed") {
					t.Errorf("refusal does not say nothing was deployed: %s", refusal.Message)
				}
			}
			if got != tt.want || code != tt.code {
				t.Fatalf("got %q / %q, want %q / %q", got, code, tt.want, tt.code)
			}
			if tt.shows != "" && !strings.Contains(out.String(), tt.shows) {
				t.Errorf("prompt lacks %q:\n%s", tt.shows, out.String())
			}
			if tt.hide != "" && strings.Contains(out.String(), tt.hide) {
				t.Errorf("prompt has %q:\n%s", tt.hide, out.String())
			}
		})
	}
}

// fakeDibbla has one app, shop, with a latest version, and applies the
// server's rule to uploads.
type fakeDibbla struct {
	latest    string
	oldServer bool
	uploads   []map[string]string
	files     []string
}

func (f *fakeDibbla) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if strings.HasSuffix(r.URL.Path, "/vcs/info") {
		info := deployedInfo()
		info.LatestSHA, info.StartingVersionCheck = f.latest, !f.oldServer
		json.NewEncoder(w).Encode(info)
		return
	}
	r.ParseMultipartForm(1 << 20)
	form := map[string]string{}
	for k, v := range r.MultipartForm.Value {
		form[k] = v[0]
	}
	f.uploads = append(f.uploads, form)
	file, _, _ := r.FormFile("archive")
	gz, _ := gzip.NewReader(file)
	f.files = nil
	for tr := tar.NewReader(gz); ; {
		h, err := tr.Next()
		if err != nil {
			break
		}
		f.files = append(f.files, h.Name)
	}
	base := form["base_sha"]
	if base != "" && !strings.HasPrefix(f.latest, base) && form["force_overwrite"] != "true" {
		w.WriteHeader(http.StatusConflict)
		fmt.Fprintf(w, `{"status":"error","error":{"code":"STARTING_VERSION_OUTDATED","message":"Your copy of shop is behind.\nRun dibbla clone shop.","latest_version":{"sha":%q,"author_name":"Ada Lovelace"}}}`, f.latest)
		return
	}
	f.latest = fmt.Sprintf("%040x", len(f.uploads))
	fmt.Fprintf(w, `{"status":"success","deployment":{"alias":"shop","commit_sha":%q}}`, f.latest)
}

func fakeServer(t *testing.T) (*fakeDibbla, *config.Config) {
	t.Helper()
	t.Cleanup(cfgdir.SetForTest(t.TempDir()))
	stdin, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	oldIn, oldQuiet := os.Stdin, deployQuiet
	os.Stdin, deployQuiet = stdin, true
	t.Cleanup(func() { os.Stdin, deployQuiet = oldIn, oldQuiet; stdin.Close() })
	f := &fakeDibbla{latest: shaB}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	return f, &config.Config{APIURL: srv.URL, APIToken: "test"}
}

func uploadFolder(cfg *config.Config, dir, remote string) int {
	return runUpload(deployCmd, cfg, uploadSource{Path: dir, App: "shop", Remote: remote, Latest: latestOnce(cfg, "shop")})
}

func TestPlainFolderIsRememberedAfterItsDeploy(t *testing.T) {
	f, cfg := fakeServer(t)
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "app.py"), []byte("v1"), 0o644)

	if code := uploadFolder(cfg, dir, ""); code != render.ExitCopyNotLatest || len(f.uploads) != 0 {
		t.Fatalf("first deploy with nobody to ask: exit %d, %d uploads", code, len(f.uploads))
	}

	// A new app has no version: it deploys, and the next deploy says so.
	f.latest = ""
	if code := uploadFolder(cfg, dir, ""); code != 0 {
		t.Fatalf("new app: exit %d", code)
	}
	first := f.latest
	if code := uploadFolder(cfg, dir, ""); code != 0 || f.uploads[1]["base_sha"] != first {
		t.Fatalf("second deploy: exit %d, base_sha %q, want %q", code, f.uploads[1]["base_sha"], first)
	}

	// A colleague deploys: refused, and what the folder is stays known.
	mine := f.latest
	f.latest = shaA
	for range 2 {
		if code := uploadFolder(cfg, dir, ""); code != render.ExitCopyNotLatest {
			t.Fatalf("stale deploy: exit %d", code)
		}
		if got := f.uploads[len(f.uploads)-1]["base_sha"]; got != mine {
			t.Fatalf("stale deploy sent %q, want %q", got, mine)
		}
	}

	// Another folder is another copy.
	n := len(f.uploads)
	if code := uploadFolder(cfg, t.TempDir(), ""); code != render.ExitCopyNotLatest || len(f.uploads) != n {
		t.Fatalf("another folder: exit %d", code)
	}
}

func TestPlainFolderAgainstAnOlderServer(t *testing.T) {
	f, cfg := fakeServer(t)
	f.oldServer = true
	if code := uploadFolder(cfg, t.TempDir(), ""); code != 0 {
		t.Fatalf("exit %d", code)
	}
	if _, sent := f.uploads[0]["base_sha"]; sent {
		t.Fatal("sent a starting version nobody knows")
	}
}

func TestLinkedFolderUploadCarriesTheVersionItIsBasedOn(t *testing.T) {
	gitEnv(t)
	f, cfg := fakeServer(t)
	work, bare := linkedRepo(t)
	cloned := git(t, work, "rev-parse", "HEAD")
	f.latest = cloned
	os.WriteFile(filepath.Join(work, ".gitignore"), []byte("secret.env\n"), 0o644)
	os.WriteFile(filepath.Join(work, "secret.env"), []byte("KEY=1"), 0o644)
	os.WriteFile(filepath.Join(work, "new.txt"), []byte("mine"), 0o644)
	git(t, work, "add", "new.txt")
	git(t, work, "commit", "--quiet", "-m", "mine")

	if code := uploadFolder(cfg, work, "origin"); code != 0 {
		t.Fatalf("exit %d", code)
	}
	if up := f.uploads[0]; up["base_sha"] != cloned || up["update"] != "true" {
		t.Fatalf("upload %v, want base_sha %s and a rolling update", up, cloned)
	}
	if got := strings.Join(f.files, " "); !strings.Contains(got, "new.txt") || strings.Contains(got, "secret.env") {
		t.Fatalf("archive holds %s", got)
	}

	// A colleague deploys after the clone. Fetching their commit is not
	// having it.
	f.latest = commitElsewhere(t, bare)
	if code := uploadFolder(cfg, work, "origin"); code != render.ExitCopyNotLatest {
		t.Fatalf("stale copy: exit %d", code)
	}
	git(t, work, "pull", "--quiet", "--rebase", "origin", "main")
	if code := uploadFolder(cfg, work, "origin"); code != 0 {
		t.Fatalf("after the pull: exit %d", code)
	}
}

func TestUploadFromLinkedOnlyWhenPushIsRefused(t *testing.T) {
	yes, no := true, false
	for _, tt := range []struct {
		can  *bool
		err  error
		want bool
	}{{&yes, nil, false}, {&no, nil, true}, {nil, nil, false}, {nil, io.EOF, false}} {
		if got := uploadFromLinked(func() (*vcs.Info, error) { return &vcs.Info{CanPush: tt.can}, tt.err }); got != tt.want {
			t.Errorf("can_push %v, err %v: upload %v", tt.can, tt.err, got)
		}
	}
}

func TestStartingVersionOfALinkedFolder(t *testing.T) {
	gitEnv(t)
	work, bare := linkedRepo(t)
	cloned := git(t, work, "rev-parse", "HEAD")
	at := func(recorded string, fetched bool) string {
		return gitlink.StartingVersion(work, "origin", "main", recorded, fetched)
	}
	if got := at("", true); got != cloned {
		t.Errorf("after clone: %s", got)
	}
	if got := at(shaA, false); got != shaA {
		t.Errorf("deployed from here, not fetched since: %s", got)
	}
	if got := at(shaA, true); got != cloned {
		t.Errorf("recorded version of an app that was created again: %s", got)
	}
	uploaded := commitElsewhere(t, bare)
	git(t, work, "fetch", "--quiet", "origin")
	if got := at(uploaded, true); got != uploaded {
		t.Errorf("deployed from here, fetched since: %s", got)
	}
	git(t, work, "pull", "--quiet", "--ff-only", "origin", "main")
	if got := at(cloned, true); got != uploaded {
		t.Errorf("after pull: %s", got)
	}
}
