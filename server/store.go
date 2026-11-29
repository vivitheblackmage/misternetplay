package main

import (
	"errors"
	"os"
	"path/filepath"
)

// The server's files on disk (SPEC.md 7, Storage). A crash or a power cut
// at any moment leaves each file whole: the old version or the new one, never
// a half-written one. That matters on a Raspberry Pi that loses power and on a
// MiSTer's FAT card, where a rename alone does not order the writes.
//
//   - writeAtomic: a file written to <path>.new, flushed to the disk, renamed
//     over <path>, and the folder flushed (pictures, music, everything big);
//   - writeDoc: the same for a settings or state document, keeping the version
//     before it as <path>.bak;
//   - readDoc: a document back, from <path>, else <path>.new (written whole but
//     not yet renamed when the power went), else <path>.bak, the first that
//     the caller can decode.
//
// The files are the server's own: no rights for the group or others (they hold
// players' names, their history and the town's drafts).

// syncWrites: flush each file to the disk (false only in the tests, where a
// flush per save made them 25 times slower in Docker).
var syncWrites = true

// filePerm and dirPerm: the server's own files and folders.
const (
	filePerm = 0o600
	dirPerm  = 0o700
)

// writeAtomic: data to path, whole or not at all (see above).
func writeAtomic(path string, data []byte, perm os.FileMode) error {
	return writeFile(path, data, false)
}

// writeDoc: a document to path, the version before kept as path.bak.
func writeDoc(path string, data []byte) error {
	return writeFile(path, data, true)
}

func writeFile(path string, data []byte, keep bool) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, dirPerm); err != nil {
		return err
	}
	tmp := path + ".new"
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, filePerm)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if syncWrites {
		if err := f.Sync(); err != nil {
			f.Close()
			os.Remove(tmp)
			return err
		}
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	if keep {
		if _, err := os.Stat(path); err == nil {
			if err := os.Rename(path, path+".bak"); err != nil {
				return err
			}
		}
	}
	if err := os.Rename(tmp, path); err != nil {
		return err
	}
	if syncWrites {
		syncDir(dir)
	}
	return nil
}

// syncDir flushes a folder's entries (the rename) to the disk; Windows cannot
// open a folder for that and does not need it.
func syncDir(dir string) {
	d, err := os.Open(dir)
	if err != nil {
		return
	}
	d.Sync()
	d.Close()
}

// removeDoc: a document gone, with its other versions (else a .bak would
// bring it back at the next start).
func removeDoc(path string) {
	for _, p := range []string{path, path + ".new", path + ".bak"} {
		os.Remove(p)
	}
}

// errNoDoc: none of a document's versions is there.
var errNoDoc = errors.New("no such document")

// readDoc: the first of path, path.new, path.bak that decode accepts. An
// empty file counts as missing. errNoDoc when none is there; the last decode
// error when all that are there are broken.
func readDoc(path string, decode func([]byte) error) error {
	var last error = errNoDoc
	for _, p := range []string{path, path + ".new", path + ".bak"} {
		b, err := os.ReadFile(p)
		if err != nil || len(b) == 0 {
			continue
		}
		if err := decode(b); err != nil {
			last = err
			continue
		}
		return nil
	}
	return last
}
