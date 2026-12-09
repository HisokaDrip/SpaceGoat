// Package dupes finds files with identical contents. It narrows candidates
// in three passes (same size -> same first 64 KB -> same full SHA-256) so
// only real look-alikes are ever read completely.
package dupes

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"sort"
	"strconv"
	"sync"
	"sync/atomic"

	"github.com/HisokaDrip/SpaceGoat/internal/platform"
)

// File is a candidate file.
type File struct {
	Path string `json:"path"`
	Size int64  `json:"size"`
	Mod  int64  `json:"mod"`
}

// Group is a set of files with identical contents.
type Group struct {
	Hash   string `json:"hash"`
	Size   int64  `json:"size"`
	Wasted int64  `json:"wasted"`
	Files  []File `json:"files"`
}

// Progress is reported while searching.
type Progress struct {
	Phase      string `json:"phase"`
	Done       int64  `json:"done"`
	Total      int64  `json:"total"`
	BytesDone  int64  `json:"bytesDone"`
	BytesTotal int64  `json:"bytesTotal"`
}

const partialSize = 64 * 1024

// Find returns duplicate groups sorted by wasted space, biggest first.
func Find(ctx context.Context, files []File, onProgress func(Progress)) ([]Group, error) {
	report := func(p Progress) {
		if onProgress != nil {
			onProgress(p)
		}
	}

	// Pass 1: same size.
	bySize := map[int64][]File{}
	for _, f := range files {
		if f.Size > 0 {
			bySize[f.Size] = append(bySize[f.Size], f)
		}
	}
	var sizeGroups [][]File
	for _, g := range bySize {
		if len(g) > 1 {
			sizeGroups = append(sizeGroups, g)
		}
	}
	report(Progress{Phase: "Matching sizes", Done: 1, Total: 1})

	// Drop hard links (same data reachable by two names).
	var candidates [][]File
	var n int64
	for _, g := range sizeGroups {
		n += int64(len(g))
	}
	var checked int64
	for _, g := range sizeGroups {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		seen := map[string]bool{}
		var keep []File
		for _, f := range g {
			checked++
			key, err := platform.FileKey(f.Path)
			if err != nil {
				continue // vanished or unreadable
			}
			if seen[key] {
				continue
			}
			seen[key] = true
			keep = append(keep, f)
		}
		if len(keep) > 1 {
			candidates = append(candidates, keep)
		}
		if checked%500 == 0 {
			report(Progress{Phase: "Checking files", Done: checked, Total: n})
		}
	}

	// Pass 2: hash the first 64 KB of each candidate.
	partial, err := hashGroups(ctx, candidates, true, "Quick check", report)
	if err != nil {
		return nil, err
	}

	// Pass 3: full hash (files that fit in the partial read are already done).
	var needFull, done [][]File
	for _, g := range partial {
		if g[0].Size <= partialSize {
			done = append(done, g)
		} else {
			needFull = append(needFull, g)
		}
	}
	full, err := hashGroups(ctx, needFull, false, "Deep check", report)
	if err != nil {
		return nil, err
	}
	done = append(done, full...)

	out := make([]Group, 0, len(done))
	for _, g := range done {
		sort.Slice(g, func(i, j int) bool { return g[i].Mod < g[j].Mod })
		out = append(out, Group{Size: g[0].Size, Wasted: g[0].Size * int64(len(g)-1), Files: g})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Wasted > out[j].Wasted })
	for i := range out {
		out[i].Hash = "g" + strconv.Itoa(i)
	}
	return out, nil
}

type hashJob struct {
	group int
	file  File
}

// hashGroups splits each group by content hash and keeps sub-groups of 2+.
func hashGroups(ctx context.Context, groups [][]File, partial bool, phase string, report func(Progress)) ([][]File, error) {
	var jobs []hashJob
	var bytesTotal int64
	for gi, g := range groups {
		for _, f := range g {
			jobs = append(jobs, hashJob{gi, f})
			if partial && f.Size > partialSize {
				bytesTotal += partialSize
			} else {
				bytesTotal += f.Size
			}
		}
	}
	if len(jobs) == 0 {
		return nil, nil
	}
	hashes := make([]string, len(jobs))
	var next, done, bytesDone atomic.Int64
	workers := 4
	if partial {
		workers = 8
	}
	stop := make(chan struct{})
	go func() {
		for {
			select {
			case <-stop:
				return
			default:
			}
			report(Progress{Phase: phase, Done: done.Load(), Total: int64(len(jobs)), BytesDone: bytesDone.Load(), BytesTotal: bytesTotal})
			select {
			case <-stop:
				return
			case <-ctx.Done():
				return
			case <-tick():
			}
		}
	}()
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			buf := make([]byte, 1<<20)
			for {
				i := next.Add(1) - 1
				if i >= int64(len(jobs)) || ctx.Err() != nil {
					return
				}
				hashes[i] = hashFile(jobs[i].file.Path, partial, buf, &bytesDone)
				done.Add(1)
			}
		}()
	}
	wg.Wait()
	close(stop)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	report(Progress{Phase: phase, Done: int64(len(jobs)), Total: int64(len(jobs)), BytesDone: bytesTotal, BytesTotal: bytesTotal})

	type key struct {
		group int
		hash  string
	}
	split := map[key][]File{}
	var order []key
	for i, j := range jobs {
		if hashes[i] == "" {
			continue
		}
		k := key{j.group, hashes[i]}
		if _, ok := split[k]; !ok {
			order = append(order, k)
		}
		split[k] = append(split[k], j.file)
	}
	var out [][]File
	for _, k := range order {
		if len(split[k]) > 1 {
			out = append(out, split[k])
		}
	}
	return out, nil
}

func hashFile(path string, partial bool, buf []byte, counter *atomic.Int64) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	h := sha256.New()
	var r io.Reader = f
	if partial {
		r = io.LimitReader(f, partialSize)
	}
	for {
		n, err := r.Read(buf)
		if n > 0 {
			h.Write(buf[:n])
			counter.Add(int64(n))
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return ""
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}
