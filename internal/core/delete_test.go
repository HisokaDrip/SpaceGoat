package core

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDeleteWithProgress(t *testing.T) {
	root := t.TempDir()
	for i := 0; i < 30; i++ {
		put(t, filepath.Join(root, "big", "sub", string(rune('a'+i%26))+string(rune('a'+i/26))+".bin"), 1000)
	}
	put(t, filepath.Join(root, "single.bin"), 500)
	put(t, filepath.Join(root, "keep.bin"), 7)

	var progress []DeleteProgress
	app := NewWithSettings(&Host{Emit: func(name string, data any) {
		if p, ok := data.(DeleteProgress); ok && name == "delete:progress" {
			progress = append(progress, p)
		}
	}}, filepath.Join(t.TempDir(), "s.json"))
	done := make(chan struct{})
	app.host.Emit = func(name string, data any) {
		if p, ok := data.(DeleteProgress); ok && name == "delete:progress" {
			progress = append(progress, p)
		}
		if name == "scan:done" {
			close(done)
		}
	}
	app.StartScan(root)
	<-done

	res, err := app.Delete([]string{filepath.Join(root, "big"), filepath.Join(root, "single.bin")}, true)
	if err != nil {
		t.Fatal(err)
	}
	if res.Deleted != 2 || res.Freed != 30500 || len(res.Failed) != 0 {
		t.Fatalf("result: %+v", res)
	}
	if _, err := os.Stat(filepath.Join(root, "big")); err == nil {
		t.Fatal("folder still exists")
	}
	last := progress[len(progress)-1]
	if !last.Done || last.BytesDone != 30500 || last.BytesTotal != 30500 || last.FilesDone != 31 {
		t.Fatalf("final progress wrong: %+v", last)
	}
	if s := app.GetSummary(); s.Size != 7 {
		t.Fatalf("tree not updated: %d", s.Size)
	}
}
