package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// repack: a copy of the ZIP at src with some entries changed (nil: left out)
func repack(t *testing.T, src, dst string, change map[string][]byte) {
	t.Helper()
	zr, err := zip.OpenReader(src)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	seen := map[string]bool{}
	for _, f := range zr.File {
		data, ok := change[f.Name]
		seen[f.Name] = true
		if !ok {
			rc, _ := f.Open()
			data, _ = io.ReadAll(rc)
			rc.Close()
		} else if data == nil {
			continue
		}
		w, _ := zw.Create(f.Name)
		w.Write(data)
	}
	for name, data := range change {
		if !seen[name] && data != nil {
			w, _ := zw.Create(name)
			w.Write(data)
		}
	}
	zw.Close()
	os.WriteFile(dst, b.Bytes(), 0o644)
}

func zipEntry(t *testing.T, path, name string) []byte {
	t.Helper()
	zr, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	for _, f := range zr.File {
		if f.Name == name {
			rc, _ := f.Open()
			b, _ := io.ReadAll(rc)
			rc.Close()
			return b
		}
	}
	return nil
}

// A magazine made on a PC (SPEC.md 16.9): the package (npmag.json, the
// pages, the packets), taken in by a server without making its pages again
// (a packet changed in it stays so), made again when another make made it,
// refused when its pages are not all there.
func TestMagPackage(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "in.cbz")
	os.WriteFile(src, testZip(t, map[string][]byte{"p1.png": testSmallPage(1), "p2.png": testSmallPage(2), "p3.png": testSmallPage(3)}), 0o644)
	out := filepath.Join(dir, "Test Mag 5.npmag")
	last := 0
	n, err := magBuildPackage(src, "Test Mag 5 (May 1995).cbz", out, 4, func(d, of int) { last = d })
	if err != nil || n != 3 || last != 3 {
		t.Fatalf("made: %d pages, %v, progress %d", n, err, last)
	}
	var info magPkgInfo
	json.Unmarshal(zipEntry(t, out, "npmag.json"), &info)
	if info.Format != 1 || info.Encoder != magEncoderVersion || info.Title != "Test Mag 5" || info.Issue != "May 1995" || info.Pages != 3 {
		t.Errorf("npmag.json: %+v", info)
	}
	for _, e := range []string{"pages/0001.png", "pages/0003.png", "snes/0001.npp", "snes/0003.npp"} {
		if b := zipEntry(t, out, e); len(b) == 0 || strings.HasPrefix(e, "snes/") && !magValidPacket(b) {
			t.Errorf("%s in the package", e)
		}
	}
	if ents, _ := filepath.Glob(filepath.Join(dir, ".npmag-*")); len(ents) != 0 || fileExists(out+".part") {
		t.Error("work files left")
	}
	p2, p3 := zipEntry(t, out, "snes/0002.npp"), zipEntry(t, out, "snes/0003.npp")

	s := newMags(filepath.Join(dir, "srv"))
	take := func(name, path string) magazine {
		t.Helper()
		f, _ := os.Open(path)
		id, err := s.add(name, f)
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
		<-s.work
		s.make(id)
		m, _ := s.get(id)
		return m
	}
	// page 3's packet swapped for page 2's: kept as it came (nothing made)
	same := filepath.Join(dir, "same.npmag")
	repack(t, out, same, map[string][]byte{"snes/0003.npp": p2})
	m := take("whatever.npmag", same)
	got, _ := os.ReadFile(magPacketPath(filepath.Join(s.dir, m.ID), 3))
	if !m.done() || m.Pages != 3 || m.Title != "Test Mag 5" || m.Issue != "May 1995" || !bytes.Equal(got, p2) || fileExists(filepath.Join(s.dir, m.ID, "source")) {
		t.Errorf("a package taken in: %+v", m)
	}
	// made by another make: its packets made here
	info.Encoder = magEncoderVersion + 1
	jb, _ := json.Marshal(info)
	other := filepath.Join(dir, "other.npmag")
	repack(t, out, other, map[string][]byte{"snes/0003.npp": p2, "npmag.json": jb})
	m = take("other.npmag", other)
	got, _ = os.ReadFile(magPacketPath(filepath.Join(s.dir, m.ID), 3))
	if !m.done() || !bytes.Equal(got, p3) {
		t.Error("a package from another make: its packets not made again")
	}
	// a page missing, a name off the pages
	broken := filepath.Join(dir, "broken.npmag")
	repack(t, out, broken, map[string][]byte{"pages/0002.png": nil, "pages/../../evil.png": testSmallPage(9)})
	m = take("broken.npmag", broken)
	if m.Err == "" || m.done() || !strings.Contains(m.Err, "2 of its 3") {
		t.Errorf("a package without a page: %+v", m)
	}
	if fileExists(filepath.Join(s.dir, "evil.png")) || fileExists(filepath.Join(dir, "evil.png")) {
		t.Error("a name out of the package's folders was written")
	}
}

// A collection (SPEC.md 16.9): a ZIP or tar of magazine files becomes one
// magazine each (loose pictures and notes left out); one magazine file alone
// in a ZIP is read from there; a magazine of pages is not split. On a server
// the collection's entry goes and each magazine comes in line.
func TestMagSplit(t *testing.T) {
	dir := t.TempDir()
	cbz := func(n int) []byte {
		return testZip(t, map[string][]byte{"a.png": testSmallPage(n), "b.png": testSmallPage(n + 1)})
	}
	coll := filepath.Join(dir, "coll.zip")
	os.WriteFile(coll, testZip(t, map[string][]byte{"Mag B.cbz": cbz(3), "Mag A (Jan 1990).cbz": cbz(1), "cover.jpg": testPage(t, 40, 60, 1, "jpg"), "readme.txt": []byte("hi")}), 0o644)
	parts, tmp, err := scanSplit(coll, dir)
	if err != nil || len(parts) != 2 || parts[0].name != "Mag A (Jan 1990).cbz" || parts[1].name != "Mag B.cbz" || tmp == "" || !fileExists(parts[1].path) {
		t.Fatalf("a collection: %+v %v", parts, err)
	}
	os.RemoveAll(tmp)
	// a tar of two
	var tb bytes.Buffer
	tw := tar.NewWriter(&tb)
	for i, name := range []string{"x/One.cbz", "x/Two.cbz"} {
		d := cbz(i * 4)
		tw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(d)), Typeflag: tar.TypeReg})
		tw.Write(d)
	}
	tw.Close()
	tarp := filepath.Join(dir, "coll.tar")
	os.WriteFile(tarp, tb.Bytes(), 0o644)
	if parts, tmp, err := scanSplit(tarp, dir); err != nil || len(parts) != 2 || parts[0].name != "One.cbz" {
		t.Errorf("a tar collection: %+v %v", parts, err)
	} else {
		os.RemoveAll(tmp)
	}
	// one magazine file in a ZIP; a magazine of pages
	one := filepath.Join(dir, "one.zip")
	os.WriteFile(one, testZip(t, map[string][]byte{"Only.cbz": cbz(5)}), 0o644)
	if parts, tmp, _ := scanSplit(one, dir); len(parts) != 1 {
		t.Errorf("one in a ZIP: %+v", parts)
	} else {
		os.RemoveAll(tmp)
	}
	pages := filepath.Join(dir, "pages.cbz")
	os.WriteFile(pages, testZip(t, map[string][]byte{"1.png": testSmallPage(1), "2.png": testSmallPage(2), "3.png": testSmallPage(3), "x.cbz": cbz(1)}), 0o644)
	if parts, _, _ := scanSplit(pages, dir); parts != nil {
		t.Errorf("a magazine of pages split: %+v", parts)
	}
	if ents, _ := filepath.Glob(filepath.Join(dir, ".split-*")); len(ents) != 0 {
		t.Errorf("%d split folders left", len(ents))
	}
	// on a server
	s := newMags(filepath.Join(dir, "srv"))
	f, _ := os.Open(coll)
	id, _ := s.add("coll.zip", f)
	f.Close()
	<-s.work
	s.make(id)
	all := s.all()
	if len(all) != 2 || fileExists(filepath.Join(s.dir, id, "meta.json")) {
		t.Fatalf("the collection on a server: %d magazines", len(all))
	}
	for range all {
		s.make(<-s.work)
	}
	all = s.all()
	if !all[0].done() || !all[1].done() || all[0].Title != "Mag B" && all[1].Title != "Mag B" || all[0].Issue != "Jan 1990" && all[1].Issue != "Jan 1990" {
		t.Errorf("its magazines: %+v", all)
	}
}

// make-magazine.bat's program (-make-magazine): files dragged onto it, a
// collection among them, each made into a .npmag next to it; a package
// given again left as it is; one not a magazine counted; no work files left.
func TestMagazineTool(t *testing.T) {
	dir := t.TempDir()
	mk := func(n int) []byte {
		return testZip(t, map[string][]byte{"a.png": testSmallPage(n), "b.png": testSmallPage(n + 1)})
	}
	coll := filepath.Join(dir, "Collection.zip")
	os.WriteFile(coll, testZip(t, map[string][]byte{"Super Play 12 (Oct 1993).cbz": mk(1), "Super Play 13.cbz": mk(3)}), 0o644)
	single := filepath.Join(dir, "Nintendo Power 028 (Sep 1991).cbz")
	os.WriteFile(single, mk(5), 0o644)
	junk := filepath.Join(dir, "notes.cbz")
	os.WriteFile(junk, []byte("not a magazine at all"), 0o644)
	var out bytes.Buffer
	if code := magazineTool([]string{coll, single, junk}, &out); code != 1 {
		t.Errorf("exit %d (one not a magazine)", code)
	}
	for _, want := range []string{"Super Play 12 (Oct 1993).npmag", "Super Play 13.npmag", "Nintendo Power 028 (Sep 1991).npmag"} {
		if !magIsPackage(filepath.Join(dir, want)) {
			t.Errorf("no %s", want)
		}
	}
	text := out.String()
	if !strings.Contains(text, "2 magazines in it") || !strings.Contains(text, "3 made") || !strings.Contains(text, "1 not") || !strings.Contains(text, "admin page") {
		t.Errorf("what it said:\n%s", text)
	}
	out.Reset()
	if code := magazineTool([]string{filepath.Join(dir, "Super Play 13.npmag")}, &out); code != 0 || !strings.Contains(out.String(), "made already") {
		t.Errorf("a package again: %d %s", code, out.String())
	}
	if ents, _ := filepath.Glob(filepath.Join(dir, ".*")); len(ents) != 0 {
		t.Errorf("work files left: %v", ents)
	}
	if code := magazineTool(nil, &out); code != 1 {
		t.Error("no files")
	}
}

// The admin page's upload with several files at once: a package and a
// magazine both taken in, the package on the shelf once taken in.
func TestAdminMagsSeveral(t *testing.T) {
	f := newAdminFixture(t)
	f.a.bsx.Mags = newMags(f.a.bsx.Dir)
	s := f.a.bsx.Mags
	f.login()
	dir := t.TempDir()
	src := filepath.Join(dir, "in.cbz")
	os.WriteFile(src, testZip(t, map[string][]byte{"1.png": testSmallPage(1), "2.png": testSmallPage(2)}), 0o644)
	pkg := filepath.Join(dir, "Packed 1.npmag")
	if _, err := magBuildPackage(src, "Packed 1.cbz", pkg, 2, func(int, int) {}); err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	mw := multipart.NewWriter(&b)
	mw.WriteField("csrf", f.csrf)
	for name, path := range map[string]string{"Packed 1.npmag": pkg, "Plain 2.cbz": src} {
		w, _ := mw.CreateFormFile("file", name)
		data, _ := os.ReadFile(path)
		w.Write(data)
	}
	mw.Close()
	q := httptest.NewRequest("POST", "/admin/magazines/upload", &b)
	q.Header.Set("Content-Type", mw.FormDataContentType())
	q.RemoteAddr = "127.0.0.1:5000"
	q.AddCookie(f.cookie)
	w := httptest.NewRecorder()
	f.h.ServeHTTP(w, q)
	if ok, msg := magMsg(w); ok != "ok" || !strings.Contains(msg, "Packed 1") || !strings.Contains(msg, "Plain 2") {
		t.Fatalf("two files: %s %s", ok, msg)
	}
	for range 2 {
		s.make(<-s.work)
	}
	for _, m := range s.all() {
		if !m.done() {
			t.Errorf("%s not made: %s", m.Title, m.Err)
		}
	}
}
