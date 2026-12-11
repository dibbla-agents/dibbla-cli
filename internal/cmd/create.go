package cmd

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/dibbla-agents/dibbla-cli/internal/create"
	"github.com/dibbla-agents/dibbla-cli/internal/platform"
	"github.com/dibbla-agents/dibbla-cli/internal/preflight"
	"github.com/dibbla-agents/dibbla-cli/internal/prompt"
	"github.com/spf13/cobra"
)

func init() {
	rootCmd.AddCommand(createCmd)
	createCmd.AddCommand(goWorkerCmd)
	createCmd.AddCommand(tsConnectorCmd)
	tsConnectorCmd.Flags().BoolVar(&tsConnectorSkipInstall, "skip-install", false, "Don't run npm install after writing the files")
}

var createCmd = &cobra.Command{
	Use:   "create",
	Short: "Create a new Dibbla project",
	Long:  `Create a new Dibbla project from a template.`,
}

var goWorkerCmd = &cobra.Command{
	Use:   "go-worker [name]",
	Short: "Create a new Go worker project",
	Long: `Create a new Dibbla Go worker project from the starter template.

Examples:
  dibbla create go-worker my-worker
  dibbla create go-worker`,
	Args: cobra.MaximumNArgs(1),
	Run:  runGoWorker,
}

var tsConnectorSkipInstall bool

var tsConnectorCmd = &cobra.Command{
	Use:   "ts-connector <name>",
	Short: "Create a Connector written in TypeScript (@dibbla/sdk-ts)",
	Long: `Create a Connector in TypeScript: a worker built on @dibbla/sdk-ts whose
functions become MCP tools at https://mcp.<domain>/platform/servers/<name>.
Sign-in, the access list and the history of calls come from the platform.

<name> is the directory, the tool server name (mcp: in dibbla.yaml) and the
last part of the MCP address. The project is ready to deploy as generated:
a Dockerfile, dibbla.yaml, one example tool, REVIEW.md and docs/index.md.

Examples:
  dibbla create ts-connector my-tools
  cd my-tools && dibbla deploy . --alias my-tools
  dibbla mcp server my-tools`,
	Args: cobra.ExactArgs(1),
	RunE: runTSConnector,
}

func runTSConnector(cmd *cobra.Command, args []string) error {
	name := args[0]
	if err := create.ValidateConnectorName(name); err != nil {
		return err
	}
	if preflight.DirectoryExists(name) {
		return fmt.Errorf("directory '%s' already exists", name)
	}
	fmt.Printf("Creating TypeScript Connector %s...\n", name)
	if err := create.TSConnector(create.TSConnectorConfig{Name: name, SkipInstall: tsConnectorSkipInstall}); err != nil {
		return err
	}
	fmt.Println()
	fmt.Printf("%s Ready. Deploy it, then connect your assistant:\n", platform.Icon("🎉", "[*]"))
	fmt.Printf("   cd %s\n", name)
	fmt.Printf("   dibbla deploy . --alias %s\n", name)
	fmt.Printf("   dibbla mcp server %s\n", name)
	fmt.Println()
	fmt.Println("   Your tools are in src/index.ts; README.md says how to add one.")
	return nil
}

func runGoWorker(cmd *cobra.Command, args []string) {
	fmt.Printf("%s Dibbla Go Worker Generator\n", platform.Icon("🚀", ">>"))
	fmt.Println()

	// Run pre-flight checks
	fmt.Println("Checking prerequisites...")
	preflight.CheckGo()
	fmt.Println()

	// Get project name (from arg or prompt)
	var projectName string
	if len(args) > 0 {
		projectName = args[0]
	} else {
		projectName = prompt.AskProjectName()
	}

	// Check if directory exists
	if preflight.DirectoryExists(projectName) {
		fmt.Printf("%s Error: Directory '%s' already exists\n", platform.Icon("❌", "[X]"), projectName)
		os.Exit(1)
	}

	// Show full path and confirm
	fullPath, _ := filepath.Abs(projectName)
	fmt.Printf("\n%s Project will be created at:\n   %s\n\n", platform.Icon("📁", "[DIR]"), fullPath)

	if !prompt.AskConfirm("Continue?") {
		fmt.Println("Cancelled.")
		os.Exit(0)
	}

	// Get hosting type
	hostingType := prompt.AskHostingType()
	isSelfHosted := hostingType == prompt.HostingSelfHosted

	// Self-hosted configuration
	var grpcAddress string
	var useTLS bool
	if isSelfHosted {
		grpcAddress = prompt.AskGrpcAddress()
		useTLS = prompt.AskUseTLS()
	}

	// Get API token (with context-aware message)
	apiToken := prompt.AskAPIToken(isSelfHosted)

	// Get frontend preference
	includeFrontend := prompt.AskIncludeFrontend()

	fmt.Println()
	fmt.Println("Creating project...")

	// Create the project
	config := create.ProjectConfig{
		Name:            projectName,
		Token:           apiToken,
		IncludeFrontend: includeFrontend,
		SelfHosted:      isSelfHosted,
		GrpcAddress:     grpcAddress,
		UseTLS:          useTLS,
	}

	if err := create.GoWorker(config); err != nil {
		fmt.Printf("%s Error: %v\n", platform.Icon("❌", "[X]"), err)
		os.Exit(1)
	}

	// Success message
	fmt.Println()
	fmt.Printf("%s Ready! Run your worker:\n", platform.Icon("🎉", "[*]"))
	fmt.Printf("   cd %s\n", projectName)
	if apiToken == "" {
		fmt.Println("   # Don't forget to add your API token to .env first!")
	}
	fmt.Println("   go run ./cmd/worker")

	if includeFrontend {
		fmt.Println()
		fmt.Println("   Frontend (in a separate terminal):")
		fmt.Printf("   cd %s/frontend && npm run dev\n", projectName)
	}
}
