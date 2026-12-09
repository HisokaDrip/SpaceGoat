// Package scan walks a folder tree in parallel and keeps a compact
// in-memory model of it (folders as nodes, files as small value structs).
package scan

import (
	"path/filepath"
	"sort"
	"strings"
)

// File is a single file inside a Dir. Kept small on purpose: a full drive
// can hold millions of these.
type File struct {
	Name string
	Size int64
	Mod  int64 // unix seconds
}

// Dir is a folder node. Size/Files/Dirs/Mod are subtree totals once the
// scan has finished.
type Dir struct {
	ID       int32
	Name     string // for the root this is the full path
	Parent   *Dir
	Size     int64
	Files    int64
	Dirs     int64
	Mod      int64
	Denied   bool
	Removed  bool
	Virtual  bool // the "This PC" node that holds several drives
	Subdirs  []*Dir
	FileList []File
}

// Path rebuilds the absolute path of the folder.
func (d *Dir) Path() string {
	if d.Parent == nil {
		if d.Virtual {
			return ""
		}
		return d.Name
	}
	var parts []string
	n := d
	for n.Parent != nil {
		parts = append(parts, n.Name)
		n = n.Parent
	}
	for i, j := 0, len(parts)-1; i < j; i, j = i+1, j-1 {
		parts[i], parts[j] = parts[j], parts[i]
	}
	if n.Virtual {
		return filepath.Join(parts...) // parts[0] is the drive root, e.g. "C:\"
	}
	return filepath.Join(append([]string{n.Name}, parts...)...)
}

// Depth returns how many levels below the scan root the folder sits.
func (d *Dir) Depth() int {
	n := 0
	for p := d.Parent; p != nil; p = p.Parent {
		n++
	}
	return n
}

// finalize assigns IDs, computes subtree totals and sorts children by size.
// It returns every folder in breadth-first order so that index[id] == dir.
func finalize(root *Dir) []*Dir {
	order := []*Dir{root}
	for i := 0; i < len(order); i++ {
		order = append(order, order[i].Subdirs...)
	}
	for i, d := range order {
		d.ID = int32(i)
	}
	for i := len(order) - 1; i >= 0; i-- {
		d := order[i]
		var size, files, dirs int64
		mod := d.Mod
		for _, f := range d.FileList {
			size += f.Size
			if f.Mod > mod {
				mod = f.Mod
			}
		}
		files = int64(len(d.FileList))
		for _, c := range d.Subdirs {
			size += c.Size
			files += c.Files
			dirs += c.Dirs + 1
			if c.Mod > mod {
				mod = c.Mod
			}
		}
		d.Size, d.Files, d.Dirs, d.Mod = size, files, dirs, mod
		sort.Slice(d.Subdirs, func(a, b int) bool { return d.Subdirs[a].Size > d.Subdirs[b].Size })
		sort.Slice(d.FileList, func(a, b int) bool { return d.FileList[a].Size > d.FileList[b].Size })
	}
	return order
}

// Ext returns the lower-case extension of a file name without the dot, or
// "" when the name has no sensible extension.
func Ext(name string) string {
	i := strings.LastIndexByte(name, '.')
	if i <= 0 || i == len(name)-1 {
		return ""
	}
	e := name[i+1:]
	if len(e) > 12 || strings.ContainsAny(e, " ()[]") {
		return ""
	}
	return strings.ToLower(e)
}
