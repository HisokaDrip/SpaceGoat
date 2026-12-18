//go:build windows

package scan

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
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

// A sparse file can say 1 GB but use almost nothing. SpaceGoat must count
// what it really takes on the disk.
func TestSparseFileCountsRealSize(t *testing.T) {
	root := t.TempDir()
	p := filepath.Join(root, "sparse.vhdx")
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	const fsctlSetSparse = 0x900C4
	var ret uint32
	if err := windows.DeviceIoControl(windows.Handle(f.Fd()), fsctlSetSparse, nil, 0, nil, 0, &ret, nil); err != nil {
		f.Close()
		t.Skipf("can't make a sparse file here: %v", err)
	}
	if _, err := f.Write(make([]byte, 64*1024)); err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(1 << 30); err != nil {
		t.Fatal(err)
	}
	f.Close()
	write(t, filepath.Join(root, "normal.bin"), 5000)

	res, err := Scan(context.Background(), []string{root}, Options{Workers: 2})
	if err != nil {
		t.Fatal(err)
	}
	if res.Root.Size >= 10<<20 {
		t.Fatalf("sparse 1 GB file counted as %d bytes; want its real size (well under 10 MB)", res.Root.Size)
	}
	if res.Root.Size < 5000 {
		t.Fatalf("total %d is too small; the normal file must still count", res.Root.Size)
	}
	t.Logf("folder with a 1 GB sparse file counted as %d bytes", res.Root.Size)
}
