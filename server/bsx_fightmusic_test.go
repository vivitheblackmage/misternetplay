package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"
)

// Battle music (SPEC.md 16.5, the boss fight's music and the arena's): the
// song a fight plays now (the boss's own, the event's, a rush's first
// boss's), its mark in the fight's packet, a boss of the library's own, the
// arena's in the duel's packet, and both stations on the radio's stream.
func TestFightMusic(t *testing.T) {
	dir := t.TempDir()
	a, bm := readMP3(t, "radio_a.mp3"), readMP3(t, "radio_b.mp3")
	b := newBoss(dir)
	now := time.Date(2026, 11, 29, 20, 0, 0, 0, time.UTC)
	b.now = func() time.Time { return now }
	if err := b.set("Abyssal", 300, now.Add(-time.Minute), 2, nil); err != nil {
		t.Fatal(err)
	}
	if f, mark := b.music(); f != "" || mark != 0 {
		t.Error("music without any")
	}
	if err := b.ownSave([]ownBoss{{Key: "own1", Name: "Frost Lich", Base: "classic"}}); err != nil {
		t.Fatal(err)
	}
	if b.ownMusicSet("nope", a) == nil || b.ownMusicSet("own1", []byte("not an mp3")) == nil {
		t.Error("music for no boss of the library, or not an MP3")
	}
	if err := b.ownMusicSet("own1", bm); err != nil {
		t.Fatal(err)
	}
	if b.musicFile() != "" { // the event is not that boss
		t.Error("another boss's music")
	}
	if err := b.setMusic(a); err != nil {
		t.Fatal(err)
	}
	event, own := b.musicPath(), b.ownMusicPath("own1")
	if f, mark := b.music(); f != event || mark != 1 {
		t.Errorf("the event's: %q %d", f, mark)
	}
	b.mu.Lock()
	b.Ev.Own = "own1" // (as useOwn: one of the library, with its own)
	b.mu.Unlock()
	if f, mark := b.music(); f != own || mark != 3 {
		t.Errorf("its own over the event's: %q %d", f, mark)
	}
	// a rush: the first as it came, then Frost Lich with its own, then the seraph
	b.mu.Lock()
	b.Ev.Own = ""
	b.Ev.Rush = []rushStage{{Name: "Abyssal"}, {Name: "Frost Lich", Own: "own1"}, {Name: "Seraph Vorn", Art: "seraph", Mech: "seraph"}}
	b.mu.Unlock()
	stage := func(k int) string {
		b.mu.Lock()
		b.applyStage(k)
		b.mu.Unlock()
		return b.musicFile()
	}
	if m0, m1, m2 := stage(0), stage(1), stage(2); m0 != event || m1 != own || m2 != event {
		t.Errorf("the rush's songs: %q %q %q", m0, m1, m2)
	}
	b.setMusic(nil) // none sent with it: a boss without its own plays the first one's
	b.mu.Lock()
	b.Ev.Rush[0].Own = "own1"
	b.mu.Unlock()
	if m := stage(2); m != own {
		t.Errorf("the first boss's own: %q", m)
	}
	b.mu.Lock()
	b.Ev.Rush[0].Own = ""
	b.mu.Unlock()
	if m := stage(2); m != "" {
		t.Errorf("none at all: %q", m)
	}
	// the fight's packet: the flag and the song's mark
	b.setMusic(a)
	arm := newArmory(dir)
	x := newBattle(b, arm)
	x.now = b.now
	p := x.packet("Mesen", "1")
	if len(p) != battlePacket || p[7]&4 == 0 || p[504] != 1 {
		t.Errorf("the packet: %d bytes, flags %#x, mark %d", len(p), p[7], p[504])
	}
	if err := b.ownRemove("own1"); err != nil || fileThere(own) {
		t.Errorf("its music gone with it: %v", err)
	}
	// the arena: its flag in the duel's packet
	h := newDuelHall(dir, arm)
	if q := h.packet("Mesen", "1"); q[333] != 0 {
		t.Error("the arena's music without any")
	}
	if h.setMusic([]byte("nope")) == nil {
		t.Error("not an MP3")
	}
	if err := h.setMusic(bm); err != nil {
		t.Fatal(err)
	}
	if q := h.packet("Mesen", "1"); len(q) != duelPacket || q[333] != 1 {
		t.Errorf("the arena's music: %d", q[333])
	}
	// the stream: station 255 the fight's song, 254 the arena's
	r := newRadio(dir + "/radio")
	r.music, r.arena = b.musicFile, func() string {
		if h.hasMusic() {
			return h.musicPath()
		}
		return ""
	}
	get := func(st string) *httptest.ResponseRecorder {
		ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
		defer cancel()
		w := httptest.NewRecorder()
		r.streamHandler(func(http.ResponseWriter, *http.Request) bool { return true })(w, httptest.NewRequest("GET", "/bsx/radio?st="+st, nil).WithContext(ctx))
		return w
	}
	for _, st := range []string{"255", "254"} {
		w := get(st)
		if w.Code != 200 || w.Header().Get("Content-Type") != "audio/mpeg" || w.Body.Len() < 1000 {
			t.Errorf("station %s: %d %q %d bytes", st, w.Code, w.Header().Get("Content-Type"), w.Body.Len())
		}
	}
	h.setMusic(nil)
	if w := get("254"); w.Code != 404 {
		t.Errorf("the arena silent: %d", w.Code)
	}
	if _, err := os.Stat(h.musicPath()); err == nil {
		t.Error("the arena's file stays")
	}
}
