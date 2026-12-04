package apps

import (
	"net/http"
	"strings"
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
	"language",
}

// The app's own mail texts (DIB-2121/DIB-2122): a subject and a text for
// each account mail the app's sign-in sends. The API names them
// email.<mail>.<part> — the same path as under login: in dibbla.yaml — and
// nests them in the body as {"email": {"verify": {"subject": "…"}}}.
var LoginMails = []string{"verify", "existing", "reset"}

// LoginEmailFields is every mail text field, in order.
var LoginEmailFields = func() []string {
	var out []string
	for _, m := range LoginMails {
		out = append(out, "email."+m+".subject", "email."+m+".body")
	}
	return out
}()

// AllLoginFields is the page's fields, then the mail texts.
var AllLoginFields = append(append([]string{}, LoginFields...), LoginEmailFields...)

// IsLoginEmailField reports whether field is a mail text.
func IsLoginEmailField(field string) bool { return strings.HasPrefix(field, "email.") }

// MailText is one mail's own words; "" = the mail's standard words.
type MailText struct {
	Subject string `json:"subject"`
	Body    string `json:"body"`
}

// CodeAppLoginSetInManifest is the server's code for a field dibbla.yaml sets.
const CodeAppLoginSetInManifest = "APP_LOGIN_SET_IN_MANIFEST"

// LoginAppearance mirrors the profile's login object.
type LoginAppearance struct {
	Title           string              `json:"title"`
	WelcomeText     string              `json:"welcome_text"`
	PrimaryColor    string              `json:"primary_color"`
	BackgroundColor string              `json:"background_color"`
	TextColor       string              `json:"text_color"`
	ButtonStyle     string              `json:"button_style"`
	TermsURL        string              `json:"terms_url"`
	PrivacyURL      string              `json:"privacy_url"`
	Language        string              `json:"language"`
	ButtonTextColor string              `json:"button_text_color,omitempty"`
	Email           map[string]MailText `json:"email,omitempty"`
	Sources         map[string]string   `json:"sources,omitempty"`
	LockedFields    []string            `json:"locked_fields,omitempty"`
}

// Get returns a field's value by its API name.
func (l LoginAppearance) Get(field string) string {
	if IsLoginEmailField(field) {
		parts := strings.SplitN(strings.TrimPrefix(field, "email."), ".", 2)
		if len(parts) != 2 {
			return ""
		}
		if parts[1] == "subject" {
			return l.Email[parts[0]].Subject
		}
		return l.Email[parts[0]].Body
	}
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
	case "language":
		return l.Language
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
	for _, f := range AllLoginFields {
		if l.Get(f) != "" {
			return false
		}
	}
	return true
}

// SetLoginAppearance changes the fields in changes ("" = default), the mail
// texts by their email.<mail>.<part> names.
func SetLoginAppearance(apiURL, apiToken, alias string, changes map[string]string) (*AppProfile, error) {
	return decodeProfile(doChecksRequest(http.MethodPut, profileURL(apiURL, alias)+"/login", apiToken, LoginWireBody(changes)))
}

// LoginWireBody is changes as the PUT takes them: the page's fields at the
// top, the mail texts nested under email.
func LoginWireBody(changes map[string]string) map[string]any {
	out := map[string]any{}
	for f, v := range changes {
		if !IsLoginEmailField(f) {
			out[f] = v
			continue
		}
		parts := strings.SplitN(strings.TrimPrefix(f, "email."), ".", 2)
		mails, _ := out["email"].(map[string]any)
		if mails == nil {
			mails = map[string]any{}
			out["email"] = mails
		}
		mail, _ := mails[parts[0]].(map[string]any)
		if mail == nil {
			mail = map[string]any{}
			mails[parts[0]] = mail
		}
		mail[parts[1]] = v
	}
	return out
}
