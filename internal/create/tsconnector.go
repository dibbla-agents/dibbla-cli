package create

import (
	"bytes"
	"embed"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"text/template"

	"github.com/dibbla-agents/dibbla-cli/internal/platform"
)

//go:embed all:templates/ts-connector
var tsConnectorFS embed.FS

const tsConnectorRoot = "templates/ts-connector"

// connectorNameRe is the rule the platform applies to a tool server name
// (`mcp:` in dibbla.yaml): 1–64 letters, digits, '.', '_' and '-'. The name
// is also the npm package name, so it is held to lower case here.
var connectorNameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)

// ValidateConnectorName reports why name cannot be a Connector name, or nil.
func ValidateConnectorName(name string) error {
	if !connectorNameRe.MatchString(name) {
		return fmt.Errorf("%q is not a valid Connector name: use 1–64 lower-case letters, digits, '.', '_' or '-', starting with a letter or digit", name)
	}
	return nil
}

// TSConnectorConfig holds what a TypeScript Connector project is generated from.
type TSConnectorConfig struct {
	// Name is the directory, the npm package and the tool server name.
	Name string
	// SkipInstall skips `npm install` even when npm is available.
	SkipInstall bool
}

// TSConnector writes a TypeScript Connector project into the directory
// cfg.Name. The template is embedded in the binary, so no network is needed
// apart from the optional npm install.
func TSConnector(cfg TSConnectorConfig) error {
	if err := ValidateConnectorName(cfg.Name); err != nil {
		return err
	}
	fmt.Println("  Writing project files...")
	if err := writeTSConnector(cfg.Name, cfg); err != nil {
		return err
	}
	if cfg.SkipInstall {
		return nil
	}
	if _, err := exec.LookPath("npm"); err != nil {
		fmt.Printf("  %s npm not found: run 'npm install' yourself before 'npm run dev'.\n", platform.Icon("⚠️", "[!]"))
		fmt.Println("     The deploy does not need it; the Dockerfile installs dependencies.")
		return nil
	}
	fmt.Println("  Installing dependencies (npm install)...")
	cmd := exec.Command("npm", "install", "--no-audit", "--no-fund")
	cmd.Dir = cfg.Name
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		// Non-fatal: the project is complete and the Docker build installs on its own.
		fmt.Printf("  %s Warning: npm install failed: %v\n", platform.Icon("⚠️", "[!]"), err)
	}
	return nil
}

// writeTSConnector renders every template file into dest, which must not exist.
func writeTSConnector(dest string, cfg TSConnectorConfig) error {
	if _, err := os.Stat(dest); err == nil {
		return fmt.Errorf("directory %q already exists", dest)
	}
	return fs.WalkDir(tsConnectorFS, tsConnectorRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel := strings.TrimPrefix(strings.TrimPrefix(path, tsConnectorRoot), "/")
		target := filepath.Join(dest, filepath.FromSlash(rel))
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		raw, err := tsConnectorFS.ReadFile(path)
		if err != nil {
			return err
		}
		tmpl, err := template.New(rel).Option("missingkey=error").Parse(string(raw))
		if err != nil {
			return fmt.Errorf("template %s: %w", rel, err)
		}
		var out bytes.Buffer
		if err := tmpl.Execute(&out, cfg); err != nil {
			return fmt.Errorf("template %s: %w", rel, err)
		}
		return os.WriteFile(target, out.Bytes(), 0o644)
	})
}
