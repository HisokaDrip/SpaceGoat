package dupes

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestFind(t *testing.T) {
	dir := t.TempDir()
	big := bytes.Repeat([]byte("spacegoat"), 20000) // 180 KB, > partial size
	bigOther := append(append([]byte{}, big[:len(big)-1]...), 'X')
	files := map[string][]byte{
		"a.bin": big, "b.bin": big, "c.bin": bigOther, // c differs only at the end
		"s1.txt": []byte("hello"), "s2.txt": []byte("hello"), "s3.txt": []byte("world"),
	}
	var list []File
	for name, data := range files {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatal(err)
		}
		list = append(list, File{Path: p, Size: int64(len(data))})
	}
	// A hard link must not count as a duplicate.
	if err := os.Link(filepath.Join(dir, "a.bin"), filepath.Join(dir, "a-link.bin")); err != nil {
		t.Fatal(err)
	}
	list = append(list, File{Path: filepath.Join(dir, "a-link.bin"), Size: int64(len(big))})

	groups, err := Find(context.Background(), list, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(groups) != 2 {
		t.Fatalf("want 2 groups, got %d: %+v", len(groups), groups)
	}
	if groups[0].Size != int64(len(big)) || len(groups[0].Files) != 2 || groups[0].Wasted != int64(len(big)) {
		t.Fatalf("big group wrong: %+v", groups[0])
	}
	if len(groups[1].Files) != 2 || groups[1].Size != 5 {
		t.Fatalf("small group wrong: %+v", groups[1])
	}
}
