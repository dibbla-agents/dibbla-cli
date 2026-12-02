package apps

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Customer users and Let people sign up (DIB-2090, epic DIB-2054): the
// organization's own customers — people it lets into its apps without making
// them members — and the per-app setting that lets anyone who signs in on the
// app's sign-in page get that app. Both live in auth-service, reached through
// the gateway at /api/auth/v1/… with the CLI's token; the org is the one the
// transport names with X-Org-ID. Business and Enterprise only: on Hobby the
// list answers available:false and every change is refused with
// PLAN_FEATURE_UNAVAILABLE.

// CustomerUserApp is one app a customer user has, or is invited to.
type CustomerUserApp struct {
	Alias        string `json:"alias"`
	Role         string `json:"role"`
	InvitationID string `json:"invitation_id,omitempty"`
}

// CustomerUser is one person on the organization's list.
type CustomerUser struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Email       string            `json:"email"`
	LastLoginAt *time.Time        `json:"last_login_at"`
	Source      string            `json:"source"`
	Since       time.Time         `json:"since"`
	Apps        []CustomerUserApp `json:"apps"`
}

// PendingCustomerUser is an address invited to apps that has not signed in.
type PendingCustomerUser struct {
	Email     string            `json:"email"`
	InvitedAt time.Time         `json:"invited_at"`
	Apps      []CustomerUserApp `json:"apps"`
}

// CustomerUsersList is GET /api/v1/orgs/current/customer-users.
type CustomerUsersList struct {
	Available     bool                  `json:"available"`
	Plan          string                `json:"plan"`
	CustomerUsers []CustomerUser        `json:"customer_users"`
	Invitations   []PendingCustomerUser `json:"invitations"`
	Total         int                   `json:"total"`
}

// HowTheyCame is the list's word for how someone became a customer user.
// "backfill" is someone who was already on an app's list when customer
// users came (DIB-2086); they were never invited as one (DIB-2114). The
// connector (platform_apps view=customer_users) uses the same words.
func (c *CustomerUser) HowTheyCame() string {
	switch c.Source {
	case "sign_up":
		return "signed up"
	case "backfill":
		return "already had access"
	default:
		return "invited"
	}
}

// Has reports whether the row has the app.
func hasApp(list []CustomerUserApp, alias string) *CustomerUserApp {
	for i := range list {
		if list[i].Alias == alias {
			return &list[i]
		}
	}
	return nil
}

// FindByEmail returns the customer user or the pending invitation for an
// address (case-insensitive), or neither.
func (l *CustomerUsersList) FindByEmail(email string) (*CustomerUser, *PendingCustomerUser) {
	e := strings.ToLower(strings.TrimSpace(email))
	for i := range l.CustomerUsers {
		if strings.ToLower(l.CustomerUsers[i].Email) == e {
			return &l.CustomerUsers[i], nil
		}
	}
	for i := range l.Invitations {
		if strings.ToLower(l.Invitations[i].Email) == e {
			return nil, &l.Invitations[i]
		}
	}
	return nil, nil
}

// ForApp narrows the list to the people who have, or are invited to, alias.
func (l *CustomerUsersList) ForApp(alias string) *CustomerUsersList {
	out := &CustomerUsersList{Available: l.Available, Plan: l.Plan, CustomerUsers: []CustomerUser{}, Invitations: []PendingCustomerUser{}}
	for _, c := range l.CustomerUsers {
		if hasApp(c.Apps, alias) != nil {
			out.CustomerUsers = append(out.CustomerUsers, c)
		}
	}
	for _, p := range l.Invitations {
		if hasApp(p.Apps, alias) != nil {
			out.Invitations = append(out.Invitations, p)
		}
	}
	out.Total = len(out.CustomerUsers)
	return out
}

// HasApp reports whether the customer user has alias.
func (c *CustomerUser) HasApp(alias string) bool { return hasApp(c.Apps, alias) != nil }

// AppInvitation is the pending invitation's app row for alias, or nil.
func (p *PendingCustomerUser) AppInvitation(alias string) *CustomerUserApp {
	return hasApp(p.Apps, alias)
}

func customerUsersURL(apiURL string) string {
	return strings.TrimSuffix(apiURL, "/") + "/api/auth/v1/orgs/current/customer-users"
}

func authAppURL(apiURL, alias string) string {
	return strings.TrimSuffix(apiURL, "/") + "/api/auth/v1/apps/" + url.PathEscape(alias)
}

func decodeOK(status int, body []byte, ok []int, out any) error {
	for _, s := range ok {
		if status == s {
			if out == nil {
				return nil
			}
			if err := json.Unmarshal(body, out); err != nil {
				return fmt.Errorf("decode response: %w (body=%s)", err, string(body))
			}
			return nil
		}
	}
	return statusError(status, body)
}

// ListCustomerUsers reads the organization's customer users and pending
// invitations. Owners and admins only.
func ListCustomerUsers(apiURL, apiToken string) (*CustomerUsersList, []byte, error) {
	status, body, err := doChecksRequest(http.MethodGet, customerUsersURL(apiURL), apiToken, nil)
	if err != nil {
		return nil, nil, err
	}
	var out CustomerUsersList
	if err := decodeOK(status, body, []int{http.StatusOK}, &out); err != nil {
		return nil, body, err
	}
	return &out, body, nil
}

// InviteResult is one app's outcome of an invitation: granted (the address
// has an account and got access at once), pending (invited, access on first
// sign-in) or already_invited.
type InviteResult struct {
	App    string `json:"app"`
	Status string `json:"status"`
	Role   string `json:"role,omitempty"`
}

// InviteCustomerUser invites an address to one or more apps.
func InviteCustomerUser(apiURL, apiToken, email string, aliases []string, role string) ([]InviteResult, []byte, error) {
	req := map[string]any{"email": email, "apps": aliases}
	if role != "" {
		req["role"] = role
	}
	status, body, err := doChecksRequest(http.MethodPost, customerUsersURL(apiURL), apiToken, req)
	if err != nil {
		return nil, nil, err
	}
	var out struct {
		Apps []InviteResult `json:"apps"`
	}
	if err := decodeOK(status, body, []int{http.StatusCreated, http.StatusOK}, &out); err != nil {
		return nil, body, err
	}
	return out.Apps, body, nil
}

// GrantCustomerUserApp gives a customer user one more app.
func GrantCustomerUserApp(apiURL, apiToken, userID, alias, role string) ([]byte, error) {
	var req any
	if role != "" {
		req = map[string]string{"role": role}
	}
	status, body, err := doChecksRequest(http.MethodPut, customerUsersURL(apiURL)+"/"+url.PathEscape(userID)+"/apps/"+url.PathEscape(alias), apiToken, req)
	if err != nil {
		return nil, err
	}
	return body, decodeOK(status, body, []int{http.StatusOK}, nil)
}

// RemoveCustomerUserApp takes one app away; they stay a customer user.
func RemoveCustomerUserApp(apiURL, apiToken, userID, alias string) error {
	status, body, err := doChecksRequest(http.MethodDelete, customerUsersURL(apiURL)+"/"+url.PathEscape(userID)+"/apps/"+url.PathEscape(alias), apiToken, nil)
	if err != nil {
		return err
	}
	return decodeOK(status, body, []int{http.StatusOK, http.StatusNoContent}, nil)
}

// WithdrawAppInvitation withdraws a pending invitation to one app.
func WithdrawAppInvitation(apiURL, apiToken, alias, invitationID string) error {
	status, body, err := doChecksRequest(http.MethodDelete, authAppURL(apiURL, alias)+"/invitations/"+url.PathEscape(invitationID), apiToken, nil)
	if err != nil {
		return err
	}
	return decodeOK(status, body, []int{http.StatusOK, http.StatusNoContent}, nil)
}

// RemoveCustomerUser removes a customer user from the organization: every
// app access and invitation goes. Their Dibbla account is kept. Answers the
// apps they lost.
func RemoveCustomerUser(apiURL, apiToken, userID string) ([]string, error) {
	status, body, err := doChecksRequest(http.MethodDelete, customerUsersURL(apiURL)+"/"+url.PathEscape(userID), apiToken, nil)
	if err != nil {
		return nil, err
	}
	var out struct {
		AppsRemoved []string `json:"apps_removed"`
	}
	if err := decodeOK(status, body, []int{http.StatusOK}, &out); err != nil {
		return nil, err
	}
	return out.AppsRemoved, nil
}

// WithdrawCustomerUserInvitations withdraws every app invitation to an
// address that has not signed in yet.
func WithdrawCustomerUserInvitations(apiURL, apiToken, email string) error {
	status, body, err := doChecksRequest(http.MethodDelete, customerUsersURL(apiURL)+"/invitations?email="+url.QueryEscape(email), apiToken, nil)
	if err != nil {
		return err
	}
	return decodeOK(status, body, []int{http.StatusOK}, nil)
}

// SignUpSetting is an app's Let people sign up setting.
type SignUpSetting struct {
	Enabled bool `json:"enabled"`
	// Available is false on a plan without customer users (Hobby).
	Available bool `json:"available"`
	// Applies is false when the app is not set to invited people and teams
	// only: the setting is kept but lets nobody in.
	Applies   bool   `json:"applies"`
	CanManage bool   `json:"can_manage"`
	Plan      string `json:"plan,omitempty"`
}

// GetSignUp reads the app's Let people sign up setting.
func GetSignUp(apiURL, apiToken, alias string) (*SignUpSetting, []byte, error) {
	status, body, err := doChecksRequest(http.MethodGet, authAppURL(apiURL, alias)+"/sign-up", apiToken, nil)
	if err != nil {
		return nil, nil, err
	}
	var out SignUpSetting
	if err := decodeOK(status, body, []int{http.StatusOK}, &out); err != nil {
		return nil, body, err
	}
	return &out, body, nil
}

// SetSignUp turns Let people sign up on or off for the app.
func SetSignUp(apiURL, apiToken, alias string, enabled bool) (*SignUpSetting, []byte, error) {
	status, body, err := doChecksRequest(http.MethodPut, authAppURL(apiURL, alias)+"/sign-up", apiToken, map[string]bool{"enabled": enabled})
	if err != nil {
		return nil, nil, err
	}
	var out SignUpSetting
	if err := decodeOK(status, body, []int{http.StatusOK}, &out); err != nil {
		return nil, body, err
	}
	return &out, body, nil
}
