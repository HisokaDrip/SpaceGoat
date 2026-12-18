//go:build !windows

package platform

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// Setup is called once at start-up.
func Setup() {}

// Drives lists a few useful roots on non-Windows systems (used by the
// browser-based development harness).
func Drives() []Drive {
	var out []Drive
	roots := []string{"/", os.Getenv("HOME")}
	if fake := os.Getenv("SPACEGOAT_FAKE_DRIVES"); fake != "" {
		roots = strings.Split(fake, ",") // dev harness: pretend these folders are drives
	}
	for i, p := range roots {
		if p == "" {
			continue
		}
		var st syscall.Statfs_t
		if err := syscall.Statfs(p, &st); err != nil {
			continue
		}
		out = append(out, Drive{
			Path: p, Label: []string{"System", "Data", "Games", "Backup"}[i%4], FS: "ext4", Kind: "fixed",
			Total: int64(st.Blocks) * st.Bsize, Free: int64(st.Bavail) * st.Bsize,
		})
	}
	return out
}

func trashDir() string { return filepath.Join(os.TempDir(), "spacegoat-trash") }

// MoveToTrash moves the item into a private trash folder (dev harness only).
func MoveToTrash(path string) error {
	if err := os.MkdirAll(trashDir(), 0o755); err != nil {
		return err
	}
	dst := filepath.Join(trashDir(), fmt.Sprintf("%d-%s", time.Now().UnixNano(), filepath.Base(path)))
	return os.Rename(path, dst)
}

// DeletePermanently removes a file or folder.
func DeletePermanently(path string) error { return os.RemoveAll(path) }

// Reveal opens the file manager (best effort).
func Reveal(path string) error { return exec.Command("xdg-open", filepath.Dir(path)).Start() }

// OpenFolder opens a folder in the file manager (best effort).
func OpenFolder(path string) error { return exec.Command("xdg-open", path).Start() }

// IsAdmin reports whether the process runs as root.
func IsAdmin() bool { return os.Geteuid() == 0 }

// RelaunchAsAdmin is not supported outside Windows.
func RelaunchAsAdmin() error { return errors.New("only supported on Windows") }

// OpenURI opens a URI through the desktop (best effort).
func OpenURI(target string) error { return exec.Command("xdg-open", target).Start() }

// RecycleBin returns the size of the dev trash folder.
func RecycleBin() (size, items int64, err error) {
	_ = filepath.WalkDir(trashDir(), func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			if info, e := d.Info(); e == nil {
				size += info.Size()
				items++
			}
		}
		return nil
	})
	return size, items, nil
}

// EmptyRecycleBin empties the dev trash folder.
func EmptyRecycleBin() error { return os.RemoveAll(trashDir()) }

// FileKey returns device+inode so hard links are recognised.
func FileKey(path string) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if st, ok := info.Sys().(*syscall.Stat_t); ok {
		return fmt.Sprintf("%d:%d", st.Dev, st.Ino), nil
	}
	return path, nil
}

func protectedExact() []string {
	h := os.Getenv("HOME")
	return []string{"/home", "/root", h, "/usr", "/etc", "/var", "/opt", "/bin", "/sbin", "/lib", "/lib64"}
}

func protectedTree() []string {
	return []string{"/proc", "/sys", "/dev", "/boot", "/usr", "/etc", "/bin", "/sbin", "/lib", "/lib64", "/run"}
}

// SystemFolderNames lists folder names the duplicate finder skips by default.
func SystemFolderNames() []string {
	return []string{"proc", "sys", "dev", "usr", "lib", "node_modules", ".git", "site-packages", ".venv", "venv", "__pycache__", ".cache"}
}

// CaseInsensitive is false on Linux.
const CaseInsensitive = false

// DiskSize is how much space a file really takes on the disk. A sparse file
// can say 500 GB but use only 10 MB.
func DiskSize(path string, info os.FileInfo) int64 {
	size := info.Size()
	if st, ok := info.Sys().(*syscall.Stat_t); ok && st.Blocks*512 < size {
		return st.Blocks * 512
	}
	return size
}
