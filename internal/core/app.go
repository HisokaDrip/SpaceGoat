// Package core is the API the user interface talks to. Every exported
// method on App is callable from JavaScript.
package core

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/HisokaDrip/SpaceGoat/internal/dupes"
	"github.com/HisokaDrip/SpaceGoat/internal/exclude"
	"github.com/HisokaDrip/SpaceGoat/internal/junk"
	"github.com/HisokaDrip/SpaceGoat/internal/platform"
	"github.com/HisokaDrip/SpaceGoat/internal/scan"
)

// Version of the app.
const Version = "1.3.1"

// Host lets the shell (Wails window or the dev server) plug in the things
// that need a window: events, dialogs, the clipboard and quitting.
type Host struct {
	Emit       func(event string, data any)
	PickFolder func(title string) (string, error)
	PickFile   func(title string) (string, error)
	Clipboard  func(text string) error
	Quit       func()
}

// App holds the current scan and runs long tasks.
type App struct {
	host *Host

	mu     sync.RWMutex
	res    *scan.Result
	target string
	types  *scan.TypeStats

	scanMu     sync.Mutex
	scanCancel context.CancelFunc
	scanGen    int

	dupeMu     sync.Mutex
	dupeCancel context.CancelFunc

	junkMu sync.Mutex

	delMu     sync.Mutex
	delCancel context.CancelFunc

	setMu        sync.Mutex
	settings     settings
	settingsFile string
	matcher      atomic.Pointer[exclude.Matcher]
}

// New creates the API. host may be filled in later (before first use).
func New(host *Host) *App {
	return NewWithSettings(host, settingsPath())
}

// NewWithSettings is New with an explicit settings file (used by tests and
// the dev server).
func NewWithSettings(host *Host, file string) *App {
	platform.Setup()
	a := &App{host: host, settingsFile: file}
	a.loadSettings()
	return a
}

func (a *App) emit(event string, data any) {
	if a.host != nil && a.host.Emit != nil {
		a.host.Emit(event, data)
	}
}

// ---- general ---------------------------------------------------------------

// Info describes the environment.
type Info struct {
	Version string `json:"version"`
	OS      string `json:"os"`
	Admin   bool   `json:"admin"`
	Sep     string `json:"sep"`
	Home    string `json:"home"`
}

// GetInfo returns version, OS and whether we run as administrator.
func (a *App) GetInfo() Info {
	home, _ := os.UserHomeDir()
	return Info{Version: Version, OS: runtime.GOOS, Admin: platform.IsAdmin(), Sep: string(filepath.Separator), Home: home}
}

// GetDrives lists drives with total and free space.
func (a *App) GetDrives() []platform.Drive {
	d := platform.Drives()
	if d == nil {
		d = []platform.Drive{}
	}
	return d
}

// PickFolder opens a folder picker. Returns "" if cancelled.
func (a *App) PickFolder() (string, error) {
	if a.host == nil || a.host.PickFolder == nil {
		return "", errors.New("folder picker unavailable")
	}
	return a.host.PickFolder("Choose a folder to scan")
}

// Reveal shows the item in Explorer.
func (a *App) Reveal(path string) error { return platform.Reveal(path) }

// OpenFolder opens a folder itself in Explorer.
func (a *App) OpenFolder(path string) error { return platform.OpenFolder(path) }

// CopyText puts text on the clipboard.
func (a *App) CopyText(text string) error {
	if a.host == nil || a.host.Clipboard == nil {
		return errors.New("clipboard unavailable")
	}
	return a.host.Clipboard(text)
}

// RestartAsAdmin relaunches elevated and closes this window.
func (a *App) RestartAsAdmin() error {
	if err := platform.RelaunchAsAdmin(); err != nil {
		return err
	}
	if a.host != nil && a.host.Quit != nil {
		go func() {
			time.Sleep(300 * time.Millisecond)
			a.host.Quit()
		}()
	}
	return nil
}

// OpenDiskCleanup launches Windows' own Disk Cleanup.
func (a *App) OpenDiskCleanup() error { return platform.OpenURI("cleanmgr.exe") }

// OpenStorageSettings opens Settings > Storage.
func (a *App) OpenStorageSettings() error { return platform.OpenURI("ms-settings:storagesense") }

// ---- scanning ----------------------------------------------------------------

// Summary describes a finished scan.
type Summary struct {
	Root       string          `json:"root"`
	Target     string          `json:"target"` // what to pass to StartScan to scan the same thing again
	Virtual    bool            `json:"virtual"`
	Roots      []string        `json:"roots,omitempty"`
	Excluded   int64           `json:"excluded"`
	RootID     int32           `json:"rootId"`
	Size       int64           `json:"size"`
	Files      int64           `json:"files"`
	Dirs       int64           `json:"dirs"`
	Denied     int64           `json:"denied"`
	DurationMs int64           `json:"durationMs"`
	ScannedAt  int64           `json:"scannedAt"`
	Drive      *platform.Drive `json:"drive,omitempty"`
}

// AllDrives is the StartScan target that means every local drive that isn't
// excluded.
const AllDrives = "*"

// StartScan begins scanning path in the background ("*" scans every local
// drive that isn't excluded). Progress arrives as "scan:progress" events,
// then "scan:done", "scan:error" or "scan:cancelled".
func (a *App) StartScan(path string) error {
	path = strings.TrimSpace(path)
	if path == "" {
		return errors.New("no folder chosen")
	}
	skip := a.skipper()
	roots := []string{path}
	virtual := false
	if path == AllDrives {
		roots = nil
		virtual = true
		for _, d := range platform.Drives() {
			if d.Kind == "fixed" && !skip.Covers(d.Path) {
				roots = append(roots, d.Path)
			}
		}
		if len(roots) == 0 {
			return errors.New("every drive is excluded, so there's nothing to scan")
		}
	}
	a.scanMu.Lock()
	if a.scanCancel != nil {
		a.scanCancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.scanCancel = cancel
	a.scanGen++
	gen := a.scanGen
	a.scanMu.Unlock()
	a.CancelDuplicates()

	go func() {
		res, err := scan.Scan(ctx, roots, scan.Options{Skip: skip, Virtual: virtual, OnProgress: func(p scan.Progress) {
			if ctx.Err() == nil {
				a.emit("scan:progress", p)
			}
		}})
		a.scanMu.Lock()
		current := gen == a.scanGen
		if current {
			a.scanCancel = nil
		}
		a.scanMu.Unlock()
		if !current {
			return
		}
		if err != nil {
			if errors.Is(err, context.Canceled) {
				a.emit("scan:cancelled", nil)
			} else {
				a.emit("scan:error", err.Error())
			}
			return
		}
		a.mu.Lock()
		a.res = res
		a.target = path
		a.types = nil
		a.mu.Unlock()
		runtime.GC()
		a.emit("scan:done", a.summary())
	}()
	return nil
}

// CancelScan stops a running scan.
func (a *App) CancelScan() {
	a.scanMu.Lock()
	defer a.scanMu.Unlock()
	if a.scanCancel != nil {
		a.scanCancel()
	}
}

func (a *App) summary() *Summary {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.res == nil {
		return nil
	}
	r := a.res.Root
	s := &Summary{Root: r.Name, Target: a.target, Virtual: r.Virtual, Excluded: a.res.Excluded, RootID: r.ID,
		Size: r.Size, Files: r.Files, Dirs: r.Dirs,
		Denied: a.res.Denied, DurationMs: a.res.Duration.Milliseconds(), ScannedAt: a.res.Started.Unix()}
	if r.Virtual {
		for _, c := range r.Subdirs {
			s.Roots = append(s.Roots, c.Name)
		}
	} else {
		for _, d := range platform.Drives() {
			if strings.EqualFold(filepath.Clean(d.Path), filepath.Clean(r.Name)) {
				dd := d
				s.Drive = &dd
			}
		}
	}
	return s
}

// GetSummary returns the current scan, or nil.
func (a *App) GetSummary() *Summary { return a.summary() }

func (a *App) dir(id int) (*scan.Dir, *scan.Result, error) {
	if a.res == nil {
		return nil, nil, errors.New("nothing scanned yet")
	}
	if id < 0 || id >= len(a.res.Index) || a.res.Index[id] == nil {
		return a.res.Root, a.res, nil
	}
	return a.res.Index[id], a.res, nil
}

// GetDir returns the listing for folder id (0 = scan root).
func (a *App) GetDir(id int) (*scan.DirView, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	d, res, err := a.dir(id)
	if err != nil {
		return nil, err
	}
	return scan.View(d, res.Root, platform.IsProtected), nil
}

// GetArcs returns radial chart data for folder id.
func (a *App) GetArcs(id int, depth int) (*scan.Arc, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	d, _, err := a.dir(id)
	if err != nil {
		return nil, err
	}
	if depth < 1 || depth > 8 {
		depth = 5
	}
	return scan.Arcs(d, depth, 0.0025), nil
}

// FindDir returns the folder id for a path inside the scan, or -1.
func (a *App) FindDir(path string) int {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.res == nil {
		return -1
	}
	if strings.EqualFold(filepath.Clean(path), filepath.Clean(a.res.Root.Name)) {
		return 0
	}
	_, sub, _, ok := scan.Find(a.res.Root, path)
	if !ok || sub == nil {
		return -1
	}
	return int(sub.ID)
}

// GetTopFiles returns the largest files, optionally of one category.
func (a *App) GetTopFiles(category string, limit int) ([]scan.Item, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.res == nil {
		return nil, errors.New("nothing scanned yet")
	}
	if limit <= 0 || limit > 2000 {
		limit = 500
	}
	return scan.TopFiles(a.res.Root, category, limit, platform.IsProtected), nil
}

// GetFileTypes returns totals per category and per extension.
func (a *App) GetFileTypes() (*scan.TypeStats, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.res == nil {
		return nil, errors.New("nothing scanned yet")
	}
	if a.types == nil {
		a.types = scan.Types(a.res.Root, 150)
	}
	return a.types, nil
}

// ---- deleting --------------------------------------------------------------

// DeleteFailure explains why one item was not deleted.
type DeleteFailure struct {
	Path  string `json:"path"`
	Name  string `json:"name"`
	Error string `json:"error"`
}

// DeleteResult summarises a delete request.
type DeleteResult struct {
	Deleted int             `json:"deleted"`
	Freed   int64           `json:"freed"`
	Failed  []DeleteFailure `json:"failed"`
}

func (a *App) sizeOf(p string) int64 {
	a.mu.RLock()
	if a.res != nil {
		parent, sub, fi, ok := scan.Find(a.res.Root, p)
		if ok {
			defer a.mu.RUnlock()
			if sub != nil {
				return sub.Size
			}
			return parent.FileList[fi].Size
		}
	}
	a.mu.RUnlock()
	if info, err := os.Stat(p); err == nil && !info.IsDir() {
		return platform.DiskSize(p, info)
	}
	return 0
}

func friendly(err error) string {
	s := err.Error()
	switch {
	case os.IsPermission(err), strings.Contains(strings.ToLower(s), "access is denied"):
		return "access denied, try running as administrator"
	case strings.Contains(strings.ToLower(s), "being used by another process"):
		return "it's open in another app"
	}
	return s
}

// ---- junk ------------------------------------------------------------------

// JunkProgress is sent while measuring or cleaning.
type JunkProgress struct {
	Done  int    `json:"done"`
	Total int    `json:"total"`
	Name  string `json:"name"`
}

// ScanJunk measures every junk category.
func (a *App) ScanJunk() ([]junk.Found, error) {
	if !a.junkMu.TryLock() {
		return nil, errors.New("already working on junk files")
	}
	defer a.junkMu.Unlock()
	found := junk.MeasureAll(context.Background(), a.junkSkip(), func(done, total int, name string) {
		a.emit("junk:progress", JunkProgress{done, total, name})
	})
	if found == nil {
		found = []junk.Found{}
	}
	return found, nil
}

// CleanSummary is the outcome of CleanJunk.
type CleanSummary struct {
	Freed   int64              `json:"freed"`
	Deleted int64              `json:"deleted"`
	Skipped int64              `json:"skipped"`
	Results []junk.CleanResult `json:"results"`
}

// CleanJunk deletes the chosen categories.
func (a *App) CleanJunk(ids []string) (*CleanSummary, error) {
	if !a.junkMu.TryLock() {
		return nil, errors.New("already working on junk files")
	}
	defer a.junkMu.Unlock()
	sum := &CleanSummary{Results: []junk.CleanResult{}}
	for i, id := range ids {
		def, ok := junk.ByID(id)
		if !ok {
			continue
		}
		a.emit("junk:cleaning", JunkProgress{i, len(ids), def.Name})
		r := junk.Clean(context.Background(), def, a.junkSkip())
		sum.Freed += r.Freed
		sum.Deleted += r.Deleted
		sum.Skipped += r.Skipped
		sum.Results = append(sum.Results, r)
	}
	a.emit("junk:cleaning", JunkProgress{len(ids), len(ids), ""})
	return sum, nil
}

// ---- duplicates --------------------------------------------------------------

// DupeResult is sent with "dupes:done".
type DupeResult struct {
	Groups      []dupes.Group `json:"groups"`
	TotalGroups int           `json:"totalGroups"`
	Wasted      int64         `json:"wasted"`
	Files       int           `json:"files"`
	Scanned     int           `json:"scanned"`
}

// StartDuplicates looks for identical files in the current scan.
// includeSystem also looks inside Windows, Program Files, AppData etc.
func (a *App) StartDuplicates(minSize int64, includeSystem bool) error {
	a.mu.RLock()
	if a.res == nil {
		a.mu.RUnlock()
		return errors.New("scan a drive or folder first")
	}
	skip := map[string]bool{}
	if !includeSystem {
		for _, n := range platform.SystemFolderNames() {
			skip[n] = true
		}
	}
	if minSize < 1 {
		minSize = 1
	}
	excl := a.skipper()
	var files []dupes.File
	stack := []*scan.Dir{a.res.Root}
	for len(stack) > 0 {
		d := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		var dpath string
		for _, f := range d.FileList {
			if f.Size < minSize {
				break // sorted by size
			}
			if dpath == "" {
				dpath = d.Path()
			}
			p := filepath.Join(dpath, f.Name)
			if excl.Covers(p) {
				continue
			}
			files = append(files, dupes.File{Path: p, Size: f.Size, Mod: f.Mod})
		}
		for _, c := range d.Subdirs {
			if skip[strings.ToLower(c.Name)] && !d.Virtual {
				continue
			}
			stack = append(stack, c)
		}
	}
	a.mu.RUnlock()

	a.dupeMu.Lock()
	if a.dupeCancel != nil {
		a.dupeCancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.dupeCancel = cancel
	a.dupeMu.Unlock()

	go func() {
		groups, err := dupes.Find(ctx, files, func(p dupes.Progress) {
			if ctx.Err() == nil {
				a.emit("dupes:progress", p)
			}
		})
		if err != nil {
			if errors.Is(err, context.Canceled) {
				a.emit("dupes:cancelled", nil)
			} else {
				a.emit("dupes:error", err.Error())
			}
			return
		}
		res := DupeResult{TotalGroups: len(groups), Scanned: len(files)}
		for _, g := range groups {
			res.Wasted += g.Wasted
			res.Files += len(g.Files)
		}
		if len(groups) > 1500 {
			groups = groups[:1500]
		}
		if groups == nil {
			groups = []dupes.Group{}
		}
		res.Groups = groups
		a.emit("dupes:done", res)
	}()
	return nil
}

// CancelDuplicates stops a running duplicate search.
func (a *App) CancelDuplicates() {
	a.dupeMu.Lock()
	defer a.dupeMu.Unlock()
	if a.dupeCancel != nil {
		a.dupeCancel()
		a.dupeCancel = nil
	}
}
