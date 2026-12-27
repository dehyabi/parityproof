package files

import (
	"os"
	"path/filepath"
	"testing"
)

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestScanAndCompare(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "source")
	tgt := filepath.Join(root, "target")

	writeFile(t, filepath.Join(src, "same.txt"), "identical")
	writeFile(t, filepath.Join(src, "changed.txt"), "aaaaaaaa")
	writeFile(t, filepath.Join(src, "sized.txt"), "1234567890")
	writeFile(t, filepath.Join(src, "only-source.txt"), "here")

	writeFile(t, filepath.Join(tgt, "same.txt"), "identical")
	writeFile(t, filepath.Join(tgt, "changed.txt"), "bbbbbbbb")
	writeFile(t, filepath.Join(tgt, "sized.txt"), "12345")
	writeFile(t, filepath.Join(tgt, "only-target.txt"), "there")

	source, err := Scan([]string{src})
	if err != nil {
		t.Fatalf("scan source: %v", err)
	}
	target, err := Scan([]string{tgt})
	if err != nil {
		t.Fatalf("scan target: %v", err)
	}

	got := make(map[string]string)
	for _, d := range Compare(source, target) {
		got[d.Key] = d.Problem
	}

	want := map[string]string{
		"changed.txt":     "content_mismatch",
		"sized.txt":       "size_mismatch",
		"only-source.txt": "missing_in_target",
		"only-target.txt": "missing_in_source",
	}
	if len(got) != len(want) {
		t.Fatalf("diffs = %v, want %v", got, want)
	}
	for key, problem := range want {
		if got[key] != problem {
			t.Errorf("%s = %q, want %q", key, got[key], problem)
		}
	}
}

func TestScanMultipleRootsPrefixesIndex(t *testing.T) {
	root := t.TempDir()
	a := filepath.Join(root, "a")
	b := filepath.Join(root, "b")
	writeFile(t, filepath.Join(a, "x.txt"), "1")
	writeFile(t, filepath.Join(b, "x.txt"), "2")

	entries, err := Scan([]string{a, b})
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"0/x.txt", "1/x.txt"} {
		if _, ok := entries[key]; !ok {
			t.Errorf("missing key %q in %v", key, keysOf(entries))
		}
	}
}

func TestScanRejectsNonDirectory(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "f.txt")
	writeFile(t, file, "x")
	if _, err := Scan([]string{file}); err == nil {
		t.Fatal("expected an error for a file root")
	}
}

func keysOf(m map[string]Entry) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
