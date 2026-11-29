package main

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

// The challenge board: a challenge for a game and a time, "I'm in" once per
// player, quick messages, the texts, the viewer's file, the channels over
// /bsx/vote, old ones going.
func TestBoard(t *testing.T) {
	dir := t.TempDir()
	b := newBoard(dir)
	clock := time.Date(2026, 11, 22, 19, 10, 0, 0, time.UTC)
	b.now = func() time.Time { return clock }
	games := boardGames(map[string][]string{"NES": {"Kung Fu.nes", "Contra.nes"}, "SNES": {"F-Zero.sfc"}})
	if len(games) != 3 || games[0].Name != "Contra.nes" || games[2].Core != "SNES" {
		t.Fatalf("games %+v", games)
	}
	if _, err := b.act(boardNew+1*8+4, "Alex", games); err != nil { // Kung Fu at 20:00
		t.Fatal(err)
	}
	if _, err := b.act(boardNew+1*8+4, "Alex", games); err == nil {
		t.Error("the same challenge twice")
	}
	if _, err := b.act(boardNew+9*8, "Alex", games); err == nil {
		t.Error("no such game")
	}
	b.act(boardNew+2*8+0, "Bo", games) // F-Zero now
	cs, _ := b.snapshot()
	if len(cs) != 2 || cs[0].Game != "F-Zero.sfc" || cs[1].At.Hour() != 20 {
		t.Fatalf("challenges %+v", cs)
	}
	b.act(boardJoin+cs[1].N, "Bo", games)
	b.act(boardJoin+cs[1].N, "Bo", games)
	b.act(boardSay+1, "Cy", games)
	c, m := b.texts()
	if !strings.Contains(c, "Bo: F-Zero now, 1 in.") || !strings.Contains(c, "Alex: Kung Fu 20:00, 2 in.") || m != "Cy: GG, well played!" {
		t.Errorf("texts %q %q", c, m)
	}
	// kept; the viewer's file lists them
	b2 := newBoard(dir)
	b2.now = b.now
	parts, _ := viewerFile(viewDoc{Title: "Board", Board: &boardDoc{Title: "Board", Games: games, B: b2}}, clock, nil)
	img := parts[0].Data
	doc, text := img[viewDocOff:], img[viewText:]
	line := func(i int) string { return strings.TrimRight(string(text[6+i*29+1:6+(i+1)*29]), " ") }
	if doc[5] != 5 || doc[4] != 2 || doc[6] != 3 || doc[7] != byte(len(boardTimes)) || doc[13] != 1 {
		t.Fatalf("doc % x", doc[:24])
	}
	if line(int(doc[8])) != "Bo: F-Zero now, 1 in" || line(int(doc[9])+1) != "NES   Kung Fu" || line(int(doc[10])+4) != "at 20:00" ||
		line(int(doc[11])) != "Anyone up for a game?" || line(int(doc[12])) != "Cy: GG, well played!" {
		t.Errorf("lines %q %q %q %q %q", line(int(doc[8])), line(int(doc[9])+1), line(int(doc[10])+4), line(int(doc[11])), line(int(doc[12])))
	}
	// over /bsx/vote
	p := newPolls(dir)
	p.board, p.boardGames = b2, func() []boardGame { return games }
	h := p.voteHandler(func(http.ResponseWriter, *http.Request) bool { return true })
	w := httptest.NewRecorder()
	h(w, httptest.NewRequest("POST", "/bsx/vote?ch="+strconv.Itoa(boardSay)+"&name=Dee", nil))
	if w.Code != 200 {
		t.Errorf("say: %d %s", w.Code, w.Body.String())
	}
	if _, ms := b2.snapshot(); len(ms) != 2 || ms[0].Who != "Dee" {
		t.Errorf("messages %+v", ms)
	}
	// later: the challenges go, then the messages
	clock = clock.Add(2 * time.Hour)
	if cs, _ := b2.snapshot(); len(cs) != 0 {
		t.Errorf("old challenges %+v", cs)
	}
	clock = clock.Add(24 * time.Hour)
	if _, ms := b2.snapshot(); len(ms) != 0 {
		t.Error("old messages")
	}
	if !validList("board") {
		t.Error("validList")
	}
}
