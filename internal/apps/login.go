package apps

import (
	"net/http"
)

// The Sign-in appearance (DIB-2084, epic DIB-2053): how a login-protected
// app's sign-in page looks. deploy-api serves it as login on
// GET /deployments/{alias}/profile and changes it with
// PUT /deployments/{alias}/profile/login — the fields in the body change,
// "" sets one back to the default. Refusals are 400 VALIDATION_FAILED with
// each field and its reason in details; a field dibbla.yaml (login:) sets
// is 409 APP_LOGIN_SET_IN_MANIFEST.

// LoginFields is every field, in the order it is shown.
var LoginFields = []string{
	"title", "welcome_text",
	"primary_color", "background_color", "text_color",
	"button_style", "terms_url", "privacy_url",
}

// CodeAppLoginSetInManifest is the server's code for a field dibbla.yaml sets.
const CodeAppLoginSetInManifest = "APP_LOGIN_SET_IN_MANIFEST"

// LoginAppearance mirrors the profile's login object.
type LoginAppearance struct {
	Title           string            `json:"title"`
	WelcomeText     string            `json:"welcome_text"`
	PrimaryColor    string            `json:"primary_color"`
	BackgroundColor string            `json:"background_color"`
	TextColor       string            `json:"text_color"`
	ButtonStyle     string            `json:"button_style"`
	TermsURL        string            `json:"terms_url"`
	PrivacyURL      string            `json:"privacy_url"`
	ButtonTextColor string            `json:"button_text_color,omitempty"`
	Sources         map[string]string `json:"sources,omitempty"`
	LockedFields    []string          `json:"locked_fields,omitempty"`
}

// Get returns a field's value by its API name.
func (l LoginAppearance) Get(field string) string {
	switch field {
	case "title":
		return l.Title
	case "welcome_text":
		return l.WelcomeText
	case "primary_color":
		return l.PrimaryColor
	case "background_color":
		return l.BackgroundColor
	case "text_color":
		return l.TextColor
	case "button_style":
		return l.ButtonStyle
	case "terms_url":
		return l.TermsURL
	case "privacy_url":
		return l.PrivacyURL
	}
	return ""
}

// Locked reports whether dibbla.yaml sets the field.
func (l LoginAppearance) Locked(field string) bool {
	for _, f := range l.LockedFields {
		if f == field {
			return true
		}
	}
	return false
}

// Empty reports whether no field is set: the page's own look.
func (l LoginAppearance) Empty() bool {
	for _, f := range LoginFields {
		if l.Get(f) != "" {
			return false
		}
	}
	return true
}

// SetLoginAppearance changes the fields in changes ("" = default).
func SetLoginAppearance(apiURL, apiToken, alias string, changes map[string]string) (*AppProfile, error) {
	return decodeProfile(doChecksRequest(http.MethodPut, profileURL(apiURL, alias)+"/login", apiToken, changes))
}
