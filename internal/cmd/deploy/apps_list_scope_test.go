package deploy

import (
	"bytes"
	"strings"
	"testing"

	"github.com/dibbla-agents/dibbla-cli/internal/apps"
	"github.com/dibbla-agents/dibbla-cli/internal/config"
)

func TestPrintAppsListNamesScopeAndOtherPlaces(t *testing.T) {
	cfg := &config.Config{APIURL: "https://api.dibbla.com", Context: "prod", OrgID: "org_1", OrgName: "Fernwood Labs"}
	var b bytes.Buffer
	printAppsList(&b, cfg, &apps.DeploymentsListResponse{Deployments: []apps.Deployment{{Alias: "early-mockups"}}, Total: 1})
	out := b.String()
	if !strings.HasPrefix(out, "Showing apps in Fernwood Labs (context prod, https://api.dibbla.com).\n") {
		t.Errorf("header missing or not first:\n%s", out)
	}
	for _, s := range []string{"Found 1 applications:", "early-mockups", "Not finding the app", "dibbla org list", "dibbla context list"} {
		if !strings.Contains(out, s) {
			t.Errorf("output lacks %q:\n%s", s, out)
		}
	}
	if strings.Index(out, "early-mockups") > strings.Index(out, "Not finding the app") {
		t.Errorf("footer must come after the table:\n%s", out)
	}
}

func TestPrintAppsListEmptySaysWhichOrg(t *testing.T) {
	var b bytes.Buffer
	printAppsList(&b, &config.Config{APIURL: "https://api.dibbla.com", Context: "prod"}, &apps.DeploymentsListResponse{})
	out := b.String()
	if strings.Contains(out, "No applications deployed yet.") {
		t.Errorf("old empty text reads as 'you have no apps':\n%s", out)
	}
	for _, s := range []string{"No applications in your account's default organization yet.", "Not finding the app", "dibbla org list"} {
		if !strings.Contains(out, s) {
			t.Errorf("output lacks %q:\n%s", s, out)
		}
	}
}
