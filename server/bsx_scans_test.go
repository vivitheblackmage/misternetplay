package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// a picture of w x h with its number drawn as a band of grey (to tell the
// pages apart after the import)
func testPage(t *testing.T, w, h, n int, kind string) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{uint8(n * 20), 240, 240, 255})
		}
	}
	var b bytes.Buffer
	if kind == "png" {
		png.Encode(&b, img)
	} else {
		jpeg.Encode(&b, img, &jpeg.Options{Quality: 90})
	}
	return b.Bytes()
}

func testZip(t *testing.T, files map[string][]byte) []byte {
	t.Helper()
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		w, _ := zw.Create(n)
		w.Write(files[n])
	}
	zw.Close()
	return b.Bytes()
}

// the pages imported: their numbers (from the first pixel's red) in order
func importedPages(t *testing.T, dir string) []int {
	t.Helper()
	ents, _ := os.ReadDir(dir)
	var out []int
	for _, e := range ents {
		if e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		b, _ := os.ReadFile(filepath.Join(dir, e.Name()))
		img, _, err := image.Decode(bytes.NewReader(b))
		if err != nil {
			t.Fatalf("%s: %v", e.Name(), err)
		}
		r, _, _, _ := img.At(0, 0).RGBA()
		out = append(out, int((r>>8)+10)/20)
	}
	return out
}

// Scanned magazines' import (SPEC.md 16.9): every format read without
// anything installed, the pages in natural order, what is not a page left
// out, an archive in an archive one step down, a PDF's JPEG pages, the sizes
// bounded.
func TestScanImport(t *testing.T) {
	if !natLess("page2.jpg", "page10.jpg") || natLess("page10.jpg", "page2.jpg") || !natLess("a/01.png", "a/1b.png") || !natLess("Page 9", "page 10") {
		t.Error("natural order")
	}
	if scanKind([]byte("Rar!\x1a\x07\x01\x00")) != "rar" || scanKind([]byte("PK\x03\x04")) != "zip" || scanKind([]byte("%PDF-1.4")) != "pdf" ||
		scanKind([]byte{0xFF, 0xD8, 0xFF, 0xE0}) != "jpg" || scanKind([]byte("7z\xbc\xaf\x27\x1c")) != "7z" || scanKind([]byte("RIFF\x00\x00\x00\x00WEBPVP8 ")) != "webp" {
		t.Error("kinds")
	}
	dir := t.TempDir()
	run := func(name string, data []byte) ([]int, error) {
		src := filepath.Join(dir, name)
		os.WriteFile(src, data, 0o644)
		out := filepath.Join(dir, "out-"+name)
		_, err := scanImport(src, out)
		return importedPages(t, out), err
	}
	eq := func(a []int, b ...int) bool { return fmt.Sprint(a) == fmt.Sprint(b) }

	// CBZ: pages out of order, things that are not pages
	cbz := testZip(t, map[string][]byte{
		"Mag/page10.jpg": testPage(t, 40, 60, 10, "jpg"), "Mag/page2.jpg": testPage(t, 40, 60, 2, "jpg"),
		"Mag/page1.png": testPage(t, 40, 60, 1, "png"), "Mag/Thumbs.db": []byte("x"), "__MACOSX/Mag/._page1.png": testPage(t, 40, 60, 7, "png"),
		"Mag/info.txt": []byte("scanned by"), "Mag/tiny.png": testPage(t, 8, 8, 9, "png"), "Mag/wide.png": testPage(t, 12001, 16, 8, "png"),
	})
	if p, err := run("a.cbz", cbz); err != nil || !eq(p, 1, 2, 10) {
		t.Errorf("CBZ: %v %v", p, err)
	}
	// CBT
	var tb bytes.Buffer
	tw := tar.NewWriter(&tb)
	for _, n := range []int{3, 1, 2} {
		d := testPage(t, 40, 60, n, "jpg")
		tw.WriteHeader(&tar.Header{Name: fmt.Sprintf("p%d.jpg", n), Mode: 0o644, Size: int64(len(d)), Typeflag: tar.TypeReg})
		tw.Write(d)
	}
	tw.Close()
	if p, err := run("b.cbt", tb.Bytes()); err != nil || !eq(p, 1, 2, 3) {
		t.Errorf("CBT: %v %v", p, err)
	}
	// a ZIP holding a CBZ (as a ZIP holding a CBR); one more step down is left out
	inner := testZip(t, map[string][]byte{"1.jpg": testPage(t, 40, 60, 4, "jpg"), "2.jpg": testPage(t, 40, 60, 5, "jpg")})
	deeper := testZip(t, map[string][]byte{"x.cbz": testZip(t, map[string][]byte{"1.jpg": testPage(t, 40, 60, 6, "jpg")})})
	outer := testZip(t, map[string][]byte{"Magazine.cbz": inner, "zz.cbz": deeper, "readme.txt": []byte("hi")})
	if p, err := run("c.zip", outer); err != nil || !eq(p, 4, 5) {
		t.Errorf("nested: %v %v", p, err)
	}
	// a PDF of JPEG pages
	var pdf bytes.Buffer
	pdf.WriteString("%PDF-1.4\n")
	for i, n := range []int{2, 3} {
		j := testPage(t, 40, 60, n, "jpg")
		fmt.Fprintf(&pdf, "%d 0 obj\n<< /Type /XObject /Subtype /Image /Width 40 /Height 60 /ColorSpace /DeviceRGB /BitsPerComponent 8 /Filter /DCTDecode /Length %d >>\nstream\n", i+1, len(j))
		pdf.Write(j)
		pdf.WriteString("\nendstream\nendobj\n")
	}
	pdf.WriteString("trailer\n<< >>\n%%EOF\n")
	if p, err := run("d.pdf", pdf.Bytes()); err != nil || !eq(p, 2, 3) {
		t.Errorf("PDF: %v %v", p, err)
	}
	// one picture
	if p, err := run("e.png", testPage(t, 40, 60, 7, "png")); err != nil || !eq(p, 7) {
		t.Errorf("a picture: %v %v", p, err)
	}
	// nothing of ours
	if _, err := run("f.cbz", testZip(t, map[string][]byte{"a.txt": []byte("no")})); err == nil || !strings.Contains(err.Error(), "No pages") {
		t.Errorf("no pages: %v", err)
	}
	if _, err := run("g.doc", []byte("just words, not a magazine at all")); err == nil {
		t.Error("not a magazine")
	}
}

// The user's magazine (a ZIP holding a RAR5 CBR, ROADMAP 5f), when it is
// here: all its pages, as pictures.
func TestScanImportSample(t *testing.T) {
	src := os.Getenv("NP_SCAN_SAMPLE")
	if src == "" {
		t.Skip("NP_SCAN_SAMPLE not set")
	}
	out := t.TempDir()
	n, err := scanImport(src, out)
	if err != nil || n < 10 {
		t.Fatalf("%d pages, %v", n, err)
	}
	ents, _ := os.ReadDir(out)
	sizes := map[string]int{}
	for _, e := range ents {
		if e.IsDir() {
			continue
		}
		f, _ := os.Open(filepath.Join(out, e.Name()))
		cfg, _, err := image.DecodeConfig(f)
		f.Close()
		if err != nil {
			t.Errorf("%s: %v", e.Name(), err)
		}
		sizes[fmt.Sprintf("%dx%d", cfg.Width, cfg.Height)]++
	}
	t.Logf("%d pages, sizes %v", n, sizes)
}
