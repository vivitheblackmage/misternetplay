package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"unicode"

	"github.com/nwaples/rardecode/v2"
	_ "golang.org/x/image/webp"
)

// Scanned magazines (ROADMAP 5f, research/tidningar-i-staden.md): a magazine
// comes as a comic archive or a PDF and is unpacked here into its pages, one
// picture a file, in the order of their names. Read without anything
// installed: CBR/RAR (RAR4 and RAR5), CBZ/ZIP, CBT/tar, JPEG, PNG, GIF and
// WebP pictures, an archive in an archive (one step down: a ZIP holding a
// CBR), and a PDF's JPEG pages; with 7-Zip installed CB7/7z, with poppler's
// pdftoppm any PDF. What comes from an archive is untrusted: its names are
// never used as paths, and the sizes are bounded (scanLimits).

const (
	scanPagesMax   = 999       // pages in a magazine (three digits on the SNES)
	scanPageMax    = 100 << 20 // a page's file
	scanTotalMax   = 2 << 30   // a magazine unpacked
	scanPixelsMax  = 12000     // a page's side
	scanNestedMax  = 1         // archives in archives
	scanArchiveMax = 4 << 30   // an archive in an archive, spilled to a file
)

// scanKind: what the bytes at the start of a file are ("" none of ours).
func scanKind(head []byte) string {
	switch {
	case bytes.HasPrefix(head, []byte("Rar!\x1a\x07")):
		return "rar"
	case bytes.HasPrefix(head, []byte("PK\x03\x04")), bytes.HasPrefix(head, []byte("PK\x05\x06")):
		return "zip"
	case bytes.HasPrefix(head, []byte("7z\xbc\xaf\x27\x1c")):
		return "7z"
	case bytes.HasPrefix(head, []byte("%PDF")):
		return "pdf"
	case len(head) > 262 && string(head[257:262]) == "ustar":
		return "tar"
	case bytes.HasPrefix(head, []byte{0xFF, 0xD8, 0xFF}):
		return "jpg"
	case bytes.HasPrefix(head, []byte("\x89PNG")):
		return "png"
	case bytes.HasPrefix(head, []byte("GIF8")):
		return "gif"
	case len(head) >= 12 && string(head[:4]) == "RIFF" && string(head[8:12]) == "WEBP":
		return "webp"
	}
	return ""
}

func scanPicture(kind string) bool {
	return kind == "jpg" || kind == "png" || kind == "gif" || kind == "webp"
}

// scanEntry: a file in an archive as it comes: its name (only to sort) and
// a way to read it once.
type scanEntry struct {
	name string
	size int64 // -1: not known
	open func() (io.ReadCloser, error)
}

// natLess: names in natural order ("page2" before "page10"), folders first
// as they are.
func natLess(a, b string) bool {
	a, b = strings.ToLower(a), strings.ToLower(b)
	for a != "" && b != "" {
		ra, rb := []rune(a)[0], []rune(b)[0]
		if unicode.IsDigit(ra) && unicode.IsDigit(rb) {
			na, nb := leadDigits(a), leadDigits(b)
			ta, tb := strings.TrimLeft(na, "0"), strings.TrimLeft(nb, "0")
			if len(ta) != len(tb) {
				return len(ta) < len(tb)
			}
			if ta != tb {
				return ta < tb
			}
			a, b = a[len(na):], b[len(nb):]
			continue
		}
		if ra != rb {
			return ra < rb
		}
		a, b = a[len(string(ra)):], b[len(string(rb)):]
	}
	return len(a) < len(b)
}

func leadDigits(s string) string {
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	return s[:i]
}

// scanSkip: a name that is not a page (system files, folders of Mac
// resources, notes).
func scanSkip(name string) bool {
	base := strings.ToLower(filepath.Base(strings.ReplaceAll(name, "\\", "/")))
	return strings.Contains(strings.ToLower(name), "__macosx") || strings.HasPrefix(base, ".") || base == "thumbs.db" ||
		base == "desktop.ini" || strings.HasSuffix(base, ".nfo") || strings.HasSuffix(base, ".txt") || strings.HasSuffix(base, ".xml")
}

// scanImport: the pages of a magazine file (src) into dir as 0001.<ext>,
// 0002.<ext> ... (a wide page, a spread, stays one page here); the number of
// pages. dir must be empty.
func scanImport(src, dir string) (int, error) {
	if err := os.MkdirAll(dir, dirPerm); err != nil {
		return 0, err
	}
	im := &scanImporter{dir: dir}
	if err := im.file(src, 0); err != nil {
		return im.n, err
	}
	if im.n == 0 {
		return 0, errors.New("No pages in it: a magazine is a CBR, CBZ, CB7, CBT, PDF or pictures (JPEG, PNG, GIF, WebP).")
	}
	return im.n, nil
}

type scanImporter struct {
	dir   string
	n     int
	total int64
}

// page: one page's bytes, checked to be a picture of a sane size.
func (im *scanImporter) page(data []byte) error {
	kind := scanKind(data[:min(len(data), 300)])
	if !scanPicture(kind) {
		return nil
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width < 16 || cfg.Height < 16 || cfg.Width > scanPixelsMax || cfg.Height > scanPixelsMax {
		return nil // (not a page we can show)
	}
	if im.n >= scanPagesMax {
		return fmt.Errorf("More than %d pages.", scanPagesMax)
	}
	im.total += int64(len(data))
	if im.total > scanTotalMax {
		return errors.New("The magazine is larger than 2 GB unpacked.")
	}
	im.n++
	return writeAtomic(filepath.Join(im.dir, fmt.Sprintf("%04d.%s", im.n, kind)), data, 0o644)
}

// file: a file of any of the kinds.
func (im *scanImporter) file(path string, depth int) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	head := make([]byte, 300)
	n, _ := io.ReadFull(f, head)
	head = head[:n]
	f.Seek(0, io.SeekStart)
	st, err := f.Stat()
	if err != nil {
		return err
	}
	kind := scanKind(head)
	switch {
	case scanPicture(kind):
		if st.Size() > scanPageMax {
			return errors.New("That picture is larger than 100 MB.")
		}
		b, err := io.ReadAll(f)
		if err != nil {
			return err
		}
		return im.page(b)
	case kind == "zip":
		zr, err := zip.NewReader(f, st.Size())
		if err != nil {
			return fmt.Errorf("The ZIP/CBZ cannot be read: %v", err)
		}
		var es []scanEntry
		for _, zf := range zr.File {
			zf := zf
			if zf.FileInfo().IsDir() {
				continue
			}
			es = append(es, scanEntry{zf.Name, int64(zf.UncompressedSize64), func() (io.ReadCloser, error) { return zf.Open() }})
		}
		return im.entries(es, depth)
	case kind == "tar":
		return im.stream(f, depth, func(r io.Reader, each func(string, int64, io.Reader) error) error {
			tr := tar.NewReader(r)
			for {
				h, err := tr.Next()
				if err == io.EOF {
					return nil
				}
				if err != nil {
					return fmt.Errorf("The tar/CBT cannot be read: %v", err)
				}
				if h.Typeflag != tar.TypeReg {
					continue
				}
				if err := each(h.Name, h.Size, tr); err != nil {
					return err
				}
			}
		})
	case kind == "rar":
		return im.stream(f, depth, func(r io.Reader, each func(string, int64, io.Reader) error) error {
			rr, err := rardecode.NewReader(r)
			if err != nil {
				return fmt.Errorf("The RAR/CBR cannot be read: %v", err)
			}
			for {
				h, err := rr.Next()
				if err == io.EOF {
					return nil
				}
				if err != nil {
					return fmt.Errorf("The RAR/CBR cannot be read: %v", err)
				}
				if h.IsDir {
					continue
				}
				if err := each(h.Name, h.UnPackedSize, rr); err != nil {
					return err
				}
			}
		})
	case kind == "7z":
		return im.external7z(path, depth)
	case kind == "pdf":
		return im.pdf(f, st.Size(), path)
	}
	return errors.New("Not a magazine: a CBR, CBZ, CB7, CBT, PDF or pictures (JPEG, PNG, GIF, WebP).")
}

// stream: an archive read in its order (RAR, tar: they cannot be read in
// another): pictures kept by name to be sorted, an archive in it spilled to
// a file and read in turn; all in name order at the end.
func (im *scanImporter) stream(f *os.File, depth int, walk func(io.Reader, func(string, int64, io.Reader) error) error) error {
	tmp, err := os.MkdirTemp(im.dir, ".in-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	type got struct{ name, file string }
	var gots []got
	k := 0
	err = walk(f, func(name string, size int64, r io.Reader) error {
		if scanSkip(name) {
			return nil
		}
		if size > scanArchiveMax {
			return errors.New("A file in it is larger than 4 GB.")
		}
		head := make([]byte, 300)
		n, _ := io.ReadFull(r, head)
		head = head[:n]
		kind := scanKind(head)
		if kind == "" || kind == "pdf" && depth >= scanNestedMax || !scanPicture(kind) && depth >= scanNestedMax {
			return nil
		}
		if scanPicture(kind) && size > scanPageMax {
			return nil
		}
		k++
		p := filepath.Join(tmp, fmt.Sprintf("%05d", k))
		out, err := os.Create(p)
		if err != nil {
			return err
		}
		lim := int64(scanArchiveMax)
		if scanPicture(kind) {
			lim = scanPageMax
		}
		_, err = io.Copy(out, io.MultiReader(bytes.NewReader(head), io.LimitReader(r, lim)))
		out.Close()
		if err != nil {
			return err
		}
		gots = append(gots, got{name, p})
		return nil
	})
	if err != nil {
		return err
	}
	sort.SliceStable(gots, func(i, j int) bool { return natLess(gots[i].name, gots[j].name) })
	for _, g := range gots {
		if err := im.file(g.file, depth+1); err != nil {
			return err
		}
		os.Remove(g.file)
	}
	return nil
}

// entries: an archive read in any order (ZIP): in name order, pictures as
// pages, an archive in it spilled to a file and read.
func (im *scanImporter) entries(es []scanEntry, depth int) error {
	sort.SliceStable(es, func(i, j int) bool { return natLess(es[i].name, es[j].name) })
	for _, e := range es {
		if scanSkip(e.name) || e.size > scanArchiveMax {
			continue
		}
		rc, err := e.open()
		if err != nil {
			return fmt.Errorf("%s cannot be read: %v", filepath.Base(e.name), err)
		}
		head := make([]byte, 300)
		n, _ := io.ReadFull(rc, head)
		head = head[:n]
		kind := scanKind(head)
		switch {
		case scanPicture(kind):
			b, err := io.ReadAll(io.LimitReader(rc, scanPageMax))
			rc.Close()
			if err != nil {
				return err
			}
			if err := im.page(append(head, b...)); err != nil {
				return err
			}
		case kind != "" && depth < scanNestedMax:
			tmp, err := os.CreateTemp(im.dir, ".in-")
			if err != nil {
				rc.Close()
				return err
			}
			_, err = io.Copy(tmp, io.MultiReader(bytes.NewReader(head), io.LimitReader(rc, scanArchiveMax)))
			rc.Close()
			tmp.Close()
			if err == nil {
				err = im.file(tmp.Name(), depth+1)
			}
			os.Remove(tmp.Name())
			if err != nil {
				return err
			}
		default:
			rc.Close()
		}
	}
	return nil
}

// external7z: a CB7/7z with 7-Zip's program (7z, 7za or 7zz), into a folder
// and read from there.
func (im *scanImporter) external7z(path string, depth int) error {
	var exe string
	for _, n := range []string{"7z", "7za", "7zz", "7z.exe", "7za.exe"} {
		if p, err := exec.LookPath(n); err == nil {
			exe = p
			break
		}
		if p := filepath.Join(exeDir(), n); fileExists(p) {
			exe = p
			break
		}
	}
	if exe == "" {
		return errors.New("A CB7/7z needs 7-Zip on the server: on a Raspberry Pi or Debian sudo apt install 7zip; on Windows 7z.exe in the server's folder. Or pack it as a CBZ.")
	}
	tmp, err := os.MkdirTemp(im.dir, ".7z-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	if out, err := exec.Command(exe, "x", "-y", "-o"+tmp, "--", path).CombinedOutput(); err != nil {
		return fmt.Errorf("7-Zip could not unpack it: %s", strings.TrimSpace(string(out[:min(len(out), 200)])))
	}
	var es []scanEntry
	filepath.WalkDir(tmp, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		info, _ := d.Info()
		rel, _ := filepath.Rel(tmp, p)
		es = append(es, scanEntry{rel, info.Size(), func() (io.ReadCloser, error) { return os.Open(p) }})
		return nil
	})
	return im.entries(es, depth)
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.Mode().IsRegular()
}

// pdf: a PDF's pages: its JPEG pictures (/DCTDecode) in the order they are
// in the file (a scanned PDF has one a page), else with pdftoppm when it is
// installed.
func (im *scanImporter) pdf(f *os.File, size int64, path string) error {
	if size > scanArchiveMax {
		return errors.New("The PDF is larger than 4 GB.")
	}
	b, err := io.ReadAll(f)
	if err != nil {
		return err
	}
	jpegs := pdfJPEGs(b)
	if len(jpegs) > 0 {
		for _, j := range jpegs {
			if err := im.page(j); err != nil {
				return err
			}
		}
		return nil
	}
	exe := ""
	for _, n := range []string{"pdftoppm", "pdftoppm.exe"} {
		if p, err := exec.LookPath(n); err == nil {
			exe = p
			break
		}
		if p := filepath.Join(exeDir(), n); fileExists(p) {
			exe = p
			break
		}
	}
	if exe == "" {
		return errors.New("This PDF's pages are not JPEG pictures: the server needs poppler's pdftoppm for it (on a Raspberry Pi or Debian sudo apt install poppler-utils), or give it as a CBZ.")
	}
	tmp, err := os.MkdirTemp(im.dir, ".pdf-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	if out, err := exec.Command(exe, "-r", "200", "-jpeg", "--", path, filepath.Join(tmp, "p")).CombinedOutput(); err != nil {
		return fmt.Errorf("pdftoppm could not read it: %s", strings.TrimSpace(string(out[:min(len(out), 200)])))
	}
	var es []scanEntry
	ents, _ := os.ReadDir(tmp)
	for _, e := range ents {
		p := filepath.Join(tmp, e.Name())
		es = append(es, scanEntry{e.Name(), -1, func() (io.ReadCloser, error) { return os.Open(p) }})
	}
	return im.entries(es, scanNestedMax)
}

// pdfJPEGs: the streams of a PDF that are JPEG pictures (an image XObject
// with the DCTDecode filter alone), in file order. The stream's own bytes
// are the JPEG file.
func pdfJPEGs(b []byte) [][]byte {
	var out [][]byte
	at := 0
	for {
		i := bytes.Index(b[at:], []byte("stream"))
		if i < 0 {
			return out
		}
		i += at
		at = i + 6
		if i >= 3 && string(b[i-3:i]) == "end" {
			continue // (endstream)
		}
		// the dictionary before it
		d := bytes.LastIndex(b[max(0, i-2048):i], []byte("<<"))
		if d < 0 {
			continue
		}
		dict := b[max(0, i-2048)+d : i]
		if !bytes.Contains(dict, []byte("/DCTDecode")) || !bytes.Contains(dict, []byte("/Image")) ||
			bytes.Contains(dict, []byte("/FlateDecode")) || bytes.Contains(dict, []byte("/ASCII")) {
			continue
		}
		s := at
		if s < len(b) && b[s] == '\r' {
			s++
		}
		if s < len(b) && b[s] == '\n' {
			s++
		}
		e := bytes.Index(b[s:], []byte("endstream"))
		if e < 0 {
			return out
		}
		data := bytes.TrimRight(b[s:s+e], "\r\n")
		if bytes.HasPrefix(data, []byte{0xFF, 0xD8}) && len(data) <= scanPageMax {
			out = append(out, data)
		}
		at = s + e + 9
	}
}
