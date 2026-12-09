//go:build windows

package platform

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDrives(t *testing.T) {
	ds := Drives()
	if len(ds) == 0 {
		t.Fatal("no drives found")
	}
	found := false
	for _, d := range ds {
		t.Logf("%s %q %s %s total=%d free=%d", d.Path, d.Label, d.FS, d.Kind, d.Total, d.Free)
		if d.Kind == "fixed" && d.Total > 0 {
			found = true
		}
	}
	if !found {
		t.Fatal("no fixed drive with a size")
	}
}

func TestIsProtected(t *testing.T) {
	sys := os.Getenv("SystemRoot")
	profile := os.Getenv("USERPROFILE")
	cases := map[string]bool{
		`C:\`:                                   true,
		sys:                                     true,
		filepath.Join(sys, "System32"):          true,
		filepath.Join(sys, "System32", "x.dll"): true,
		os.Getenv("ProgramFiles"):               true,
		profile:                                 true,
		filepath.Join(profile, "Downloads"):     true,
		filepath.Join(profile, "Downloads", "movie.mp4"): false,
		`C:\pagefile.sys`:                       true,
		`D:\System Volume Information`:          true,
		`D:\Games\big.iso`:                      false,
		filepath.Join(os.Getenv("ProgramFiles"), "SomeOldApp"): false,
	}
	for p, want := range cases {
		if got := IsProtected(p); got != want {
			t.Errorf("IsProtected(%q) = %v, want %v", p, got, want)
		}
	}
}

func TestMoveToTrashAndRecycleBin(t *testing.T) {
	if _, _, err := RecycleBin(); err != nil {
		t.Fatalf("RecycleBin: %v", err)
	}
	f := filepath.Join(t.TempDir(), "spacegoat-trash-test.txt")
	if err := os.WriteFile(f, []byte("bye"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := MoveToTrash(f); err != nil {
		t.Fatalf("MoveToTrash: %v", err)
	}
	if _, err := os.Stat(f); err == nil {
		t.Fatal("file still exists after MoveToTrash")
	}
}

func TestFileKeyHardLink(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a.bin")
	b := filepath.Join(dir, "b.bin")
	c := filepath.Join(dir, "c.bin")
	os.WriteFile(a, []byte("same"), 0o644)
	os.WriteFile(c, []byte("same"), 0o644)
	if err := os.Link(a, b); err != nil {
		t.Fatal(err)
	}
	ka, _ := FileKey(a)
	kb, _ := FileKey(b)
	kc, _ := FileKey(c)
	if ka == "" || ka != kb {
		t.Fatalf("hard links should share a key: %q %q", ka, kb)
	}
	if ka == kc {
		t.Fatal("different files should have different keys")
	}
}
