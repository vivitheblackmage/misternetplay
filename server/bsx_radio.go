package main

import (
	"context"
	"crypto/sha1"
	_ "embed"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf16"
)

// The radio (ROADMAP 6K I7): stations with a playlist of MP3 files each, on
// one clock for everybody: a station plays its list round and round from
// the radio's epoch, so a MiSTer tuning in hears what the others hear.
//
//	GET /bsx/radio?key=<key>&st=<1..8>   the station's MP3 frames from now
//	                                     on, paced (radioLead ahead), until
//	                                     the MiSTer hangs up (radioMaxStream)
//
// Main decodes them (dr_mp3) and gives them to the core's MSU-1 player as
// track $F000 + station; the viewer's radio (mode 7) picks the station and
// shows what plays from the live channel radioChannel. Files are kept in
// bsx/radio/ under their content's hash, the stations in bsx/radio.json.
const (
	radioChannel   = 0x3F42 // Main fetches $3F40-$3F4F again and again (as the live quiz)
	radioStations  = 8
	radioTracks    = 300
	radioFileMax   = 40 << 20
	radioLead      = 3 * time.Second
	radioListFirst = 0x3F44 // the stations' playlists: $3F44 + the station's place (Main's live range $3F40-$3F4F)
	radioListMax   = 64     // songs in a playlist packet
	radioListSize  = 40     // a song in it
	radioMaxStream = 6 * time.Hour
	radioPerIP     = 3
	radioAll       = 48
	radioTrackSize = 128 // a station in the live packet
)

// radioTrack: a song in the library or on a station's list (its title,
// artist and length as the library has them; Off: on the list but skipped).
type radioTrack struct {
	File   string `json:"file"` // in bsx/radio
	Title  string `json:"title"`
	Artist string `json:"artist"`
	Ms     int64  `json:"ms"`
	Off    bool   `json:"off,omitempty"`
	Module bool   `json:"module,omitempty"` // a music module as it is (<hash>.xmp, bsx_radio_modules.go), not an MP3
}

type radioStation struct {
	ID      int          `json:"id"`
	Name    string       `json:"name"`
	Tracks  []radioTrack `json:"tracks"`
	Shuffle bool         `json:"shuffle,omitempty"` // a new order each round (the same everywhere)
	Hours   []radioBlock `json:"hours,omitempty"`   // on the air only then; none: always
}

// radioBlock: a time a station is on the air: the days ticked (bit 0 Monday
// to bit 6 Sunday) from From to To, minutes after midnight in the server's
// time zone (To at or before From: on past midnight). Each block starts the
// station's list from its first song, as a show.
type radioBlock struct {
	Days uint8 `json:"days"`
	From int   `json:"from"`
	To   int   `json:"to"`
}

func dayAt(day time.Time, min int) time.Time {
	return time.Date(day.Year(), day.Month(), day.Day(), min/60, min%60, 0, 0, day.Location())
}

func weekday(t time.Time) int { return (int(t.Weekday()) + 6) % 7 } // Monday 0

// onAir: the block a station is in at t, its start and end (false: off the
// air); with no blocks always, from epoch.
func (s *radioStation) onAir(t, epoch time.Time) (time.Time, time.Time, bool) {
	if len(s.Hours) == 0 {
		return epoch, time.Time{}, true
	}
	return blocksOnAir(s.Hours, t)
}

// nextOn: when a scheduled station comes on the air after t (zero: never).
func (s *radioStation) nextOn(t time.Time) time.Time { return blocksNext(s.Hours, t) }

// blocksOnAir: the block of hours t is in, its start and end (false: none;
// the radio's stations and the broadcast list's programs, bsx_programs.go).
func blocksOnAir(hours []radioBlock, t time.Time) (time.Time, time.Time, bool) {
	zone := broadcastZone() // (the broadcast's clock: bsx_clock.go)
	t = t.In(zone)
	for d := -1; d <= 0; d++ { // one that began yesterday may still run
		day := time.Date(t.Year(), t.Month(), t.Day()+d, 0, 0, 0, 0, zone)
		for _, b := range hours {
			if b.Days&(1<<weekday(day)) == 0 {
				continue
			}
			st, en := dayAt(day, b.From), dayAt(day, b.To)
			if b.To <= b.From {
				en = dayAt(day.AddDate(0, 0, 1), b.To)
			}
			if !t.Before(st) && t.Before(en) {
				return st, en, true
			}
		}
	}
	return time.Time{}, time.Time{}, false
}

// blocksNextBlock: the next block of hours after t, its start and end (zero:
// never).
func blocksNextBlock(hours []radioBlock, t time.Time) (time.Time, time.Time) {
	st := blocksNext(hours, t)
	if st.IsZero() {
		return st, st
	}
	day := time.Date(st.Year(), st.Month(), st.Day(), 0, 0, 0, 0, st.Location())
	var en time.Time
	for _, b := range hours {
		if b.Days&(1<<weekday(day)) == 0 || !dayAt(day, b.From).Equal(st) {
			continue
		}
		e := dayAt(day, b.To)
		if b.To <= b.From {
			e = dayAt(day.AddDate(0, 0, 1), b.To)
		}
		if en.IsZero() || e.After(en) {
			en = e
		}
	}
	return st, en
}

// blocksNext: when the next block of hours starts after t (zero: never).
func blocksNext(hours []radioBlock, t time.Time) time.Time {
	var best time.Time
	zone := broadcastZone()
	t = t.In(zone)
	for d := 0; d <= 7; d++ {
		day := time.Date(t.Year(), t.Month(), t.Day()+d, 0, 0, 0, 0, zone)
		for _, b := range hours {
			if b.Days&(1<<weekday(day)) == 0 {
				continue
			}
			if st := dayAt(day, b.From); st.After(t) && (best.IsZero() || st.Before(best)) {
				best = st
			}
		}
	}
	return best
}

// setHours: a station's times on the air (none: always).
func (r *radio) setHours(id int, hours []radioBlock) error {
	for _, b := range hours {
		if b.Days&0x7F == 0 || b.From < 0 || b.From > 1439 || b.To < 0 || b.To > 1440 || b.From == b.To {
			return errors.New("Each time needs a day and two different times of day.")
		}
	}
	if len(hours) > 21 {
		return errors.New("At most 21 times.")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	s := r.station(id)
	if s == nil {
		return errors.New("That station is gone.")
	}
	s.Hours = hours
	r.rev++
	return r.save()
}

type radio struct {
	dir      string
	mu       sync.Mutex
	Epoch    time.Time       `json:"epoch"`
	Stations []*radioStation `json:"stations"`
	Library  []radioTrack    `json:"library"`        // every song uploaded
	Look     string          `json:"look,omitempty"` // the radio in the town: "" its own program (bsxview/player.s), "plain" the viewer's page
	now      func() time.Time
	frames   map[string]*mp3Index
	streams  int
	perIP    map[string]int
	rev      int           // counts changes: a stream follows them at the next song
	music    func() string // the boss fight's music (station battleMusic): its file, "" none
	arena    func() string // the arena's duels' music (station arenaMusic): its file, "" none
	tools    radioTools    // the programs that make MP3 of other formats (bsx_radio_convert.go)
	queue    radioQueue    // songs being made into MP3 in the background (bsx_radio_queue.go)
}

func newRadio(dir string) *radio {
	r := &radio{dir: dir, now: time.Now, frames: map[string]*mp3Index{}, perIP: map[string]int{}, tools: findRadioTools()}
	readDoc(filepath.Join(dir, "radio.json"), func(raw []byte) error {
		var n radio
		if err := json.Unmarshal(raw, &n); err != nil {
			return err
		}
		return json.Unmarshal(raw, r)
	})
	if r.Epoch.IsZero() {
		r.Epoch = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	}
	// the library has every station's songs (radio.json before it had one)
	for _, st := range r.Stations {
		for _, t := range st.Tracks {
			if r.song(t.File) < 0 {
				t.Off = false
				r.Library = append(r.Library, t)
			}
		}
	}
	return r
}

// song: a file's place in the library (-1: none; locked).
func (r *radio) song(file string) int {
	for i, t := range r.Library {
		if t.File == file {
			return i
		}
	}
	return -1
}

func (r *radio) fileDir() string { return filepath.Join(r.dir, "radio") }

// save (locked).
func (r *radio) save() error {
	raw, _ := json.MarshalIndent(r, "", "  ")
	return writeDoc(filepath.Join(r.dir, "radio.json"), append(raw, '\n'))
}

// ---------------------------------------------------------------- MP3

// mp3Index: an MP3 file's frames (MPEG 1, 2 or 2.5, layer III).
type mp3Index struct {
	Off  []int64 // each frame's offset
	Len  []int32 // and length
	Rate int     // samples a second
	SPF  int     // samples a frame
}

func (x *mp3Index) ms() int64 {
	if x.Rate == 0 {
		return 0
	}
	return int64(len(x.Off)) * int64(x.SPF) * 1000 / int64(x.Rate)
}

var mp3Rates = [4][3]int{{11025, 12000, 8000}, {}, {22050, 24000, 16000}, {44100, 48000, 32000}}
var mp3Kbps1 = [16]int{0, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320, 0}
var mp3Kbps2 = [16]int{0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160, 0}

// mp3Header: a layer III frame header at b: its length, rate, samples and
// version (0 length: not one).
func mp3Header(b []byte) (n, rate, spf, ver int) {
	if len(b) < 4 || b[0] != 0xFF || b[1]&0xE0 != 0xE0 {
		return 0, 0, 0, 0
	}
	ver = int(b[1]>>3) & 3
	if ver == 1 || (b[1]>>1)&3 != 1 { // reserved, or not layer III
		return 0, 0, 0, 0
	}
	bi, si, pad := int(b[2]>>4), int(b[2]>>2)&3, int(b[2]>>1)&1
	if bi == 0 || bi == 15 || si == 3 {
		return 0, 0, 0, 0
	}
	rate = mp3Rates[ver][si]
	if ver == 3 {
		return 144*mp3Kbps1[bi]*1000/rate + pad, rate, 1152, ver
	}
	return 72*mp3Kbps2[bi]*1000/rate + pad, rate, 576, ver
}

// id3Size: the ID3v2 tag's length at the start (0: none).
func id3Size(b []byte) int {
	if len(b) < 10 || string(b[:3]) != "ID3" {
		return 0
	}
	n := int(b[6]&0x7F)<<21 | int(b[7]&0x7F)<<14 | int(b[8]&0x7F)<<7 | int(b[9]&0x7F)
	n += 10
	if b[5]&0x10 != 0 {
		n += 10
	}
	return n
}

// mp3Scan: the frames of an MP3 file (one rate and version all through:
// a frame that differs, or garbage, is skipped by looking for the next two
// frames in a row).
func mp3Scan(b []byte) (*mp3Index, error) {
	end := len(b)
	if end >= 128 && string(b[end-128:end-125]) == "TAG" {
		end -= 128
	}
	x := &mp3Index{}
	ver := -1
	for p := id3Size(b); p+4 <= end; {
		n, rate, spf, v := mp3Header(b[p:end])
		ok := n > 4 && p+n <= end && (ver < 0 || (v == ver && rate == x.Rate))
		if ok && ver < 0 {
			// the first: the next frame must follow
			n2, r2, _, v2 := mp3Header(b[p+n : end])
			ok = (n2 > 4 && r2 == rate && v2 == v) || p+n == end
		}
		if !ok {
			p++
			continue
		}
		if ver < 0 {
			ver, x.Rate, x.SPF = v, rate, spf
		}
		x.Off = append(x.Off, int64(p))
		x.Len = append(x.Len, int32(n))
		p += n
	}
	if len(x.Off) < 10 {
		return nil, errors.New("not an MP3 file (MPEG layer III)")
	}
	return x, nil
}

// mp3Tags: the title and artist from an ID3v2 (2.2-2.4) or ID3v1 tag.
func mp3Tags(b []byte) (title, artist string) {
	if n := id3Size(b); n > 10 && n <= len(b) {
		major := b[3]
		p := 10
		if b[5]&0x40 != 0 && major >= 3 && p+4 <= n { // the extended header
			sz := int(binary.BigEndian.Uint32(b[p:]))
			if major == 4 {
				sz = int(b[p]&0x7F)<<21 | int(b[p+1]&0x7F)<<14 | int(b[p+2]&0x7F)<<7 | int(b[p+3]&0x7F)
			} else {
				sz += 4
			}
			p += sz
		}
		for p+6 <= n {
			var id string
			var sz, hdr int
			if major == 2 {
				id, sz, hdr = string(b[p:p+3]), int(b[p+3])<<16|int(b[p+4])<<8|int(b[p+5]), 6
			} else {
				if p+10 > n {
					break
				}
				id, hdr = string(b[p:p+4]), 10
				sz = int(binary.BigEndian.Uint32(b[p+4:]))
				if major == 4 {
					sz = int(b[p+4]&0x7F)<<21 | int(b[p+5]&0x7F)<<14 | int(b[p+6]&0x7F)<<7 | int(b[p+7]&0x7F)
				}
			}
			if id[0] == 0 || sz <= 0 || p+hdr+sz > n {
				break
			}
			body := b[p+hdr : p+hdr+sz]
			switch id {
			case "TIT2", "TT2":
				title = id3Text(body)
			case "TPE1", "TP1":
				artist = id3Text(body)
			}
			p += hdr + sz
		}
	}
	if (title == "" || artist == "") && len(b) >= 128 && string(b[len(b)-128:len(b)-125]) == "TAG" {
		v1 := func(s []byte) string { return strings.TrimSpace(strings.TrimRight(latin1(s), "\x00")) }
		if title == "" {
			title = v1(b[len(b)-125 : len(b)-95])
		}
		if artist == "" {
			artist = v1(b[len(b)-95 : len(b)-65])
		}
	}
	return clip(title, 60), clip(artist, 60)
}

func latin1(b []byte) string {
	r := make([]rune, len(b))
	for i, c := range b {
		r[i] = rune(c)
	}
	return string(r)
}

// id3Text: a text frame's first string (its encoding byte first).
func id3Text(b []byte) string {
	if len(b) < 2 {
		return ""
	}
	enc, s := b[0], b[1:]
	var out string
	switch enc {
	case 1, 2: // UTF-16 with a byte order mark, UTF-16BE
		be := enc == 2
		if len(s) >= 2 && s[0] == 0xFF && s[1] == 0xFE {
			be, s = false, s[2:]
		} else if len(s) >= 2 && s[0] == 0xFE && s[1] == 0xFF {
			be, s = true, s[2:]
		}
		var u []uint16
		for i := 0; i+1 < len(s); i += 2 {
			c := uint16(s[i])<<8 | uint16(s[i+1])
			if !be {
				c = uint16(s[i+1])<<8 | uint16(s[i])
			}
			if c == 0 {
				break
			}
			u = append(u, c)
		}
		out = string(utf16.Decode(u))
	case 3:
		out = string(s)
		if i := strings.IndexByte(out, 0); i >= 0 {
			out = out[:i]
		}
	default:
		if i := strings.IndexByte(string(s), 0); i >= 0 {
			s = s[:i]
		}
		out = latin1(s)
	}
	return strings.TrimSpace(strings.ToValidUTF8(out, ""))
}

func clip(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		r = r[:n]
	}
	return string(r)
}

// index: a file's frames, scanned once (locked or not: frames has its own use
// under r.mu).
func (r *radio) index(file string) (*mp3Index, error) {
	r.mu.Lock()
	x := r.frames[file]
	r.mu.Unlock()
	if x != nil {
		return x, nil
	}
	b, err := os.ReadFile(filepath.Join(r.fileDir(), file))
	if err != nil {
		return nil, err
	}
	if x, err = mp3Scan(b); err != nil {
		return nil, err
	}
	r.mu.Lock()
	r.frames[file] = x
	r.mu.Unlock()
	return x, nil
}

// ---------------------------------------------------------------- admin

func (r *radio) station(id int) *radioStation {
	for _, s := range r.Stations {
		if s.ID == id {
			return s
		}
	}
	return nil
}

func (r *radio) addStation(name string) (int, error) {
	name = strings.TrimSpace(name)
	if name == "" || len([]rune(name)) > 24 {
		return 0, errors.New("A name of 1 to 24 characters.")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for id := 1; id <= radioStations; id++ {
		if r.station(id) == nil {
			r.Stations = append(r.Stations, &radioStation{ID: id, Name: name})
			sortStations(r.Stations)
			return id, r.save()
		}
	}
	return 0, fmt.Errorf("At most %d stations.", radioStations)
}

func sortStations(s []*radioStation) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j].ID < s[j-1].ID; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

func (r *radio) renameStation(id int, name string) error {
	name = strings.TrimSpace(name)
	if name == "" || len([]rune(name)) > 24 {
		return errors.New("A name of 1 to 24 characters.")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	s := r.station(id)
	if s == nil {
		return errors.New("That station is gone.")
	}
	s.Name = name
	return r.save()
}

func (r *radio) removeStation(id int) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i, s := range r.Stations {
		if s.ID == id {
			r.Stations = append(r.Stations[:i], r.Stations[i+1:]...)
			r.rev++
			return r.save()
		}
	}
	return errors.New("That station is gone.")
}

// upload: a song into the library and, when station is not 0, onto the end
// of that station's list (name: the file's name, for a title when it has
// none). An MP3 as it is; another format made into one first
// (bsx_radio_convert.go), its original kept in radio/src/.
func (r *radio) upload(station int, data []byte, name string) (radioTrack, error) {
	return r.uploadP(station, data, name, nil)
}

// uploadP: upload, telling progress the seconds made so far of a song that is
// made into MP3 (bsx_radio_queue.go).
func (r *radio) uploadP(station int, data []byte, name string, progress func(sec float64)) (radioTrack, error) {
	if len(data) > radioFileMax {
		return radioTrack{}, fmt.Errorf("%s: larger than %d MB.", name, radioFileMax>>20)
	}
	orig, ext := data, strings.ToLower(filepath.Ext(name))
	var ftitle, fartist string
	// a module libxmp reads: a song as it is, played on the MiSTer
	// (bsx_radio_modules.go); one it does not read becomes an MP3 as before
	if radioModuleExt[ext] {
		if x, ok := radioXmpInfo(context.Background(), data); ok {
			return r.addModule(station, data, name, ext, x)
		}
	}
	if ext != ".mp3" {
		mp3, t, a, err := r.tools.convertP(data, name, progress)
		if err != nil {
			return radioTrack{}, fmt.Errorf("%s: %v.", name, err)
		}
		data, ftitle, fartist = mp3, t, a
	}
	x, err := mp3Scan(data)
	if err != nil {
		return radioTrack{}, fmt.Errorf("%s: %v.", name, err)
	}
	// an MP3's own tags; a converted song's names from its original file
	title, artist := mp3Tags(data)
	if ext != ".mp3" {
		title, artist = ftitle, fartist
	}
	if title == "" {
		title = clip(strings.TrimSuffix(filepath.Base(name), filepath.Ext(name)), 60)
	}
	sum := sha1.Sum(orig) // (the original's: the same module twice is one song)
	t := radioTrack{File: hex.EncodeToString(sum[:8]) + ".mp3", Title: title, Artist: artist, Ms: x.ms()}
	// a module's rows for the music player's tracker (bsx_radio_rows.go): only
	// when their end agrees with the MP3's length (within 1%), never wrong notes
	var rows []byte
	if s, err := readModule(orig, ext); err == nil && s.EndMs > 0 && abs64(s.EndMs-t.Ms)*100 <= t.Ms {
		rows = s.rowsFile()
	} else if err == nil {
		log.Printf("radio: %s: the rows end at %d ms, the MP3 at %d ms: no tracker for it", name, s.EndMs, t.Ms)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	var st *radioStation
	if station != 0 {
		if st = r.station(station); st == nil {
			return radioTrack{}, errors.New("That station is gone.")
		}
		if len(st.Tracks) >= radioTracks {
			return radioTrack{}, fmt.Errorf("At most %d songs on a station.", radioTracks)
		}
	}
	if i := r.song(t.File); i >= 0 {
		t = r.Library[i] // had it: its title as it was edited
	} else {
		if len(r.Library) >= radioTracks*radioStations {
			return radioTrack{}, errors.New("The library is full.")
		}
		os.MkdirAll(r.fileDir(), dirPerm)
		if err := writeAtomic(filepath.Join(r.fileDir(), t.File), data, 0o644); err != nil {
			return radioTrack{}, err
		}
		if ext != ".mp3" { // the original, for the music player (its rows)
			os.MkdirAll(filepath.Join(r.fileDir(), "src"), dirPerm)
			writeAtomic(filepath.Join(r.fileDir(), "src", strings.TrimSuffix(t.File, ".mp3")+ext), orig, 0o644)
			if rows != nil {
				writeAtomic(r.rowsPath(t.File), rows, 0o644)
			}
		}
		r.Library = append(r.Library, t)
	}
	r.frames[t.File] = x
	if st != nil {
		st.Tracks = append(st.Tracks, t)
	}
	r.rev++
	return t, r.save()
}

// addFromLibrary: a library song onto the end of a station's list.
func (r *radio) addFromLibrary(station int, file string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	st, i := r.station(station), r.song(file)
	switch {
	case st == nil:
		return errors.New("That station is gone.")
	case i < 0:
		return errors.New("That song is gone.")
	case len(st.Tracks) >= radioTracks:
		return fmt.Errorf("At most %d songs on a station.", radioTracks)
	}
	st.Tracks = append(st.Tracks, r.Library[i])
	r.rev++
	return r.save()
}

// trackAction: "on", "off", "up", "down" or "remove" on song i of a
// station's list; "allon", "alloff", "shuffle", "inorder" on the station.
func (r *radio) trackAction(id, i int, what string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	s := r.station(id)
	if s == nil {
		return errors.New("That station is gone.")
	}
	switch what {
	case "allon", "alloff":
		for k := range s.Tracks {
			s.Tracks[k].Off = what == "alloff"
		}
	case "shuffle", "inorder":
		s.Shuffle = what == "shuffle"
	default:
		if i < 0 || i >= len(s.Tracks) {
			return errors.New("That song is gone.")
		}
		switch what {
		case "on", "off":
			s.Tracks[i].Off = what == "off"
		case "remove":
			s.Tracks = append(s.Tracks[:i], s.Tracks[i+1:]...)
		case "up":
			if i > 0 {
				s.Tracks[i], s.Tracks[i-1] = s.Tracks[i-1], s.Tracks[i]
			}
		case "down":
			if i+1 < len(s.Tracks) {
				s.Tracks[i], s.Tracks[i+1] = s.Tracks[i+1], s.Tracks[i]
			}
		default:
			return errors.New("No such thing to do.")
		}
	}
	r.rev++
	return r.save()
}

// libraryEdit: a song's title and artist, in the library and on every list.
func (r *radio) libraryEdit(file, title, artist string) error {
	title, artist = clip(strings.TrimSpace(title), 60), clip(strings.TrimSpace(artist), 60)
	if title == "" {
		return errors.New("A song needs a title.")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	i := r.song(file)
	if i < 0 {
		return errors.New("That song is gone.")
	}
	r.Library[i].Title, r.Library[i].Artist = title, artist
	for _, st := range r.Stations {
		for k := range st.Tracks {
			if st.Tracks[k].File == file {
				st.Tracks[k].Title, st.Tracks[k].Artist = title, artist
			}
		}
	}
	r.rev++
	return r.save()
}

// libraryDelete: a song out of the library, off every list, its file gone.
func (r *radio) libraryDelete(file string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	i := r.song(file)
	if i < 0 {
		return errors.New("That song is gone.")
	}
	r.Library = append(r.Library[:i], r.Library[i+1:]...)
	for _, st := range r.Stations {
		var keep []radioTrack
		for _, t := range st.Tracks {
			if t.File != file {
				keep = append(keep, t)
			}
		}
		st.Tracks = keep
	}
	r.tidyFiles()
	r.rev++
	return r.save()
}

// tidyFiles removes the files the library does not have (locked).
func (r *radio) tidyFiles() {
	used := map[string]bool{}
	for _, t := range r.Library {
		used[t.File] = true
	}
	files, _ := filepath.Glob(filepath.Join(r.fileDir(), "*.mp3"))
	mods, _ := filepath.Glob(filepath.Join(r.fileDir(), "*"+radioModuleFile))
	files = append(files, mods...)
	for _, f := range files {
		if !used[filepath.Base(f)] {
			os.Remove(f)
			delete(r.frames, filepath.Base(f))
		}
	}
	srcs, _ := filepath.Glob(filepath.Join(r.fileDir(), "src", "*"))
	for _, f := range srcs {
		b := filepath.Base(f)
		if !used[strings.TrimSuffix(b, filepath.Ext(b))+".mp3"] {
			os.Remove(f)
		}
	}
}

// ---------------------------------------------------------------- now

// order: the songs of a station's round k as they play (their places in
// its list): the ones not unticked, in the list's order or shuffled with
// the station and the round as the seed, so every server and MiSTer agrees.
func (s *radioStation) order(k int64) []int {
	var o []int
	for i, t := range s.Tracks {
		if !t.Off && t.Ms > 0 {
			o = append(o, i)
		}
	}
	if s.Shuffle && len(o) > 1 {
		x := uint64(k)*0x9E3779B97F4A7C15 ^ uint64(s.ID)*0xBF58476D1CE4E5B9
		for i := len(o) - 1; i > 0; i-- {
			x ^= x >> 31
			x *= 0x94D049BB133111EB
			x ^= x >> 29
			j := int(x % uint64(i+1))
			o[i], o[j] = o[j], o[i]
		}
	}
	return o
}

func (s *radioStation) roundMs() int64 {
	var total int64
	for _, t := range s.Tracks {
		if !t.Off && t.Ms > 0 {
			total += t.Ms
		}
	}
	return total
}

// place: where a station is at t: its round, the place in the round's
// order, the song (its place in the list) and how far into it.
func (r *radio) place(s *radioStation, t time.Time) (k int64, j, song int, off time.Duration, ok bool) {
	total := s.roundMs()
	start, _, on := s.onAir(t, r.Epoch)
	if total <= 0 || !on {
		return 0, 0, 0, 0, false
	}
	el := t.Sub(start).Milliseconds()
	k, pos := el/total, el%total
	if pos < 0 {
		k, pos = k-1, pos+total
	}
	for j, i := range s.order(k) {
		if pos < s.Tracks[i].Ms {
			return k, j, i, time.Duration(pos) * time.Millisecond, true
		}
		pos -= s.Tracks[i].Ms
	}
	return k, 0, s.order(k)[0], 0, true
}

// at: what a station plays at t: the song (its place in the list) and how far
// into it (false: nothing to play).
func (r *radio) at(s *radioStation, t time.Time) (int, time.Duration, bool) {
	_, _, i, off, ok := r.place(s, t)
	return i, off, ok
}

// next: the song after round k's place j (into the next round).
func (s *radioStation) next(k int64, j int) (int64, int, int) {
	o := s.order(k)
	if j+1 < len(o) {
		return k, j + 1, o[j+1]
	}
	return k + 1, 0, s.order(k + 1)[0]
}

type radioNow struct {
	Off                       bool      // scheduled and off the air now
	Back, Until               time.Time // when it comes on again (off) / goes off (on a schedule)
	Song                      int       // its place in the station's list
	ID                        int
	Name, Title, Artist, Next string
	Elapsed, Length           time.Duration
	On                        bool
}

// nowPlaying: every station now.
func (r *radio) nowPlaying() []radioNow {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	now := r.now()
	var out []radioNow
	for _, s := range r.Stations {
		n := radioNow{ID: s.ID, Name: s.Name}
		if _, until, on := s.onAir(now, r.Epoch); !on {
			n.Off, n.Back = true, s.nextOn(now)
		} else {
			n.Until = until
		}
		if k, j, i, off, ok := r.place(s, now); ok {
			t := s.Tracks[i]
			n.On, n.Title, n.Artist, n.Elapsed, n.Song = true, t.Title, t.Artist, off, i
			n.Length = time.Duration(t.Ms) * time.Millisecond
			_, _, ni := s.next(k, j)
			n.Next = s.Tracks[ni].Title
		}
		out = append(out, n)
	}
	return out
}

// onAirText: a station's song as the admin page shows it ("Title - Artist").
func onAirText(n radioNow) string {
	if n.Artist != "" {
		return n.Title + " - " + n.Artist
	}
	return n.Title
}

// radioNowState: a station's song for the admin page's clock (GET
// /admin/radio/now): the page counts on from Ms by itself and asks again at
// the song's end.
type radioNowState struct {
	ID      int
	On      bool
	Now     string // what plays ("" nothing)
	Song    int    // its place in the station's list
	Ms, Len int64  // how far into it and its length
}

func (r *radio) nowStatus() []radioNowState {
	out := []radioNowState{}
	for _, n := range r.nowPlaying() {
		s := radioNowState{ID: n.ID, On: n.On}
		if n.On {
			s.Now, s.Song, s.Ms, s.Len = onAirText(n), n.Song, n.Elapsed.Milliseconds(), n.Length.Milliseconds()
		}
		out = append(out, s)
	}
	return out
}

// onAirKey: which stations are on the air now (townUrgent: one coming on or
// going off goes out to the towns at once; a new song does not).
func (r *radio) onAirKey() string {
	var b strings.Builder
	for _, n := range r.nowPlaying() {
		fmt.Fprintf(&b, "r%d:%v ", n.ID, !n.Off)
	}
	return b.String()
}

// text: {radio}: the first station's song.
func (r *radio) text() string {
	for _, n := range r.nowPlaying() {
		if n.On {
			s := "On the radio: " + n.Title
			if n.Artist != "" {
				s += " by " + n.Artist
			}
			return s + " (" + n.Name + ")."
		}
	}
	var back time.Time
	for _, n := range r.nowPlaying() {
		if n.Off && !n.Back.IsZero() && (back.IsZero() || n.Back.Before(back)) {
			back = n.Back
		}
	}
	if !back.IsZero() {
		return "The radio is off the air until " + back.Format("Mon 15:04") + "."
	}
	return "The radio is off."
}

// packet: the live channel's radio state: "NPRA", the number of stations,
// then per station radioTrackSize bytes: its id, on, 2 bytes padding, the
// seconds into the song and its length (LE 16 bit each), the name (24), the
// title (28), the artist (28), the next song (28), 12 bytes padding.
func (r *radio) packet() []byte {
	ns := r.nowPlaying()
	out := make([]byte, 16+radioStations*radioTrackSize)
	copy(out, "NPRA")
	out[4] = byte(len(ns))
	put := func(at int, s string, n int) {
		s = viewChars(s)
		if len(s) > n {
			s = s[:n]
		}
		for i := 0; i < n; i++ {
			out[at+i] = ' '
		}
		copy(out[at:], s)
	}
	for i, n := range ns {
		if i == radioStations {
			break
		}
		p := 16 + i*radioTrackSize
		out[p] = byte(n.ID)
		if n.On {
			out[p+1] = 1
		}
		if n.Off { // off the air: the viewer shows when it is back
			out[p+1] = 2
			n.Title, n.Artist, n.Next = "OFF AIR", "No more times this week.", ""
			if !n.Back.IsZero() {
				n.Artist = "Back " + n.Back.Format("Mon 15:04") + "."
			}
		}
		binary.LittleEndian.PutUint16(out[p+4:], uint16(min64(int64(n.Elapsed/time.Second), 65535)))
		binary.LittleEndian.PutUint16(out[p+6:], uint16(min64(int64(n.Length/time.Second), 65535)))
		put(p+8, n.Name, 24)
		put(p+32, n.Title, 28)
		put(p+60, n.Artist, 28)
		put(p+88, n.Next, 28)
	}
	return out
}

func min64(a, b int64) int64 {
	if a < b {
		return a
	}
	return b
}

// radioFile: the viewer as the radio: the document's mode 6 and the cover
// line; what plays comes on radioChannel (viewer.s radioinit).
func radioFile(title string, now time.Time) ([]bsxPart, int) {
	img := make([]byte, len(bsxViewer))
	copy(img, bsxViewer)
	doc := make([]byte, viewText-viewDocOff)
	copy(doc, "NPD3")
	doc[5] = 6
	text := []byte("NPTV")
	text = append(text, 1, 0, 1)
	t := padText([]byte(viewChars(firstLine(title))), viewCols)
	for j := range t {
		if t[j] == 0 {
			t[j] = ' '
		}
	}
	text = append(text, t...)
	copy(img[viewDocOff:], doc)
	copy(img[viewText:], text)
	bsxProgramHeader(img, title, now)
	return viewParts(img, len(text)), len(img)
}

// entry: a building's list "radio": one "Radio", the radio's own program
// (bsxview/player.s: the player and playlist windows, the song with its time
// and an analyzer from Main's own channel $3F50), or the viewer's page when
// the admin set the look to "plain".
func (r *radio) entry() []listEntry {
	ns := r.nowPlaying()
	if len(ns) == 0 {
		return nil
	}
	desc := fmt.Sprintf("%d stations. ", len(ns)) + r.text() + " Listen with A, the volume with L and R; it plays on in the town."
	r.mu.Lock()
	plain := r.Look == "plain"
	r.mu.Unlock()
	if plain {
		return []listEntry{{Name: "Radio", Text: desc, View: &viewDoc{Title: "Radio", Radio: true}}}
	}
	return []listEntry{{Name: "Radio", Text: desc, View: &viewDoc{Title: "Radio", Player: true}}}
}

// setLook: the radio in the town: "player" (its own program, the default) or
// "plain" (the viewer's page).
func (r *radio) setLook(look string) error {
	if look != "player" && look != "plain" {
		return errors.New("The radio's look: player or plain.")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.Look = ""
	if look == "plain" {
		r.Look = "plain"
	}
	r.rev++
	return r.save()
}

// playlist: a station's songs as its program shows them (radioListFirst +
// the station's place): "NPRL", the station's id, the songs here (at most
// radioListMax), the one playing among them (255: none), flags (1 shuffled,
// 2 off the air), all its songs and the first one's number (LE 16 each),
// the round's length in hours, minutes and seconds, a byte; then per song
// radioListSize bytes: "title - artist" (36, spaces after), its length in
// seconds (LE 16), 2 bytes. The round's order (shuffled the same everywhere)
// where the MiSTers hear it: radioLead behind the clock. nil: no station
// there.
func (r *radio) playlist(place int) []byte {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if place < 0 || place >= len(r.Stations) || place >= radioStations {
		return nil
	}
	s := r.Stations[place]
	heard := r.now().Add(-radioLead)
	k, j, _, _, ok := r.place(s, heard)
	order := s.order(k)
	out := make([]byte, 16)
	copy(out, "NPRL")
	out[4] = byte(s.ID)
	out[6] = 255
	if s.Shuffle {
		out[7] |= 1
	}
	if !ok {
		out[7] |= 2
	}
	first := 0
	if len(order) > radioListMax && ok {
		first = j - 8
		if first < 0 {
			first = 0
		}
		if first > len(order)-radioListMax {
			first = len(order) - radioListMax
		}
	}
	n := len(order) - first
	if n > radioListMax {
		n = radioListMax
	}
	out[5] = byte(n)
	if ok && j >= first && j < first+n {
		out[6] = byte(j - first)
	}
	binary.LittleEndian.PutUint16(out[8:], uint16(len(order)))
	binary.LittleEndian.PutUint16(out[10:], uint16(first))
	total := s.roundMs() / 1000
	if total > 99*3600+59*60+59 {
		total = 99*3600 + 59*60 + 59
	}
	out[12], out[13], out[14] = byte(total/3600), byte(total/60%60), byte(total%60)
	for _, i := range order[first : first+n] {
		t := s.Tracks[i]
		e := make([]byte, radioListSize)
		text := t.Title
		if t.Artist != "" {
			text += " - " + t.Artist
		}
		text = viewChars(text)
		for x := 0; x < 36; x++ {
			e[x] = ' '
		}
		if len(text) > 36 {
			text = text[:36]
		}
		copy(e, text)
		binary.LittleEndian.PutUint16(e[36:], uint16(min64(t.Ms/1000, 65535)))
		out = append(out, e...)
	}
	return out
}

// The music player (bsxview/player.s, built by bsxview/build_player.sh).
//
//go:embed bsx_player.bin
var bsxPlayer []byte

// playerFile: the music player's program with its title and day in the
// header, as the viewer's file: its code and data from 0 (at least
// viewMinFirst), the header and the vectors at $7FB0.
func playerFile(title string, now time.Time) ([]bsxPart, int) {
	img := make([]byte, len(bsxPlayer))
	copy(img, bsxPlayer)
	bsxProgramHeader(img, title, now)
	end := viewHeader
	for end > 0 && img[end-1] == 0 {
		end--
	}
	first := max(end, viewMinFirst)
	return []bsxPart{{0, img[:first]}, {viewHeader, img[viewHeader:]}}, len(img)
}

// bsxProgramMax: a downloaded program's bytes at most: with more, the BIOS
// jumps into the program's data instead of starting it (tried in Mesen
// 2026-11-25 with the old radio program and filler: 17.5 KB in all goes, 18
// KB halts at $80:BC9C, wherever the bytes lie). player.s keeps under it.
const bsxProgramMax = 0x4300

// ---------------------------------------------------------------- the stream

// streamHandler: GET /bsx/radio, with the players' key.
func (r *radio) streamHandler(ok func(http.ResponseWriter, *http.Request) bool) http.HandlerFunc {
	return func(w http.ResponseWriter, q *http.Request) {
		if !ok(w, q) {
			return
		}
		id, _ := strconv.Atoi(q.URL.Query().Get("st"))
		ip := clientIP(q.RemoteAddr)
		if id == battleMusic || id == arenaMusic { // a fight's music, from its start, round and round
			file := ""
			if f := map[int]func() string{battleMusic: r.music, arenaMusic: r.arena}[id]; f != nil {
				file = f()
			}
			if _, err := os.Stat(file); file == "" || err != nil {
				http.Error(w, "no music", http.StatusNotFound)
				return
			}
			w.Header().Set("Content-Type", "audio/mpeg")
			ctx, cancel := context.WithTimeout(q.Context(), radioMaxStream)
			defer cancel()
			r.loop(ctx, w, file)
			return
		}
		r.mu.Lock()
		s := r.station(id)
		name, playing := "", false
		if s != nil {
			_, _, on := s.onAir(r.now(), r.Epoch)
			name, playing = s.Name, s.roundMs() > 0 && on
		}
		busy := r.streams >= radioAll || r.perIP[ip] >= radioPerIP
		if playing && !busy {
			r.streams++
			r.perIP[ip]++
		}
		r.mu.Unlock()
		if !playing {
			http.Error(w, "no such station", http.StatusNotFound)
			return
		}
		if busy {
			http.Error(w, "too many listeners", http.StatusServiceUnavailable)
			return
		}
		defer func() {
			r.mu.Lock()
			r.streams--
			if r.perIP[ip]--; r.perIP[ip] <= 0 {
				delete(r.perIP, ip)
			}
			r.mu.Unlock()
		}()
		// the stream's clock (the music player, research/musikspelaren.md):
		// its first frame is the station at this time (unix ms); every frame
		// after it follows on (a sample is 1/rate s), so Main knows the song
		// and how far into it what it plays is (/bsx/radio/at)
		start := r.now()
		w.Header().Set("Content-Type", "audio/mpeg")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("X-Radio-At", strconv.FormatInt(start.UnixMilli(), 10))
		v2 := q.URL.Query().Get("v") == "2"
		log.Printf("http %s: radio %d (%s)", q.RemoteAddr, id, name)
		ctx, cancel := context.WithTimeout(q.Context(), radioMaxStream)
		defer cancel()
		if v2 {
			io.WriteString(w, "NPA2")
		}
		r.streamFrom(ctx, w, id, start, v2)
	}
}

// atHandler: GET /bsx/radio/at?st=<station>&t=<unix ms>: the song a station
// plays at t (Main asks for the one it plays now by its stream's clock:
// X-Radio-At and the samples since), as one line: NPRS1, its file, when it
// began (unix ms), its length (ms), its title, its artist, and "rows" when
// the server has its tracker rows (else "-"). 404: nothing plays then.
func (r *radio) atHandler(ok func(http.ResponseWriter, *http.Request) bool) http.HandlerFunc {
	return func(w http.ResponseWriter, q *http.Request) {
		if !ok(w, q) {
			return
		}
		id, _ := strconv.Atoi(q.URL.Query().Get("st"))
		ms, err := strconv.ParseInt(q.URL.Query().Get("t"), 10, 64)
		if err != nil {
			http.Error(w, "t: unix ms", http.StatusBadRequest)
			return
		}
		t := time.UnixMilli(ms)
		r.mu.Lock()
		s := r.station(id)
		var tr radioTrack
		var off time.Duration
		found := false
		if s != nil {
			var i int
			if i, off, found = r.at(s, t); found {
				tr = s.Tracks[i]
			}
		}
		r.mu.Unlock()
		if !found {
			http.Error(w, "nothing plays", http.StatusNotFound)
			return
		}
		rows := "-"
		if tr.Module {
			rows = "mod" // (the MiSTer plays it and has its rows itself)
		} else if r.hasRows(tr.File) {
			rows = "rows"
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		fmt.Fprintf(w, "NPRS1\t%s\t%d\t%d\t%s\t%s\t%s\n", tr.File, t.Add(-off).UnixMilli(), tr.Ms,
			cleanField(tr.Title, 60), cleanField(tr.Artist, 60), rows)
	}
}

// rowsPath: where a song's tracker rows are (bsx_radio_rows.go).
func (r *radio) rowsPath(file string) string {
	return filepath.Join(r.fileDir(), "src", strings.TrimSuffix(file, ".mp3")+".rows")
}

// hasRows: the server has a song's tracker rows.
func (r *radio) hasRows(file string) bool {
	_, err := os.Stat(r.rowsPath(file))
	return err == nil
}

// rowsHandler: GET /bsx/radio/rows?file=<a library song's file>: its tracker
// rows (rowsFile's "NPMR"), 404 when it has none.
func (r *radio) rowsHandler(ok func(http.ResponseWriter, *http.Request) bool) http.HandlerFunc {
	return func(w http.ResponseWriter, q *http.Request) {
		if !ok(w, q) {
			return
		}
		f := q.URL.Query().Get("file")
		if len(f) != 20 || !strings.HasSuffix(f, ".mp3") || !isHex(f[:16], 16) {
			http.Error(w, "file: a song's", http.StatusBadRequest)
			return
		}
		r.mu.Lock()
		known := r.song(f) >= 0
		r.mu.Unlock()
		data, err := os.ReadFile(r.rowsPath(f))
		if !known || err != nil {
			http.Error(w, "no rows", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Write(data)
	}
}

// stream writes a station from now, radioLead ahead of the clock, song
// after song; a change to the list (r.rev) is followed at the next song, from
// where the clock says the listener will be then.
func (r *radio) stream(ctx context.Context, w io.Writer, id int) {
	r.streamFrom(ctx, w, id, r.now(), false)
}

// streamFrom: v2 writes records (bsx_radio_modules.go): MP3 frames and
// modules; without it a module's time is silent MP3 frames.
func (r *radio) streamFrom(ctx context.Context, w io.Writer, id int, start time.Time, v2 bool) {
	fl, _ := w.(http.Flusher)
	var sent time.Duration // audio written
	buf := make([]byte, 0, 64<<10)
	var batch []byte // v2: the frames of the next "MP3 " record
	rev := -1
	var st radioStation
	var k int64
	var j, song int
	var off time.Duration
	var end time.Time // the block's end (zero: always on the air)
	for {
		r.mu.Lock()
		if r.rev != rev {
			rev = r.rev
			if s := r.station(id); s != nil {
				st = *s
				st.Tracks = append([]radioTrack(nil), s.Tracks...)
			} else {
				st.Tracks = nil
			}
			var ok bool
			if k, j, song, off, ok = r.place(&st, start.Add(sent)); !ok {
				r.mu.Unlock()
				return
			}
			_, end, _ = st.onAir(start.Add(sent), r.Epoch)
		}
		r.mu.Unlock()
		t := st.Tracks[song]
		if t.Module {
			err := r.streamModule(ctx, w, fl, t, off, &sent, start, end, v2)
			off = 0
			if err != nil {
				return
			}
			k, j, song = st.next(k, j)
			continue
		}
		x, err := r.index(t.File)
		f, err2 := os.Open(filepath.Join(r.fileDir(), t.File))
		if err != nil || err2 != nil {
			log.Printf("radio: %s: %v %v", t.File, err, err2)
			if f != nil {
				f.Close()
			}
			return
		}
		first := int(int64(off) * int64(x.Rate) / int64(x.SPF) / int64(time.Second))
		off = 0
		per := time.Duration(x.SPF) * time.Second / time.Duration(x.Rate)
		for f2 := first; f2 < len(x.Off); f2++ {
			if !end.IsZero() && !start.Add(sent).Before(end) {
				f.Close()
				return // off the air
			}
			for sent-r.now().Sub(start) > radioLead {
				select {
				case <-ctx.Done():
					f.Close()
					return
				case <-time.After(50 * time.Millisecond):
				}
			}
			n := int(x.Len[f2])
			if cap(buf)-len(buf) < n {
				buf = buf[:0]
			}
			b := buf[len(buf) : len(buf)+n]
			if _, err := f.ReadAt(b, x.Off[f2]); err != nil {
				break
			}
			if v2 {
				batch = append(batch, b...)
				if f2%8 == 7 || f2 == len(x.Off)-1 {
					err = radioRecord(w, "MP3 ", batch)
					batch = batch[:0]
				}
			} else {
				_, err = w.Write(b)
			}
			if err != nil {
				f.Close()
				return
			}
			sent += per
			if fl != nil && f2%8 == 0 {
				fl.Flush()
			}
			if ctx.Err() != nil {
				f.Close()
				return
			}
		}
		f.Close()
		k, j, song = st.next(k, j)
	}
}

// loop: one MP3 file from its start, again and again, radioLead ahead.
func (r *radio) loop(ctx context.Context, w io.Writer, file string) {
	data, err := os.ReadFile(file)
	if err != nil {
		return
	}
	x, err := mp3Scan(data)
	if err != nil {
		return
	}
	fl, _ := w.(http.Flusher)
	start := r.now()
	per := time.Duration(x.SPF) * time.Second / time.Duration(x.Rate)
	var sent time.Duration
	for {
		for k := range x.Off {
			for sent-r.now().Sub(start) > radioLead {
				select {
				case <-ctx.Done():
					return
				case <-time.After(50 * time.Millisecond):
				}
			}
			if _, err := w.Write(data[x.Off[k] : x.Off[k]+int64(x.Len[k])]); err != nil {
				return
			}
			sent += per
			if fl != nil && k%8 == 0 {
				fl.Flush()
			}
		}
	}
}
