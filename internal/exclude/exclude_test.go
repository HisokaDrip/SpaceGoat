package exclude

import (
	"os"
	"path/filepath"
	"testing"
)

func TestClassifyAndMatch(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "Games")
	os.MkdirAll(sub, 0o755)
	file := filepath.Join(dir, "big.iso")
	os.WriteFile(file, []byte("x"), 0o644)

	cases := map[string]string{sub: "folder", file: "file", "node_modules": "pattern", "*.ISO": "pattern"}
	if filepath.Separator == '/' {
		cases["/"] = "drive"
	}
	var rules []Rule
	for in, want := range cases {
		r, err := Classify(in)
		if err != nil {
			t.Fatalf("Classify(%q): %v", in, err)
		}
		if r.Kind != want {
			t.Fatalf("Classify(%q) kind = %s, want %s", in, r.Kind, want)
		}
		if r.Kind != "drive" {
			rules = append(rules, r)
		}
	}
	for _, bad := range []string{"", "   ", `some\relative\path`, "/does/not/exist/at/all"} {
		if _, err := Classify(bad); err == nil {
			t.Fatalf("Classify(%q) should fail", bad)
		}
	}

	m := New(rules)
	if !m.Exact(sub) || !m.Exact(sub+string(filepath.Separator)) {
		t.Fatal("folder should match exactly, with or without trailing separator")
	}
	if !m.Covers(filepath.Join(sub, "Steam", "x.pak")) {
		t.Fatal("contents of an excluded folder are covered")
	}
	if m.Covers(filepath.Join(dir, "GamesOther")) {
		t.Fatal("a sibling with a shared prefix must not be covered")
	}
	if !m.MayContain(dir) || m.MayContain(sub) {
		t.Fatal("MayContain wrong")
	}
	if !m.Name("node_modules") || !m.Name("Windows.iso") || m.Name("notes.txt") {
		t.Fatal("pattern matching wrong")
	}
	if !m.Covers(filepath.Join(dir, "proj", "node_modules", "react", "index.js")) {
		t.Fatal("pattern anywhere in the path should be covered")
	}
	if !Same(Rule{Path: "*.iso", Kind: "pattern"}, Rule{Path: "*.ISO", Kind: "pattern"}) {
		t.Fatal("patterns should compare case-insensitively")
	}
}

func TestEmptyMatcher(t *testing.T) {
	var m *Matcher
	if !m.Empty() || m.Covers("/x") || m.Name("x") || m.Exact("/x") || m.MayContain("/") {
		t.Fatal("nil matcher must match nothing")
	}
}
