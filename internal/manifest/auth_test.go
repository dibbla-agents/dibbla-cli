package manifest

import (
	"errors"
	"strings"
	"testing"
)

// DIB-2153: auth.app_type / auth.app_users are checked locally the way
// deploy-api checks them.
func TestValidateAuthAppUsers(t *testing.T) {
	const head = "version: 1\nservices:\n  web:\n    build: .\n    public: true\n    auth:\n"
	for _, c := range []struct {
		name, auth, wantErr string
	}{
		{"external sign in", "      app_users: anyone_who_signs_in\n", ""},
		{"internal with type", "      app_type: internal\n      app_users: teams_and_people\n", ""},
		{"type alone", "      app_type: external\n", ""},
		{"type with older keys", "      app_type: internal\n      require_login: true\n      access_policy: all_members\n", ""},
		{"older keys alone", "      require_login: true\n      access_policy: invite_only\n", ""},
		{"env-aware", "      app_users:\n        default: teams_and_people\n        dev: everyone_in_the_organization\n      app_type: internal\n", ""},
		{"unknown type", "      app_type: public\n", "app_type"},
		{"unknown users", "      app_users: members\n", "app_users"},
		{"contradicting", "      app_type: internal\n      app_users: anyone\n", "is a choice for External apps, not Internal"},
		{"contradicting in one env", "      app_type:\n        default: internal\n        dev: external\n      app_users:\n        default: everyone_in_the_organization\n", "(env dev)"},
		{"with require_login", "      app_users: anyone\n      require_login: false\n", "cannot be combined with require_login or access_policy"},
		{"with access_policy", "      app_users: invited_people_only\n      access_policy: invite_only\n", "cannot be combined"},
		{"not a string", "      app_users: [anyone]\n", "must be a string"},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, err := ParseAndValidateBytes([]byte(head + c.auth))
			if c.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			var me *Error
			if !errors.As(err, &me) || me.Code != ErrCodeManifestInvalid || !strings.Contains(me.Error(), c.wantErr) {
				t.Fatalf("err = %v, want MANIFEST_INVALID containing %q", err, c.wantErr)
			}
			if !strings.HasPrefix(me.Path, "services.web.auth.") {
				t.Errorf("path = %q", me.Path)
			}
		})
	}
}
