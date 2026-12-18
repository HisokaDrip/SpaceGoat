package core

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"

	"github.com/HisokaDrip/SpaceGoat/internal/platform"
	"github.com/HisokaDrip/SpaceGoat/internal/scan"
)

// DeleteProgress is sent as "delete:progress" while Delete runs.
type DeleteProgress struct {
	Index      int    `json:"index"` // item being worked on (0-based)
	Total      int    `json:"total"`
	Name       string `json:"name"`
	Permanent  bool   `json:"permanent"`
	BytesDone  int64  `json:"bytesDone"`
	BytesTotal int64  `json:"bytesTotal"`
	FilesDone  int64  `json:"filesDone"`
	Done       bool   `json:"done"`
}

// Delete moves items to the Recycle Bin, or deletes them for good when
// permanent is true. System folders are always refused. Progress arrives as
// "delete:progress" events; CancelDelete stops after the current file.
func (a *App) Delete(paths []string, permanent bool) (*DeleteResult, error) {
	a.delMu.Lock()
	if a.delCancel != nil {
		a.delMu.Unlock()
		return nil, errors.New("already deleting, wait for it to finish")
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.delCancel = cancel
	a.delMu.Unlock()
	defer func() {
		a.delMu.Lock()
		a.delCancel = nil
		a.delMu.Unlock()
		cancel()
	}()

	out := &DeleteResult{Failed: []DeleteFailure{}}
	type item struct {
		path, name string
		size       int64
	}
	var items []item
	var total int64
	for _, p := range paths {
		p = filepath.Clean(p)
		name := filepath.Base(p)
		if platform.IsProtected(p) {
			out.Failed = append(out.Failed, DeleteFailure{p, name, "Windows needs this, so SpaceGoat won't delete it"})
			continue
		}
		sz := a.sizeOf(p)
		items = append(items, item{p, name, sz})
		total += sz
	}

	var done, files atomic.Int64
	prog := DeleteProgress{Total: len(items), Permanent: permanent, BytesTotal: total}
	last := time.Time{}
	send := func(force bool) {
		if !force && time.Since(last) < 90*time.Millisecond {
			return
		}
		last = time.Now()
		prog.BytesDone, prog.FilesDone = done.Load(), files.Load()
		a.emit("delete:progress", prog)
	}

	for i, it := range items {
		if ctx.Err() != nil {
			out.Failed = append(out.Failed, DeleteFailure{it.path, it.name, "stopped before it was deleted"})
			continue
		}
		prog.Index, prog.Name = i, it.name
		send(true)
		before := done.Load()
		var err error
		if permanent {
			err = removeTree(ctx, it.path, func(n int64) {
				done.Add(n)
				files.Add(1)
				send(false)
			})
		} else {
			err = platform.MoveToTrash(it.path)
			if err == nil {
				done.Add(it.size)
			}
		}
		_, statErr := os.Lstat(it.path)
		gone := statErr != nil
		if gone {
			out.Deleted++
			out.Freed += it.size
			done.Store(before + it.size)
		} else {
			msg := "it's open in another app"
			if err != nil {
				msg = friendly(err)
			}
			out.Failed = append(out.Failed, DeleteFailure{it.path, it.name, msg})
		}
		// Keep the tree in step with the disk, even for partial deletes.
		a.mu.Lock()
		if a.res != nil {
			if gone {
				scan.Remove(a.res.Root, a.res.Index, it.path)
			}
			a.types = nil
		}
		a.mu.Unlock()
		send(true)
	}
	prog.Index, prog.Done = len(items), true
	send(true)
	if out.Deleted > 0 {
		a.emit("tree:changed", out)
	}
	return out, nil
}

// CancelDelete stops a running delete after the current file.
func (a *App) CancelDelete() {
	a.delMu.Lock()
	defer a.delMu.Unlock()
	if a.delCancel != nil {
		a.delCancel()
	}
}

// removeTree deletes a file or folder permanently, reporting each file's
// size as it goes. Links and junctions are removed as links, never followed.
// Files that can't be deleted are left and reported in the error.
func removeTree(ctx context.Context, root string, onFile func(size int64)) error {
	info, err := os.Lstat(root)
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode()&(fs.ModeSymlink|fs.ModeIrregular) != 0 {
		if err := removeOne(root); err != nil {
			return err
		}
		onFile(platform.DiskSize(root, info))
		return nil
	}
	var failed int
	var walk func(dir string)
	walk = func(dir string) {
		ents, err := os.ReadDir(dir)
		if err != nil {
			failed++
			return
		}
		for _, e := range ents {
			if ctx.Err() != nil {
				return
			}
			p := filepath.Join(dir, e.Name())
			if e.Type()&(fs.ModeSymlink|fs.ModeIrregular) != 0 || !e.IsDir() {
				var size int64
				if fi, err := e.Info(); err == nil && e.Type().IsRegular() {
					size = platform.DiskSize(p, fi)
				}
				if removeOne(p) == nil {
					onFile(size)
				} else {
					failed++
				}
				continue
			}
			walk(p)
			_ = os.Remove(p) // fails if something inside was kept
		}
	}
	walk(root)
	if ctx.Err() != nil {
		return errors.New("stopped part-way")
	}
	if err := os.Remove(root); err != nil {
		if failed > 0 {
			return fmt.Errorf("%d files couldn't be deleted (in use or locked)", failed)
		}
		return err
	}
	return nil
}

func removeOne(p string) error {
	err := os.Remove(p)
	if err != nil && os.IsPermission(err) {
		_ = os.Chmod(p, 0o666)
		err = os.Remove(p)
	}
	return err
}
