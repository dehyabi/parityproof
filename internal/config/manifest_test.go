package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeManifest(t *testing.T, body string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "cutover.yaml")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadEnablesChecksFromInputs(t *testing.T) {
	path := writeManifest(t, `
source:
  postgres: "postgres://user:secret@localhost:5432/app"
  files: ["./uploads"]
  env: ["./.env"]
target:
  postgres: "postgres://user:secret@localhost:5433/app"
  files: ["./target-uploads"]
  env: ["./target.env"]
`)

	m, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !m.Checks.SchemaOn() || !m.Checks.DataOn() || !m.Checks.FilesOn() || !m.Checks.ConfigOn() {
		t.Fatalf("expected all checks enabled, got %+v", m.Checks)
	}
	dir := filepath.Dir(path)
	if got, want := m.Source.Files[0], filepath.Join(dir, "uploads"); got != want {
		t.Fatalf("source files = %q, want %q", got, want)
	}
}

func TestLoadHonoursExplicitChecks(t *testing.T) {
	path := writeManifest(t, `
source:
  postgres: "postgres://localhost:5432/app"
target:
  postgres: "postgres://localhost:5433/app"
checks:
  data: false
`)
	m, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !m.Checks.SchemaOn() {
		t.Fatal("schema should default to enabled when the postgres pair is present")
	}
	if m.Checks.DataOn() {
		t.Fatal("data was explicitly disabled")
	}
	if m.Checks.FilesOn() || m.Checks.ConfigOn() {
		t.Fatal("file/config checks should stay off without inputs")
	}
}

func TestLoadRejectsNothingToVerify(t *testing.T) {
	path := writeManifest(t, "options:\n  timeout: \"1m\"\n")
	if _, err := Load(path); err == nil {
		t.Fatal("expected an error when nothing can be verified")
	}
}

func TestLoadRejectsUnknownFields(t *testing.T) {
	path := writeManifest(t, `
source:
  postgres: "postgres://localhost:5432/app"
target:
  postgres: "postgres://localhost:5433/app"
schemas: true
`)
	if _, err := Load(path); err == nil || !strings.Contains(err.Error(), "field schemas not found") {
		t.Fatalf("expected unknown-field error, got %v", err)
	}
}

func TestTimeout(t *testing.T) {
	if got := (&Manifest{}).Timeout(); got != DefaultTimeout {
		t.Fatalf("default timeout = %v", got)
	}
	m := &Manifest{Options: Options{Timeout: "90s"}}
	if got := m.Timeout(); got.Seconds() != 90 {
		t.Fatalf("timeout = %v", got)
	}
}

func TestRedactDSN(t *testing.T) {
	cases := map[string]string{
		"postgres://user:secret@host:5432/app": "postgres://user@host:5432/app",
		"postgres://host/app":                  "postgres://host/app",
		"host=localhost user=app password=x":   "postgres (redacted)",
		"":                                     "(none)",
	}
	for in, want := range cases {
		if got := RedactDSN(in); got != want {
			t.Errorf("RedactDSN(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestStarterManifestParses(t *testing.T) {
	path := writeManifest(t, StarterManifest)
	m, err := Load(path)
	if err != nil {
		t.Fatalf("starter manifest does not load: %v", err)
	}
	if !m.Checks.SchemaOn() || !m.Checks.DataOn() || !m.Checks.FilesOn() || !m.Checks.ConfigOn() {
		t.Fatalf("starter manifest should enable every check, got %+v", m.Checks)
	}
}

func TestIgnoreRules(t *testing.T) {
	m := &Manifest{
		Ignore: Ignore{
			Schemas: []string{"audit"},
			Tables:  []string{"public.logs", "*_old"},
			Files:   []string{"tmp/", "*.log"},
		},
	}
	if !m.IgnoredTable("audit", "events") {
		t.Error("schema ignore failed")
	}
	if !m.IgnoredTable("public", "logs") {
		t.Error("exact table ignore failed")
	}
	if !m.IgnoredTable("public", "orders_old") {
		t.Error("table pattern ignore failed")
	}
	if m.IgnoredTable("public", "orders") {
		t.Error("unrelated table was ignored")
	}
	if !m.IgnoredFile("tmp/cache.bin") {
		t.Error("directory prefix ignore failed")
	}
	if !m.IgnoredFile("debug.log") {
		t.Error("file pattern ignore failed")
	}
	if m.IgnoredFile("invoices/a.pdf") {
		t.Error("unrelated file was ignored")
	}
}
