package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

// DEVICE LOGIN (DIB-3315) — RFC 8628 device authorization.
//
// The browser flow needs this machine's loopback reachable from the browser,
// which an SSH session, a container or a remote runner does not have. Here the
// CLI asks the server for a short code, shows it with an address, and polls;
// the person opens the address on any device where they are signed in and
// approves. The server then hands the next poll an ordinary CLI session — the
// same credential the browser flow ends with — so storage and logout are
// unchanged.

// DeviceClientID is the client the server's device endpoints serve.
const DeviceClientID = "dibbla-cli"

const deviceGrantType = "urn:ietf:params:oauth:grant-type:device_code"

// DeviceCode is the server's answer to a start request.
type DeviceCode struct {
	DeviceCode              string `json:"device_code"`
	UserCode                string `json:"user_code"`
	VerificationURI         string `json:"verification_uri"`
	VerificationURIComplete string `json:"verification_uri_complete"`
	ExpiresIn               int    `json:"expires_in"`
	Interval                int    `json:"interval"`
}

// ErrDeviceUnsupported means the server predates device login.
var ErrDeviceUnsupported = errors.New("this server does not support logging in with a code yet")

// DeviceLoginError is a final, named outcome of polling.
type DeviceLoginError struct {
	Code    string // access_denied, expired_token, invalid_grant, …
	Message string
}

func (e *DeviceLoginError) Error() string { return e.Message }

// DeviceFlow talks to one server. HTTP and Sleep are seams for tests.
type DeviceFlow struct {
	APIBaseURL string
	HTTP       *http.Client
	Sleep      func(ctx context.Context, d time.Duration) error
}

func (f *DeviceFlow) client() *http.Client {
	if f.HTTP != nil {
		return f.HTTP
	}
	return &http.Client{Timeout: 30 * time.Second}
}

func (f *DeviceFlow) sleep(ctx context.Context, d time.Duration) error {
	if f.Sleep != nil {
		return f.Sleep(ctx, d)
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func (f *DeviceFlow) post(ctx context.Context, path string, form url.Values) (int, []byte, error) {
	endpoint := strings.TrimSuffix(f.APIBaseURL, "/") + path
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	resp, err := f.client().Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	return resp.StatusCode, body, err
}

// DeviceName is what the approval page shows as "From …": this host's name.
func DeviceName() string {
	h, err := os.Hostname()
	if err != nil {
		return ""
	}
	return h
}

// Start asks for a code.
func (f *DeviceFlow) Start(ctx context.Context, deviceName string) (*DeviceCode, error) {
	status, body, err := f.post(ctx, "/auth/device/code", url.Values{
		"client_id":   {DeviceClientID},
		"device_name": {deviceName},
	})
	if err != nil {
		return nil, fmt.Errorf("could not reach %s: %w", f.APIBaseURL, err)
	}
	if status != http.StatusOK {
		// Only an OAuth-shaped refusal ({"error": "<code>"}) comes from the
		// device endpoint itself. An older server has no such route: its
		// gateway answers 404, or auth-service hands the unknown /auth/ path to
		// its signed-in routes and answers 401 with its own error object.
		var e struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(body, &e) != nil || e.Error == "" {
			return nil, ErrDeviceUnsupported
		}
		return nil, fmt.Errorf("could not start the login (HTTP %d): %s", status, oauthDescription(body))
	}
	var dc DeviceCode
	if err := json.Unmarshal(body, &dc); err != nil || dc.DeviceCode == "" || dc.UserCode == "" || dc.VerificationURI == "" {
		// A server without the route can also answer 200 with an HTML page
		// (an SPA fallback), which is the same thing as a 404 here.
		return nil, ErrDeviceUnsupported
	}
	if dc.Interval <= 0 {
		dc.Interval = 5
	}
	if dc.ExpiresIn <= 0 {
		dc.ExpiresIn = 600
	}
	return &dc, nil
}

func oauthDescription(body []byte) string {
	var e struct {
		Error       string `json:"error"`
		Description string `json:"error_description"`
	}
	if json.Unmarshal(body, &e) == nil && (e.Error != "" || e.Description != "") {
		if e.Description != "" {
			return e.Description
		}
		return e.Error
	}
	return strings.TrimSpace(string(body))
}

// Poll waits for the person's answer. It honours the interval, grows it on
// slow_down as RFC 8628 §3.5 requires, and stops at the code's expiry.
func (f *DeviceFlow) Poll(ctx context.Context, dc *DeviceCode) (*CLISession, error) {
	interval := time.Duration(dc.Interval) * time.Second
	deadline := time.Now().Add(time.Duration(dc.ExpiresIn) * time.Second)
	form := url.Values{
		"grant_type":  {deviceGrantType},
		"device_code": {dc.DeviceCode},
		"client_id":   {DeviceClientID},
	}
	for {
		if err := f.sleep(ctx, interval); err != nil {
			return nil, err
		}
		if f.Sleep == nil && time.Now().After(deadline) {
			return nil, &DeviceLoginError{Code: "expired_token", Message: "the code expired before it was approved; run dibbla login again for a new one"}
		}
		status, body, err := f.post(ctx, "/auth/device/token", form)
		if err != nil {
			// A dropped connection is not an answer: keep polling until the
			// code expires, which bounds this loop on its own.
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			continue
		}
		if status == http.StatusOK {
			var ok struct {
				AccessToken  string `json:"access_token"`
				CLISessionID string `json:"cli_session_id"`
			}
			if err := json.Unmarshal(body, &ok); err != nil || ok.AccessToken == "" {
				return nil, fmt.Errorf("the server approved the login but sent no session")
			}
			return &CLISession{ID: ok.CLISessionID, Token: ok.AccessToken}, nil
		}
		var e struct {
			Error       string `json:"error"`
			Description string `json:"error_description"`
			Interval    int    `json:"interval"`
		}
		_ = json.Unmarshal(body, &e)
		switch e.Error {
		case "authorization_pending":
			continue
		case "slow_down":
			if e.Interval > 0 {
				interval = time.Duration(e.Interval) * time.Second
			} else {
				interval += 5 * time.Second
			}
			continue
		case "access_denied":
			return nil, &DeviceLoginError{Code: e.Error, Message: "the login was denied on the approval page"}
		case "expired_token":
			return nil, &DeviceLoginError{Code: e.Error, Message: "the code expired before it was approved; run dibbla login again for a new one"}
		case "invalid_grant":
			return nil, &DeviceLoginError{Code: e.Error, Message: "the server no longer knows this code; run dibbla login again"}
		}
		if status >= 500 {
			continue
		}
		return nil, fmt.Errorf("login failed (HTTP %d): %s", status, oauthDescription(body))
	}
}
