package envfile

import (
	"os"
	"path/filepath"
	"testing"
)

func write(t *testing.T, name, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestKeysIgnoresCommentsAndValues(t *testing.T) {
	path := write(t, ".env", `
# comment
DATABASE_URL=postgres://user:secret@host/db

export API_KEY=abc123
EMPTY=
not a key
`)
	keys, err := Keys(path)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"API_KEY", "DATABASE_URL", "EMPTY"}
	if len(keys) != len(want) {
		t.Fatalf("keys = %v, want %v", keys, want)
	}
	for i := range want {
		if keys[i] != want[i] {
			t.Fatalf("keys = %v, want %v", keys, want)
		}
	}
}

func TestCompareReportsKeyOnlyDiffs(t *testing.T) {
	src := write(t, ".env", "A=1\nB=2\nC=3\n")
	tgt := write(t, ".env", "A=9\nC=3\nD=4\n")

	diffs, err := Compare(src, tgt)
	if err != nil {
		t.Fatal(err)
	}
	got := make(map[string]string)
	for _, d := range diffs {
		got[d.Key] = d.Problem
	}
	if got["B"] != "env_key_missing_in_target" {
		t.Errorf("B = %q", got["B"])
	}
	if got["D"] != "env_key_missing_in_source" {
		t.Errorf("D = %q", got["D"])
	}
	if _, ok := got["A"]; ok {
		t.Error("A has a different value but the same key; it must not be reported")
	}
}
