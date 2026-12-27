// Package envfile compares the key sets of two .env-style files. Values are
// never read into the comparison output.
package envfile

import (
	"bufio"
	"fmt"
	"os"
	"sort"
	"strings"
)

// Diff is one environment-key difference.
type Diff struct {
	Key     string
	Problem string // env_key_missing_in_target | env_key_missing_in_source
}

// Keys returns the sorted variable names defined in a .env-style file.
// Blank lines, comments, and "export " prefixes are ignored; values are
// discarded.
func Keys(path string) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	defer f.Close()

	seen := make(map[string]struct{})
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		key, _, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		if key == "" {
			continue
		}
		seen[key] = struct{}{}
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}

	keys := make([]string, 0, len(seen))
	for k := range seen {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys, nil
}

// Compare reports keys present on only one side.
func Compare(sourcePath, targetPath string) ([]Diff, error) {
	src, err := Keys(sourcePath)
	if err != nil {
		return nil, err
	}
	dst, err := Keys(targetPath)
	if err != nil {
		return nil, err
	}

	inSrc := toSet(src)
	inDst := toSet(dst)

	var diffs []Diff
	for _, k := range src {
		if _, ok := inDst[k]; !ok {
			diffs = append(diffs, Diff{Key: k, Problem: "env_key_missing_in_target"})
		}
	}
	for _, k := range dst {
		if _, ok := inSrc[k]; !ok {
			diffs = append(diffs, Diff{Key: k, Problem: "env_key_missing_in_source"})
		}
	}
	return diffs, nil
}

func toSet(keys []string) map[string]struct{} {
	set := make(map[string]struct{}, len(keys))
	for _, k := range keys {
		set[k] = struct{}{}
	}
	return set
}
