package config

import (
	"testing"

	"github.com/dibbla-agents/dibbla-cli/internal/contextcfg"
)

// Load reports where the context and the org came from, so output can say
// "org from --org" when an override is what put the user somewhere (DIB-3113).
func TestLoadReportsContextAndOrgSources(t *testing.T) {
	tests := []struct {
		name                      string
		flagCtx, envCtx           string
		flagOrg, envOrg, envToken string
		wantCtxSrc, wantOrgSrc    string
		wantEnvToken              bool
	}{
		{name: "selected context, pinned org", wantCtxSrc: ContextFromCurrent, wantOrgSrc: OrgFromContext},
		{name: "--context", flagCtx: "dev", wantCtxSrc: ContextFromFlag, wantOrgSrc: ""},
		{name: "DIBBLA_CONTEXT", envCtx: "dev", wantCtxSrc: ContextFromEnv, wantOrgSrc: ""},
		{name: "--org", flagOrg: "org-x", wantCtxSrc: ContextFromCurrent, wantOrgSrc: OrgFromFlag},
		{name: "DIBBLA_ORG_ID", envOrg: "org-x", wantCtxSrc: ContextFromCurrent, wantOrgSrc: OrgFromEnv},
		{name: "--org beats DIBBLA_ORG_ID", flagOrg: "org-x", envOrg: "org-y", wantCtxSrc: ContextFromCurrent, wantOrgSrc: OrgFromFlag},
		{name: "DIBBLA_API_TOKEN reads no context", envToken: "tok-env", wantEnvToken: true},
		{name: "DIBBLA_API_TOKEN with DIBBLA_ORG_ID", envToken: "tok-env", envOrg: "org-x", wantOrgSrc: OrgFromEnv, wantEnvToken: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			isolate(t)
			fk := newFakeKeyring(t)
			writeContexts(t, "prod", map[string]contextcfg.Context{
				"prod": {APIURL: "https://api.dibbla.com", Org: "org-prod", OrgName: "Prod Inc"},
				"dev":  {APIURL: "https://api.example.test"},
			})
			fk.items["dibbla-cli/api_token::prod"] = "tok-prod"
			fk.items["dibbla-cli/api_token::dev"] = "tok-dev"

			ContextOverride, FlagOrgID = tt.flagCtx, tt.flagOrg
			if tt.envCtx != "" {
				t.Setenv("DIBBLA_CONTEXT", tt.envCtx)
			}
			if tt.envOrg != "" {
				t.Setenv("DIBBLA_ORG_ID", tt.envOrg)
			}
			if tt.envToken != "" {
				t.Setenv("DIBBLA_API_TOKEN", tt.envToken)
			}

			cfg := Load()
			if cfg.ContextSource != tt.wantCtxSrc {
				t.Errorf("ContextSource = %q, want %q", cfg.ContextSource, tt.wantCtxSrc)
			}
			if cfg.OrgSource != tt.wantOrgSrc {
				t.Errorf("OrgSource = %q, want %q", cfg.OrgSource, tt.wantOrgSrc)
			}
			if cfg.EnvToken != tt.wantEnvToken {
				t.Errorf("EnvToken = %v, want %v", cfg.EnvToken, tt.wantEnvToken)
			}
		})
	}
}
