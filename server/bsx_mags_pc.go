package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/nwaples/rardecode/v2"
)

// Magazines made on a PC (SPEC.md 16.9): the server's own program with
// -make-magazine (make-magazine.bat: files dragged onto it) makes each
// magazine with all of the PC's cores into a package, <name>.npmag, next to
// its file; the owner uploads that on the admin page and the server only
// unpacks it, with no pages to make. The same code splits a collection (a
// ZIP of several magazines) into one magazine each, and makes a server's own
// pages two at a time.

// magEncoderVersion: the packets' make (bsx_scan_pic.go, magPacket). A
// package from another keeps its pages and gets its packets made again.
// Count it up with any change to what a packet holds.
const magEncoderVersion = 1

// a package's npmag.json
type magPkgInfo struct {
	Format  int    `json:"format"`
	Encoder int    `json:"encoder"`
	Title   string `json:"title"`
	Issue   string `json:"issue"`
	Source  string `json:"source"`
	Pages   int    `json:"pages"`
}

// magWorkers: pages made at once on a server: two where there are cores
// for it (a Raspberry Pi has four), so the netplay traffic keeps its own.
func magWorkers() int {
	if runtime.NumCPU() >= 3 {
		return 2
	}
	return 1
}

// magMakePackets: the packets of the pages in dir/pages (names in order) into
// dir/snes, workers at once; those there already kept. progress gets the
// count made so far.
func magMakePackets(dir string, names []string, workers int, progress func(done int)) error {
	os.MkdirAll(filepath.Join(dir, "snes"), dirPerm)
	var todo []int
	done := 0
	for i := range names {
		if fileExists(magPacketPath(dir, i+1)) {
			done++
		} else {
			todo = append(todo, i)
		}
	}
	progress(done)
	var mu sync.Mutex
	var first error
	jobs := make(chan int)
	var wg sync.WaitGroup
	for w := 0; w < max(1, workers); w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				mu.Lock()
				stop := first != nil
				mu.Unlock()
				if stop {
					continue
				}
				b, err := os.ReadFile(filepath.Join(dir, "pages", names[i]))
				if err == nil {
					var p []byte
					if p, err = magPacket(b, i+1, len(names)); err == nil {
						err = writeAtomic(magPacketPath(dir, i+1), p, 0o644)
					}
				}
				mu.Lock()
				if err != nil && first == nil {
					first = fmt.Errorf("page %d: %v", i+1, err)
				} else if err == nil {
					done++
					progress(done)
				}
				mu.Unlock()
			}
		}()
	}
	for _, i := range todo {
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	return first
}

// scanPart: a magazine found in a collection, spilled to a file.
type scanPart struct{ name, path string }

var errWalkStop = errors.New("enough")

// scanSplit: the magazines in src when it is a collection (a ZIP, RAR or tar
// of magazine files: archives or PDFs, and fewer than 3 loose pictures),
// spilled into a new folder under the folder given (returned too, to remove;
// "" when nothing was kept). One magazine file alone in it comes back as one
// part (read from there, not spilled twice); a magazine of pages as none.
func scanSplit(src, under string) ([]scanPart, string, error) {
	f, err := os.Open(src)
	if err != nil {
		return nil, "", err
	}
	defer f.Close()
	head := make([]byte, 300)
	n, _ := io.ReadFull(f, head)
	kind := scanKind(head[:n])
	if kind != "zip" && kind != "rar" && kind != "tar" {
		return nil, "", nil
	}
	f.Seek(0, io.SeekStart)
	tmp, err := os.MkdirTemp(under, ".split-")
	if err != nil {
		return nil, "", err
	}
	var parts []scanPart
	pics := 0
	keep := func(name string, size int64, r io.Reader) error {
		if scanSkip(name) || size > scanArchiveMax {
			return nil
		}
		head := make([]byte, 300)
		n, _ := io.ReadFull(r, head)
		head = head[:n]
		switch k := scanKind(head); {
		case scanPicture(k):
			if pics++; pics >= 3 {
				return errWalkStop // (pages: one magazine)
			}
		case k == "zip" || k == "rar" || k == "tar" || k == "7z" || k == "pdf":
			if len(parts) >= magsMax {
				return fmt.Errorf("More than %d magazines in it.", magsMax)
			}
			p := filepath.Join(tmp, fmt.Sprintf("%04d", len(parts)+1))
			out, err := os.Create(p)
			if err != nil {
				return err
			}
			_, err = io.Copy(out, io.MultiReader(bytes.NewReader(head), io.LimitReader(r, scanArchiveMax)))
			out.Close()
			if err != nil {
				return err
			}
			parts = append(parts, scanPart{filepath.Base(strings.ReplaceAll(name, "\\", "/")), p})
		}
		return nil
	}
	st, _ := f.Stat()
	switch kind {
	case "zip":
		zr, e := zip.NewReader(f, st.Size())
		if e != nil {
			err = e
			break
		}
		files := append([]*zip.File(nil), zr.File...)
		sort.SliceStable(files, func(i, j int) bool { return natLess(files[i].Name, files[j].Name) })
		for _, zf := range files {
			if zf.FileInfo().IsDir() {
				continue
			}
			rc, e := zf.Open()
			if e != nil {
				continue
			}
			err = keep(zf.Name, int64(zf.UncompressedSize64), rc)
			rc.Close()
			if err != nil {
				break
			}
		}
	case "rar":
		rr, e := rardecode.NewReader(f)
		if e != nil {
			err = e
			break
		}
		for {
			h, e := rr.Next()
			if e != nil {
				if e != io.EOF {
					err = e
				}
				break
			}
			if h.IsDir {
				continue
			}
			if err = keep(h.Name, h.UnPackedSize, rr); err != nil {
				break
			}
		}
	case "tar":
		tr := tar.NewReader(f)
		for {
			h, e := tr.Next()
			if e != nil {
				if e != io.EOF {
					err = e
				}
				break
			}
			if h.Typeflag != tar.TypeReg {
				continue
			}
			if err = keep(h.Name, h.Size, tr); err != nil {
				break
			}
		}
	}
	if err == errWalkStop || pics > 0 && len(parts) < 2 {
		err = nil
		parts = nil
	}
	if err != nil || len(parts) == 0 {
		os.RemoveAll(tmp)
		return nil, "", err
	}
	sort.SliceStable(parts, func(i, j int) bool { return natLess(parts[i].name, parts[j].name) })
	return parts, tmp, nil
}

var pkgPageName = regexp.MustCompile(`^pages/(\d{4})\.(jpg|png|gif|webp)$`)

// magFromPackage: src when it is a package (a ZIP with npmag.json): its pages
// into dir/pages and, when it was made as this server makes them, its
// packets into dir/snes. ok false (and no error) when it is not one.
func magFromPackage(src, dir string) (info magPkgInfo, packets int, ok bool, err error) {
	zr, e := zip.OpenReader(src)
	if e != nil {
		return info, 0, false, nil
	}
	defer zr.Close()
	byName := map[string]*zip.File{}
	for _, zf := range zr.File {
		byName[zf.Name] = zf
	}
	jf := byName["npmag.json"]
	if jf == nil || jf.UncompressedSize64 > 64<<10 {
		return info, 0, false, nil
	}
	rc, err := jf.Open()
	if err != nil {
		return info, 0, true, err
	}
	err = json.NewDecoder(io.LimitReader(rc, 64<<10)).Decode(&info)
	rc.Close()
	if err != nil || info.Format != 1 || info.Pages < 1 || info.Pages > scanPagesMax {
		return info, 0, true, errors.New("Not a magazine package this server knows (npmag.json).")
	}
	// the pages, in their order, checked as any page
	var pages []*zip.File
	for _, zf := range zr.File {
		if pkgPageName.MatchString(zf.Name) {
			pages = append(pages, zf)
		}
	}
	sort.Slice(pages, func(i, j int) bool { return pages[i].Name < pages[j].Name })
	if len(pages) != info.Pages {
		return info, 0, true, fmt.Errorf("The package has %d of its %d pages.", len(pages), info.Pages)
	}
	pdir := filepath.Join(dir, "pages")
	os.RemoveAll(pdir)
	os.MkdirAll(pdir, dirPerm)
	im := &scanImporter{dir: pdir}
	for i, zf := range pages {
		if n, _ := strconv.Atoi(pkgPageName.FindStringSubmatch(zf.Name)[1]); n != i+1 || zf.UncompressedSize64 > scanPageMax {
			return info, 0, true, errors.New("The package's pages are not in order.")
		}
		rc, err := zf.Open()
		if err != nil {
			return info, 0, true, err
		}
		b, err := io.ReadAll(io.LimitReader(rc, scanPageMax))
		rc.Close()
		if err != nil {
			return info, 0, true, err
		}
		if err := im.page(b); err != nil {
			return info, 0, true, err
		}
		if im.n != i+1 {
			return info, 0, true, fmt.Errorf("The package's page %d is not a picture.", i+1)
		}
	}
	// its packets: only as this server makes them, each checked
	if info.Encoder != magEncoderVersion {
		return info, 0, true, nil
	}
	os.MkdirAll(filepath.Join(dir, "snes"), dirPerm)
	for p := 1; p <= info.Pages; p++ {
		zf := byName[fmt.Sprintf("snes/%04d.npp", p)]
		if zf == nil || zf.UncompressedSize64 > magPacketMax {
			continue
		}
		rc, err := zf.Open()
		if err != nil {
			continue
		}
		b, err := io.ReadAll(io.LimitReader(rc, magPacketMax+1))
		rc.Close()
		if err != nil || !magValidPacket(b) {
			continue
		}
		if writeAtomic(magPacketPath(dir, p), b, 0o644) == nil {
			packets++
		}
	}
	return info, packets, true, nil
}

// magIsPackage: path is a package (a ZIP with npmag.json).
func magIsPackage(path string) bool {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return false
	}
	defer zr.Close()
	for _, zf := range zr.File {
		if zf.Name == "npmag.json" {
			return true
		}
	}
	return false
}

// magBuildPackage: the magazine in src (its name: the title's) made into the
// package out, workers pages at once; its pages.
func magBuildPackage(src, name, out string, workers int, progress func(done, of int)) (int, error) {
	work, err := os.MkdirTemp(filepath.Dir(out), ".npmag-")
	if err != nil {
		return 0, err
	}
	defer os.RemoveAll(work)
	n, err := scanImport(src, filepath.Join(work, "pages"))
	if err != nil {
		return 0, err
	}
	names := magPageFiles(filepath.Join(work, "pages"))
	if err := magMakePackets(work, names, workers, func(d int) { progress(d, n) }); err != nil {
		return 0, err
	}
	title, issue := magTitleOf(name)
	info := magPkgInfo{Format: 1, Encoder: magEncoderVersion, Title: title, Issue: issue, Source: clip(filepath.Base(name), 120), Pages: n}
	part := out + ".part"
	f, err := os.Create(part)
	if err != nil {
		return 0, err
	}
	zw := zip.NewWriter(f)
	add := func(name string, method uint16, data []byte) error {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: method, Modified: time.Now()})
		if err == nil {
			_, err = w.Write(data)
		}
		return err
	}
	jb, _ := json.MarshalIndent(info, "", "  ")
	err = add("npmag.json", zip.Deflate, jb)
	for i, pn := range names {
		if err != nil {
			break
		}
		var b []byte
		if b, err = os.ReadFile(filepath.Join(work, "pages", pn)); err == nil {
			// (the pictures are packed already: stored as they are)
			err = add(fmt.Sprintf("pages/%04d%s", i+1, strings.ToLower(filepath.Ext(pn))), zip.Store, b)
		}
	}
	for p := 1; p <= n && err == nil; p++ {
		var b []byte
		if b, err = os.ReadFile(magPacketPath(work, p)); err == nil {
			err = add(fmt.Sprintf("snes/%04d.npp", p), zip.Deflate, b)
		}
	}
	if e := zw.Close(); err == nil {
		err = e
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err == nil {
		err = os.Rename(part, out)
	}
	if err != nil {
		os.Remove(part)
		return 0, err
	}
	return n, nil
}

// magazineTool: -make-magazine files...: each magazine (a collection: each
// in it) made into <name>.npmag next to its file, with all the cores; 0 when
// all went well.
func magazineTool(files []string, say io.Writer) int {
	if len(files) == 0 {
		fmt.Fprintln(say, "Drag magazines (CBR, CBZ, PDF, ZIP ...) onto make-magazine.bat: each one is made for the SNES into a .npmag file next to it, to upload on the admin page (Magazines).")
		return 1
	}
	workers := runtime.NumCPU()
	// (the work files are thrown away after: not synced to the disk one by
	// one, which took more than half the time; the package is one file)
	syncWrites = false
	made, failed := 0, 0
	t0 := time.Now()
	for _, src := range files {
		base := filepath.Base(src)
		dir := filepath.Dir(src)
		if magIsPackage(src) {
			fmt.Fprintf(say, "%s: made already, upload it as it is.\n", base)
			continue
		}
		fmt.Fprintf(say, "%s\n", base)
		parts, tmp, err := scanSplit(src, dir)
		if err != nil {
			fmt.Fprintf(say, "  could not be read: %v\n", err)
			failed++
			continue
		}
		var jobs []scanPart
		switch {
		case len(parts) > 1:
			fmt.Fprintf(say, "  %d magazines in it\n", len(parts))
			jobs = parts
		case len(parts) == 1: // one magazine file in it: read from there, named as the file dragged
			jobs = []scanPart{{base, parts[0].path}}
		default:
			jobs = []scanPart{{base, src}}
		}
		for _, j := range jobs {
			out := filepath.Join(dir, strings.TrimSuffix(j.name, filepath.Ext(j.name))+".npmag")
			t1 := time.Now()
			n, err := magBuildPackage(j.path, j.name, out, workers, func(d, of int) {
				fmt.Fprintf(say, "\r  %s: page %d of %d   ", j.name, d, of)
			})
			if err != nil {
				fmt.Fprintf(say, "\r  %s: not made: %v\n", j.name, err)
				failed++
				continue
			}
			st, _ := os.Stat(out)
			fmt.Fprintf(say, "\r  %s: %d pages, %s (%d MB) in %s\n", j.name, n, filepath.Base(out), st.Size()>>20, time.Since(t1).Round(time.Second))
			made++
		}
		if tmp != "" {
			os.RemoveAll(tmp)
		}
	}
	fmt.Fprintf(say, "\n%d made (%s)", made, time.Since(t0).Round(time.Second))
	if failed > 0 {
		fmt.Fprintf(say, ", %d not", failed)
	}
	fmt.Fprintln(say, ". Upload the .npmag files on the admin page: Magazines, Add a magazine.")
	if failed > 0 {
		return 1
	}
	return 0
}
