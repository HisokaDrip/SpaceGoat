package core

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"

	"github.com/HisokaDrip/SpaceGoat/internal/exclude"
	"github.com/HisokaDrip/SpaceGoat/internal/scan"
)

type settings struct {
	Exclusions []exclude.Rule `json:"exclusions"`
}

func settingsPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = os.TempDir()
	}
	return filepath.Join(dir, "SpaceGoat", "settings.json")
}

func (a *App) loadSettings() {
	a.setMu.Lock()
	defer a.setMu.Unlock()
	b, err := os.ReadFile(a.settingsFile)
	if err == nil {
		_ = json.Unmarshal(b, &a.settings)
	}
	if a.settings.Exclusions == nil {
		a.settings.Exclusions = []exclude.Rule{}
	}
	a.matcher.Store(exclude.New(a.settings.Exclusions))
}

// saveSettings writes atomically. Caller holds setMu.
func (a *App) saveSettings() error {
	if err := os.MkdirAll(filepath.Dir(a.settingsFile), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(a.settings, "", "  ")
	if err != nil {
		return err
	}
	tmp := a.settingsFile + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, a.settingsFile)
}

func (a *App) skipper() *exclude.Matcher { return a.matcher.Load() }

func (a *App) junkSkip() func(string) bool {
	m := a.skipper()
	if m.Empty() {
		return nil
	}
	return m.Covers
}

// GetExclusions lists what SpaceGoat leaves alone, folders and drives first.
func (a *App) GetExclusions() []exclude.Rule {
	a.setMu.Lock()
	defer a.setMu.Unlock()
	out := append([]exclude.Rule{}, a.settings.Exclusions...)
	order := map[string]int{"drive": 0, "folder": 1, "file": 2, "pattern": 3}
	sort.SliceStable(out, func(i, j int) bool {
		if order[out[i].Kind] != order[out[j].Kind] {
			return order[out[i].Kind] < order[out[j].Kind]
		}
		return out[i].Path < out[j].Path
	})
	return out
}

// ExcludeResult reports a new exclusion and what it hid from the current scan.
type ExcludeResult struct {
	Rule   exclude.Rule `json:"rule"`
	Hidden int64        `json:"hidden"` // items taken out of the current scan
	Size   int64        `json:"size"`   // bytes taken out of the current scan
	Exists bool         `json:"exists"` // it was already excluded
}

// AddExclusion excludes a drive, folder, file (full path) or name pattern
// such as node_modules or *.iso. Matching items disappear from the current
// scan right away and are skipped by future scans, duplicate searches and
// junk cleaning.
func (a *App) AddExclusion(input string) (*ExcludeResult, error) {
	rule, err := exclude.Classify(input)
	if err != nil {
		return nil, err
	}
	a.setMu.Lock()
	for _, r := range a.settings.Exclusions {
		if exclude.Same(r, rule) {
			a.setMu.Unlock()
			return &ExcludeResult{Rule: r, Exists: true}, nil
		}
	}
	a.settings.Exclusions = append(a.settings.Exclusions, rule)
	if err := a.saveSettings(); err != nil {
		a.settings.Exclusions = a.settings.Exclusions[:len(a.settings.Exclusions)-1]
		a.setMu.Unlock()
		return nil, errors.New("couldn't save settings: " + err.Error())
	}
	m := exclude.New(a.settings.Exclusions)
	a.matcher.Store(m)
	a.setMu.Unlock()

	res := &ExcludeResult{Rule: rule}
	a.mu.Lock()
	if a.res != nil {
		before, files := a.res.Root.Size, a.res.Root.Files
		dirs := a.res.Root.Dirs
		if rule.Kind == "pattern" {
			one := exclude.New([]exclude.Rule{rule})
			res.Hidden = scan.Prune(a.res.Root, a.res.Index, func(name string, _ bool) bool { return one.Name(name) })
		} else if scan.Remove(a.res.Root, a.res.Index, rule.Path) {
			res.Hidden = 1
		}
		res.Size = before - a.res.Root.Size
		if res.Hidden > 0 {
			a.res.Excluded += res.Hidden
			a.types = nil
		}
		_, _ = files, dirs
	}
	a.mu.Unlock()
	if res.Hidden > 0 {
		a.emit("tree:changed", res)
	}
	return res, nil
}

// RemoveExclusion stops excluding something. It shows up again after the
// next scan.
func (a *App) RemoveExclusion(path string) error {
	a.setMu.Lock()
	defer a.setMu.Unlock()
	kept := a.settings.Exclusions[:0:0]
	found := false
	for _, r := range a.settings.Exclusions {
		if r.Path == path {
			found = true
			continue
		}
		kept = append(kept, r)
	}
	if !found {
		return errors.New("that isn't excluded")
	}
	old := a.settings.Exclusions
	a.settings.Exclusions = kept
	if err := a.saveSettings(); err != nil {
		a.settings.Exclusions = old
		return errors.New("couldn't save settings: " + err.Error())
	}
	a.matcher.Store(exclude.New(kept))
	return nil
}

// IsExcluded reports whether a path is covered by an exclusion.
func (a *App) IsExcluded(path string) bool { return a.skipper().Covers(path) }

// PickFile opens a file picker. Returns "" if cancelled.
func (a *App) PickFile() (string, error) {
	if a.host == nil || a.host.PickFile == nil {
		return "", errors.New("file picker unavailable")
	}
	return a.host.PickFile("Choose a file to exclude")
}
