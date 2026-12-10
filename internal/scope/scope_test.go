package scope

import (
	"bytes"
	"strings"
	"testing"

	"github.com/dibbla-agents/dibbla-cli/internal/config"
)

func TestWhereNamesOrgContextServerAndOverrides(t *testing.T) {
	tests := []struct {
		name string
		cfg  config.Config
		want string
	}{
		{
			name: "pinned org on the selected context",
			cfg:  config.Config{APIURL: "https://api.dibbla.com", Context: "prod", ContextSource: config.ContextFromCurrent, OrgID: "org_1", OrgName: "Fernwood Labs", OrgSource: config.OrgFromContext},
			want: "Fernwood Labs (context prod, https://api.dibbla.com)",
		},
		{
			name: "no pin",
			cfg:  config.Config{APIURL: "https://api.dibbla.com", Context: "prod", ContextSource: config.ContextFromCurrent},
			want: "your account's default organization (context prod, https://api.dibbla.com)",
		},
		{
			name: "--org with only an id",
			cfg:  config.Config{APIURL: "https://api.dibbla.com", Context: "prod", ContextSource: config.ContextFromCurrent, OrgID: "org_2", OrgSource: config.OrgFromFlag},
			want: "organization org_2 (context prod, https://api.dibbla.com; org from --org)",
		},
		{
			name: "DIBBLA_ORG_ID",
			cfg:  config.Config{APIURL: "https://api.dibbla.com", Context: "prod", ContextSource: config.ContextFromCurrent, OrgID: "org_2", OrgSource: config.OrgFromEnv},
			want: "organization org_2 (context prod, https://api.dibbla.com; org from DIBBLA_ORG_ID)",
		},
		{
			name: "--context",
			cfg:  config.Config{APIURL: "https://api.example.test", Context: "dev", ContextSource: config.ContextFromFlag},
			want: "your account's default organization (context dev, https://api.example.test; context from --context)",
		},
		{
			name: "DIBBLA_CONTEXT and --org",
			cfg:  config.Config{APIURL: "https://api.example.test", Context: "dev", ContextSource: config.ContextFromEnv, OrgID: "org_3", OrgName: "Acme", OrgSource: config.OrgFromFlag},
			want: "Acme (context dev, https://api.example.test; context from DIBBLA_CONTEXT, org from --org)",
		},
		{
			name: "DIBBLA_API_TOKEN, no context",
			cfg:  config.Config{APIURL: "https://api.dibbla.com", EnvToken: true},
			want: "your account's default organization (https://api.dibbla.com; token from DIBBLA_API_TOKEN)",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Where(&tt.cfg); got != tt.want {
				t.Errorf("Where =\n  %q\nwant\n  %q", got, tt.want)
			}
		})
	}
}

func TestListTexts(t *testing.T) {
	cfg := &config.Config{APIURL: "https://api.dibbla.com", Context: "prod", OrgID: "org_1", OrgName: "Fernwood Labs"}
	if got, want := ListHeader(cfg), "Showing apps in Fernwood Labs (context prod, https://api.dibbla.com)."; got != want {
		t.Errorf("ListHeader = %q, want %q", got, want)
	}
	if got, want := EmptyList(cfg), "No applications in Fernwood Labs yet."; got != want {
		t.Errorf("EmptyList = %q, want %q", got, want)
	}
	if got, want := EmptyList(&config.Config{}), "No applications in your account's default organization yet."; got != want {
		t.Errorf("EmptyList unpinned = %q, want %q", got, want)
	}
	var b bytes.Buffer
	WriteListFooter(&b)
	for _, s := range []string{"another organization or context", "dibbla org list", "dibbla apps list --org <id>", "dibbla context list"} {
		if !strings.Contains(b.String(), s) {
			t.Errorf("footer lacks %q:\n%s", s, b.String())
		}
	}
}

func TestNotFoundHintsNameWhereTheyLooked(t *testing.T) {
	orig := Current
	t.Cleanup(func() { Current = orig })
	Current = func() *config.Config {
		return &config.Config{APIURL: "https://api.dibbla.com", Context: "prod", OrgID: "org_1", OrgName: "Dibbla"}
	}
	for name, write := range map[string]func(*bytes.Buffer){
		"app":       func(b *bytes.Buffer) { WriteAppNotFoundHint(b) },
		"operation": func(b *bytes.Buffer) { WriteOperationNotFoundHint(b) },
	} {
		var b bytes.Buffer
		write(&b)
		for _, s := range []string{"hint:", "Dibbla (context prod, https://api.dibbla.com)", "just invited", "dibbla org list", "--org <id>", "dibbla context list"} {
			if !strings.Contains(b.String(), s) {
				t.Errorf("%s hint lacks %q:\n%s", name, s, b.String())
			}
		}
		if strings.Contains(b.String(), "run 'dibbla apps list'") {
			t.Errorf("%s hint still sends the reader back to the same org:\n%s", name, b.String())
		}
	}
}
