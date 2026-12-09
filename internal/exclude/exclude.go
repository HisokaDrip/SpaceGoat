// Package exclude decides which files, folders and drives SpaceGoat leaves
// alone. A rule is either a full path (a drive, folder or file) or a name
// pattern such as "node_modules" or "*.iso" that matches anywhere.
package exclude

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Rule is one exclusion.
type Rule struct {
	Path  string `json:"path"`
	Kind  string `json:"kind"` // drive, folder, file, pattern
	Added int64  `json:"added"`
}

const sep = string(filepath.Separator)

// Norm normalises a path for comparisons (case-insensitive on Windows, no
// trailing separator, so "C:\" becomes "c:").
func Norm(p string) string {
	p = filepath.Clean(p)
	if filepath.Separator == '\\' {
		p = strings.ToLower(p)
	}
	return strings.TrimRight(p, `\/`)
}

// IsDriveRoot reports whether p is the root of a drive ("C:\") or of the
// file system ("/").
func IsDriveRoot(p string) bool {
	vol := filepath.VolumeName(p)
	rest := strings.Trim(strings.TrimPrefix(p, vol), `\/`)
	if vol != "" {
		return rest == ""
	}
	return p != "" && rest == ""
}

// Classify turns user input into a rule: an absolute path becomes a drive,
// folder or file rule; a bare name becomes a pattern.
func Classify(input string) (Rule, error) {
	in := strings.TrimSpace(strings.Trim(strings.TrimSpace(input), `"`))
	if in == "" {
		return Rule{}, errors.New("type a path or a name first")
	}
	r := Rule{Added: time.Now().Unix()}
	if !filepath.IsAbs(in) {
		if strings.ContainsAny(in, `\/`) || strings.HasSuffix(in, ":") {
			return Rule{}, errors.New(`use a full path like C:\Games, or just a name like node_modules or *.iso`)
		}
		if _, err := filepath.Match(strings.ToLower(in), "x"); err != nil {
			return Rule{}, errors.New("that pattern isn't valid")
		}
		r.Path, r.Kind = in, "pattern"
		return r, nil
	}
	p := filepath.Clean(in)
	if vol := filepath.VolumeName(p); vol != "" && vol == p {
		p += sep
	}
	r.Path = p
	if IsDriveRoot(p) {
		r.Kind = "drive"
		return r, nil
	}
	info, err := os.Lstat(p)
	if err != nil {
		return Rule{}, errors.New("that path doesn't exist")
	}
	if info.IsDir() {
		r.Kind = "folder"
	} else {
		r.Kind = "file"
	}
	return r, nil
}

// Same reports whether two rules describe the same thing.
func Same(a, b Rule) bool {
	if a.Kind == "pattern" || b.Kind == "pattern" {
		return a.Kind == b.Kind && strings.EqualFold(a.Path, b.Path)
	}
	return Norm(a.Path) == Norm(b.Path)
}

// Matcher answers "is this excluded?" quickly.
type Matcher struct {
	exact    map[string]bool
	paths    []string
	patterns []string
}

// New builds a matcher from rules.
func New(rules []Rule) *Matcher {
	m := &Matcher{exact: map[string]bool{}}
	for _, r := range rules {
		if r.Kind == "pattern" {
			m.patterns = append(m.patterns, strings.ToLower(r.Path))
			continue
		}
		n := Norm(r.Path)
		m.exact[n] = true
		m.paths = append(m.paths, n)
	}
	return m
}

// Empty reports whether nothing is excluded.
func (m *Matcher) Empty() bool { return m == nil || (len(m.paths) == 0 && len(m.patterns) == 0) }

// HasPaths reports whether any path rules exist.
func (m *Matcher) HasPaths() bool { return m != nil && len(m.paths) > 0 }

// HasPatterns reports whether any name patterns exist.
func (m *Matcher) HasPatterns() bool { return m != nil && len(m.patterns) > 0 }

// Name reports whether a single file or folder name matches a pattern.
func (m *Matcher) Name(name string) bool {
	if !m.HasPatterns() {
		return false
	}
	n := strings.ToLower(name)
	for _, p := range m.patterns {
		if p == n {
			return true
		}
		if ok, _ := filepath.Match(p, n); ok {
			return true
		}
	}
	return false
}

// Exact reports whether path itself is an excluded path.
func (m *Matcher) Exact(path string) bool {
	return m.HasPaths() && m.exact[Norm(path)]
}

// MayContain reports whether some excluded path lies inside dir, so its
// children need checking one by one.
func (m *Matcher) MayContain(dir string) bool {
	if !m.HasPaths() {
		return false
	}
	d := Norm(dir) + sep
	for _, p := range m.paths {
		if strings.HasPrefix(p, d) {
			return true
		}
	}
	return false
}

// Covers reports whether path is excluded, lies inside an excluded folder or
// drive, or has an excluded name anywhere along it.
func (m *Matcher) Covers(path string) bool {
	if m.Empty() {
		return false
	}
	if m.HasPaths() {
		n := Norm(path)
		for _, p := range m.paths {
			if n == p || strings.HasPrefix(n, p+sep) {
				return true
			}
		}
	}
	if m.HasPatterns() {
		for _, part := range strings.FieldsFunc(path, func(r rune) bool { return r == '\\' || r == '/' }) {
			if m.Name(part) {
				return true
			}
		}
	}
	return false
}
