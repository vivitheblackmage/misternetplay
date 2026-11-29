package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func readMP3(t *testing.T, name string) []byte {
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// MP3 frames and tags: 44.1 kHz stereo with ID3v2, 22.05 kHz mono with
// ID3v1 (MPEG 2, 576 samples a frame), 32 kHz with no tag; garbage refused.
func TestMP3Scan(t *testing.T) {
	for _, c := range []struct {
		file          string
		rate, spf     int
		ms            int64
		title, artist string
	}{
		{"radio_a.mp3", 44100, 1152, 3000, "Sine Song", "Test Band"},
		{"radio_b.mp3", 22050, 576, 2000, "Low One", "Mono Unit"},
		{"radio_c.mp3", 32000, 1152, 2000, "", ""}, // lame made 32 kHz of the 48 kHz at 96 kbit/s
	} {
		b := readMP3(t, c.file)
		x, err := mp3Scan(b)
		if err != nil {
			t.Fatalf("%s: %v", c.file, err)
		}
		if x.Rate != c.rate || x.SPF != c.spf || x.ms() < c.ms || x.ms() > c.ms+120 {
			t.Errorf("%s: %d Hz, %d a frame, %d ms", c.file, x.Rate, x.SPF, x.ms())
		}
		for k := range x.Off {
			if n, _, _, _ := mp3Header(b[x.Off[k]:]); n != int(x.Len[k]) {
				t.Fatalf("%s: frame %d", c.file, k)
			}
		}
		if ti, ar := mp3Tags(b); ti != c.title || ar != c.artist {
			t.Errorf("%s: %q %q", c.file, ti, ar)
		}
	}
	if _, err := mp3Scan(bytes.Repeat([]byte("not an mp3 "), 1000)); err == nil {
		t.Error("garbage")
	}
	// an ID3v2.3 frame in UTF-16 with a byte order mark
	tag := []byte("ID3\x03\x00\x00\x00\x00\x00\x17TIT2\x00\x00\x00\x0d\x00\x00\x01\xff\xfeH\x00\xe5\x00j\x00!\x00\x00\x00")
	if ti, _ := mp3Tags(tag); ti != "Håj!" {
		t.Errorf("UTF-16 %q", ti)
	}
}

type syncBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuf) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuf) bytes() []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]byte(nil), s.b.Bytes()...)
}

// The radio: stations, songs on one clock, what plays (the packet and
// {radio}), the stream from now (the right frame, on to the next song,
// radioLead ahead), the list and the admin actions.
func TestRadio(t *testing.T) {
	dir := t.TempDir()
	r := newRadio(dir)
	clock := r.Epoch.Add(1500 * time.Millisecond)
	r.now = func() time.Time { return clock }
	if r.text() != "The radio is off." {
		t.Error(r.text())
	}
	id, err := r.addStation("Netplay FM")
	if err != nil || id != 1 {
		t.Fatal(id, err)
	}
	a, b := readMP3(t, "radio_a.mp3"), readMP3(t, "radio_b.mp3")
	if _, err := r.upload(1, a, "a.mp3"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.upload(1, b, "b.mp3"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.upload(1, []byte("nope"), "x.mp3"); err == nil {
		t.Error("garbage added")
	}
	r.addStation("Empty")
	if r.text() != "On the radio: Sine Song by Test Band (Netplay FM)." {
		t.Errorf("%q", r.text())
	}
	ns := r.nowPlaying()
	if len(ns) != 2 || !ns[0].On || ns[0].Elapsed != 1500*time.Millisecond || ns[0].Next != "Low One" || ns[1].On {
		t.Fatalf("%+v", ns)
	}
	p := r.packet()
	if string(p[:4]) != "NPRA" || p[4] != 2 || p[16] != 1 || p[17] != 1 || binary.LittleEndian.Uint16(p[20:]) != 1 || binary.LittleEndian.Uint16(p[22:]) != 3 ||
		strings.TrimSpace(string(p[24:48])) != "Netplay FM" || strings.TrimSpace(string(p[48:76])) != "Sine Song" || strings.TrimSpace(string(p[104:132])) != "Low One" || p[16+128] != 2 || p[16+129] != 0 {
		t.Errorf("packet % x", p[:40])
	}
	// kept
	r2 := newRadio(dir)
	if len(r2.Stations) != 2 || len(r2.Stations[0].Tracks) != 2 || r2.Stations[0].Tracks[1].Artist != "Mono Unit" {
		t.Fatalf("%+v", r2.Stations)
	}
	// round and round: 3.03 + 2.04 s or so
	total := r.Stations[0].Tracks[0].Ms + r.Stations[0].Tracks[1].Ms
	clock = r.Epoch.Add(time.Duration(10*total+r.Stations[0].Tracks[0].Ms+500) * time.Millisecond)
	if ns := r.nowPlaying(); ns[0].Title != "Low One" || ns[0].Elapsed != 500*time.Millisecond {
		t.Errorf("later %+v", ns[0])
	}
	// the stream at 1.5 s: frame 57 of a, then b
	clock = r.Epoch.Add(1500 * time.Millisecond)
	xa, _ := mp3Scan(a)
	xb, _ := mp3Scan(b)
	var out syncBuf
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan bool)
	go func() { r.stream(ctx, &out, 1); done <- true }()
	time.Sleep(300 * time.Millisecond)
	got := out.bytes()
	cancel()
	<-done
	k := int(1500 * 44100 / 1152 / 1000)
	if !bytes.HasPrefix(got, a[xa.Off[k]:xa.Off[k]+int64(xa.Len[k])]) {
		t.Fatal("not from the frame playing now")
	}
	restA := int(xa.Off[len(xa.Off)-1]+int64(xa.Len[len(xa.Off)-1])) - int(xa.Off[k])
	if !bytes.HasPrefix(got[restA:], b[xb.Off[0]:xb.Off[0]+int64(xb.Len[0])]) {
		t.Fatal("not on to the next song")
	}
	sent := time.Duration(len(xa.Off)-k)*1152*time.Second/44100 + time.Duration(0)
	var nb int
	for nb = 0; nb < len(xb.Off) && restA+int(xb.Off[nb]-xb.Off[0]) < len(got); nb++ {
	}
	sent += time.Duration(nb) * 576 * time.Second / 22050
	if sent < radioLead || sent > radioLead+200*time.Millisecond {
		t.Errorf("%v ahead", sent)
	}
	// the handler: no such station, an empty one
	h := r.streamHandler(func(http.ResponseWriter, *http.Request) bool { return true })
	w := httptest.NewRecorder()
	h(w, httptest.NewRequest("GET", "/bsx/radio?st=2", nil))
	if w.Code != 404 {
		t.Errorf("empty station: %d", w.Code)
	}
	// the list: one "Radio", the radio's own program (from 0, its header
	// with the title at $7FB0); the plain page when the admin says so
	l := r.entry()
	if len(l) != 1 || !l[0].View.Player || l[0].Name != "Radio" {
		t.Fatalf("%+v", l)
	}
	pp, size := viewerFile(*l[0].View, clock, nil)
	if size != 0x8000 || len(pp) != 2 || pp[0].Off != 0 || len(pp[0].Data) < viewMinFirst || pp[1].Off != viewHeader ||
		!bytes.Equal(pp[0].Data[:16], bsxPlayer[:16]) || !strings.HasPrefix(string(pp[1].Data[0x10:0x20]), "Radio") {
		t.Errorf("the player's file: %d bytes, %d parts", size, len(pp))
	}
	r.Look = "plain"
	l = r.entry()
	r.Look = ""
	parts, _ := viewerFile(*l[0].View, clock, nil)
	img := parts[0].Data
	if string(img[viewDocOff:viewDocOff+4]) != "NPD3" || img[viewDocOff+5] != 6 || string(img[viewText:viewText+4]) != "NPTV" {
		t.Error("radio file")
	}
	// admin actions
	if err := r.trackAction(1, 1, "up"); err != nil || r.Stations[0].Tracks[0].Title != "Low One" {
		t.Error("up")
	}
	r.trackAction(1, 0, "remove")
	if len(r.Stations[0].Tracks) != 1 {
		t.Error("remove")
	}
	files, _ := os.ReadDir(r.fileDir())
	if len(files) != 2 || len(r.Library) != 2 {
		t.Errorf("the library keeps both: %d files, %d songs", len(files), len(r.Library))
	}
	if r.renameStation(1, "Retro FM") != nil || r.removeStation(2) != nil || len(r.Stations) != 1 || !validList("radio") {
		t.Error("stations")
	}
}

// The playlist: unticked songs skipped, shuffle the same everywhere and new
// each round, the library (add from it, edit, delete), the stream following
// a change at the next song.
func TestRadioPlaylist(t *testing.T) {
	dir := t.TempDir()
	r := newRadio(dir)
	clock := r.Epoch
	r.now = func() time.Time { return clock }
	r.addStation("Netplay FM")
	a, b, c := readMP3(t, "radio_a.mp3"), readMP3(t, "radio_b.mp3"), readMP3(t, "radio_c.mp3")
	r.upload(1, a, "a.mp3")
	r.upload(1, b, "b.mp3")
	tc, _ := r.upload(0, c, "c.mp3") // the library only
	if len(r.Library) != 3 || len(r.Stations[0].Tracks) != 2 {
		t.Fatalf("%d %d", len(r.Library), len(r.Stations[0].Tracks))
	}
	if err := r.addFromLibrary(1, tc.File); err != nil || len(r.Stations[0].Tracks) != 3 {
		t.Fatal("add from the library", err)
	}
	st := r.Stations[0]
	// unticked: never plays
	r.trackAction(1, 1, "off")
	for ms := int64(0); ms < 3*st.roundMs(); ms += 250 {
		if i, _, _ := r.at(st, r.Epoch.Add(time.Duration(ms)*time.Millisecond)); i == 1 {
			t.Fatal("an unticked song played")
		}
	}
	if st.roundMs() != st.Tracks[0].Ms+st.Tracks[2].Ms {
		t.Error("the round counts unticked songs")
	}
	r.trackAction(1, 0, "allon")
	// shuffle: a permutation, the same twice, not the same every round
	r.trackAction(1, 0, "shuffle")
	seen := map[string]bool{}
	for k := int64(0); k < 12; k++ {
		o := st.order(k)
		if len(o) != 3 {
			t.Fatal(o)
		}
		if o2 := st.order(k); o2[0] != o[0] || o2[2] != o[2] {
			t.Fatal("not the same twice")
		}
		seen[fmt.Sprint(o)] = true
	}
	if len(seen) < 3 {
		t.Errorf("shuffle hardly shuffles: %v", seen)
	}
	r.trackAction(1, 0, "inorder")
	// edit and delete in the library
	if err := r.libraryEdit(tc.File, "Third", "Someone"); err != nil || st.Tracks[2].Title != "Third" || r.Library[2].Artist != "Someone" {
		t.Error("edit", err)
	}
	if err := r.libraryDelete(tc.File); err != nil || len(st.Tracks) != 2 || len(r.Library) != 2 {
		t.Error("delete", err)
	}
	if _, err := os.Stat(filepath.Join(r.fileDir(), tc.File)); err == nil {
		t.Error("the file stayed")
	}
	// the stream follows a change: a unticked after it started plays to its
	// end, then b (a again would have followed b otherwise)
	xa, _ := mp3Scan(a)
	xb, _ := mp3Scan(b)
	var out syncBuf
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan bool)
	go func() { r.stream(ctx, &out, 1); done <- true }()
	time.Sleep(100 * time.Millisecond)
	r.trackAction(1, 1, "off") // b off: after a comes a again
	clock = clock.Add(10 * time.Second)
	time.Sleep(300 * time.Millisecond)
	got := out.bytes()
	cancel()
	<-done
	endA := int(xa.Off[len(xa.Off)-1] + int64(xa.Len[len(xa.Off)-1]) - xa.Off[0])
	if len(got) < endA+int(xa.Len[0]) || !bytes.Equal(got[endA:endA+int(xa.Len[0])], a[xa.Off[0]:xa.Off[0]+int64(xa.Len[0])]) {
		t.Errorf("after a: not a again (%d bytes)", len(got))
	}
	_ = xb
	// the packet's next song follows the ticks too
	if ns := r.nowPlaying(); ns[0].Next != ns[0].Title {
		t.Errorf("next with one song on: %+v", ns[0])
	}
}

// Times on the air: on and off at a block's edges, a block past midnight,
// when it is back, each block from the first song, the packet and {radio}
// off the air, a stream ending with its block, no stream off the air.
func TestRadioHours(t *testing.T) {
	dir := t.TempDir()
	r := newRadio(dir)
	mon := time.Date(2026, 11, 23, 0, 0, 0, 0, time.Local) // a Monday
	clock := mon
	r.now = func() time.Time { return clock }
	r.addStation("Evening FM")
	a, b := readMP3(t, "radio_a.mp3"), readMP3(t, "radio_b.mp3")
	r.upload(1, a, "a.mp3")
	r.upload(1, b, "b.mp3")
	if err := r.setHours(1, []radioBlock{{0, 60, 120}}); err == nil {
		t.Error("a time with no days")
	}
	if err := r.setHours(1, []radioBlock{{0x1F, 18 * 60, 23 * 60}, {1 << 5, 22 * 60, 2 * 60}}); err != nil {
		t.Fatal(err)
	}
	st := r.Stations[0]
	at := func(day, h, m, s int) time.Time {
		return mon.AddDate(0, 0, day).Add(time.Duration(h)*time.Hour + time.Duration(m)*time.Minute + time.Duration(s)*time.Second)
	}
	for _, c := range []struct {
		t  time.Time
		on bool
	}{
		{at(0, 17, 59, 59), false}, {at(0, 18, 0, 0), true}, {at(0, 22, 59, 59), true}, {at(0, 23, 0, 0), false},
		{at(5, 21, 59, 0), false}, {at(5, 23, 30, 0), true}, {at(6, 1, 30, 0), true}, {at(6, 2, 0, 0), false}, {at(6, 18, 30, 0), false},
	} {
		if _, _, on := st.onAir(c.t, r.Epoch); on != c.on {
			t.Errorf("%v: on %v", c.t, on)
		}
	}
	if back := st.nextOn(at(0, 23, 0, 0)); !back.Equal(at(1, 18, 0, 0)) {
		t.Errorf("back %v", back)
	}
	// each block from the first song
	if i, off, ok := r.at(st, at(2, 18, 0, 1)); !ok || i != 0 || off != time.Second {
		t.Errorf("Wednesday 18:00:01: %d %v %v", i, off, ok)
	}
	// off the air: the packet, {radio}
	clock = at(0, 23, 30, 0)
	p := r.packet()
	if p[17] != 2 || strings.TrimSpace(string(p[48:76])) != "OFF AIR" || strings.TrimSpace(string(p[76:104])) != "Back Tue 18:00." {
		t.Errorf("packet %d %q %q", p[17], p[48:76], p[76:104])
	}
	if r.text() != "The radio is off the air until Tue 18:00." {
		t.Errorf("%q", r.text())
	}
	h := r.streamHandler(func(http.ResponseWriter, *http.Request) bool { return true })
	w := httptest.NewRecorder()
	h(w, httptest.NewRequest("GET", "/bsx/radio?st=1", nil))
	if w.Code != 404 {
		t.Errorf("off the air: %d", w.Code)
	}
	// a stream two seconds before the end stops with it
	clock = at(0, 22, 59, 58)
	var out syncBuf
	done := make(chan bool)
	go func() { r.stream(context.Background(), &out, 1); done <- true }()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("the stream went on past the end")
	}
	xa, _ := mp3Scan(a)
	xb, _ := mp3Scan(b)
	// two seconds of whatever plays then (within a frame or two)
	if n := len(out.bytes()); n < 2*16000/2 || n > 3*16000 {
		t.Errorf("%d bytes for 2 s", n)
	}
	_, _ = xa, xb
	// always again
	if r.setHours(1, nil) != nil || len(st.Hours) != 0 {
		t.Error("always")
	}
	if _, _, on := st.onAir(at(0, 23, 30, 0), r.Epoch); !on {
		t.Error("not always on")
	}
}

// The radio's playlist channel ($3F44 + the station's place): the round's
// songs in their order where the MiSTers hear them (radioLead behind), the
// one playing, the round's length; shuffled the same as the stream; none for
// a station that is not there. And the town's one entry: the program, or the
// plain page when the admin says so.
func TestRadioPlaylistChannel(t *testing.T) {
	dir := t.TempDir()
	r := newRadio(dir)
	t0 := time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC)
	r.Epoch = t0
	r.now = func() time.Time { return t0.Add(radioLead + 65*time.Second) } // heard: 65 s in
	r.Stations = []*radioStation{{ID: 3, Name: "Mixed", Tracks: []radioTrack{
		{File: "a.mp3", Title: "First", Artist: "One", Ms: 60000},
		{File: "b.mp3", Title: "Second", Ms: 30000},
		{File: "c.mp3", Title: "Third", Artist: "Three", Ms: 90000, Off: true},
		{File: "d.mp3", Title: "A very long title that goes on and on", Artist: "Somebody", Ms: 45000},
	}}}
	p := r.playlist(0)
	if p == nil || string(p[:4]) != "NPRL" || p[4] != 3 || p[5] != 3 || p[6] != 1 || p[7] != 0 {
		t.Fatalf("head: % x", p[:16])
	}
	if binary.LittleEndian.Uint16(p[8:]) != 3 || binary.LittleEndian.Uint16(p[10:]) != 0 || p[12] != 0 || p[13] != 2 || p[14] != 15 {
		t.Errorf("counts and the round's length: % x", p[8:16])
	}
	song := func(i int) (string, uint16) {
		e := p[16+i*radioListSize:]
		return strings.TrimRight(string(e[:36]), " "), binary.LittleEndian.Uint16(e[36:])
	}
	if s, l := song(0); s != "First - One" || l != 60 {
		t.Errorf("song 1: %q %d", s, l)
	}
	if s, l := song(1); s != "Second" || l != 30 {
		t.Errorf("song 2 (no artist): %q %d", s, l)
	}
	if s, _ := song(2); len(s) != 36 || !strings.HasPrefix(s, "A very long title") {
		t.Errorf("song 3 cut at 36: %q", s)
	}
	if len(p) != 16+3*radioListSize || r.playlist(1) != nil || r.playlist(-1) != nil {
		t.Errorf("size %d; another place", len(p))
	}
	// shuffled: the order the stream plays, the flag
	r.Stations[0].Shuffle = true
	p = r.playlist(0)
	k, j, i, _, _ := r.place(r.Stations[0], r.now().Add(-radioLead))
	o := r.Stations[0].order(k)
	if p[7]&1 == 0 || int(p[6]) != j || o[j] != i {
		t.Errorf("shuffled: flags %d, playing %d (place %d)", p[7], p[6], j)
	}
	for n, idx := range o {
		want := r.Stations[0].Tracks[idx].Title
		if len(want) > 36 {
			want = want[:36]
		}
		if s, _ := song(n); !strings.HasPrefix(s, want) {
			t.Errorf("shuffled song %d: %q, want %q", n, s, want)
		}
	}
	// the town's entry: one, the program; plain when set
	r.Stations[0].Shuffle = false
	if l := r.entry(); len(l) != 1 || l[0].Name != "Radio" || l[0].View == nil || !l[0].View.Player {
		t.Errorf("the entry: %+v", l)
	}
	if err := r.setLook("plain"); err != nil {
		t.Fatal(err)
	}
	if l := r.entry(); len(l) != 1 || l[0].View == nil || !l[0].View.Radio || l[0].View.Player {
		t.Errorf("the plain entry: %+v", l)
	}
	if r.setLook("fancy") == nil {
		t.Error("an unknown look was taken")
	}
	raw, _ := os.ReadFile(filepath.Join(dir, "radio.json"))
	if !strings.Contains(string(raw), `"look": "plain"`) {
		t.Errorf("not saved: %s", raw)
	}
	r.setLook("player")
	raw, _ = os.ReadFile(filepath.Join(dir, "radio.json"))
	if strings.Contains(string(raw), `"look"`) {
		t.Errorf("the default is saved as nothing: %s", raw)
	}
}

// The radio's program stays under bsxProgramMax: the BIOS does not start a
// longer download (tried in Mesen).
func TestRadioProgramSize(t *testing.T) {
	end := viewHeader
	for end > 0 && bsxPlayer[end-1] == 0 {
		end--
	}
	if end > bsxProgramMax {
		t.Errorf("the radio's program is %d bytes, the BIOS starts at most %d", end, bsxProgramMax)
	}
}

// The admin page's clock on each station (GET /admin/radio/now): what plays,
// how far into it and its length, so the page counts on by itself and asks
// again at a song's end (the time on the page stood still where the page was
// made).
func TestAdminRadioNow(t *testing.T) {
	fx := newAdminFixture(t)
	r := newRadio(filepath.Join(fx.a.bsx.Dir, "radio"))
	var mu sync.Mutex
	clock := r.Epoch
	r.now = func() time.Time { mu.Lock(); defer mu.Unlock(); return clock }
	fx.a.bsx.Radio = r
	r.addStation("Netplay FM")
	r.addStation("Quiet")
	ta, _ := r.upload(1, readMP3(t, "radio_a.mp3"), "a.mp3")
	tb, _ := r.upload(1, readMP3(t, "radio_b.mp3"), "b.mp3")
	fx.login()
	get := func() []radioNowState {
		w := fx.do("GET", "/admin/radio/now", "127.0.0.1:5000", nil, "", "")
		var s []radioNowState
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &s) != nil {
			t.Fatalf("status %d %s", w.Code, w.Body.String())
		}
		return s
	}
	mu.Lock()
	clock = r.Epoch.Add(1500 * time.Millisecond)
	mu.Unlock()
	s := get()
	if len(s) != 2 || s[0].ID != 1 || !s[0].On || s[0].Now != ta.Title+" - "+ta.Artist || s[0].Song != 0 || s[0].Ms != 1500 || s[0].Len != ta.Ms {
		t.Errorf("station 1: %+v", s)
	}
	if s[1].ID != 2 || s[1].On {
		t.Errorf("station 2 (no songs): %+v", s[1])
	}
	mu.Lock()
	clock = r.Epoch.Add(time.Duration(ta.Ms+250) * time.Millisecond)
	mu.Unlock()
	if s = get(); s[0].Song != 1 || s[0].Now != tb.Title+" - "+tb.Artist || s[0].Ms != 250 || s[0].Len != tb.Ms {
		t.Errorf("the next song: %+v", s[0])
	}
	// the page: each station's line and bar for the script, a quiet station's
	// hidden (not data-on...: html/template takes those for event handlers)
	page := fx.do("GET", "/admin", "127.0.0.1:5000", nil, "", "").Body.String()
	if !strings.Contains(page, `<a href="#radio/library" data-tab="library" role="tab">Library<span class="n">2</span></a>`) || !strings.Contains(page, `<div class="tabpanel" data-tab="library">`) {
		t.Error("the radio's library has no tab of its own")
	}
	if !strings.Contains(page, "[hidden]{display:none!important}") {
		t.Error("the page's hidden lines would show (a display rule wins over hidden)")
	}
	for _, want := range []string{`data-airline="1"`, `data-airbar="1"`, `data-airline="2" hidden`, `class="playlist" data-st="1"`, `"/admin/radio/now"`} {
		if !strings.Contains(page, want) {
			t.Errorf("the page has no %s", want)
		}
	}
}
