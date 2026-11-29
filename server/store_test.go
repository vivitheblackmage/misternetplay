package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// The tests write without flushing to the disk (syncWrites), except
// TestStore's own writes.
func TestMain(m *testing.M) {
	syncWrites = false
	os.Exit(m.Run())
}

// Storage (SPEC.md 7, Features): a document's versions as a power cut can leave them
// (only .new, a broken file with a good .bak), the version before kept, a
// removed document gone with its versions, the files private to the server.
func TestStore(t *testing.T) {
	syncWrites = true
	defer func() { syncWrites = false }()
	dir := t.TempDir()
	p := filepath.Join(dir, "sub", "doc.json")
	read := func() (int, error) {
		var v struct{ N int }
		err := readDoc(p, func(b []byte) error { return json.Unmarshal(b, &v) })
		return v.N, err
	}
	if _, err := read(); err != errNoDoc {
		t.Fatalf("nothing there: %v", err)
	}
	for n := 1; n <= 3; n++ {
		if err := writeDoc(p, []byte(`{"N":`+string(rune('0'+n))+`}`)); err != nil {
			t.Fatal(err)
		}
	}
	if n, err := read(); n != 3 || err != nil {
		t.Fatalf("written: %d %v", n, err)
	}
	if b, _ := os.ReadFile(p + ".bak"); string(b) != `{"N":2}` {
		t.Errorf(".bak: %q", b)
	}
	if _, err := os.Stat(p + ".new"); err == nil {
		t.Error(".new left behind")
	}
	if runtime.GOOS != "windows" {
		if st, _ := os.Stat(p); st.Mode().Perm() != filePerm {
			t.Errorf("file mode %v", st.Mode().Perm())
		}
		if st, _ := os.Stat(filepath.Dir(p)); st.Mode().Perm() != dirPerm {
			t.Errorf("folder mode %v", st.Mode().Perm())
		}
	}
	// the power went between the renames: no doc.json, a whole .new
	os.Rename(p, p+".new")
	if n, err := read(); n != 3 || err != nil {
		t.Errorf("only .new: %d %v", n, err)
	}
	// the power went while writing: a broken doc.json, the .bak whole
	os.WriteFile(p, []byte(`{"N":`), 0o600)
	os.Remove(p + ".new")
	if n, err := read(); n != 2 || err != nil {
		t.Errorf("broken file: %d %v", n, err)
	}
	// empty counts as missing
	os.WriteFile(p, nil, 0o600)
	if n, _ := read(); n != 2 {
		t.Errorf("empty file: %d", n)
	}
	removeDoc(p)
	if _, err := read(); err != errNoDoc {
		t.Errorf("removed: %v", err)
	}
	// big files: no .bak
	q := filepath.Join(dir, "song.mp3")
	writeAtomic(q, []byte("one"), 0o644)
	writeAtomic(q, []byte("two"), 0o644)
	if _, err := os.Stat(q + ".bak"); err == nil {
		t.Error("a .bak of a big file")
	}
	if b, _ := os.ReadFile(q); string(b) != "two" {
		t.Errorf("song: %q", b)
	}
}
