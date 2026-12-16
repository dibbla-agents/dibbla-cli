package cmd

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dibbla-agents/dibbla-cli/internal/auth"
)

// stubMachine makes acquireToken see a machine with or without a local
// browser, and records whether it fell back to device login — so these tests
// never depend on the host's $DISPLAY or reach a real server.
func stubMachine(t *testing.T, noBrowserReason string) *int {
	t.Helper()
	origReason, origDevice := noLocalBrowser, runDeviceLogin
	t.Cleanup(func() { noLocalBrowser, runDeviceLogin = origReason, origDevice })
	calls := 0
	noLocalBrowser = func() string { return noBrowserReason }
	runDeviceLogin = func(string) (*auth.CLISession, error) {
		calls++
		return &auth.CLISession{ID: "cs_1", Token: "ds_abc"}, nil
	}
	return &calls
}

// TestAcquireToken_NonInteractiveError_MentionsAllOptions verifies that the
// TTY-check error, on a machine that has a browser, surfaces every way out
// (--browser, --device, --api-key, env var) so users invoking from Claude
// Code or other non-TTY shells can recover without reading docs.
func TestAcquireToken_NonInteractiveError_MentionsAllOptions(t *testing.T) {
	calls := stubMachine(t, "")

	// In `go test`, stdin is not a TTY by default, so acquireToken returns
	// the error path we want to assert on.
	_, err := acquireToken("https://api.dibbla.com")
	if err == nil {
		t.Fatal("expected acquireToken to reject non-TTY stdin")
	}
	if *calls != 0 {
		t.Fatal("a machine with a browser must not fall back to device login on its own")
	}
	msg := err.Error()
	for _, want := range []string{"--browser", "--device", "--api-key", "DIBBLA_API_TOKEN"} {
		if !strings.Contains(msg, want) {
			t.Errorf("error message missing %q hint:\n%s", want, msg)
		}
	}
	// Sanity: the error must point at the live api-keys page, not the
	// long-dead /settings/api-tokens path.
	if strings.Contains(msg, "/settings/api-tokens") {
		t.Errorf("error message points at dead URL /settings/api-tokens:\n%s", msg)
	}
	if !strings.Contains(msg, "/api-keys") {
		t.Errorf("error message should link to /api-keys:\n%s", msg)
	}
}

// TestAcquireToken_NoBrowserUsesDeviceLogin: over SSH (or on a machine with
// no browser at all), login no longer refuses or asks for a pasted token — it
// logs in with a code, interactive or not (DIB-3315).
func TestAcquireToken_NoBrowserUsesDeviceLogin(t *testing.T) {
	calls := stubMachine(t, "SSH session detected")
	cred, err := acquireToken("https://api.dibbla.com")
	if err != nil {
		t.Fatalf("acquireToken: %v", err)
	}
	if *calls != 1 || cred.Token != "ds_abc" || cred.SessionID != "cs_1" {
		t.Fatalf("calls=%d cred=%+v, want the device login's session", *calls, cred)
	}
}

func TestNoLocalBrowserReason_SSH(t *testing.T) {
	t.Setenv("SSH_CONNECTION", "10.0.0.1 1234 10.0.0.2 22")
	if noLocalBrowserReason() == "" {
		t.Fatal("an SSH session must count as having no local browser")
	}
}

// TestDeviceLogin_OlderServerPointsAtAPIToken: a server from before device
// login answers its own 401 for the unknown route; the CLI must say what to
// do instead rather than print that body.
func TestDeviceLogin_OlderServerPointsAtAPIToken(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":{"code":"MISSING_IDENTITY","message":"X-User-ID header is required"}}`))
	}))
	t.Cleanup(srv.Close)
	_, err := deviceLogin(srv.URL)
	if err == nil {
		t.Fatal("expected an error")
	}
	for _, want := range []string{"--api-key", "DIBBLA_API_TOKEN"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error missing %q:\n%s", want, err)
		}
	}
	if strings.Contains(err.Error(), "MISSING_IDENTITY") {
		t.Errorf("error leaks the server's body:\n%s", err)
	}
}

// TestLoginFlag_DeviceExists guards the --device flag.
func TestLoginFlag_DeviceExists(t *testing.T) {
	f := loginCmd.Flags().Lookup("device")
	if f == nil || f.Value.Type() != "bool" {
		t.Fatal("expected a bool --device flag on loginCmd")
	}
}

// TestLoginHelp_PointsCIAtAPIToken: the help names the way automation logs in.
func TestLoginHelp_PointsCIAtAPIToken(t *testing.T) {
	for _, want := range []string{"--device", "DIBBLA_API_TOKEN", "--api-key", "CI"} {
		if !strings.Contains(loginCmd.Long, want) {
			t.Errorf("login help missing %q", want)
		}
	}
}

// TestLoginFlag_BrowserExists guards against an accidental removal of the
// --browser flag definition.
func TestLoginFlag_BrowserExists(t *testing.T) {
	f := loginCmd.Flags().Lookup("browser")
	if f == nil {
		t.Fatal("expected --browser flag to be registered on loginCmd")
	}
	if f.Value.Type() != "bool" {
		t.Errorf("--browser flag type = %q, want bool", f.Value.Type())
	}
}

// TestLoginFlag_APIURLExists guards the --api-url flag.
func TestLoginFlag_APIURLExists(t *testing.T) {
	f := loginCmd.Flags().Lookup("api-url")
	if f == nil {
		t.Fatal("expected --api-url flag to be registered on loginCmd")
	}
	if f.Value.Type() != "string" {
		t.Errorf("--api-url flag type = %q, want string", f.Value.Type())
	}
}

// TestLoginFlag_WriteEnvExists guards the --write-env flag.
func TestLoginFlag_WriteEnvExists(t *testing.T) {
	f := loginCmd.Flags().Lookup("write-env")
	if f == nil {
		t.Fatal("expected --write-env flag to be registered on loginCmd")
	}
	if f.Value.Type() != "bool" {
		t.Errorf("--write-env flag type = %q, want bool", f.Value.Type())
	}
}

// TestLoginFlag_NoKeychainExists guards the --no-keychain flag.
func TestLoginFlag_NoKeychainExists(t *testing.T) {
	f := loginCmd.Flags().Lookup("no-keychain")
	if f == nil {
		t.Fatal("expected --no-keychain flag to be registered on loginCmd")
	}
	if f.Value.Type() != "bool" {
		t.Errorf("--no-keychain flag type = %q, want bool", f.Value.Type())
	}
}

// TestResolveLoginBaseURL_APIURLPositionalConflict verifies that giving
// both --api-url and a positional arg is rejected, rather than silently
// preferring one — ambiguity in an auth command is always worth an error.
func TestResolveLoginBaseURL_APIURLPositionalConflict(t *testing.T) {
	orig := loginAPIURL
	t.Cleanup(func() { loginAPIURL = orig })

	loginAPIURL = "https://api.dibbla.net"
	_, err := resolveLoginBaseURL([]string{"https://api.dibbla.com"})
	if err == nil {
		t.Fatal("expected error when both --api-url and positional arg given")
	}
	if !strings.Contains(err.Error(), "both") {
		t.Errorf("error should mention both sources, got: %v", err)
	}
}

// TestResolveLoginBaseURL_APIURLFlagWinsOverEnv verifies that explicit
// --api-url takes precedence over $DIBBLA_API_URL — flag > env is the
// standard CLI precedence and the user expects it.
func TestResolveLoginBaseURL_APIURLFlagWinsOverEnv(t *testing.T) {
	orig := loginAPIURL
	t.Cleanup(func() { loginAPIURL = orig })

	t.Setenv("DIBBLA_API_URL", "https://api.from.env")
	loginAPIURL = "https://api.from.flag"

	got, err := resolveLoginBaseURL(nil)
	if err != nil {
		t.Fatalf("resolveLoginBaseURL: %v", err)
	}
	if got != "https://api.from.flag" {
		t.Errorf("got %q, want flag value", got)
	}
}
