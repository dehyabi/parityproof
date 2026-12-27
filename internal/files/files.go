// Package files fingerprints filesystem trees so two copies can be compared.
package files

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
)

// Entry is one file's fingerprint.
type Entry struct {
	Key  string
	Size int64
	Hash string
}

// Diff is one file-level difference.
type Diff struct {
	Key     string
	Problem string // missing_in_target | missing_in_source | size_mismatch | content_mismatch
	Detail  string
}

// Scan walks every root and returns entries keyed by path relative to the
// root. With a single root the key is the plain relative path ("invoices/a.pdf");
// with several roots it is prefixed by the root's position ("0/invoices/a.pdf").
// Source and target roots must therefore be listed in the same order.
func Scan(roots []string) (map[string]Entry, error) {
	out := make(map[string]Entry)
	for i, root := range roots {
		abs, err := filepath.Abs(root)
		if err != nil {
			return nil, fmt.Errorf("resolve %s: %w", root, err)
		}
		info, err := os.Stat(abs)
		if err != nil {
			return nil, fmt.Errorf("stat %s: %w", root, err)
		}
		if !info.IsDir() {
			return nil, fmt.Errorf("%s is not a directory", root)
		}

		err = filepath.WalkDir(abs, func(path string, d os.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if d.IsDir() {
				return nil
			}
			rel, err := filepath.Rel(abs, path)
			if err != nil {
				return err
			}
			key := filepath.ToSlash(rel)
			if len(roots) > 1 {
				key = filepath.ToSlash(fmt.Sprintf("%d/%s", i, rel))
			}
			hash, size, err := hashFile(path)
			if err != nil {
				return fmt.Errorf("hash %s: %w", path, err)
			}
			out[key] = Entry{Key: key, Size: size, Hash: hash}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

// Compare reports missing, extra, resized, and changed files. Results are
// sorted by key so output is stable.
func Compare(source, target map[string]Entry) []Diff {
	var diffs []Diff

	for key, src := range source {
		dst, ok := target[key]
		if !ok {
			diffs = append(diffs, Diff{Key: key, Problem: "missing_in_target"})
			continue
		}
		switch {
		case src.Size != dst.Size:
			diffs = append(diffs, Diff{
				Key:     key,
				Problem: "size_mismatch",
				Detail:  fmt.Sprintf("source %s · target %s", humanSize(src.Size), humanSize(dst.Size)),
			})
		case src.Hash != dst.Hash:
			diffs = append(diffs, Diff{
				Key:     key,
				Problem: "content_mismatch",
				Detail:  fmt.Sprintf("sha256 %s… vs %s…", short(src.Hash), short(dst.Hash)),
			})
		}
	}
	for key := range target {
		if _, ok := source[key]; !ok {
			diffs = append(diffs, Diff{Key: key, Problem: "missing_in_source"})
		}
	}

	sort.Slice(diffs, func(i, j int) bool {
		if diffs[i].Key != diffs[j].Key {
			return diffs[i].Key < diffs[j].Key
		}
		return diffs[i].Problem < diffs[j].Problem
	})
	return diffs
}

func hashFile(path string) (string, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()

	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}

func short(hash string) string {
	if len(hash) <= 12 {
		return hash
	}
	return hash[:12]
}

func humanSize(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), "KMGTPE"[exp])
}
