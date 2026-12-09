package scan

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
)

// Progress is reported while a scan is running.
type Progress struct {
	Files     int64  `json:"files"`
	Dirs      int64  `json:"dirs"`
	Bytes     int64  `json:"bytes"`
	Denied    int64  `json:"denied"`
	Current   string `json:"current"`
	ElapsedMs int64  `json:"elapsedMs"`
}

// Result is a finished scan.
type Result struct {
	Root     *Dir
	Index    []*Dir
	Started  time.Time
	Duration time.Duration
	Denied   int64
}

// entry is one item returned by the platform directory lister.
type entry struct {
	name      string
	isDir     bool
	size      int64
	mod       int64
	skip      bool // a link (symlink / junction): never counted or followed
	noRecurse bool // a folder we list but do not open (e.g. online-only cloud folder)
}

type job struct {
	dir  *Dir
	path string
}

type scanner struct {
	mu        sync.Mutex
	cond      *sync.Cond
	stack     []job
	active    int
	cancelled bool

	files, dirs, bytes, denied atomic.Int64
	ticks                      atomic.Int64
	current                    atomic.Pointer[string]
}

// Workers picks a sensible amount of parallel directory readers.
func Workers() int {
	n := runtime.NumCPU() * 2
	if n < 4 {
		n = 4
	}
	if n > 24 {
		n = 24
	}
	return n
}

// Scan walks root using several goroutines. onProgress is called roughly
// ten times a second from a separate goroutine.
func Scan(ctx context.Context, root string, workers int, onProgress func(Progress)) (*Result, error) {
	root = filepath.Clean(root)
	if vol := filepath.VolumeName(root); vol != "" && vol == root {
		root += string(filepath.Separator) // "C:" -> "C:\"
	}
	st, err := os.Stat(root)
	if err != nil {
		return nil, fmt.Errorf("can't open %s: %w", root, err)
	}
	if !st.IsDir() {
		return nil, errors.New("that is a file, not a folder")
	}
	if workers <= 0 {
		workers = Workers()
	}

	started := time.Now()
	rootDir := &Dir{Name: root, Mod: st.ModTime().Unix()}
	s := &scanner{stack: []job{{rootDir, root}}}
	s.cond = sync.NewCond(&s.mu)
	s.current.Store(&root)

	done := make(chan struct{})
	report := func() {
		if onProgress == nil {
			return
		}
		cur := ""
		if p := s.current.Load(); p != nil {
			cur = *p
		}
		onProgress(Progress{
			Files: s.files.Load(), Dirs: s.dirs.Load(), Bytes: s.bytes.Load(),
			Denied: s.denied.Load(), Current: cur, ElapsedMs: time.Since(started).Milliseconds(),
		})
	}
	go func() {
		t := time.NewTicker(100 * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case <-done:
				return
			case <-t.C:
				report()
			}
		}
	}()
	go func() {
		select {
		case <-ctx.Done():
			s.mu.Lock()
			s.cancelled = true
			s.stack = nil
			s.cond.Broadcast()
			s.mu.Unlock()
		case <-done:
		}
	}()

	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s.work()
		}()
	}
	wg.Wait()
	close(done)
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	index := finalize(rootDir)
	report()
	return &Result{
		Root: rootDir, Index: index, Started: started,
		Duration: time.Since(started), Denied: s.denied.Load(),
	}, nil
}

func (s *scanner) work() {
	for {
		s.mu.Lock()
		for len(s.stack) == 0 && s.active > 0 && !s.cancelled {
			s.cond.Wait()
		}
		if len(s.stack) == 0 || s.cancelled {
			s.mu.Unlock()
			return
		}
		j := s.stack[len(s.stack)-1]
		s.stack = s.stack[:len(s.stack)-1]
		s.active++
		s.mu.Unlock()

		subs := s.read(j)

		s.mu.Lock()
		s.active--
		if !s.cancelled {
			s.stack = append(s.stack, subs...)
		}
		if len(subs) > 0 || s.active == 0 {
			s.cond.Broadcast()
		}
		s.mu.Unlock()
	}
}

func (s *scanner) read(j job) []job {
	if s.ticks.Add(1)%32 == 1 {
		p := j.path
		s.current.Store(&p)
	}
	d := j.dir
	var subs []job
	var nFiles, nDirs, nBytes int64
	err := listDir(j.path, func(e entry) {
		if e.skip {
			return
		}
		if e.isDir {
			child := &Dir{Name: e.name, Parent: d, Mod: e.mod}
			d.Subdirs = append(d.Subdirs, child)
			nDirs++
			if !e.noRecurse {
				subs = append(subs, job{child, filepath.Join(j.path, e.name)})
			}
			return
		}
		d.FileList = append(d.FileList, File{Name: e.name, Size: e.size, Mod: e.mod})
		nFiles++
		nBytes += e.size
	})
	if err != nil {
		d.Denied = true
		s.denied.Add(1)
	}
	s.files.Add(nFiles)
	s.dirs.Add(nDirs)
	s.bytes.Add(nBytes)
	return subs
}
