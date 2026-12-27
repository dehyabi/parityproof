// Package config loads and validates a parityproof manifest.
package config

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// DefaultTimeout bounds a full verification run.
const DefaultTimeout = 10 * time.Minute

// Manifest describes a source/target pair and which checks to run.
type Manifest struct {
	Source  Endpoint `yaml:"source"`
	Target  Endpoint `yaml:"target"`
	Checks  Checks   `yaml:"checks"`
	Ignore  Ignore   `yaml:"ignore"`
	Options Options  `yaml:"options"`
}

// Endpoint is one side of the comparison. Every field is optional, but a
// check can only run when both sides provide the input it needs.
type Endpoint struct {
	Postgres string   `yaml:"postgres"`
	Files    []string `yaml:"files"`
	Env      []string `yaml:"env"`
}

// Checks selects which comparisons to run. A nil field means "not set in the
// manifest" so that an empty checks block can default to the available inputs.
type Checks struct {
	Schema *bool `yaml:"schema"`
	Data   *bool `yaml:"data"`
	Files  *bool `yaml:"files"`
	Config *bool `yaml:"config"`
}

// Ignore excludes known-noisy objects from the comparison. Tables match
// "schema.table", bare "table", or a filepath.Match pattern such as "*_old".
type Ignore struct {
	Schemas []string `yaml:"schemas"`
	Tables  []string `yaml:"tables"`
	Files   []string `yaml:"files"`
}

// Options tunes a run.
type Options struct {
	// Timeout is a Go duration string, for example "90s" or "10m".
	Timeout string `yaml:"timeout"`
}

// Load reads a manifest from disk, resolves relative paths against the
// manifest's directory, fills defaults, and validates it.
func Load(path string) (*Manifest, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read manifest: %w", err)
	}

	dec := yaml.NewDecoder(strings.NewReader(string(raw)))
	dec.KnownFields(true)

	var m Manifest
	if err := dec.Decode(&m); err != nil {
		return nil, fmt.Errorf("parse manifest %s: %w", path, err)
	}
	if err := m.prepare(filepath.Dir(path)); err != nil {
		return nil, err
	}
	return &m, nil
}

func (m *Manifest) prepare(dir string) error {
	m.Source.Files = resolveAll(dir, m.Source.Files)
	m.Target.Files = resolveAll(dir, m.Target.Files)
	m.Source.Env = resolveAll(dir, m.Source.Env)
	m.Target.Env = resolveAll(dir, m.Target.Env)

	hasDB := m.Source.Postgres != "" && m.Target.Postgres != ""
	hasFiles := len(m.Source.Files) > 0 && len(m.Target.Files) > 0
	hasEnv := len(m.Source.Env) > 0 && len(m.Target.Env) > 0

	// An unset check follows its inputs: present on both sides means it runs.
	// An explicit false always stays off.
	if m.Checks.Schema == nil {
		m.Checks.Schema = boolPtr(hasDB)
	}
	if m.Checks.Data == nil {
		m.Checks.Data = boolPtr(hasDB)
	}
	if m.Checks.Files == nil {
		m.Checks.Files = boolPtr(hasFiles)
	}
	if m.Checks.Config == nil {
		m.Checks.Config = boolPtr(hasEnv)
	}

	if !m.Checks.SchemaOn() && !m.Checks.DataOn() && !m.Checks.FilesOn() && !m.Checks.ConfigOn() {
		return fmt.Errorf("nothing to verify: enable at least one check or provide source/target inputs")
	}
	if (m.Checks.SchemaOn() || m.Checks.DataOn()) && !hasDB {
		return fmt.Errorf("schema/data checks need source.postgres and target.postgres")
	}
	if m.Checks.FilesOn() && !hasFiles {
		return fmt.Errorf("files check needs source.files and target.files")
	}
	if m.Checks.ConfigOn() && !hasEnv {
		return fmt.Errorf("config check needs source.env and target.env")
	}

	if m.Options.Timeout != "" {
		d, err := time.ParseDuration(m.Options.Timeout)
		if err != nil || d <= 0 {
			return fmt.Errorf("options.timeout %q is not a positive duration", m.Options.Timeout)
		}
	}
	return nil
}

// Timeout returns the run timeout, falling back to DefaultTimeout.
func (m *Manifest) Timeout() time.Duration {
	if m.Options.Timeout == "" {
		return DefaultTimeout
	}
	d, err := time.ParseDuration(m.Options.Timeout)
	if err != nil || d <= 0 {
		return DefaultTimeout
	}
	return d
}

// SchemaOn reports whether schema comparison is enabled.
func (c Checks) SchemaOn() bool { return c.Schema != nil && *c.Schema }

// DataOn reports whether data comparison is enabled.
func (c Checks) DataOn() bool { return c.Data != nil && *c.Data }

// FilesOn reports whether file comparison is enabled.
func (c Checks) FilesOn() bool { return c.Files != nil && *c.Files }

// ConfigOn reports whether environment-key comparison is enabled.
func (c Checks) ConfigOn() bool { return c.Config != nil && *c.Config }

// IgnoredSchema reports whether a schema is excluded.
func (m *Manifest) IgnoredSchema(schema string) bool {
	for _, s := range m.Ignore.Schemas {
		if matchPattern(s, schema) {
			return true
		}
	}
	return false
}

// IgnoredTable reports whether schema.table is excluded.
func (m *Manifest) IgnoredTable(schema, table string) bool {
	if m.IgnoredSchema(schema) {
		return true
	}
	full := schema + "." + table
	for _, t := range m.Ignore.Tables {
		switch {
		case t == full, matchPattern(t, full):
			return true
		case !strings.Contains(t, ".") && t == table:
			return true
		}
	}
	return false
}

// IgnoredFile reports whether a file key is excluded. A pattern ending in
// "/" excludes every key below that prefix.
func (m *Manifest) IgnoredFile(key string) bool {
	for _, p := range m.Ignore.Files {
		if strings.HasSuffix(p, "/") {
			if strings.HasPrefix(key, p) {
				return true
			}
			continue
		}
		if matchPattern(p, key) {
			return true
		}
	}
	return false
}

// RedactDSN removes the password from a connection string so it can be shown
// in reports and logs.
func RedactDSN(dsn string) string {
	if dsn == "" {
		return "(none)"
	}
	if !strings.Contains(dsn, "://") {
		return "postgres (redacted)"
	}
	u, err := url.Parse(dsn)
	if err != nil {
		return "postgres (redacted)"
	}
	if u.User != nil {
		u.User = url.User(u.User.Username())
	}
	return u.String()
}

func resolveAll(dir string, paths []string) []string {
	out := make([]string, 0, len(paths))
	for _, p := range paths {
		if p == "" {
			continue
		}
		if !filepath.IsAbs(p) {
			p = filepath.Join(dir, p)
		}
		out = append(out, filepath.Clean(p))
	}
	return out
}

func matchPattern(pattern, value string) bool {
	ok, err := filepath.Match(pattern, value)
	return err == nil && ok
}

func boolPtr(v bool) *bool { return &v }

// StarterManifest is the template written by "parityproof init".
const StarterManifest = `# parityproof manifest — compare a source and a target before switching traffic.
#
# Only the inputs you provide are checked. An unset check is enabled when both
# sides provide its input; an explicit false always stays off.
# Connection strings are shown with the password removed in every report.

source:
  postgres: "postgres://user:password@source-host:5432/app"
  files: ["./source/uploads"]
  env: ["./source/.env"]

target:
  postgres: "postgres://user:password@target-host:5432/app"
  files: ["./target/uploads"]
  env: ["./target/.env"]

checks:
  schema: true
  data: true
  files: true
  config: true

ignore:
  schemas: []
  tables: []
  files: []

options:
  timeout: "10m"
`
