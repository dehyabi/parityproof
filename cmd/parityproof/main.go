// Command parityproof proves that a database, its uploaded files, and its
// configuration all arrived intact on the target side of a migration.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/dehyabi/parityproof/internal/config"
	"github.com/dehyabi/parityproof/internal/verify"
)

// version is overridden at build time with -ldflags "-X main.version=...".
var version = "0.1.0"

const usageText = `parityproof — prove nothing was left behind during a cutover.

Usage:
  parityproof verify [flags]   compare source and target
  parityproof init [path]      write a starter manifest
  parityproof version          print the version

Examples:
  parityproof verify --manifest cutover.yaml
  parityproof verify --format json > report.json
  parityproof init

Exit codes:
  0  everything matched
  1  differences were found
  2  a check could not complete
`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usageText)
		os.Exit(2)
	}

	switch os.Args[1] {
	case "verify":
		os.Exit(runVerify(os.Args[2:]))
	case "init":
		os.Exit(runInit(os.Args[2:]))
	case "version", "--version", "-v":
		fmt.Println("parityproof", version)
	case "help", "-h", "--help":
		fmt.Print(usageText)
	default:
		fmt.Fprintf(os.Stderr, "parityproof: unknown command %q\n\n%s", os.Args[1], usageText)
		os.Exit(2)
	}
}

func runVerify(args []string) int {
	fs := flag.NewFlagSet("verify", flag.ContinueOnError)
	manifestPath := fs.String("manifest", "cutover.yaml", "path to the manifest")
	format := fs.String("format", "text", "output format: text or json")
	failOnDiff := fs.Bool("fail-on-diff", true, "exit 1 when differences are found")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	m, err := config.Load(*manifestPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "parityproof: %v\n", err)
		return 2
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, m.Timeout())
	defer cancel()

	rep := verify.Run(ctx, m)
	rep.Version = version

	switch *format {
	case "text":
		rep.WriteText(os.Stdout)
	case "json":
		if err := rep.WriteJSON(os.Stdout); err != nil {
			fmt.Fprintf(os.Stderr, "parityproof: write report: %v\n", err)
			return 2
		}
	default:
		fmt.Fprintf(os.Stderr, "parityproof: unknown format %q (use text or json)\n", *format)
		return 2
	}

	return rep.ExitCode(*failOnDiff)
}

func runInit(args []string) int {
	path := "cutover.yaml"
	if len(args) > 0 {
		path = args[0]
	}
	if _, err := os.Stat(path); err == nil {
		fmt.Fprintf(os.Stderr, "parityproof: %s already exists\n", path)
		return 2
	}
	if err := os.WriteFile(path, []byte(config.StarterManifest), 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "parityproof: write %s: %v\n", path, err)
		return 2
	}
	fmt.Printf("wrote %s\n", path)
	return 0
}
