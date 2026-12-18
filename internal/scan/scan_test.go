package scan

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/HisokaDrip/SpaceGoat/internal/exclude"
)

func write(t *testing.T, p string, n int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, make([]byte, n), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestScanTotalsAndViews(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "a", "big.mp4"), 5000)
	write(t, filepath.Join(root, "a", "b", "x.txt"), 100)
	write(t, filepath.Join(root, "a", "b", "y.png"), 300)
	write(t, filepath.Join(root, "c", "z.zip"), 2000)
	write(t, filepath.Join(root, "top.bin"), 10)
	if err := os.Symlink(filepath.Join(root, "a"), filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}

	res, err := Scan(context.Background(), []string{root}, Options{Workers: 4})
	if err != nil {
		t.Fatal(err)
	}
	r := res.Root
	if r.Size != 7410 || r.Files != 5 || r.Dirs != 3 {
		t.Fatalf("totals wrong: size=%d files=%d dirs=%d", r.Size, r.Files, r.Dirs)
	}
	if r.Subdirs[0].Name != "a" || r.Subdirs[0].Size != 5400 {
		t.Fatalf("not sorted by size: %+v", r.Subdirs[0])
	}
	for i, d := range res.Index {
		if int(d.ID) != i {
			t.Fatalf("index mismatch at %d", i)
		}
	}
	v := View(r, r, nil)
	if len(v.Items) != 3 || v.Items[0].Name != "a" || v.Items[2].Name != "top.bin" {
		t.Fatalf("view wrong: %+v", v.Items)
	}
	b := res.Index[r.Subdirs[0].Subdirs[0].ID]
	if b.Path() != filepath.Join(root, "a", "b") {
		t.Fatalf("path wrong: %s", b.Path())
	}

	arcs := Arcs(r, 3, 0.0)
	if len(arcs.Ch) != 3 || len(arcs.Ch[0].Ch) != 2 {
		t.Fatalf("arcs wrong: %+v", arcs)
	}

	top := TopFiles(r, "", 2, nil)
	if len(top) != 2 || top[0].Name != "big.mp4" || top[1].Name != "z.zip" {
		t.Fatalf("top wrong: %+v", top)
	}
	vids := TopFiles(r, "video", 10, nil)
	if len(vids) != 1 || vids[0].Cat != "video" {
		t.Fatalf("category filter wrong: %+v", vids)
	}
	ts := Types(r, 10)
	if ts.Total != 7410 || ts.Cats[0].Cat != "video" {
		t.Fatalf("types wrong: %+v", ts)
	}

	// Remove a nested file and a folder, totals follow.
	if !Remove(r, res.Index, filepath.Join(root, "a", "b", "y.png")) {
		t.Fatal("remove file failed")
	}
	if r.Size != 7110 || r.Files != 4 || res.Index[b.ID].Size != 100 {
		t.Fatalf("after file remove: %d %d", r.Size, r.Files)
	}
	if !Remove(r, res.Index, filepath.Join(root, "a")) {
		t.Fatal("remove dir failed")
	}
	if r.Size != 2010 || r.Files != 2 || r.Dirs != 1 || res.Index[b.ID] != nil {
		t.Fatalf("after dir remove: size=%d files=%d dirs=%d", r.Size, r.Files, r.Dirs)
	}
}

func TestCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Scan(ctx, []string{t.TempDir()}, Options{Workers: 2}); err == nil {
		t.Fatal("expected cancellation error")
	}
}

func TestExclusionsAndVirtualRoot(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	write(t, filepath.Join(a, "keep", "x.bin"), 100)
	write(t, filepath.Join(a, "skipme", "y.bin"), 1000)
	write(t, filepath.Join(a, "proj", "node_modules", "z.js"), 500)
	write(t, filepath.Join(a, "proj", "main.go"), 10)
	write(t, filepath.Join(a, "movie.iso"), 2000)
	write(t, filepath.Join(b, "other.txt"), 7)

	m := exclude.New([]exclude.Rule{
		{Path: filepath.Join(a, "skipme"), Kind: "folder"},
		{Path: "node_modules", Kind: "pattern"},
		{Path: "*.ISO", Kind: "pattern"},
	})
	res, err := Scan(context.Background(), []string{a, b}, Options{Workers: 3, Skip: m, Virtual: true})
	if err != nil {
		t.Fatal(err)
	}
	r := res.Root
	if !r.Virtual || r.Name != VirtualName || len(r.Subdirs) != 2 {
		t.Fatalf("virtual root wrong: %+v", r)
	}
	if r.Size != 117 || res.Excluded != 3 {
		t.Fatalf("size=%d excluded=%d, want 117 and 3", r.Size, res.Excluded)
	}
	// Paths of drive children and deeper folders come out right.
	var ad *Dir
	for _, c := range r.Subdirs {
		if c.Name == a {
			ad = c
		}
	}
	if ad == nil || ad.Path() != a {
		t.Fatalf("child path wrong")
	}
	parent, sub, _, ok := Find(r, filepath.Join(a, "keep"))
	if !ok || sub == nil || parent != ad || sub.Path() != filepath.Join(a, "keep") {
		t.Fatalf("Find under virtual root failed")
	}
	if _, sub, _, ok := Find(r, b); !ok || sub == nil || sub.Name != b {
		t.Fatal("Find of a drive child failed")
	}
	v := View(r, r, nil)
	if v.Path != "" || v.Items[0].Path == "" {
		t.Fatalf("view of virtual root wrong: %+v", v.Items)
	}

	// Pruning after the fact (pattern added later).
	n := Prune(r, res.Index, func(name string, isDir bool) bool { return name == "main.go" })
	if n != 1 || r.Size != 107 {
		t.Fatalf("prune: n=%d size=%d", n, r.Size)
	}
}

// A sparse file can say 1 GB but use almost nothing; count what it really takes.
// (On Windows the same check is in listdir_windows_test.go.)
func TestSparseTruncatedFile(t *testing.T) {
	root := t.TempDir()
	p := filepath.Join(root, "sparse.img")
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(1 << 30); err != nil {
		t.Fatal(err)
	}
	f.Close()
	if runtime.GOOS == "windows" {
		t.Skip("covered by TestSparseFileCountsRealSize")
	}
	res, err := Scan(context.Background(), []string{root}, Options{Workers: 2})
	if err != nil {
		t.Fatal(err)
	}
	if res.Root.Size >= 1<<20 {
		t.Fatalf("sparse 1 GB file counted as %d bytes", res.Root.Size)
	}
}
