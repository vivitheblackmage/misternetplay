package main

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// The magazine shelf (ROADMAP 5f, SPEC.md 16.9, research/tidningar-i-staden.md):
// scanned magazines the owner puts on the server (the admin page's
// Magazines, or a file dropped into bsx/magazines/inbox) are unpacked into
// their pages (bsx_scans.go) and made into the reader's packets in the
// background (bsx_scan_pic.go): per page one packet, the overview first and
// the reading level after it, on a fast channel of its own read from the
// disk when a MiSTer asks for it. A building with the list "magazines"
// shows each one ready, newest first; picking one downloads the reader
// (bsxview/reader.s) with the magazine's document: its pages' channels and
// the owner's marks (a region of a page with a title, and its text when it
// was read out, bsx_mags_ocr.go). Kept in bsx/magazines/<id>/: meta.json,
// pages/ (the scanned pages), snes/ (the packets).

const (
	magsMax       = 200
	magTitleMax   = 28
	magIssueMax   = 28
	magMarksMax   = 120 // as many as the reader's document holds
	magMarkMax    = 28
	magTextMax    = 20000 // a mark's text, characters
	magTextLines  = 1000  // ... its lines on the SNES (the reader's buffer in WRAM)
	magUploadMax  = 2 << 30
	magPacketMax  = 480 << 10 // PSRAM banks $81-$8F
	magOverviewW  = 256
	magOverviewH  = 192
	readerDocOff  = 0x3000 // the document at $80:B000 (reader.cfg), to $BFFF: the
	readerDocSize = 0x1000 // first fragment ends at $C000 (a longer one did not start in Mesen)
	readerMarkLen = 32
	readerMarkOff = 72
)

type magMark struct {
	ID    string  `json:"id"`
	Page  int     `json:"page"` // from 1
	X     float64 `json:"x"`    // the region on the page, 0-1
	Y     float64 `json:"y"`
	W     float64 `json:"w"`
	H     float64 `json:"h"`
	Title string  `json:"title"`
	Text  string  `json:"text,omitempty"` // read out (OCR) and corrected
}

type magazine struct {
	ID     string    `json:"id"`
	Title  string    `json:"title"`
	Issue  string    `json:"issue"`
	Source string    `json:"source"` // the file it came as
	Added  time.Time `json:"added"`
	Pages  int       `json:"pages"` // 0: not unpacked yet
	Ready  int       `json:"ready"` // pages made into packets
	Err    string    `json:"err,omitempty"`
	Marks  []magMark `json:"marks,omitempty"`
	Rev    int       `json:"rev"`  // counts the changes (the marks' text channel's name)
	Made   int       `json:"made"` // counts the times its pages were made (their channels' name)
}

func (m *magazine) done() bool { return m.Pages > 0 && m.Ready >= m.Pages && m.Err == "" }

type magStore struct {
	dir  string // bsx/magazines
	now  func() time.Time
	mu   sync.Mutex
	mags []*magazine
	work chan string
	busy string // the one being made
}

func newMags(bsxDir string) *magStore {
	s := &magStore{dir: filepath.Join(bsxDir, "magazines"), now: time.Now, work: make(chan string, magsMax+8)}
	ents, _ := os.ReadDir(s.dir)
	for _, e := range ents {
		if !e.IsDir() || !isHex(e.Name(), 16) {
			continue
		}
		var m magazine
		if err := readDoc(filepath.Join(s.dir, e.Name(), "meta.json"), func(b []byte) error { return json.Unmarshal(b, &m) }); err != nil || m.ID != e.Name() {
			continue
		}
		s.mags = append(s.mags, &m)
	}
	s.sortLocked()
	return s
}

func (s *magStore) sortLocked() {
	sort.SliceStable(s.mags, func(i, j int) bool { return s.mags[i].Added.After(s.mags[j].Added) })
}

// start: the worker, with what was not finished queued again, the marks'
// texts written (as this server writes them), and the inbox looked at now
// and every minute.
func (s *magStore) start() {
	var made []string
	s.mu.Lock()
	for _, m := range s.mags {
		if !m.done() && m.Err == "" {
			s.work <- m.ID
		} else if m.done() {
			made = append(made, m.ID)
		}
	}
	s.mu.Unlock()
	for _, id := range made {
		s.writeMarksText(id)
	}
	go func() {
		for id := range s.work {
			s.make(id)
		}
	}()
	go func() {
		for {
			s.inbox()
			time.Sleep(time.Minute)
		}
	}()
}

func (s *magStore) save(m *magazine) error {
	b, _ := json.MarshalIndent(m, "", "  ")
	return writeDoc(filepath.Join(s.dir, m.ID, "meta.json"), b)
}

func (s *magStore) find(id string) *magazine {
	for _, m := range s.mags {
		if m.ID == id {
			return m
		}
	}
	return nil
}

// all: copies, newest first.
func (s *magStore) all() []magazine {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]magazine, len(s.mags))
	for i, m := range s.mags {
		out[i] = *m
		out[i].Marks = append([]magMark(nil), m.Marks...)
	}
	return out
}

func (s *magStore) get(id string) (magazine, bool) {
	for _, m := range s.all() {
		if m.ID == id {
			return m, true
		}
	}
	return magazine{}, false
}

// magTitleOf: a file's name as a title and an issue: "Nintendo Power 028
// (Sep 1991) Super Mario World.cbr" is "Nintendo Power 028" and "Sep 1991".
func magTitleOf(name string) (string, string) {
	base := strings.TrimSuffix(filepath.Base(name), filepath.Ext(name))
	base = strings.TrimSpace(strings.ReplaceAll(base, "_", " "))
	title, issue := base, ""
	if i := strings.Index(base, "("); i > 0 {
		if j := strings.Index(base[i:], ")"); j > 0 {
			title, issue = strings.TrimSpace(base[:i]), strings.TrimSpace(base[i+1:i+j])
		}
	}
	return clip(title, magTitleMax), clip(issue, magIssueMax)
}

// add: a magazine from a file's contents (r, its name): kept as it came,
// made in the background. The new one's id.
func (s *magStore) add(name string, r io.Reader) (string, error) {
	return s.take(name, func(dst string) error {
		f, err := os.Create(dst)
		if err != nil {
			return err
		}
		w, err := io.Copy(f, io.LimitReader(r, magUploadMax+1))
		if e := f.Close(); err == nil {
			err = e
		}
		if err == nil && w > magUploadMax {
			err = errors.New("A magazine is at most 2 GB.")
		}
		if err == nil && w == 0 {
			err = errors.New("That file is empty.")
		}
		return err
	})
}

// addFile: as add, the file at path moved in (renamed: nothing copied on the
// same disk; a collection's file may be larger than an upload).
func (s *magStore) addFile(name, path string) (string, error) {
	return s.take(name, func(dst string) error {
		if os.Rename(path, dst) == nil {
			return nil
		}
		in, err := os.Open(path)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.Create(dst)
		if err != nil {
			return err
		}
		_, err = io.Copy(out, in)
		if e := out.Close(); err == nil {
			err = e
		}
		if err == nil {
			os.Remove(path)
		}
		return err
	})
}

// take: a new magazine named after name, its file put in place by put, in
// line to be made.
func (s *magStore) take(name string, put func(dst string) error) (string, error) {
	s.mu.Lock()
	n := len(s.mags)
	s.mu.Unlock()
	if n >= magsMax {
		return "", fmt.Errorf("At most %d magazines.", magsMax)
	}
	id := tvID(8)
	dir := filepath.Join(s.dir, id)
	if err := os.MkdirAll(dir, dirPerm); err != nil {
		return "", err
	}
	if err := put(filepath.Join(dir, "source")); err != nil {
		os.RemoveAll(dir)
		return "", err
	}
	title, issue := magTitleOf(name)
	m := &magazine{ID: id, Title: title, Issue: issue, Source: clip(filepath.Base(name), 120), Added: s.now(), Rev: 1}
	if err := s.save(m); err != nil {
		os.RemoveAll(dir)
		return "", err
	}
	s.mu.Lock()
	s.mags = append(s.mags, m)
	s.sortLocked()
	s.mu.Unlock()
	s.queue(id)
	return id, nil
}

// queue: id in line for the worker (never waiting: the worker itself puts a
// collection's magazines in line).
func (s *magStore) queue(id string) {
	select {
	case s.work <- id:
	default:
		go func() { s.work <- id }()
	}
}

// drop: a magazine gone from the list and the disk (a collection once split).
func (s *magStore) drop(id string) {
	s.mu.Lock()
	for i, m := range s.mags {
		if m.ID == id {
			s.mags = append(s.mags[:i], s.mags[i+1:]...)
			break
		}
	}
	s.mu.Unlock()
	os.RemoveAll(filepath.Join(s.dir, id))
}

// inbox: files dropped into bsx/magazines/inbox (a large one copied by
// hand) taken in, the file moved into the magazine.
func (s *magStore) inbox() {
	in := filepath.Join(s.dir, "inbox")
	os.MkdirAll(in, dirPerm)
	ents, _ := os.ReadDir(in)
	for _, e := range ents {
		if !e.Type().IsRegular() || strings.HasPrefix(e.Name(), ".") || strings.HasSuffix(e.Name(), ".refused") {
			continue // (a refused one stays, named so, for the owner to see)
		}
		p := filepath.Join(in, e.Name())
		info, err := e.Info()
		if err != nil || time.Since(info.ModTime()) < 30*time.Second {
			continue // (still being copied)
		}
		id, err := s.addFile(e.Name(), p)
		if err != nil {
			log.Printf("magazines: %s: %v", e.Name(), err)
			os.Rename(p, p+".refused")
			continue
		}
		log.Printf("magazines: %s taken in as %s", e.Name(), id)
	}
}

// make: a magazine unpacked and its pages made into packets (those not
// made yet).
func (s *magStore) make(id string) {
	s.mu.Lock()
	m := s.find(id)
	if m == nil {
		s.mu.Unlock()
		return
	}
	s.busy = id
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.busy = ""
		s.mu.Unlock()
	}()
	dir := filepath.Join(s.dir, id)
	fail := func(err error) {
		s.mu.Lock()
		m.Err = err.Error()
		s.save(m)
		s.mu.Unlock()
		log.Printf("magazines: %s: %v", id, err)
	}
	if m.Pages == 0 {
		src := filepath.Join(dir, "source")
		// a package made on a PC (make-magazine.bat): its pages, and its
		// packets when they are as this server makes them
		info, have, isPkg, err := magFromPackage(src, dir)
		if isPkg && err != nil {
			fail(err)
			return
		}
		n := 0
		if isPkg {
			n = info.Pages
			s.mu.Lock()
			if t := strings.TrimSpace(info.Title); t != "" {
				m.Title, m.Issue = clip(t, magTitleMax), clip(strings.TrimSpace(info.Issue), magIssueMax)
			}
			if info.Source != "" {
				m.Source = clip(filepath.Base(info.Source), 120)
			}
			s.mu.Unlock()
			log.Printf("magazines: %s is a package: %d pages, %d made already", id, n, have)
		} else {
			// a collection: each magazine in it one of its own
			parts, tmp, err := scanSplit(src, dir)
			if err != nil {
				fail(err)
				return
			}
			if len(parts) > 1 {
				k := 0
				for _, p := range parts {
					if _, err := s.addFile(p.name, p.path); err != nil {
						log.Printf("magazines: %s in %s: %v", p.name, m.Source, err)
					} else {
						k++
					}
				}
				os.RemoveAll(tmp)
				log.Printf("magazines: %s held %d magazines, %d taken in", m.Source, len(parts), k)
				s.drop(id)
				return
			}
			from := src
			if len(parts) == 1 { // one magazine's file in it: read from there
				from = parts[0].path
			}
			pages := filepath.Join(dir, "pages")
			os.RemoveAll(pages)
			n, err = scanImport(from, pages)
			if tmp != "" {
				os.RemoveAll(tmp)
			}
			if err != nil {
				fail(err)
				return
			}
		}
		s.mu.Lock()
		m.Pages = n
		s.save(m)
		s.mu.Unlock()
		os.Remove(src) // (the pages are kept)
	}
	names := magPageFiles(filepath.Join(dir, "pages"))
	if len(names) != m.Pages {
		fail(fmt.Errorf("%d of its %d pages are there", len(names), m.Pages))
		return
	}
	err := magMakePackets(dir, names, magWorkers(), func(done int) {
		s.mu.Lock()
		m.Ready = done
		if done%10 == 0 || done == len(names) {
			s.save(m)
		}
		s.mu.Unlock()
	})
	if err != nil {
		fail(err)
		return
	}
	s.mu.Lock()
	m.Ready = len(names)
	m.Rev++
	m.Made++
	s.save(m)
	s.mu.Unlock()
	s.writeMarksText(id)
	log.Printf("magazines: %s (%s) ready, %d pages", m.Title, id, len(names))
}

func magPageFiles(dir string) []string {
	ents, _ := os.ReadDir(dir)
	var names []string
	for _, e := range ents {
		if e.Type().IsRegular() && !strings.HasPrefix(e.Name(), ".") {
			names = append(names, e.Name())
		}
	}
	scanSortPages(names)
	return names
}

func magPacketPath(dir string, page int) string {
	return filepath.Join(dir, "snes", fmt.Sprintf("%04d.npp", page))
}

// magPacket: a page as the reader receives it: "NPMP", where the reading
// level starts (32 bits), the overview (an NPI2 picture, the whole page on
// one screen) from 8, zeros to a multiple of 32, the reading level (an NPS1
// block: its tiles then cross no 32 KB PSRAM bank).
func magPacket(page []byte, n, pages int) ([]byte, error) {
	ov, err := snesPicture(page, magOverviewW, magOverviewH)
	if err != nil {
		return nil, err
	}
	blk, err := scanEncodePage(page, n, pages)
	if err != nil {
		return nil, err
	}
	out := make([]byte, 8, 8+len(ov)+32+len(blk))
	copy(out, "NPMP")
	out = append(out, ov...)
	for len(out)%32 != 0 {
		out = append(out, 0)
	}
	binary.LittleEndian.PutUint32(out[4:], uint32(len(out)))
	out = append(out, blk...)
	if len(out) > magPacketMax {
		return nil, errors.New("the page does not fit in the reader's memory")
	}
	return out, nil
}

// writeMarksText: each mark's text as a packet of its own, snes/t-<mark>.npt
// ("NPMT", its lines (u16), then the lines: 28 characters each, at most
// magTextLines), for the reader's Y; the files of marks without text, or
// gone, removed.
func (s *magStore) writeMarksText(id string) {
	m, ok := s.get(id)
	if !ok {
		return
	}
	dir := filepath.Join(s.dir, id, "snes")
	os.MkdirAll(dir, dirPerm)
	keep := map[string]bool{}
	for _, mk := range m.Marks {
		if strings.TrimSpace(mk.Text) == "" {
			continue
		}
		name := "t-" + mk.ID + ".npt"
		keep[name] = true
		writeAtomic(filepath.Join(dir, name), magTextPacket(mk.Text), 0o644)
	}
	ents, _ := os.ReadDir(dir)
	for _, e := range ents {
		if n := e.Name(); strings.HasPrefix(n, "t-") && strings.HasSuffix(n, ".npt") && !keep[n] || n == "marks.npt" {
			os.Remove(filepath.Join(dir, n))
		}
	}
}

// magTextPacket: a mark's text for the reader, wrapped as the viewer wraps.
func magTextPacket(text string) []byte {
	var lines []string
	for _, par := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		lines = append(lines, viewWrap(viewChars(par), viewCols)...)
	}
	for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
		lines = lines[:len(lines)-1]
	}
	if len(lines) > magTextLines {
		lines = append(lines[:magTextLines-1], "(The rest is cut here.)")
	}
	out := append([]byte("NPMT"), byte(len(lines)), byte(len(lines)>>8))
	for _, l := range lines {
		out = append(out, padText([]byte(l), viewCols)...)
	}
	return out
}

// update: a magazine's title and issue.
func (s *magStore) update(id, title, issue string) error {
	title, issue = strings.TrimSpace(title), strings.TrimSpace(issue)
	if title == "" || len([]rune(title)) > magTitleMax || len([]rune(issue)) > magIssueMax {
		return fmt.Errorf("A title of 1 to %d characters and an issue of at most %d.", magTitleMax, magIssueMax)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	m := s.find(id)
	if m == nil {
		return errors.New("No such magazine.")
	}
	m.Title, m.Issue = title, issue
	m.Rev++
	return s.save(m)
}

// remove: a magazine and its files.
func (s *magStore) remove(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.busy == id {
		return errors.New("It is being made: wait until it is done.")
	}
	for i, m := range s.mags {
		if m.ID == id {
			s.mags = append(s.mags[:i], s.mags[i+1:]...)
			return os.RemoveAll(filepath.Join(s.dir, id))
		}
	}
	return errors.New("No such magazine.")
}

// retry: one that failed made again (from its source if it is still there).
func (s *magStore) retry(id string) error {
	s.mu.Lock()
	m := s.find(id)
	if m == nil {
		s.mu.Unlock()
		return errors.New("No such magazine.")
	}
	if m.Err == "" {
		s.mu.Unlock()
		return errors.New("It has no error to try again.")
	}
	m.Err = ""
	s.save(m)
	s.mu.Unlock()
	s.queue(id)
	return nil
}

// setMark: a mark added (id "") or changed; its id.
func (s *magStore) setMark(id string, mk magMark) (string, error) {
	mk.Title = strings.TrimSpace(mk.Title)
	if mk.Title == "" || len([]rune(mk.Title)) > magMarkMax {
		return "", fmt.Errorf("A mark needs a title of 1 to %d characters.", magMarkMax)
	}
	if len([]rune(mk.Text)) > magTextMax {
		return "", fmt.Errorf("A mark's text is at most %d characters.", magTextMax)
	}
	if mk.W <= 0 || mk.H <= 0 || mk.X < 0 || mk.Y < 0 || mk.X+mk.W > 1.0001 || mk.Y+mk.H > 1.0001 {
		return "", errors.New("Draw the mark on the page.")
	}
	s.mu.Lock()
	m := s.find(id)
	if m == nil {
		s.mu.Unlock()
		return "", errors.New("No such magazine.")
	}
	if mk.Page < 1 || mk.Page > m.Pages {
		s.mu.Unlock()
		return "", errors.New("No such page.")
	}
	if mk.ID == "" {
		if len(m.Marks) >= magMarksMax {
			s.mu.Unlock()
			return "", fmt.Errorf("At most %d marks.", magMarksMax)
		}
		mk.ID = tvID(5)
		m.Marks = append(m.Marks, mk)
	} else {
		found := false
		for i := range m.Marks {
			if m.Marks[i].ID == mk.ID {
				m.Marks[i] = mk
				found = true
			}
		}
		if !found {
			s.mu.Unlock()
			return "", errors.New("That mark is gone.")
		}
	}
	sort.SliceStable(m.Marks, func(i, j int) bool {
		a, b := m.Marks[i], m.Marks[j]
		if a.Page != b.Page {
			return a.Page < b.Page
		}
		return a.Y < b.Y
	})
	m.Rev++
	err := s.save(m)
	s.mu.Unlock()
	s.writeMarksText(id)
	return mk.ID, err
}

func (s *magStore) removeMark(id, mark string) error {
	s.mu.Lock()
	m := s.find(id)
	if m == nil {
		s.mu.Unlock()
		return errors.New("No such magazine.")
	}
	for i := range m.Marks {
		if m.Marks[i].ID == mark {
			m.Marks = append(m.Marks[:i], m.Marks[i+1:]...)
			m.Rev++
			err := s.save(m)
			s.mu.Unlock()
			s.writeMarksText(id)
			return err
		}
	}
	s.mu.Unlock()
	return errors.New("That mark is gone.")
}

// pagePath: a page's scan (the admin page's preview, OCR).
func (s *magStore) pagePath(id string, page int) string {
	names := magPageFiles(filepath.Join(s.dir, id, "pages"))
	if page < 1 || page > len(names) {
		return ""
	}
	return filepath.Join(s.dir, id, "pages", names[page-1])
}

// bsxReader: the reader (bsxview/reader.s, build_reader.sh).
//
//go:embed bsx_reader.bin
var bsxReader []byte

// magDoc: a magazine as the reader's document (viewDoc.Mag).
type magDoc struct {
	s  *magStore
	id string
}

// entries: the list "magazines": the ones ready, newest first.
func (s *magStore) entries() []listEntry {
	var out []listEntry
	for _, m := range s.all() {
		if !m.done() {
			continue
		}
		text := m.Title
		if m.Issue != "" {
			text += ", " + m.Issue
		}
		// how to read it (and long, as an article's: in the Mesen rig, with
		// its A pressed every 45 frames, a description under about 100
		// characters stopped the BIOS at $81:C1CE after "Receive program?
		// Yes"; not seen on the MiSTer, HANDOFF 2026-11-27)
		text += fmt.Sprintf(": %d scanned pages. Pick it to read it: each page whole first, A reads where the frame is, L and R turn the page.", m.Pages)
		out = append(out, listEntry{Name: clip(m.Title, 20), Text: text, View: &viewDoc{Title: m.Title, Mag: &magDoc{s, m.ID}}})
	}
	return out
}

// text: {magazines}: the newest one ("Nintendo Power 028, Sep 1991"), "" none.
func (s *magStore) text() string {
	for _, m := range s.all() {
		if m.done() {
			if m.Issue != "" {
				return m.Title + ", " + m.Issue
			}
			return m.Title
		}
	}
	return ""
}

// readerFile: the reader with the magazine's document; its pages and the
// marks' texts on fast channels (from the disk).
func readerFile(d *magDoc, now time.Time, fast *fastStore) ([]bsxPart, int) {
	img := make([]byte, len(bsxReader))
	copy(img, bsxReader)
	m, ok := d.s.get(d.id)
	title := "Magazine"
	if ok {
		title = m.Title
		dir := filepath.Join(d.s.dir, m.ID)
		var paths []string
		for p := 1; p <= m.Pages; p++ {
			paths = append(paths, magPacketPath(dir, p))
		}
		// the pages keep their channels while they are the same; a mark's
		// text has one of its own while it is the same (a mark or a title
		// changed takes no new channel, a text changed one)
		base := fast.putFiles(fmt.Sprintf("mag:%s:%d", m.ID, m.Made), paths)
		doc := img[readerDocOff : readerDocOff+readerDocSize]
		copy(doc, "NPM1")
		binary.LittleEndian.PutUint16(doc[4:], uint16(m.Pages))
		binary.LittleEndian.PutUint16(doc[6:], base)
		copy(doc[16:44], padText([]byte(viewChars(m.Title)), viewCols))
		sub := fmt.Sprintf("%d pages", m.Pages)
		if m.Issue != "" {
			sub = m.Issue + ", " + sub
		}
		copy(doc[44:72], padText([]byte(viewChars(sub)), viewCols))
		n := 0
		for _, mk := range m.Marks {
			at := readerMarkOff + n*readerMarkLen
			if at+readerMarkLen > len(doc) {
				break
			}
			e := doc[at : at+readerMarkLen]
			binary.LittleEndian.PutUint16(e[0:], uint16(mk.Page))
			e[2] = byte(min(255, max(0, int((mk.X+mk.W/2)*256))))
			e[3] = byte(min(255, max(0, int((mk.Y+mk.H/2)*256))))
			if strings.TrimSpace(mk.Text) != "" {
				h := sha256.Sum256([]byte(mk.Text))
				ch := fast.putFiles(fmt.Sprintf("magt:%s:%s:%x", m.ID, mk.ID, h[:6]), []string{filepath.Join(dir, "snes", "t-"+mk.ID+".npt")})
				binary.LittleEndian.PutUint16(e[4:], ch)
			}
			copy(e[6:32], padText([]byte(viewChars(mk.Title)), 26))
			n++
		}
		binary.LittleEndian.PutUint16(doc[8:], uint16(n))
	}
	bsxProgramHeader(img, title, now)
	// the code and the document in the first fragment, to $C000: the viewer's
	// first fragment is never longer, and one of $4800 did not start in Mesen
	// (HANDOFF 2026-11-27)
	return []bsxPart{{0, img[:readerDocOff+readerDocSize]}, {viewHeader, img[viewHeader:]}}, len(img)
}

// magValidPacket: a packet's parts agree (tests).
// magOverview: a packet's overview (the NPI2 picture), as long as its header
// says (nil when the packet is too short for it).
func magOverview(b []byte) []byte {
	if len(b) < 8+picHead {
		return nil
	}
	ov := b[8:]
	tw, th, nt, np := int(ov[4]), int(ov[5]), int(binary.LittleEndian.Uint16(ov[6:])), int(ov[8])
	n := picHead + np*32 + tw*th*2 + nt*32
	if n > len(ov) {
		return nil
	}
	return ov[:n]
}

func magValidPacket(b []byte) bool {
	if len(b) < 8+picHead || !bytes.HasPrefix(b, []byte("NPMP")) || len(b) > magPacketMax {
		return false
	}
	at := int(binary.LittleEndian.Uint32(b[4:]))
	ov := magOverview(b)
	if ov == nil || at%32 != 0 || at != (8+len(ov)+31)&^31 || at > len(b) || !picValid(ov) {
		return false
	}
	_, _, ok := scanParse(b[at:])
	return ok
}
