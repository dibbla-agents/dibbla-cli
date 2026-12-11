package create

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dibbla-agents/dibbla-cli/internal/manifest"
)

func TestTSConnectorWritesADeployableProject(t *testing.T) {
	dest := filepath.Join(t.TempDir(), "my-tools")
	if err := writeTSConnector(dest, TSConnectorConfig{Name: "my-tools"}); err != nil {
		t.Fatal(err)
	}

	for _, f := range []string{"Dockerfile", "dibbla.yaml", "package.json", "tsconfig.json", "src/index.ts",
		"REVIEW.md", "docs/index.md", "README.md", ".gitignore", ".dockerignore", ".env.example"} {
		data, err := os.ReadFile(filepath.Join(dest, f))
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		if strings.Contains(string(data), "{{") {
			t.Errorf("%s still holds template syntax", f)
		}
	}

	// The manifest publishes the Connector under the project's name, and the
	// worker registers under the same name.
	m, err := manifest.ParseAndValidate(filepath.Join(dest, "dibbla.yaml"))
	if err != nil {
		t.Fatalf("dibbla.yaml: %v", err)
	}
	if got := m.MCPServers(); len(got) != 1 || got[0] != "my-tools" {
		t.Errorf("mcp servers = %v, want [my-tools]", got)
	}
	for _, svc := range m.Services {
		if svc.Public != nil {
			t.Error("a standalone Connector must not be public")
		}
	}
	yaml, _ := os.ReadFile(filepath.Join(dest, "dibbla.yaml"))
	if !strings.Contains(string(yaml), "SERVER_NAME: my-tools") {
		t.Error("SERVER_NAME does not match mcp:")
	}
	// A deployed worker must reach its own installation, not a pinned one.
	if strings.Contains(string(yaml), "GRPC_SERVER_ADDRESS") {
		t.Error("dibbla.yaml must not pin GRPC_SERVER_ADDRESS")
	}

	idx, _ := os.ReadFile(filepath.Join(dest, "src/index.ts"))
	for _, want := range []string{"@dibbla/sdk-ts", "newSimpleFunction", "caller"} {
		if !strings.Contains(string(idx), want) {
			t.Errorf("src/index.ts lacks %q", want)
		}
	}
}

func TestTSConnectorRefusesAnExistingDirectory(t *testing.T) {
	dest := t.TempDir()
	if err := writeTSConnector(dest, TSConnectorConfig{Name: "x"}); err == nil {
		t.Fatal("expected an error for an existing directory")
	}
}

func TestValidateConnectorName(t *testing.T) {
	for _, ok := range []string{"crm", "my-tools", "a.b_c-1"} {
		if err := ValidateConnectorName(ok); err != nil {
			t.Errorf("%q: %v", ok, err)
		}
	}
	for _, bad := range []string{"", "My-Tools", "-x", "a/b", "a b", strings.Repeat("a", 65)} {
		if err := ValidateConnectorName(bad); err == nil {
			t.Errorf("%q: expected an error", bad)
		}
	}
}
