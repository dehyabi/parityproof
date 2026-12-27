// Package report holds the verification result model and its renderers.
package report

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"
)

// Status is the outcome of a single check.
type Status string

const (
	StatusOK      Status = "ok"
	StatusDiff    Status = "diff"
	StatusError   Status = "error"
	StatusSkipped Status = "skipped"
)

// Finding is one concrete difference found by a check.
type Finding struct {
	Scope  string `json:"scope"`
	Kind   string `json:"kind"`
	Detail string `json:"detail,omitempty"`
}

// CheckResult groups the findings of one check.
type CheckResult struct {
	Check    string    `json:"check"`
	Status   Status    `json:"status"`
	Findings []Finding `json:"findings,omitempty"`
	Notes    []string  `json:"notes,omitempty"`
	Error    string    `json:"error,omitempty"`
}

// Summary aggregates the result counts.
type Summary struct {
	Checks   int `json:"checks"`
	OK       int `json:"ok"`
	Diff     int `json:"diff"`
	Error    int `json:"error"`
	Skipped  int `json:"skipped"`
	Findings int `json:"findings"`
}

// Report is the full outcome of a verification run.
type Report struct {
	Version     string        `json:"version"`
	GeneratedAt time.Time     `json:"generated_at"`
	Source      string        `json:"source"`
	Target      string        `json:"target"`
	Results     []CheckResult `json:"results"`
	Summary     Summary       `json:"summary"`
}

// Finalize recomputes the summary from the collected results.
func (r *Report) Finalize() {
	s := Summary{Checks: len(r.Results)}
	for _, res := range r.Results {
		s.Findings += len(res.Findings)
		switch res.Status {
		case StatusOK:
			s.OK++
		case StatusDiff:
			s.Diff++
		case StatusError:
			s.Error++
		case StatusSkipped:
			s.Skipped++
		}
	}
	r.Summary = s
}

// ExitCode maps the report to a process exit code.
//
// 0 — everything matched (or differences were ignored with failOnDiff=false)
// 1 — differences were found
// 2 — a check could not complete
func (r *Report) ExitCode(failOnDiff bool) int {
	if r.Summary.Error > 0 {
		return 2
	}
	if failOnDiff && r.Summary.Diff > 0 {
		return 1
	}
	return 0
}

// WriteJSON writes the report as indented JSON.
func (r *Report) WriteJSON(w io.Writer) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(r)
}

// WriteText writes a human-readable report.
func (r *Report) WriteText(w io.Writer) {
	fmt.Fprintf(w, "parityproof %s\n", r.Version)
	fmt.Fprintf(w, "source  %s\n", r.Source)
	fmt.Fprintf(w, "target  %s\n", r.Target)

	for _, res := range r.Results {
		fmt.Fprintf(w, "\n%-8s %-6s %s\n", strings.ToUpper(res.Check), res.Status, strings.Join(res.Notes, " · "))
		for _, f := range res.Findings {
			fmt.Fprintf(w, "  - %s\n", Describe(f))
		}
		if res.Error != "" {
			fmt.Fprintf(w, "  ! %s\n", res.Error)
		}
	}

	fmt.Fprintf(w, "\n%s\n", r.summaryLine())
}

func (r *Report) summaryLine() string {
	parts := make([]string, 0, 4)
	parts = append(parts, fmt.Sprintf("%d checks", r.Summary.Checks))
	parts = append(parts, fmt.Sprintf("%d ok", r.Summary.OK))
	if r.Summary.Diff > 0 {
		parts = append(parts, fmt.Sprintf("%d with differences", r.Summary.Diff))
	}
	if r.Summary.Error > 0 {
		parts = append(parts, fmt.Sprintf("%d failed", r.Summary.Error))
	}
	if r.Summary.Skipped > 0 {
		parts = append(parts, fmt.Sprintf("%d skipped", r.Summary.Skipped))
	}
	line := strings.Join(parts, " · ")
	if r.Summary.Findings > 0 {
		line += fmt.Sprintf(" · %d findings", r.Summary.Findings)
	}
	return line
}

// Describe renders one finding as a short line.
func Describe(f Finding) string {
	msg, ok := kindMessage[f.Kind]
	if !ok {
		msg = f.Kind
	}
	if f.Detail != "" {
		return fmt.Sprintf("%-24s %s  (%s)", msg, f.Scope, f.Detail)
	}
	return fmt.Sprintf("%-24s %s", msg, f.Scope)
}

var kindMessage = map[string]string{
	"table_missing_in_target":    "table missing in target",
	"table_missing_in_source":    "table missing in source",
	"missing_in_target":          "missing in target",
	"missing_in_source":          "missing in source",
	"type_mismatch":              "type differs",
	"nullable_mismatch":          "nullability differs",
	"default_mismatch":           "default differs",
	"index_missing_in_target":    "index missing in target",
	"index_missing_in_source":    "index missing in source",
	"index_definition_differs":   "index differs",
	"sequence_missing_in_target": "sequence missing in target",
	"sequence_missing_in_source": "sequence missing in source",
	"row_count_mismatch":         "row count differs",
	"checksum_mismatch":          "checksum differs",
	"size_mismatch":              "size differs",
	"content_mismatch":           "content differs",
	"env_key_missing_in_target":  "key missing in target",
	"env_key_missing_in_source":  "key missing in source",
	"query_failed":               "query failed",
	"scan_failed":                "scan failed",
	"read_failed":                "read failed",
}
