//go:build !windows

package scan

import (
	"os"
	"syscall"
)

// LongPath is a no-op outside Windows.
func LongPath(p string) string { return p }

func listDir(path string, fn func(e entry)) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	ents, err := f.ReadDir(-1)
	for _, de := range ents {
		t := de.Type()
		e := entry{name: de.Name()}
		switch {
		case t&os.ModeSymlink != 0:
			e.skip = true
		case de.IsDir():
			e.isDir = true
			if info, ierr := de.Info(); ierr == nil {
				e.mod = info.ModTime().Unix()
			}
		case t.IsRegular():
			info, ierr := de.Info()
			if ierr != nil {
				continue
			}
			e.size = info.Size()
			// A sparse file can say 500 GB but really use 10 MB: count what it really takes.
			if st, ok := info.Sys().(*syscall.Stat_t); ok && st.Blocks*512 < e.size {
				e.size = st.Blocks * 512
			}
			e.mod = info.ModTime().Unix()
		default:
			e.skip = true // devices, sockets, pipes
		}
		fn(e)
	}
	return err
}
