package scan

import (
	"context"
	"os"
	"path/filepath"
	"testing"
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

	res, err := Scan(context.Background(), root, 4, nil)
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
	if _, err := Scan(ctx, t.TempDir(), 2, nil); err == nil {
		t.Fatal("expected cancellation error")
	}
}
