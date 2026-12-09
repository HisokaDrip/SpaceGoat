package core

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func newTestApp(t *testing.T) (*App, chan string) {
	t.Helper()
	events := make(chan string, 1000)
	host := &Host{Emit: func(name string, _ any) {
		select {
		case events <- name:
		default:
		}
	}}
	return NewWithSettings(host, filepath.Join(t.TempDir(), "settings.json")), events
}

func waitFor(t *testing.T, events chan string, want string) {
	t.Helper()
	deadline := time.After(10 * time.Second)
	for {
		select {
		case e := <-events:
			if e == want {
				return
			}
			if e == "scan:error" {
				t.Fatal("scan failed")
			}
		case <-deadline:
			t.Fatalf("timed out waiting for %s", want)
		}
	}
}

func put(t *testing.T, p string, n int) {
	t.Helper()
	os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, make([]byte, n), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestExclusionsEndToEnd(t *testing.T) {
	root := t.TempDir()
	put(t, filepath.Join(root, "keep", "a.bin"), 100)
	put(t, filepath.Join(root, "games", "big.pak"), 5000)
	put(t, filepath.Join(root, "proj", "node_modules", "x.js"), 700)
	put(t, filepath.Join(root, "disk.iso"), 900)

	a, events := newTestApp(t)
	if err := a.StartScan(root); err != nil {
		t.Fatal(err)
	}
	waitFor(t, events, "scan:done")
	if s := a.GetSummary(); s.Size != 6700 || s.Target != root {
		t.Fatalf("summary wrong: %+v", s)
	}

	// Excluding a folder hides it from the current scan at once.
	r, err := a.AddExclusion(filepath.Join(root, "games"))
	if err != nil || r.Rule.Kind != "folder" || r.Hidden != 1 || r.Size != 5000 {
		t.Fatalf("add folder: %+v %v", r, err)
	}
	if again, _ := a.AddExclusion(filepath.Join(root, "games") + string(filepath.Separator)); !again.Exists {
		t.Fatal("duplicate exclusion should be detected")
	}
	// A pattern prunes matches anywhere.
	if r, err := a.AddExclusion("node_modules"); err != nil || r.Hidden != 1 || r.Size != 700 {
		t.Fatalf("add pattern: %+v %v", r, err)
	}
	if s := a.GetSummary(); s.Size != 1000 || s.Excluded != 2 {
		t.Fatalf("after exclusions: %+v", s)
	}

	// Persisted to disk.
	b, _ := os.ReadFile(a.settingsFile)
	var st settings
	if json.Unmarshal(b, &st) != nil || len(st.Exclusions) != 2 {
		t.Fatalf("settings not saved: %s", b)
	}

	// A fresh scan skips them from the start, and *.iso too.
	a.AddExclusion("*.iso")
	a.StartScan(root)
	waitFor(t, events, "scan:done")
	if s := a.GetSummary(); s.Size != 100 || s.Excluded != 3 {
		t.Fatalf("rescan: size=%d excluded=%d", s.Size, s.Excluded)
	}

	// Removing brings things back on the next scan.
	if err := a.RemoveExclusion(filepath.Join(root, "games")); err != nil {
		t.Fatal(err)
	}
	a.StartScan(root)
	waitFor(t, events, "scan:done")
	if s := a.GetSummary(); s.Size != 5100 {
		t.Fatalf("after removing: %d", s.Size)
	}

	// Reloading the app keeps the remaining rules.
	b2 := NewWithSettings(&Host{}, a.settingsFile)
	if got := b2.GetExclusions(); len(got) != 2 {
		t.Fatalf("reload: %+v", got)
	}
	if !b2.IsExcluded(filepath.Join(root, "x", "node_modules", "y")) {
		t.Fatal("IsExcluded should honour patterns")
	}
}
