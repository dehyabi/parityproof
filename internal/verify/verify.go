// Package verify runs the manifest's checks and builds a report.
package verify

import (
	"context"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/dehyabi/parityproof/internal/config"
	"github.com/dehyabi/parityproof/internal/envfile"
	"github.com/dehyabi/parityproof/internal/files"
	"github.com/dehyabi/parityproof/internal/postgres"
	"github.com/dehyabi/parityproof/internal/report"
)

// Run performs every enabled check. It never returns an error: failures are
// recorded per check so a partial report is still useful.
func Run(ctx context.Context, m *config.Manifest) *report.Report {
	rep := &report.Report{
		GeneratedAt: time.Now().UTC(),
		Source:      sideLabel(m.Source),
		Target:      sideLabel(m.Target),
	}

	var src, tgt *postgres.Client
	var dbErr error
	if m.Checks.SchemaOn() || m.Checks.DataOn() {
		src, tgt, dbErr = connectPair(ctx, m)
		defer func() {
			if src != nil {
				_ = src.Close(context.Background())
			}
			if tgt != nil {
				_ = tgt.Close(context.Background())
			}
		}()
	}

	if m.Checks.SchemaOn() {
		if dbErr != nil {
			rep.Results = append(rep.Results, failed("schema", dbErr))
		} else {
			rep.Results = append(rep.Results, checkSchema(ctx, m, src, tgt))
		}
	}
	if m.Checks.DataOn() {
		if dbErr != nil {
			rep.Results = append(rep.Results, failed("data", dbErr))
		} else {
			rep.Results = append(rep.Results, checkData(ctx, m, src, tgt))
		}
	}
	if m.Checks.FilesOn() {
		rep.Results = append(rep.Results, checkFiles(m))
	}
	if m.Checks.ConfigOn() {
		rep.Results = append(rep.Results, checkConfig(m))
	}

	rep.Finalize()
	return rep
}

func connectPair(ctx context.Context, m *config.Manifest) (*postgres.Client, *postgres.Client, error) {
	src, err := postgres.Connect(ctx, m.Source.Postgres)
	if err != nil {
		return nil, nil, fmt.Errorf("source: %w", err)
	}
	tgt, err := postgres.Connect(ctx, m.Target.Postgres)
	if err != nil {
		_ = src.Close(context.Background())
		return nil, nil, fmt.Errorf("target: %w", err)
	}
	return src, tgt, nil
}

func checkSchema(ctx context.Context, m *config.Manifest, src, tgt *postgres.Client) report.CheckResult {
	res := report.CheckResult{Check: "schema"}

	srcTables, err := src.Tables(ctx)
	if err != nil {
		return failed("schema", fmt.Errorf("list source tables: %w", err))
	}
	tgtTables, err := tgt.Tables(ctx)
	if err != nil {
		return failed("schema", fmt.Errorf("list target tables: %w", err))
	}

	inSrc := make(map[string]bool)
	inTgt := make(map[string]bool)
	for _, t := range srcTables {
		if !m.IgnoredTable(t.Schema, t.Name) {
			inSrc[t.Key()] = true
		}
	}
	for _, t := range tgtTables {
		if !m.IgnoredTable(t.Schema, t.Name) {
			inTgt[t.Key()] = true
		}
	}

	for _, key := range sortedKeys(inSrc) {
		if !inTgt[key] {
			res.Findings = append(res.Findings, report.Finding{Scope: key, Kind: "table_missing_in_target"})
		}
	}
	for _, key := range sortedKeys(inTgt) {
		if !inSrc[key] {
			res.Findings = append(res.Findings, report.Finding{Scope: key, Kind: "table_missing_in_source"})
		}
	}

	// Columns are only compared for tables that exist on both sides; a
	// missing table is already reported once above.
	srcCols, err := src.Columns(ctx)
	if err != nil {
		return failed("schema", fmt.Errorf("list source columns: %w", err))
	}
	tgtCols, err := tgt.Columns(ctx)
	if err != nil {
		return failed("schema", fmt.Errorf("list target columns: %w", err))
	}
	tgtColMap := make(map[string]postgres.Column, len(tgtCols))
	for _, c := range tgtCols {
		tgtColMap[c.Key()] = c
	}
	srcColMap := make(map[string]postgres.Column, len(srcCols))
	for _, c := range srcCols {
		srcColMap[c.Key()] = c
	}

	colCompare := 0
	for _, key := range sortedTableColumns(srcCols, m, inSrc, inTgt) {
		col := srcColMap[key]
		other, ok := tgtColMap[key]
		if !ok {
			res.Findings = append(res.Findings, report.Finding{Scope: key, Kind: "missing_in_target"})
			continue
		}
		colCompare++
		if col.Type != other.Type {
			res.Findings = append(res.Findings, report.Finding{
				Scope: key, Kind: "type_mismatch",
				Detail: fmt.Sprintf("source %s · target %s", col.Type, other.Type),
			})
			// Default expressions carry the type's cast ("'pending'::text" vs
			// "'pending'::character varying"); comparing them after a type
			// change only adds noise.
			continue
		}
		if col.Nullable != other.Nullable {
			res.Findings = append(res.Findings, report.Finding{
				Scope: key, Kind: "nullable_mismatch",
				Detail: fmt.Sprintf("source %s · target %s", col.Nullable, other.Nullable),
			})
		}
		if col.Default != other.Default {
			res.Findings = append(res.Findings, report.Finding{
				Scope: key, Kind: "default_mismatch",
				Detail: fmt.Sprintf("source %q · target %q", col.Default, other.Default),
			})
		}
	}
	for _, key := range sortedKeys(tgtColMap) {
		col := tgtColMap[key]
		if !inSrc[col.Schema+"."+col.Table] || !inTgt[col.Schema+"."+col.Table] {
			continue
		}
		if _, ok := srcColMap[key]; !ok {
			res.Findings = append(res.Findings, report.Finding{Scope: key, Kind: "missing_in_source"})
		}
	}

	srcIdx, err := src.Indexes(ctx)
	if err != nil {
		return failed("schema", fmt.Errorf("list source indexes: %w", err))
	}
	tgtIdx, err := tgt.Indexes(ctx)
	if err != nil {
		return failed("schema", fmt.Errorf("list target indexes: %w", err))
	}
	tgtIdxMap := make(map[string]postgres.Index, len(tgtIdx))
	for _, i := range tgtIdx {
		if inSrc[i.Schema+"."+i.Table] && inTgt[i.Schema+"."+i.Table] {
			tgtIdxMap[i.Key()] = i
		}
	}
	srcIdxMap := make(map[string]postgres.Index, len(srcIdx))
	for _, i := range srcIdx {
		if inSrc[i.Schema+"."+i.Table] && inTgt[i.Schema+"."+i.Table] {
			srcIdxMap[i.Key()] = i
		}
	}
	idxCompare := 0
	for _, key := range sortedKeys(srcIdxMap) {
		idx := srcIdxMap[key]
		other, ok := tgtIdxMap[key]
		if !ok {
			res.Findings = append(res.Findings, report.Finding{Scope: key, Kind: "index_missing_in_target"})
			continue
		}
		idxCompare++
		if normalize(idx.Def) != normalize(other.Def) {
			res.Findings = append(res.Findings, report.Finding{
				Scope: key, Kind: "index_definition_differs",
				Detail: fmt.Sprintf("%s · %s", truncate(idx.Def, 90), truncate(other.Def, 90)),
			})
		}
	}
	for _, key := range sortedKeys(tgtIdxMap) {
		if _, ok := srcIdxMap[key]; !ok {
			res.Findings = append(res.Findings, report.Finding{Scope: key, Kind: "index_missing_in_source"})
		}
	}

	srcSeq, err := src.Sequences(ctx)
	if err != nil {
		return failed("schema", fmt.Errorf("list source sequences: %w", err))
	}
	tgtSeq, err := tgt.Sequences(ctx)
	if err != nil {
		return failed("schema", fmt.Errorf("list target sequences: %w", err))
	}
	srcSeqSet := make(map[string]bool, len(srcSeq))
	for _, s := range srcSeq {
		if s.Owner != "" && (!inSrc[s.Owner] || !inTgt[s.Owner]) {
			continue // the missing table is already reported on its own
		}
		srcSeqSet[s.Key()] = true
	}
	tgtSeqSet := make(map[string]bool, len(tgtSeq))
	for _, s := range tgtSeq {
		if s.Owner != "" && (!inSrc[s.Owner] || !inTgt[s.Owner]) {
			continue
		}
		tgtSeqSet[s.Key()] = true
	}
	for _, key := range sortedKeys(srcSeqSet) {
		if !tgtSeqSet[key] {
			res.Findings = append(res.Findings, report.Finding{Scope: key, Kind: "sequence_missing_in_target"})
		}
	}
	for _, key := range sortedKeys(tgtSeqSet) {
		if !srcSeqSet[key] {
			res.Findings = append(res.Findings, report.Finding{Scope: key, Kind: "sequence_missing_in_source"})
		}
	}

	res.Notes = []string{fmt.Sprintf("%d tables", len(inSrc)), fmt.Sprintf("%d columns", colCompare),
		fmt.Sprintf("%d indexes", idxCompare), fmt.Sprintf("%d sequences", len(srcSeqSet))}
	res.Status = status(res.Findings)
	return res
}

func checkData(ctx context.Context, m *config.Manifest, src, tgt *postgres.Client) report.CheckResult {
	res := report.CheckResult{Check: "data"}

	srcTables, err := src.Tables(ctx)
	if err != nil {
		return failed("data", fmt.Errorf("list source tables: %w", err))
	}
	tgtTables, err := tgt.Tables(ctx)
	if err != nil {
		return failed("data", fmt.Errorf("list target tables: %w", err))
	}
	inTgt := make(map[string]bool, len(tgtTables))
	for _, t := range tgtTables {
		if !m.IgnoredTable(t.Schema, t.Name) {
			inTgt[t.Key()] = true
		}
	}

	var compared int
	var totalRows int64
	var queryErr bool
	for _, t := range srcTables {
		if m.IgnoredTable(t.Schema, t.Name) {
			continue
		}
		if !inTgt[t.Key()] {
			res.Findings = append(res.Findings, report.Finding{Scope: t.Key(), Kind: "table_missing_in_target"})
			continue
		}

		srcRows, srcSum, err := src.TableStats(ctx, t.Schema, t.Name)
		if err != nil {
			queryErr = true
			res.Findings = append(res.Findings, report.Finding{
				Scope: t.Key(), Kind: "query_failed",
				Detail: fmt.Sprintf("source: %v", err),
			})
			continue
		}
		tgtRows, tgtSum, err := tgt.TableStats(ctx, t.Schema, t.Name)
		if err != nil {
			queryErr = true
			res.Findings = append(res.Findings, report.Finding{
				Scope: t.Key(), Kind: "query_failed",
				Detail: fmt.Sprintf("target: %v", err),
			})
			continue
		}

		compared++
		totalRows += srcRows
		if srcRows != tgtRows {
			res.Findings = append(res.Findings, report.Finding{
				Scope: t.Key(), Kind: "row_count_mismatch",
				Detail: fmt.Sprintf("source %d · target %d", srcRows, tgtRows),
			})
			continue
		}
		if srcSum != tgtSum {
			res.Findings = append(res.Findings, report.Finding{
				Scope: t.Key(), Kind: "checksum_mismatch",
				Detail: fmt.Sprintf("source %s · target %s", shortHash(srcSum), shortHash(tgtSum)),
			})
		}
	}

	res.Notes = []string{fmt.Sprintf("%d tables", compared), fmt.Sprintf("%d rows", totalRows)}
	res.Status = status(res.Findings)
	if queryErr {
		res.Status = report.StatusError
	}
	return res
}

func checkFiles(m *config.Manifest) report.CheckResult {
	res := report.CheckResult{Check: "files"}

	src, err := files.Scan(m.Source.Files)
	if err != nil {
		return failed("files", fmt.Errorf("scan source: %w", err))
	}
	tgt, err := files.Scan(m.Target.Files)
	if err != nil {
		return failed("files", fmt.Errorf("scan target: %w", err))
	}

	for _, d := range files.Compare(src, tgt) {
		if m.IgnoredFile(d.Key) {
			continue
		}
		res.Findings = append(res.Findings, report.Finding{Scope: d.Key, Kind: d.Problem, Detail: d.Detail})
	}

	res.Notes = []string{fmt.Sprintf("%d files", len(src))}
	res.Status = status(res.Findings)
	return res
}

func checkConfig(m *config.Manifest) report.CheckResult {
	res := report.CheckResult{Check: "config"}

	keys := 0
	for i := range m.Source.Env {
		if i >= len(m.Target.Env) {
			break
		}
		srcPath := m.Source.Env[i]
		tgtPath := m.Target.Env[i]
		scope := filepath.Base(srcPath)
		if len(m.Source.Env) > 1 {
			scope = fmt.Sprintf("%s/%s", scope, filepath.Base(tgtPath))
		}

		diffs, err := envfile.Compare(srcPath, tgtPath)
		if err != nil {
			res.Findings = append(res.Findings, report.Finding{Scope: scope, Kind: "read_failed", Detail: err.Error()})
			continue
		}
		count, err := envfile.Keys(srcPath)
		if err == nil {
			keys += len(count)
		}
		for _, d := range diffs {
			res.Findings = append(res.Findings, report.Finding{Scope: scope, Kind: d.Problem, Detail: d.Key})
		}
	}

	res.Notes = []string{fmt.Sprintf("%d keys", keys)}
	res.Status = status(res.Findings)
	return res
}

func sortedTableColumns(cols []postgres.Column, m *config.Manifest, inSrc, inTgt map[string]bool) []string {
	seen := make(map[string]bool)
	var keys []string
	for _, c := range cols {
		table := c.Schema + "." + c.Table
		if !inSrc[table] || !inTgt[table] {
			continue
		}
		if m.IgnoredTable(c.Schema, c.Table) {
			continue
		}
		if !seen[c.Key()] {
			seen[c.Key()] = true
			keys = append(keys, c.Key())
		}
	}
	sort.Strings(keys)
	return keys
}

func failed(check string, err error) report.CheckResult {
	return report.CheckResult{Check: check, Status: report.StatusError, Error: err.Error()}
}

func status(findings []report.Finding) report.Status {
	if len(findings) > 0 {
		return report.StatusDiff
	}
	return report.StatusOK
}

func normalize(s string) string { return strings.Join(strings.Fields(s), " ") }

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

func shortHash(s string) string {
	if len(s) <= 12 {
		return s
	}
	return s[:12]
}

func sortedKeys[T any](m map[string]T) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func sideLabel(e config.Endpoint) string {
	var parts []string
	if e.Postgres != "" {
		parts = append(parts, config.RedactDSN(e.Postgres))
	}
	for _, f := range e.Files {
		parts = append(parts, "files:"+filepath.Base(f))
	}
	for _, f := range e.Env {
		parts = append(parts, "env:"+filepath.Base(f))
	}
	if len(parts) == 0 {
		return "(none)"
	}
	return strings.Join(parts, " · ")
}
