package deploy

import (
	"github.com/dibbla-agents/dibbla-cli/internal/config"
	"github.com/dibbla-agents/dibbla-cli/internal/scope"
)

// The not-found hints name the scope through scope.Current. Pin it for the
// whole package so no test reads the developer's keyring or contexts.
func init() {
	scope.Current = func() *config.Config {
		return &config.Config{APIURL: "https://api.example.test", Context: "test", OrgID: "org_t", OrgName: "Test Org"}
	}
}
