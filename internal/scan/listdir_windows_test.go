//go:build windows

package scan

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestWindowsJunctionsAndLongPaths(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "real", "data.bin"), 4096)

	// A directory junction pointing at "real" must not be counted twice.
	out, err := exec.Command("cmd", "/c", "mklink", "/J", filepath.Join(root, "jn"), filepath.Join(root, "real")).CombinedOutput()
	if err != nil {
		t.Fatalf("mklink failed: %v %s", err, out)
	}

	// A path deeper than the classic 260-character limit.
	deep := root
	for i := 0; i < 12; i++ {
		deep = filepath.Join(deep, strings.Repeat("d", 30))
	}
	if err := os.MkdirAll(`\\?\`+deep, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(`\\?\`+filepath.Join(deep, "deep.txt"), make([]byte, 100), 0o644); err != nil {
		t.Fatal(err)
	}

	res, err := Scan(context.Background(), []string{root}, Options{Workers: 4})
	if err != nil {
		t.Fatal(err)
	}
	if res.Root.Size != 4096+100 {
		t.Fatalf("size = %d, want %d (junction counted or deep file missed)", res.Root.Size, 4096+100)
	}
	for _, d := range res.Root.Subdirs {
		if d.Name == "jn" {
			t.Fatal("junction should be skipped")
		}
	}
	if res.Denied != 0 {
		t.Fatalf("unexpected denied folders: %d", res.Denied)
	}
}

func TestScanDriveRootSmoke(t *testing.T) {
	if testing.Short() {
		t.Skip("short")
	}
	// Scanning the Windows folder exercises system files, reparse points and
	// access-denied folders; it must finish without error.
	win := os.Getenv("SystemRoot")
	res, err := Scan(context.Background(), []string{filepath.Join(win, "System32", "drivers")}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Root.Files == 0 || res.Root.Size == 0 {
		t.Fatalf("nothing found in drivers folder: %+v", res.Root)
	}
}
