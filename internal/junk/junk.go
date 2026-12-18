// Package junk finds and removes files that pile up on their own: temp
// files, caches, crash dumps, update leftovers and the Recycle Bin.
package junk

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/HisokaDrip/SpaceGoat/internal/platform"
)

// Target is one place a category looks in.
type Target struct {
	Pattern string        // %ENV% variables and * wildcards allowed
	Files   bool          // the pattern matches files to delete; otherwise folders whose contents are emptied
	MinAge  time.Duration // only touch items older than this
}

// Def describes a junk category.
type Def struct {
	ID      string
	Name    string
	Desc    string
	Group   string // System, Browsers, Apps, Developer & AI
	Safety  string // safe | caution
	Admin   bool   // most of it needs administrator rights
	Default bool   // ticked by default
	Special string // "recyclebin" or "info"
	Note    string
	Targets []Target
}

// Found is a measured category, ready for the UI.
type Found struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Desc      string   `json:"desc"`
	Group     string   `json:"group"`
	Safety    string   `json:"safety"`
	Admin     bool     `json:"admin"`
	Default   bool     `json:"default"`
	Special   string   `json:"special,omitempty"`
	Note      string   `json:"note,omitempty"`
	Size      int64    `json:"size"`
	Files     int64    `json:"files"`
	Locations []string `json:"locations"`
}

// CleanResult reports what one category's cleaning freed.
type CleanResult struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Freed   int64  `json:"freed"`
	Deleted int64  `json:"deleted"`
	Skipped int64  `json:"skipped"`
	Error   string `json:"error,omitempty"`
}

// Defs returns the categories for this platform.
func Defs() []Def { return platformDefs() }

// ByID finds a definition.
func ByID(id string) (Def, bool) {
	for _, d := range Defs() {
		if d.ID == id {
			return d, true
		}
	}
	return Def{}, false
}

// expandEnv replaces %NAME% with environment values. ok is false when a
// variable is missing, so we never end up with paths like "\Temp".
func expandEnv(s string) (string, bool) {
	var b strings.Builder
	for {
		i := strings.IndexByte(s, '%')
		if i < 0 {
			b.WriteString(s)
			break
		}
		j := strings.IndexByte(s[i+1:], '%')
		if j < 0 {
			b.WriteString(s)
			break
		}
		name := s[i+1 : i+1+j]
		val := os.Getenv(name)
		if val == "" {
			return "", false
		}
		b.WriteString(s[:i])
		b.WriteString(val)
		s = s[i+2+j:]
	}
	if filepath.Separator == '/' {
		return os.ExpandEnv(b.String()), true
	}
	return b.String(), true
}

type resolved struct {
	path   string
	files  bool
	minAge time.Duration
}

// resolve turns a category's targets into existing paths, without
// duplicates and without anything that looks unsafe.
func resolve(d Def, skip func(string) bool) []resolved {
	seen := map[string]bool{}
	var out []resolved
	for _, t := range d.Targets {
		pat, ok := expandEnv(t.Pattern)
		if !ok || !filepath.IsAbs(pat) {
			continue
		}
		matches, err := filepath.Glob(pat)
		if err != nil {
			continue
		}
		for _, m := range matches {
			m = filepath.Clean(m)
			key := m
			if platform.CaseInsensitive {
				key = strings.ToLower(m)
			}
			if seen[key] || !safeRoot(m) || (skip != nil && skip(m)) {
				continue
			}
			info, err := os.Lstat(m)
			if err != nil || info.Mode()&os.ModeSymlink != 0 {
				continue
			}
			if t.Files == info.IsDir() {
				continue
			}
			seen[key] = true
			out = append(out, resolved{path: m, files: t.Files, minAge: t.MinAge})
		}
	}
	// Drop folders nested inside another folder of the same category.
	sort.Slice(out, func(i, j int) bool { return len(out[i].path) < len(out[j].path) })
	var final []resolved
	for _, r := range out {
		nested := false
		for _, f := range final {
			if !f.files && isInside(r.path, f.path) {
				nested = true
				break
			}
		}
		if !nested {
			final = append(final, r)
		}
	}
	return final
}

func isInside(p, dir string) bool {
	if platform.CaseInsensitive {
		p, dir = strings.ToLower(p), strings.ToLower(dir)
	}
	return strings.HasPrefix(p, dir+string(filepath.Separator))
}

// safeRoot refuses paths that are too shallow to be a cache folder.
func safeRoot(p string) bool {
	vol := filepath.VolumeName(p)
	rest := strings.Trim(strings.TrimPrefix(p, vol), `\/`)
	if rest == "" {
		return false
	}
	return len(strings.FieldsFunc(rest, func(r rune) bool { return r == '\\' || r == '/' })) >= 2 ||
		strings.EqualFold(rest, "tmp")
}

// Skip reports paths the user excluded; nil means nothing is excluded.
type Skip func(path string) bool

// Measure adds up what a category would remove.
func Measure(ctx context.Context, d Def, skip Skip) Found {
	f := Found{ID: d.ID, Name: d.Name, Desc: d.Desc, Group: d.Group, Safety: d.Safety, Admin: d.Admin,
		Default: d.Default, Special: d.Special, Note: d.Note, Locations: []string{}}
	if d.Special == "recyclebin" {
		size, items, err := platform.RecycleBin()
		if err == nil {
			f.Size, f.Files = size, items
		}
		f.Locations = append(f.Locations, "Recycle Bin (all drives)")
		return f
	}
	now := time.Now()
	for _, r := range resolve(d, skip) {
		if ctx.Err() != nil {
			break
		}
		f.Locations = append(f.Locations, r.path)
		if r.files {
			if info, err := os.Stat(r.path); err == nil && old(info, r.minAge, now) {
				f.Size += platform.DiskSize(r.path, info)
				f.Files++
			}
			continue
		}
		_ = filepath.WalkDir(r.path, func(p string, de fs.DirEntry, err error) error {
			if err != nil || ctx.Err() != nil {
				return nil
			}
			if skip != nil && p != r.path && skip(p) {
				if de.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			if de.Type()&(fs.ModeSymlink|fs.ModeIrregular) != 0 {
				if de.IsDir() {
					return fs.SkipDir // never measure through junctions
				}
				return nil
			}
			if de.IsDir() {
				return nil
			}
			info, err := de.Info()
			if err != nil || !old(info, r.minAge, now) {
				return nil
			}
			f.Size += platform.DiskSize(p, info)
			f.Files++
			return nil
		})
	}
	return f
}

func old(info fs.FileInfo, minAge time.Duration, now time.Time) bool {
	return minAge == 0 || now.Sub(info.ModTime()) >= minAge
}

// MeasureAll measures every category in parallel, calling onEach as each
// finishes. Categories with nothing on disk are left out.
func MeasureAll(ctx context.Context, skip Skip, onEach func(done, total int, name string)) []Found {
	defs := Defs()
	results := make([]Found, len(defs))
	var mu sync.Mutex
	done := 0
	var wg sync.WaitGroup
	sem := make(chan struct{}, 4)
	for i, d := range defs {
		wg.Add(1)
		go func(i int, d Def) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			results[i] = Measure(ctx, d, skip)
			mu.Lock()
			done++
			if onEach != nil {
				onEach(done, len(defs), d.Name)
			}
			mu.Unlock()
		}(i, d)
	}
	wg.Wait()
	var out []Found
	for _, f := range results {
		if len(f.Locations) == 0 {
			continue
		}
		if f.Special == "info" && f.Size == 0 {
			continue
		}
		out = append(out, f)
	}
	return out
}

// Clean deletes what Measure counted. Files that are in use are skipped.
func Clean(ctx context.Context, d Def, skip Skip) CleanResult {
	res := CleanResult{ID: d.ID, Name: d.Name}
	switch d.Special {
	case "info":
		return res
	case "recyclebin":
		size, items, _ := platform.RecycleBin()
		if err := platform.EmptyRecycleBin(); err != nil {
			res.Error = err.Error()
			return res
		}
		after, left, _ := platform.RecycleBin()
		res.Freed, res.Deleted = size-after, items-left
		return res
	}
	now := time.Now()
	for _, r := range resolve(d, skip) {
		if ctx.Err() != nil {
			break
		}
		if r.files {
			info, err := os.Stat(r.path)
			if err != nil || !old(info, r.minAge, now) {
				continue
			}
			size := platform.DiskSize(r.path, info)
			if removeFile(r.path) == nil {
				res.Freed += size
				res.Deleted++
			} else {
				res.Skipped++
			}
			continue
		}
		var dirs []string
		_ = filepath.WalkDir(r.path, func(p string, de fs.DirEntry, err error) error {
			if err != nil || ctx.Err() != nil {
				return nil
			}
			if p == r.path {
				return nil
			}
			if skip != nil && skip(p) {
				if de.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			if de.Type()&(fs.ModeSymlink|fs.ModeIrregular) != 0 {
				// A link or junction: remove the link itself, never what it points to.
				if os.Remove(p) == nil {
					res.Deleted++
				}
				if de.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			if de.IsDir() {
				dirs = append(dirs, p)
				return nil
			}
			info, ierr := de.Info()
			if ierr != nil || !old(info, r.minAge, now) {
				return nil
			}
			size := platform.DiskSize(p, info)
			if removeFile(p) == nil {
				res.Freed += size
				res.Deleted++
			} else {
				res.Skipped++
			}
			return nil
		})
		// Remove now-empty folders, deepest first. Non-empty ones just fail.
		for i := len(dirs) - 1; i >= 0; i-- {
			_ = os.Remove(dirs[i])
		}
	}
	return res
}

func removeFile(p string) error {
	err := os.Remove(p)
	if err != nil && os.IsPermission(err) {
		_ = os.Chmod(p, 0o666)
		err = os.Remove(p)
	}
	return err
}
