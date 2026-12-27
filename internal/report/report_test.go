package report

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestFinalizeAndExitCodes(t *testing.T) {
	ok := Report{Results: []CheckResult{{Check: "schema", Status: StatusOK}}}
	ok.Finalize()
	if got := ok.ExitCode(true); got != 0 {
		t.Fatalf("clean exit = %d", got)
	}

	diff := Report{Results: []CheckResult{{
		Check:    "files",
		Status:   StatusDiff,
		Findings: []Finding{{Scope: "a.txt", Kind: "content_mismatch"}},
	}}}
	diff.Finalize()
	if got := diff.ExitCode(true); got != 1 {
		t.Fatalf("diff exit = %d", got)
	}
	if got := diff.ExitCode(false); got != 0 {
		t.Fatalf("diff exit with failOnDiff=false = %d", got)
	}

	errRep := Report{Results: []CheckResult{{Check: "data", Status: StatusError, Error: "boom"}}}
	errRep.Finalize()
	if got := errRep.ExitCode(false); got != 2 {
		t.Fatalf("error exit = %d", got)
	}
}

func TestSummaryCounts(t *testing.T) {
	r := Report{Results: []CheckResult{
		{Check: "schema", Status: StatusOK},
		{Check: "data", Status: StatusDiff, Findings: []Finding{{}, {}}},
		{Check: "files", Status: StatusError},
		{Check: "config", Status: StatusSkipped},
	}}
	r.Finalize()
	want := Summary{Checks: 4, OK: 1, Diff: 1, Error: 1, Skipped: 1, Findings: 2}
	if r.Summary != want {
		t.Fatalf("summary = %+v, want %+v", r.Summary, want)
	}
}

func TestWriteText(t *testing.T) {
	r := Report{
		Version: "0.1.0",
		Source:  "postgres://user@src/app",
		Target:  "postgres://user@tgt/app",
		Results: []CheckResult{{
			Check:    "data",
			Status:   StatusDiff,
			Notes:    []string{"2 tables", "10 rows"},
			Findings: []Finding{{Scope: "public.orders", Kind: "row_count_mismatch", Detail: "source 5 · target 4"}},
		}},
	}
	r.Finalize()

	var buf bytes.Buffer
	r.WriteText(&buf)
	out := buf.String()

	for _, want := range []string{"parityproof 0.1.0", "source  postgres://user@src/app", "row count differs", "public.orders", "1 with differences"} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
}

func TestJSONOmitsEmptyFindings(t *testing.T) {
	r := Report{Results: []CheckResult{{Check: "schema", Status: StatusOK}}}
	r.Finalize()
	var buf bytes.Buffer
	if err := r.WriteJSON(&buf); err != nil {
		t.Fatal(err)
	}

	var payload struct {
		Results []map[string]any `json:"results"`
	}
	if err := json.Unmarshal(buf.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if len(payload.Results) != 1 {
		t.Fatalf("results = %v", payload.Results)
	}
	if _, ok := payload.Results[0]["findings"]; ok {
		t.Fatalf("empty findings should be omitted:\n%s", buf.String())
	}
}
