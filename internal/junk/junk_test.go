package junk

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestMeasureAndCleanKeepsFolderAndFreshFiles(t *testing.T) {
	dir := t.TempDir()
	cache := filepath.Join(dir, "App", "Cache")
	if err := os.MkdirAll(filepath.Join(cache, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	oldFile := filepath.Join(cache, "sub", "old.bin")
	newFile := filepath.Join(cache, "new.bin")
	os.WriteFile(oldFile, make([]byte, 1000), 0o644)
	os.WriteFile(newFile, make([]byte, 500), 0o644)
	past := time.Now().Add(-5 * time.Hour)
	os.Chtimes(oldFile, past, past)

	def := Def{ID: "t", Name: "test", Targets: []Target{{Pattern: cache, MinAge: 2 * time.Hour}}}
	f := Measure(context.Background(), def)
	if f.Size != 1000 || f.Files != 1 {
		t.Fatalf("measure: size=%d files=%d", f.Size, f.Files)
	}
	r := Clean(context.Background(), def)
	if r.Freed != 1000 || r.Deleted != 1 {
		t.Fatalf("clean: %+v", r)
	}
	if _, err := os.Stat(cache); err != nil {
		t.Fatal("the cache folder itself must stay")
	}
	if _, err := os.Stat(newFile); err != nil {
		t.Fatal("fresh files must stay")
	}
	if _, err := os.Stat(filepath.Join(cache, "sub")); err == nil {
		t.Fatal("emptied sub-folder should be removed")
	}
}

func TestUnsafeRootsRefused(t *testing.T) {
	if safeRoot(string(filepath.Separator)) {
		t.Fatal("root must be refused")
	}
	if _, ok := expandEnv(`%SPACEGOAT_SURELY_UNSET%\Temp`); ok {
		t.Fatal("missing env var must make the pattern unusable")
	}
}

func TestDefsMeasureWithoutError(t *testing.T) {
	found := MeasureAll(context.Background(), nil)
	for _, f := range found {
		if f.Size < 0 || f.Files < 0 {
			t.Fatalf("bad totals for %s", f.ID)
		}
	}
}
