package scan

import (
	"container/heap"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// Item is one row in a folder listing or a file list.
type Item struct {
	Kind   string `json:"t"` // d = folder, f = file, g = group of small items
	ID     int32  `json:"id"`
	Name   string `json:"name"`
	Path   string `json:"path,omitempty"`
	Size   int64  `json:"size"`
	Files  int64  `json:"files,omitempty"`
	Dirs   int64  `json:"dirs,omitempty"`
	Mod    int64  `json:"mod,omitempty"`
	Ext    string `json:"ext,omitempty"`
	Cat    string `json:"cat,omitempty"`
	Count  int64  `json:"count,omitempty"`
	Denied bool   `json:"denied,omitempty"`
	Prot   bool   `json:"prot,omitempty"`
}

// Crumb is one step of the breadcrumb trail.
type Crumb struct {
	ID   int32  `json:"id"`
	Name string `json:"name"`
}

// DirView is everything the explorer needs to show one folder.
type DirView struct {
	ID        int32   `json:"id"`
	Name      string  `json:"name"`
	Path      string  `json:"path"`
	Size      int64   `json:"size"`
	Files     int64   `json:"files"`
	Dirs      int64   `json:"dirs"`
	Mod       int64   `json:"mod"`
	Denied    bool    `json:"denied"`
	ParentID  int32   `json:"parentId"`
	RootSize  int64   `json:"rootSize"`
	Crumbs    []Crumb `json:"crumbs"`
	Items     []Item  `json:"items"`
	Total     int     `json:"total"`
	Truncated bool    `json:"truncated"`
}

// MaxListItems caps how many rows one folder view returns; the rest are
// folded into a single "smaller items" row.
const MaxListItems = 4000

// View builds the listing for d. protect reports paths Windows needs.
func View(d *Dir, root *Dir, protect func(string) bool) *DirView {
	path := d.Path()
	v := &DirView{
		ID: d.ID, Name: displayName(d), Path: path, Size: d.Size, Files: d.Files,
		Dirs: d.Dirs, Mod: d.Mod, Denied: d.Denied, ParentID: -1, RootSize: root.Size,
	}
	if d.Parent != nil {
		v.ParentID = d.Parent.ID
	}
	for n := d; n != nil; n = n.Parent {
		v.Crumbs = append(v.Crumbs, Crumb{ID: n.ID, Name: displayName(n)})
	}
	for i, j := 0, len(v.Crumbs)-1; i < j; i, j = i+1, j-1 {
		v.Crumbs[i], v.Crumbs[j] = v.Crumbs[j], v.Crumbs[i]
	}

	total := len(d.Subdirs) + len(d.FileList)
	v.Total = total
	items := make([]Item, 0, min(total, MaxListItems+1))
	si, fi := 0, 0
	var restSize, restCount int64
	for si < len(d.Subdirs) || fi < len(d.FileList) {
		takeDir := fi >= len(d.FileList) || (si < len(d.Subdirs) && d.Subdirs[si].Size >= d.FileList[fi].Size)
		if len(items) >= MaxListItems {
			if takeDir {
				restSize += d.Subdirs[si].Size
				si++
			} else {
				restSize += d.FileList[fi].Size
				fi++
			}
			restCount++
			continue
		}
		if takeDir {
			c := d.Subdirs[si]
			si++
			p := filepath.Join(path, c.Name)
			items = append(items, Item{Kind: "d", ID: c.ID, Name: c.Name, Path: p, Size: c.Size,
				Files: c.Files, Dirs: c.Dirs, Mod: c.Mod, Denied: c.Denied, Prot: protect != nil && protect(p)})
		} else {
			f := d.FileList[fi]
			fi++
			p := filepath.Join(path, f.Name)
			ext := Ext(f.Name)
			items = append(items, Item{Kind: "f", ID: -1, Name: f.Name, Path: p, Size: f.Size,
				Mod: f.Mod, Ext: ext, Cat: Category(ext), Prot: protect != nil && protect(p)})
		}
	}
	if restCount > 0 {
		v.Truncated = true
		items = append(items, Item{Kind: "g", ID: -1, Name: strconv.FormatInt(restCount, 10) + " smaller items",
			Size: restSize, Count: restCount})
	}
	v.Items = items
	return v
}

func displayName(d *Dir) string {
	if d.Virtual {
		return d.Name
	}
	if d.Parent == nil {
		return strings.TrimRight(d.Name, `\/`) + string(filepath.Separator)
	}
	return d.Name
}

// Arc is one segment of the radial chart.
type Arc struct {
	ID  int32  `json:"id"`
	N   string `json:"n"`
	S   int64  `json:"s"`
	K   string `json:"k"` // d, f, o (other)
	C   string `json:"c,omitempty"`
	Cnt int64  `json:"cnt,omitempty"`
	Ch  []*Arc `json:"ch,omitempty"`
}

// Arcs returns the chart data for d, depth rings deep. Items smaller than
// minFrac of d's size are folded into one "other" segment per parent.
func Arcs(d *Dir, depth int, minFrac float64) *Arc {
	minSize := int64(float64(d.Size) * minFrac)
	if minSize < 1 {
		minSize = 1
	}
	root := &Arc{ID: d.ID, N: displayName(d), S: d.Size, K: "d"}
	root.Ch = arcChildren(d, depth, minSize)
	return root
}

func arcChildren(d *Dir, depth int, minSize int64) []*Arc {
	if depth <= 0 || d.Size == 0 {
		return nil
	}
	var out []*Arc
	si, fi := 0, 0
	var restSize, restCount int64
	for si < len(d.Subdirs) || fi < len(d.FileList) {
		takeDir := fi >= len(d.FileList) || (si < len(d.Subdirs) && d.Subdirs[si].Size >= d.FileList[fi].Size)
		var size int64
		if takeDir {
			size = d.Subdirs[si].Size
		} else {
			size = d.FileList[fi].Size
		}
		if size < minSize || len(out) >= 240 {
			// Lists are sorted, so everything after this is smaller too.
			for ; si < len(d.Subdirs); si++ {
				restSize += d.Subdirs[si].Size
				restCount++
			}
			for ; fi < len(d.FileList); fi++ {
				restSize += d.FileList[fi].Size
				restCount++
			}
			break
		}
		if takeDir {
			c := d.Subdirs[si]
			si++
			out = append(out, &Arc{ID: c.ID, N: c.Name, S: c.Size, K: "d", Ch: arcChildren(c, depth-1, minSize)})
		} else {
			f := d.FileList[fi]
			fi++
			out = append(out, &Arc{ID: -1, N: f.Name, S: f.Size, K: "f", C: Category(Ext(f.Name))})
		}
	}
	if restSize >= minSize {
		out = append(out, &Arc{ID: -1, N: strconv.FormatInt(restCount, 10) + " smaller items", S: restSize, K: "o", Cnt: restCount})
	}
	return out
}

// ---- largest files -------------------------------------------------------

type fileRef struct {
	dir *Dir
	f   File
}

type minHeap []fileRef

func (h minHeap) Len() int            { return len(h) }
func (h minHeap) Less(i, j int) bool  { return h[i].f.Size < h[j].f.Size }
func (h minHeap) Swap(i, j int)       { h[i], h[j] = h[j], h[i] }
func (h *minHeap) Push(x interface{}) { *h = append(*h, x.(fileRef)) }
func (h *minHeap) Pop() interface{} {
	old := *h
	x := old[len(old)-1]
	*h = old[:len(old)-1]
	return x
}

// TopFiles returns the biggest files below root, optionally only one category.
func TopFiles(root *Dir, category string, limit int, protect func(string) bool) []Item {
	h := &minHeap{}
	walk(root, func(d *Dir) {
		for _, f := range d.FileList {
			if h.Len() >= limit && f.Size <= (*h)[0].f.Size {
				// FileList is sorted by size, nothing smaller will qualify.
				if category == "" {
					break
				}
				continue
			}
			if category != "" && Category(Ext(f.Name)) != category {
				continue
			}
			if h.Len() < limit {
				heap.Push(h, fileRef{d, f})
			} else if f.Size > (*h)[0].f.Size {
				(*h)[0] = fileRef{d, f}
				heap.Fix(h, 0)
			}
		}
	})
	refs := []fileRef(*h)
	sort.Slice(refs, func(i, j int) bool { return refs[i].f.Size > refs[j].f.Size })
	out := make([]Item, 0, len(refs))
	for _, r := range refs {
		p := filepath.Join(r.dir.Path(), r.f.Name)
		ext := Ext(r.f.Name)
		out = append(out, Item{Kind: "f", ID: -1, Name: r.f.Name, Path: p, Size: r.f.Size, Mod: r.f.Mod,
			Ext: ext, Cat: Category(ext), Prot: protect != nil && protect(p)})
	}
	return out
}

func walk(root *Dir, fn func(d *Dir)) {
	stack := []*Dir{root}
	for len(stack) > 0 {
		d := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		fn(d)
		stack = append(stack, d.Subdirs...)
	}
}

// Walk visits every folder below root (including root).
func Walk(root *Dir, fn func(d *Dir)) { walk(root, fn) }

// ---- file types ----------------------------------------------------------

// ExtStat is the total for one extension.
type ExtStat struct {
	Ext   string `json:"ext"`
	Cat   string `json:"cat"`
	Size  int64  `json:"size"`
	Count int64  `json:"count"`
}

// CatStat is the total for one category.
type CatStat struct {
	Cat   string `json:"cat"`
	Size  int64  `json:"size"`
	Count int64  `json:"count"`
}

// TypeStats summarises the scan by file type.
type TypeStats struct {
	Total int64     `json:"total"`
	Cats  []CatStat `json:"cats"`
	Exts  []ExtStat `json:"exts"`
}

// Types builds the per-extension and per-category totals.
func Types(root *Dir, maxExts int) *TypeStats {
	exts := map[string]*ExtStat{}
	walk(root, func(d *Dir) {
		for _, f := range d.FileList {
			e := Ext(f.Name)
			s := exts[e]
			if s == nil {
				s = &ExtStat{Ext: e, Cat: Category(e)}
				exts[e] = s
			}
			s.Size += f.Size
			s.Count++
		}
	})
	cats := map[string]*CatStat{}
	ts := &TypeStats{}
	list := make([]ExtStat, 0, len(exts))
	for _, s := range exts {
		list = append(list, *s)
		c := cats[s.Cat]
		if c == nil {
			c = &CatStat{Cat: s.Cat}
			cats[s.Cat] = c
		}
		c.Size += s.Size
		c.Count += s.Count
		ts.Total += s.Size
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Size > list[j].Size })
	if len(list) > maxExts {
		list = list[:maxExts]
	}
	ts.Exts = list
	for _, c := range cats {
		ts.Cats = append(ts.Cats, *c)
	}
	sort.Slice(ts.Cats, func(i, j int) bool { return ts.Cats[i].Size > ts.Cats[j].Size })
	return ts
}

// ---- tree edits after deleting -------------------------------------------

// Find locates the folder or file for path below root. It returns the
// folder that holds the item, plus either the subfolder or the file index.
func Find(root *Dir, path string) (parent *Dir, sub *Dir, fileIdx int, ok bool) {
	if root.Virtual {
		for _, c := range root.Subdirs {
			if filepath.Clean(c.Name) == filepath.Clean(path) || strings.EqualFold(filepath.Clean(c.Name), filepath.Clean(path)) {
				return root, c, -1, true
			}
			if p, s, fi, ok := findIn(c, path); ok {
				return p, s, fi, ok
			}
		}
		return nil, nil, -1, false
	}
	return findIn(root, path)
}

func findIn(root *Dir, path string) (parent *Dir, sub *Dir, fileIdx int, ok bool) {
	rootPath := root.Name
	rel, err := filepath.Rel(rootPath, path)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
		return nil, nil, -1, false
	}
	parts := strings.Split(rel, string(filepath.Separator))
	cur := root
	for i, part := range parts {
		last := i == len(parts)-1
		var next *Dir
		for _, c := range cur.Subdirs {
			if c.Name == part || strings.EqualFold(c.Name, part) {
				next = c
				break
			}
		}
		if last {
			if next != nil {
				return cur, next, -1, true
			}
			for fi, f := range cur.FileList {
				if f.Name == part || strings.EqualFold(f.Name, part) {
					return cur, nil, fi, true
				}
			}
			return nil, nil, -1, false
		}
		if next == nil {
			return nil, nil, -1, false
		}
		cur = next
	}
	return nil, nil, -1, false
}

// Remove drops the item at path from the tree and fixes the totals of every
// folder above it. index entries of removed folders are cleared.
func Remove(root *Dir, index []*Dir, path string) bool {
	parent, sub, fi, ok := Find(root, path)
	if !ok {
		return false
	}
	var size, files, dirs int64
	if sub != nil {
		size, files, dirs = sub.Size, sub.Files, sub.Dirs+1
		for i, c := range parent.Subdirs {
			if c == sub {
				parent.Subdirs = append(parent.Subdirs[:i], parent.Subdirs[i+1:]...)
				break
			}
		}
		walk(sub, func(d *Dir) {
			d.Removed = true
			if int(d.ID) < len(index) && index[d.ID] == d {
				index[d.ID] = nil
			}
		})
	} else {
		size, files = parent.FileList[fi].Size, 1
		parent.FileList = append(parent.FileList[:fi], parent.FileList[fi+1:]...)
	}
	for n := parent; n != nil; n = n.Parent {
		n.Size -= size
		n.Files -= files
		n.Dirs -= dirs
	}
	// Keep children ordered by size after the change.
	for n := parent; n != nil; n = n.Parent {
		if n.Parent != nil {
			p := n.Parent
			sort.SliceStable(p.Subdirs, func(a, b int) bool { return p.Subdirs[a].Size > p.Subdirs[b].Size })
		}
	}
	return true
}

// Prune removes every file and folder whose name match() accepts (used when
// a name pattern is excluded after a scan) and fixes the totals. It returns
// how many items were removed.
func Prune(root *Dir, index []*Dir, match func(name string, isDir bool) bool) int64 {
	var count int64
	stack := []*Dir{root}
	for len(stack) > 0 {
		d := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		var size, files, dirs int64
		kept := d.FileList[:0]
		for _, f := range d.FileList {
			if match(f.Name, false) {
				size += f.Size
				files++
				count++
			} else {
				kept = append(kept, f)
			}
		}
		d.FileList = kept
		var keptDirs []*Dir
		for _, c := range d.Subdirs {
			if !d.Virtual && match(c.Name, true) {
				size += c.Size
				files += c.Files
				dirs += c.Dirs + 1
				count++
				walk(c, func(x *Dir) {
					x.Removed = true
					if int(x.ID) < len(index) && index[x.ID] == x {
						index[x.ID] = nil
					}
				})
			} else {
				keptDirs = append(keptDirs, c)
			}
		}
		d.Subdirs = keptDirs
		if size != 0 || files != 0 || dirs != 0 {
			for n := d; n != nil; n = n.Parent {
				n.Size -= size
				n.Files -= files
				n.Dirs -= dirs
			}
		}
		stack = append(stack, d.Subdirs...)
	}
	walk(root, func(d *Dir) {
		sort.SliceStable(d.Subdirs, func(a, b int) bool { return d.Subdirs[a].Size > d.Subdirs[b].Size })
	})
	return count
}
