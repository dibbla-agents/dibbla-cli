package apiclient

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"

	"github.com/dibbla-agents/dibbla-cli/internal/accountpaused"
)

// APIError represents an HTTP error response from the API.
type APIError struct {
	StatusCode int
	Message    string
	Headers    http.Header
	// AccountPaused: Dibbla has paused the organization's account, and
	// Message is the whole sentence to print.
	AccountPaused bool
}

func (e *APIError) Error() string {
	return fmt.Sprintf("API error %d: %s", e.StatusCode, e.Message)
}

// Response holds the raw HTTP response data.
type Response struct {
	StatusCode int
	Body       []byte
	Headers    http.Header
}

// Client is an HTTP client wrapper for the Dibbla API.
type Client struct {
	BaseURL string
	Token   string
	Verbose bool
	http    *http.Client
}

// NewClient creates a new Client.
func NewClient(baseURL, token string, verbose bool) *Client {
	return &Client{
		BaseURL: baseURL,
		Token:   token,
		Verbose: verbose,
		http:    &http.Client{},
	}
}

func (c *Client) Get(path string) (*Response, error) {
	return c.do("GET", path, nil)
}

// GetWithHeaders is Get with extra request headers.
func (c *Client) GetWithHeaders(path string, headers map[string]string) (*Response, error) {
	return c.doWithHeaders("GET", path, nil, headers)
}

func (c *Client) Post(path string, body interface{}) (*Response, error) {
	return c.do("POST", path, body)
}

// PostWithHeaders is Post with extra request headers (e.g. X-Dibbla-Source).
func (c *Client) PostWithHeaders(path string, body interface{}, headers map[string]string) (*Response, error) {
	return c.doWithHeaders("POST", path, body, headers)
}

func (c *Client) Put(path string, body interface{}) (*Response, error) {
	return c.do("PUT", path, body)
}

// PutWithHeaders is Put with extra request headers (e.g. If-Match).
func (c *Client) PutWithHeaders(path string, body interface{}, headers map[string]string) (*Response, error) {
	return c.doWithHeaders("PUT", path, body, headers)
}

func (c *Client) Patch(path string, body interface{}) (*Response, error) {
	return c.do("PATCH", path, body)
}

func (c *Client) Delete(path string) (*Response, error) {
	return c.do("DELETE", path, nil)
}

func (c *Client) do(method, path string, body interface{}) (*Response, error) {
	return c.doWithHeaders(method, path, body, nil)
}

func (c *Client) doWithHeaders(method, path string, body interface{}, extra map[string]string) (*Response, error) {
	if c.http == nil {
		c.http = &http.Client{}
	}
	url := strings.TrimSuffix(c.BaseURL, "/") + path

	var reqBody io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("failed to marshal request body: %w", err)
		}
		reqBody = bytes.NewReader(data)
	}

	req, err := http.NewRequest(method, url, reqBody)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	for k, v := range extra {
		req.Header.Set(k, v)
	}

	if c.Verbose {
		fmt.Fprintf(os.Stderr, "%s %s\n", method, url)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response body: %w", err)
	}

	if c.Verbose {
		fmt.Fprintf(os.Stderr, "Status: %d\n", resp.StatusCode)
		fmt.Fprintf(os.Stderr, "Response: %s\n", string(respBody))
	}

	if resp.StatusCode >= 400 {
		msg := string(respBody)
		if paused, ok := accountpaused.Explain(respBody); ok {
			return nil, &APIError{StatusCode: resp.StatusCode, Message: paused, Headers: resp.Header, AccountPaused: true}
		}
		if resp.StatusCode == 401 || resp.StatusCode == 403 {
			if hint := AuthShadowHint(); hint != "" {
				msg = strings.TrimRight(msg, "\n") + "\n  " + hint
			}
		}
		return nil, &APIError{
			StatusCode: resp.StatusCode,
			Message:    msg,
			Headers:    resp.Header,
		}
	}

	return &Response{
		StatusCode: resp.StatusCode,
		Body:       respBody,
		Headers:    resp.Header,
	}, nil
}

// ExitCodeForStatus maps an HTTP status code to a CLI exit code.
func ExitCodeForStatus(status int) int {
	switch status {
	case 401, 403:
		return 3
	case 404:
		return 4
	case 422:
		return 5
	case 409:
		return 6
	case 408:
		return 7
	default:
		return 1
	}
}

const validateTokenPath = "/api/auth/v1/tokens/validate"

// ValidateToken calls the token validation endpoint and returns an error if the token is invalid.
// baseURL should be the API base (e.g. https://api.dibbla.com) without trailing slash.
func ValidateToken(baseURL, token string) error {
	_, err := ValidateTokenDetailed(baseURL, token, "")
	return err
}

// ValidateInfo is the subset of the validate response the CLI displays
// (P-0027): the org's plan name and the legacy RFC3339 trial end (no longer
// set, and ignored — DIB-1519), both empty on installs without billing and on
// orgs with no plan. OrganizationID, OrgRole and
// OrgSlug name the org the answer is about and the caller's role in it
// (`dibbla upgrade`, DIB-1047).
type ValidateInfo struct {
	OrganizationID string `json:"organization_id"`
	OrgRole        string `json:"org_role"`
	OrgSlug        string `json:"org_slug"`
	OrgPlan        string `json:"org_plan"`
	OrgTrialEndsAt string `json:"org_trial_ends_at"`
}

// ValidateTokenDetailed validates like ValidateToken and returns the parsed
// response body. A non-empty orgID is sent as the X-Org-ID override so the
// answer (including membership and plan) is about that org — the one the CLI
// is actually pinned to — rather than the token's default org.
func ValidateTokenDetailed(baseURL, token, orgID string) (*ValidateInfo, error) {
	baseURL = strings.TrimSuffix(baseURL, "/")
	url := baseURL + validateTokenPath

	req, err := http.NewRequest("POST", url, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")
	if orgID != "" {
		req.Header.Set("X-Org-ID", orgID)
	}

	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		info := &ValidateInfo{}
		if body, err := io.ReadAll(resp.Body); err == nil {
			// Best-effort: an unparsable body still means "valid token".
			_ = json.Unmarshal(body, info)
		}
		return info, nil
	}
	body, _ := io.ReadAll(resp.Body)
	if paused, ok := accountpaused.Explain(body); ok {
		return nil, &APIError{StatusCode: resp.StatusCode, Message: paused, AccountPaused: true}
	}
	msg := strings.TrimSpace(string(body))
	if msg == "" {
		switch resp.StatusCode {
		case 401:
			msg = "invalid or expired token"
		case 403:
			msg = "access denied"
		default:
			msg = fmt.Sprintf("validation failed (HTTP %d)", resp.StatusCode)
		}
	}
	if resp.StatusCode == 401 || resp.StatusCode == 403 {
		if hint := AuthShadowHint(); hint != "" {
			msg = msg + "\n  " + hint
		}
	}
	return nil, &APIError{StatusCode: resp.StatusCode, Message: msg}
}
