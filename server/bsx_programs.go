package main

import (
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// The broadcast list (SPEC.md 16.8, ROADMAP 5d): programs for one player, a
// Satellaview game (.bs) or an SNES game with MSU-1 (.sfc or .smc with its
// .msu and .pcm files), each in a folder of bsx/programs/. A program is on the
// air always or at set times (the radio's blocks: days and hours in the
// server's time zone). A building with the list "programs" shows what is on
// now, to download and start (Main gets the files into games/SNES/Programs/
// and loads the game: support/snes/bsx_program.cpp), and what comes later. The
// files go to players with the key while the program is on (and a while
// after, so a long download ends), with Range (a cut download goes on).

const (
	programGrace    = 3 * time.Hour // the files after a program's end
	programFilesMax = 256           // files in a program's folder
	programNameMax  = 120           // a file's or folder's name
	programsMax     = 200
)

// programGameExt: a program's game file; programMSUExt: the MSU-1 files that
// go with it (named after it: game.msu, game-1.pcm ...).
var programGameExt = map[string]bool{".bs": true, ".sfc": true, ".smc": true}

type programMeta struct {
	Title string       `json:"title,omitempty"`
	Hours []radioBlock `json:"hours,omitempty"` // on only then; none: always
	Off   bool         `json:"off,omitempty"`   // not on the list
	Sched bool         `json:"sched,omitempty"` // on only when a channel has it (bsx_tv.go)
}

type programFile struct {
	Name string
	Size int64
	Mod  time.Time
}

// tag: what a MiSTer's copy is checked against (a changed file is fetched
// again): its size and time.
func (f programFile) tag() string { return fmt.Sprintf("%x-%x", f.Size, f.Mod.Unix()) }

type bsxProgram struct {
	Folder string        // its folder in bsx/programs
	ID     string        // the game file's md5 (32 hex digits)
	Files  []programFile // the game first, the .msu, then the tracks
	Size   int64
	programMeta
	tv *tvStore // the channels (nil: none)
}

func (p *bsxProgram) title() string {
	if p.Title != "" {
		return p.Title
	}
	return p.Folder
}

type programStore struct {
	dir   string // bsx/programs
	meta  string // bsx/programs.json
	now   func() time.Time
	mu    sync.Mutex
	metas map[string]programMeta // by folder
	sums  map[string]programSum  // the game files' md5 by path, size and time
	tv    *tvStore               // the channels (bsx_tv.go; nil: none)
}

type programSum struct {
	size int64
	mod  time.Time
	md5  string
}

func newPrograms(bsxDir string) *programStore {
	s := &programStore{dir: filepath.Join(bsxDir, "programs"), meta: filepath.Join(bsxDir, "programs.json"),
		now: time.Now, metas: map[string]programMeta{}, sums: map[string]programSum{}}
	if err := readDoc(s.meta, func(b []byte) error { return json.Unmarshal(b, &s.metas) }); err != nil && !errors.Is(err, errNoDoc) {
		log.Printf("programs: %s: %v", s.meta, err)
	}
	return s
}

// programName: a file or folder name the server takes (no path, nothing
// hidden, printable).
func programName(n string) bool {
	if n == "" || len(n) > programNameMax || n[0] == '.' || strings.ContainsAny(n, "/\\\x00\r\n\t") || n == ".." {
		return false
	}
	for _, r := range n {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	return true
}

// programFiles: a folder's game and its MSU-1 files, the game first (false:
// not a program: no game file, or more than one).
func programFiles(dir string) ([]programFile, bool) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil, false
	}
	var game *programFile
	var rest []programFile
	for _, e := range ents {
		if !e.Type().IsRegular() || !programName(e.Name()) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		f := programFile{e.Name(), info.Size(), info.ModTime()}
		ext := strings.ToLower(filepath.Ext(f.Name))
		switch {
		case programGameExt[ext]:
			if game != nil {
				return nil, false
			}
			game = &f
		case ext == ".msu" || ext == ".pcm":
			rest = append(rest, f)
		}
	}
	if game == nil {
		return nil, false
	}
	base := strings.ToLower(strings.TrimSuffix(game.Name, filepath.Ext(game.Name)))
	out := []programFile{*game}
	var msu, tracks []programFile
	for _, f := range rest {
		n := strings.ToLower(f.Name)
		switch {
		case n == base+".msu":
			msu = append(msu, f)
		case strings.HasPrefix(n, base+"-") && strings.HasSuffix(n, ".pcm"):
			tracks = append(tracks, f)
		}
	}
	num := func(f programFile) int {
		v, _ := strconv.Atoi(strings.TrimSuffix(f.Name[len(base)+1:], filepath.Ext(f.Name)))
		return v
	}
	sort.Slice(tracks, func(i, j int) bool {
		if a, b := num(tracks[i]), num(tracks[j]); a != b {
			return a < b
		}
		return tracks[i].Name < tracks[j].Name
	})
	out = append(append(out, msu...), tracks...)
	if len(out) > programFilesMax {
		out = out[:programFilesMax]
	}
	return out, true
}

// list: the programs in their folders, by title.
func (s *programStore) list() []*bsxProgram {
	ents, err := os.ReadDir(s.dir)
	if err != nil {
		return nil
	}
	var out []*bsxProgram
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, e := range ents {
		if !e.IsDir() || !programName(e.Name()) || len(out) >= programsMax {
			continue
		}
		files, ok := programFiles(filepath.Join(s.dir, e.Name()))
		if !ok {
			continue
		}
		p := &bsxProgram{Folder: e.Name(), Files: files, programMeta: s.metas[e.Name()], tv: s.tv}
		for _, f := range files {
			p.Size += f.Size
		}
		game := filepath.Join(s.dir, e.Name(), files[0].Name)
		sum, ok := s.sums[game]
		if !ok || sum.size != files[0].Size || !sum.mod.Equal(files[0].Mod) {
			b, err := os.ReadFile(game)
			if err != nil {
				continue
			}
			h := md5.Sum(b)
			sum = programSum{files[0].Size, files[0].Mod, hex.EncodeToString(h[:])}
			s.sums[game] = sum
		}
		p.ID = sum.md5
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].title()) < strings.ToLower(out[j].title()) })
	return out
}

// titleOf: a program's title by its folder ("" none).
func (s *programStore) titleOf(folder string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if m, ok := s.metas[folder]; ok && m.Title != "" {
		return m.Title
	}
	return folder
}

func (s *programStore) byID(id string) *bsxProgram {
	for _, p := range s.list() {
		if p.ID == id {
			return p
		}
	}
	return nil
}

// onAir: the program is on at t, and until when (zero: always): by its own
// hours (none: always) unless it is only on channels, or by a channel's slot.
func (p *bsxProgram) onAir(t time.Time) (time.Time, bool) {
	_, en, _, ok := p.window(t)
	return en, ok
}

// window: the program is on at t: from when until when, and whether those
// are hours (false: always on).
func (p *bsxProgram) window(t time.Time) (time.Time, time.Time, bool, bool) {
	if !p.Sched {
		if len(p.Hours) == 0 {
			return time.Time{}, time.Time{}, false, true
		}
		if st, en, ok := blocksOnAir(p.Hours, t); ok {
			return st, en, true, true
		}
	}
	if p.tv != nil {
		if st, en, ok := p.tv.onAir(p.Folder, t); ok {
			return st, en, true, true
		}
	}
	return time.Time{}, time.Time{}, false, false
}

// nextBlock: when the program is on next after t, by its hours or a
// channel, and until when (zero: never).
func (p *bsxProgram) nextBlock(t time.Time) (time.Time, time.Time) {
	var st, en time.Time
	if !p.Sched && len(p.Hours) > 0 {
		st, en = blocksNextBlock(p.Hours, t)
	}
	if p.tv != nil {
		if s, e := p.tv.next(p.Folder, t); !s.IsZero() && (st.IsZero() || s.Before(st)) {
			st, en = s, e
		}
	}
	return st, en
}

// open: its files can be fetched at t: on the air, or on within the grace
// before t (a download begun near the end goes on).
func (p *bsxProgram) open(t time.Time) bool {
	if _, ok := p.onAir(t); ok {
		return true
	}
	for m := 5 * time.Minute; m <= programGrace; m += 5 * time.Minute {
		if _, ok := p.onAir(t.Add(-m)); ok {
			return true
		}
	}
	return false
}

// when: a time as the town says it ("today 18:00", "Sun 18:00" within the
// week, "2 Dec 18:00" after it).
func programWhen(t, now time.Time) string {
	t, now = t.In(broadcastZone()), now.In(broadcastZone())
	if t.YearDay() == now.YearDay() && t.Year() == now.Year() {
		return "today " + t.Format("15:04")
	}
	if t.Sub(now) >= 7*24*time.Hour {
		return t.Format("2 Jan 15:04")
	}
	return t.Format("Mon 15:04")
}

// status: on the admin page: "On now until 19:00", "Next Sun 18:00", "Always".
func (p *bsxProgram) status(now time.Time) string {
	if p.Off {
		return "Off the list"
	}
	if !p.Sched && len(p.Hours) == 0 {
		return "Always on"
	}
	if en, ok := p.onAir(now); ok {
		return "On now, until " + en.In(broadcastZone()).Format("15:04")
	}
	if n, _ := p.nextBlock(now); !n.IsZero() {
		return "Next " + programWhen(n, now)
	}
	if p.Sched {
		return "On no channel yet"
	}
	return "No times"
}

func programMB(n int64) string {
	if n < 1<<20 {
		return fmt.Sprintf("%d KB", (n+1023)>>10)
	}
	return fmt.Sprintf("%d MB", (n+(1<<20)-1)>>20)
}

// entries: the list "programs" in a building: what is on now (picking one
// gets and starts it: the matchmaker's index "play SNES <id>"), then what
// comes within a week, in time order: each program once, by its own hours
// or a channel's.
func (s *programStore) entries() []listEntry {
	now := s.now()
	var on []listEntry
	type next struct {
		at time.Time
		e  listEntry
	}
	var soon []next
	for _, p := range s.list() {
		if p.Off {
			continue
		}
		if st, en, timed, ok := p.window(now); ok {
			on = append(on, programOnEntry(p, st, en, timed))
			continue
		}
		if n, en := p.nextBlock(now); !n.IsZero() && n.Sub(now) < 7*24*time.Hour {
			if sameDay(n, now) {
				soon = append(soon, next{n, programLaterEntry(p, n, en, now)})
			} else {
				soon = append(soon, next{n, programDayLine(p, n, now)})
			}
		}
	}
	sort.SliceStable(soon, func(i, j int) bool { return soon[i].at.Before(soon[j].at) })
	for _, n := range soon {
		on = append(on, n.e)
	}
	return on
}

// channelEntries: a channel's list ("tv:<id>"): its slots from now through a
// week in time order (at most 24): on now to download, later today to
// book, the other days as lines.
func (s *programStore) channelEntries(ch string) []listEntry {
	if s.tv == nil {
		return nil
	}
	now := s.now()
	progs := map[string]*bsxProgram{}
	for _, p := range s.list() {
		if !p.Off {
			progs[p.Folder] = p
		}
	}
	var out []listEntry
	for _, a := range s.tv.airings(ch, now, now.Add(7*24*time.Hour)) {
		p := progs[a.Slot.Program]
		if p == nil {
			continue
		}
		switch {
		case !a.St.After(now):
			out = append(out, programOnEntry(p, a.St, a.En, true))
		case sameDay(a.St, now):
			out = append(out, programLaterEntry(p, a.St, a.En, now))
		default:
			out = append(out, programDayLine(p, a.St, now))
		}
		if len(out) == 24 {
			break
		}
	}
	return out
}

func sameDay(a, b time.Time) bool {
	a, b = a.In(broadcastZone()), b.In(broadcastZone())
	return a.YearDay() == b.YearDay() && a.Year() == b.Year()
}

// programOnEntry: a program on now: picking it downloads it (Main gets and
// starts it); also in the BIOS's Home ("Receive Program") with its hours
// beside the name (always on: all day).
func programOnEntry(p *bsxProgram, st, en time.Time, timed bool) listEntry {
	t := p.title()
	text := t + ". "
	if timed {
		text += "On until " + en.In(broadcastZone()).Format("15:04") + ". "
	}
	text += "Pick Download: the MiSTer gets it (" + programMB(p.Size) + ") and starts it."
	// the line's file is a page (the BIOS downloads something, no Error 22)
	// while Main fetches the program beside it
	page := &viewDoc{Title: clip(t, 28), Body: "Your MiSTer is getting " + t + " (" + programMB(p.Size) +
		") from the broadcast. The OSD shows how far it is. The game starts by itself as soon as its start is there; " +
		"the rest comes while it plays. Press B to go back to the town meanwhile."}
	var when *listWhen
	if timed {
		when = fileWhen(st, en)
	}
	return listEntry{Name: clip(t, 20), Text: text, Room: &bsxRoomRef{"play", "SNES", p.ID, strings.ReplaceAll(p.Folder, " ", "_")}, View: page, Home: true, When: when}
}

// programLaterEntry: later today: a file with its hours (the BIOS shows
// them; its Home lists it to book, ROADMAP 5d P6); picked before its time
// Main books it and starts it then (bsx.cpp).
func programLaterEntry(p *bsxProgram, st, en, now time.Time) listEntry {
	t, w := p.title(), programWhen(st, now)
	page := &viewDoc{Title: clip(t, 28), Body: t + " is on " + w + ". Your MiSTer books it: it gets it (" + programMB(p.Size) +
		") from the broadcast then and starts it, as long as the BS-X is on. Press B to go back to the town."}
	return listEntry{Name: clip(t, 20), Text: t + " is on " + w + ". Pick it to book it.",
		Room: &bsxRoomRef{"play", "SNES", p.ID, strings.ReplaceAll(p.Folder, " ", "_")}, View: page, Home: true, When: fileWhen(st, en)}
}

// programDayLine: another day: a line saying when (the BIOS shows a file
// only on its day; the schedule has the week).
func programDayLine(p *bsxProgram, st, now time.Time) listEntry {
	t, w := p.title(), programWhen(st, now)
	return listEntry{Name: clip(w+" "+t, 20), Text: t + " is on " + w + "."}
}

// fileWhen: a block of hours as a directory file's day and hours (the
// broadcast's clock; past midnight the hours go on to 24-26, as St.GIGA's
// schedule counted them).
func fileWhen(st, en time.Time) *listWhen {
	st, en = st.In(broadcastZone()), en.In(broadcastZone())
	w := &listWhen{Month: byte(st.Month()), Day: byte(st.Day()), HourStart: byte(st.Hour()), MinStart: byte(st.Minute()),
		HourEnd: byte(en.Hour()), MinEnd: byte(en.Minute())}
	if en.YearDay() != st.YearDay() || en.Year() != st.Year() {
		h := en.Hour() + 24
		if h > 31 {
			h = 31 // (five bits)
		}
		w.HourEnd = byte(h)
	}
	if w.HourEnd == 0 && w.MinEnd == 0 {
		w.HourEnd, w.MinEnd = 23, 59
	}
	return w
}

// onAirKey: the programs on the air now (townUrgent: one going on or off
// the air goes out to the towns at once, not after bsx_hold=).
func (s *programStore) onAirKey() string {
	now := s.now()
	var b strings.Builder
	for _, p := range s.list() {
		if _, ok := p.onAir(now); ok && !p.Off {
			b.WriteString("p" + p.ID + " ")
		}
	}
	return b.String()
}

// text: {programs}, what is on now ("BS Zelda 1, Dr. Mario BS"), "" none.
func (s *programStore) text() string {
	var names []string
	for _, p := range s.list() {
		if _, ok := p.onAir(s.now()); ok && !p.Off {
			names = append(names, p.title())
		}
	}
	return strings.Join(names, ", ")
}

// manifest: what a MiSTer gets first (GET /bsx/program): the title and each
// file with its size and tag.
func (p *bsxProgram) manifest() string {
	var b strings.Builder
	b.WriteString("NPP1\n")
	fmt.Fprintf(&b, "title\t%s\n", strings.Map(func(r rune) rune {
		if r < 0x20 {
			return ' '
		}
		return r
	}, p.title()))
	for _, f := range p.Files {
		fmt.Fprintf(&b, "file\t%s\t%d\t%s\n", f.Name, f.Size, f.tag())
	}
	return b.String()
}

// handlers: GET /bsx/program?key=&id= (the manifest) and
// /bsx/program/file?key=&id=&name= (a file, with Range).
func (s *programStore) handlers(mux *http.ServeMux, ok func(http.ResponseWriter, *http.Request) bool) {
	find := func(w http.ResponseWriter, q *http.Request) *bsxProgram {
		if !ok(w, q) {
			return nil
		}
		p := s.byID(q.URL.Query().Get("id"))
		if p == nil || p.Off {
			http.Error(w, "no such program", http.StatusNotFound)
			return nil
		}
		return p
	}
	mux.HandleFunc("/bsx/program", func(w http.ResponseWriter, q *http.Request) {
		p := find(w, q)
		if p == nil {
			return
		}
		if _, on := p.onAir(s.now()); !on {
			msg := "off the air"
			if n, _ := p.nextBlock(s.now()); !n.IsZero() {
				// (its start in unix ms in brackets: Main books it, bsx.cpp)
				msg += ": on " + programWhen(n, s.now()) + " (" + strconv.FormatInt(n.UnixMilli(), 10) + ")"
			}
			http.Error(w, msg, http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		io.WriteString(w, p.manifest())
		log.Printf("http %s: program %s", q.RemoteAddr, p.title())
	})
	mux.HandleFunc("/bsx/program/file", func(w http.ResponseWriter, q *http.Request) {
		p := find(w, q)
		if p == nil {
			return
		}
		if !p.open(s.now()) {
			http.Error(w, "off the air", http.StatusForbidden)
			return
		}
		name := q.URL.Query().Get("name")
		for _, f := range p.Files {
			if f.Name != name {
				continue
			}
			fh, err := os.Open(filepath.Join(s.dir, p.Folder, f.Name))
			if err != nil {
				http.Error(w, "gone", http.StatusNotFound)
				return
			}
			defer fh.Close()
			w.Header().Set("Content-Type", "application/octet-stream")
			http.ServeContent(w, q, "", f.Mod, fh) // (Range, If-Range)
			return
		}
		http.Error(w, "no such file in the program", http.StatusNotFound)
	})
}

// setMeta: a program's title, times and whether it is on the list.
func (s *programStore) setMeta(folder string, m programMeta) error {
	if !programName(folder) {
		return errors.New("no such program")
	}
	if _, err := os.Stat(filepath.Join(s.dir, folder)); err != nil {
		return errors.New("no such program")
	}
	m.Title = clip(strings.TrimSpace(strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return ' '
		}
		return r
	}, m.Title)), 60)
	if len(m.Hours) > 24 {
		return errors.New("at most 24 times")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.metas[folder] = m
	b, _ := json.MarshalIndent(s.metas, "", "  ")
	return writeDoc(s.meta, b)
}

// add: uploaded files: a game file starts a new program (its folder named
// after it); MSU-1 files alone go to folder (an existing program). Returns
// the folder.
func (s *programStore) add(folder string, files map[string][]byte) (string, error) {
	var game string
	for n := range files {
		ext := strings.ToLower(filepath.Ext(n))
		if !programName(n) || !(programGameExt[ext] || ext == ".msu" || ext == ".pcm") {
			return "", fmt.Errorf("%q: a program takes .bs, .sfc or .smc and its .msu and .pcm files", n)
		}
		if programGameExt[ext] {
			if game != "" {
				return "", errors.New("one game file at a time")
			}
			game = n
		}
	}
	if game != "" {
		folder = strings.TrimSpace(strings.TrimSuffix(game, filepath.Ext(game)))
		if _, err := os.Stat(filepath.Join(s.dir, folder)); err == nil {
			return "", fmt.Errorf("there is a program %q already: remove it first", folder)
		}
	} else if !programName(folder) {
		return "", errors.New("pick the program the MSU-1 files are for, or add its game file with them")
	} else if _, err := os.Stat(filepath.Join(s.dir, folder)); err != nil {
		return "", errors.New("no such program")
	}
	if !programName(folder) {
		return "", errors.New("the game file's name will not do as a folder")
	}
	d := filepath.Join(s.dir, folder)
	if err := os.MkdirAll(d, 0o755); err != nil {
		return "", err
	}
	for n, b := range files {
		if err := os.WriteFile(filepath.Join(d, n), b, 0o644); err != nil {
			return "", err
		}
	}
	return folder, nil
}

// remove: a program's folder and its settings.
func (s *programStore) remove(folder string) error {
	if !programName(folder) {
		return errors.New("no such program")
	}
	d := filepath.Join(s.dir, folder)
	if _, ok := programFiles(d); !ok {
		return errors.New("no such program")
	}
	if err := os.RemoveAll(d); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.metas, folder)
	b, _ := json.MarshalIndent(s.metas, "", "  ")
	return writeDoc(s.meta, b)
}
