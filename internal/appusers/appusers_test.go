package appusers

import (
	"strings"
	"testing"
)

func TestValidate(t *testing.T) {
	for _, c := range []struct {
		appType, appUsers string
		wantErr           string
	}{
		{"", "", ""},
		{"internal", "", ""},
		{"external", "", ""},
		{"", "anyone", ""},
		{"external", "anyone_who_signs_in", ""},
		{"external", "invited_people_only", ""},
		{"internal", "everyone_in_the_organization", ""},
		{"internal", "teams_and_people", ""},
		{"public", "", "not internal or external"},
		{"", "members", "is not one of anyone, anyone_who_signs_in, invited_people_only (External) or everyone_in_the_organization, teams_and_people (Internal)"},
		{"internal", "anyone_who_signs_in", "is a choice for External apps, not Internal: an Internal app takes everyone_in_the_organization or teams_and_people"},
		{"external", "teams_and_people", "is a choice for Internal apps, not External"},
	} {
		err := Validate(c.appType, c.appUsers)
		if c.wantErr == "" {
			if err != nil {
				t.Errorf("Validate(%q, %q) = %v, want nil", c.appType, c.appUsers, err)
			}
			continue
		}
		if err == nil || !strings.Contains(err.Error(), c.wantErr) {
			t.Errorf("Validate(%q, %q) = %v, want %q", c.appType, c.appUsers, err, c.wantErr)
		}
	}
}

func TestCheckFlags(t *testing.T) {
	typ, users, err := CheckFlags(" External ", "Anyone-Who-Signs-In", nil)
	if err != nil || typ != "external" || users != "anyone_who_signs_in" {
		t.Fatalf("normalized = %q %q %v", typ, users, err)
	}
	if _, _, err := CheckFlags("", "anyone", []string{"--require-login"}); err == nil || !strings.Contains(err.Error(), "--app-users cannot be combined with --require-login") {
		t.Errorf("legacy combination: %v", err)
	}
	// --app-type with the older flags is allowed; only --app-users replaces them.
	if _, _, err := CheckFlags("internal", "", []string{"--access-policy"}); err != nil {
		t.Errorf("app type with access policy: %v", err)
	}
	if _, _, err := CheckFlags("", "everyone", nil); err == nil || !strings.Contains(err.Error(), "--app-users: anyone, anyone_who_signs_in, invited_people_only (External)") {
		t.Errorf("unknown value lists the choices: %v", err)
	}
}

func TestSummary(t *testing.T) {
	for _, c := range []struct{ appType, appUsers, want string }{
		{"external", "anyone_who_signs_in", "External · Anyone who signs in"},
		{"", "teams_and_people", "Internal · Teams and people"},
		{"internal", "", "Internal"},
		{"", "", ""},
		{"external", "something_new", "External · something_new"},
	} {
		if got := Summary(c.appType, c.appUsers); got != c.want {
			t.Errorf("Summary(%q, %q) = %q, want %q", c.appType, c.appUsers, got, c.want)
		}
	}
}
