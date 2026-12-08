// Package appusers is the App type (Internal or External) and App users (who
// can open an app) as the CLI sends and shows them (DIB-2153): the wire
// values deploy-api takes on PUT /deployments/{alias}, the deploy form and
// dibbla.yaml (auth.app_type, auth.app_users), and the customer names the
// CLI prints for them.
//
// deploy-api is the source of truth; the checks here only refuse values and
// combinations the server would refuse anyway, before anything is sent.
package appusers

import (
	"fmt"
	"strings"
)

// App types.
const (
	TypeInternal = "internal"
	TypeExternal = "external"
)

// App users choices.
const (
	Anyone                    = "anyone"
	AnyoneWhoSignsIn          = "anyone_who_signs_in"
	InvitedPeopleOnly         = "invited_people_only"
	EveryoneInTheOrganization = "everyone_in_the_organization"
	TeamsAndPeople            = "teams_and_people"
)

// Choice is one App users choice: its wire value, its customer name, and
// the App type it belongs to.
type Choice struct {
	Value string
	Name  string
	Type  string
}

// Choices lists every App users choice, External's first.
var Choices = []Choice{
	{Anyone, "Anyone", TypeExternal},
	{AnyoneWhoSignsIn, "Anyone who signs in", TypeExternal},
	{InvitedPeopleOnly, "Invited people only", TypeExternal},
	{EveryoneInTheOrganization, "Everyone in the organization", TypeInternal},
	{TeamsAndPeople, "Teams and people", TypeInternal},
}

func choice(value string) (Choice, bool) {
	for _, c := range Choices {
		if c.Value == value {
			return c, true
		}
	}
	return Choice{}, false
}

// TypeOf is the App type an App users value belongs to ("" when unknown).
func TypeOf(appUsers string) string {
	c, _ := choice(appUsers)
	return c.Type
}

// Name is the customer name of an App users value; an unknown value is
// returned as it is.
func Name(appUsers string) string {
	if c, ok := choice(appUsers); ok {
		return c.Name
	}
	return appUsers
}

// TypeName is the customer name of an App type; an unknown value is returned
// as it is.
func TypeName(appType string) string {
	switch appType {
	case TypeInternal:
		return "Internal"
	case TypeExternal:
		return "External"
	}
	return appType
}

// ValuesFor lists the App users values of one App type.
func ValuesFor(appType string) []string {
	var out []string
	for _, c := range Choices {
		if c.Type == appType {
			out = append(out, c.Value)
		}
	}
	return out
}

// Normalize makes a typed value comparable: lower case, trimmed, with "-"
// read as "_" (anyone-who-signs-in is anyone_who_signs_in).
func Normalize(s string) string {
	return strings.ReplaceAll(strings.ToLower(strings.TrimSpace(s)), "-", "_")
}

// Validate checks an App type and an App users value, either of which may be
// empty: each must be a known value, and App users must belong to the App
// type when both are given. The message names the values, not a flag or a
// manifest key, so callers say where it came from.
func Validate(appType, appUsers string) error {
	if appType != "" && appType != TypeInternal && appType != TypeExternal {
		return fmt.Errorf("app type %q is not internal or external", appType)
	}
	if appUsers == "" {
		return nil
	}
	c, ok := choice(appUsers)
	if !ok {
		return fmt.Errorf("app users %q is not one of %s (External) or %s (Internal)", appUsers,
			strings.Join(ValuesFor(TypeExternal), ", "), strings.Join(ValuesFor(TypeInternal), ", "))
	}
	if appType != "" && appType != c.Type {
		return fmt.Errorf("app users %s (%s) is a choice for %s apps, not %s: an %s app takes %s; or leave out the app type, which app users sets",
			c.Value, c.Name, TypeName(c.Type), TypeName(appType), TypeName(appType), strings.Join(ValuesFor(appType), " or "))
	}
	return nil
}

// Summary is how the CLI shows an app's App type and App users, e.g.
// "External · Anyone who signs in". With no App users value it is the App
// type alone ("" when neither is known).
func Summary(appType, appUsers string) string {
	if appUsers != "" {
		t := TypeOf(appUsers)
		if t == "" {
			t = appType
		}
		if t == "" {
			return Name(appUsers)
		}
		return TypeName(t) + " · " + Name(appUsers)
	}
	return TypeName(appType)
}

// CheckFlags is the local check of --app-type and --app-users on `dibbla apps
// update` and `dibbla deploy`: it normalizes both, validates them, and
// refuses --app-users together with the older sign-in flags (legacy names the
// ones given, e.g. "--require-login"), which the server refuses as well.
func CheckFlags(appType, appUsers string, legacy []string) (string, string, error) {
	appType, appUsers = Normalize(appType), Normalize(appUsers)
	if err := Validate(appType, appUsers); err != nil {
		return "", "", fmt.Errorf("%s\n  --app-type: internal or external\n  --app-users: %s (External); %s (Internal)", err,
			strings.Join(ValuesFor(TypeExternal), ", "), strings.Join(ValuesFor(TypeInternal), ", "))
	}
	if appUsers != "" && len(legacy) > 0 {
		return "", "", fmt.Errorf("--app-users cannot be combined with %s: --app-users already says who can open the app; use one or the other", strings.Join(legacy, ", "))
	}
	return appType, appUsers, nil
}

// AppTypeFlagHelp and AppUsersFlagHelp are the help of --app-type and --app-users, shared by `dibbla apps
// update` and `dibbla deploy`.
const (
	AppTypeFlagHelp  = "App type: internal (the organization's own tool: always sign-in, members only; needs Business) or external (a service for your customers). --app-users sets it too"
	AppUsersFlagHelp = "Who can open the app (App users). External: anyone, anyone_who_signs_in, invited_people_only. Internal: everyone_in_the_organization, teams_and_people. Sets the App type too; not with --require-login/--access-policy"
)

// HelpSection is the longer explanation for command help.
const HelpSection = `App type and App users: every app is Internal or External.
  Internal is the organization's own tool: it always asks for sign-in and only
  members of the organization get in (needs the Business plan). External is a
  service for the organization's customers (every plan, Hobby included); its
  owners and admins always get in, and other people who sign in are Customer
  users. App users is who can open the app, within its type:
    External  --app-users anyone                        Anyone (no sign-in)
              --app-users anyone_who_signs_in           Anyone who signs in: whoever creates an
                                                        account or signs in on the app's sign-in
                                                        page gets in, as a Customer user
              --app-users invited_people_only           Invited people only: people invited one
                                                        by one by email (no teams)
    Internal  --app-users everyone_in_the_organization  Everyone in the organization
              --app-users teams_and_people              Teams and people
  --app-users sets the App type too; given with it, --app-type must match.
  --app-type on its own changes only the type, as on the app's Users tab.
  --app-users is the newer way to say what --require-login and
  --access-policy say; it cannot be combined with them. An organization that
  has turned off Allow external apps refuses External.`
