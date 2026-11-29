package main

import (
	"encoding/binary"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

// The live board (the user 2026-11-29: "det vore najs om challanges laddade
// om automatiskt när nån skrev"): the board's file keeps boardShown places
// for challenges and boardMsgShown for messages and names its live channel;
// that channel ("NPBL") has the challenges and messages now, with a mark
// that changes with them, so the open board shows a new one at once.
func TestBoardLive(t *testing.T) {
	dir := t.TempDir()
	b := newBoard(dir)
	clock := time.Date(2026, 11, 29, 19, 10, 0, 0, time.UTC)
	b.now = func() time.Time { return clock }
	games := boardGames(map[string][]string{"NES": {"Kung Fu.nes"}, "SNES": {"F-Zero.sfc"}})
	if _, err := b.act(boardNew+1*8+0, "Bo", games); err != nil { // F-Zero now
		t.Fatal(err)
	}
	b.act(boardSay+1, "Cy", games)
	// the file: fixed places, the live channel
	parts, _ := viewerFile(viewDoc{Title: "Board", Board: &boardDoc{Title: "Board", Games: games, B: b}}, clock, nil)
	img := parts[0].Data
	doc, text := img[viewDocOff:], img[viewText:]
	line := func(i int) string { return strings.TrimRight(string(text[6+i*29+1:6+(i+1)*29]), " ") }
	if doc[4] != 1 || int(doc[9])-int(doc[8]) != boardShown || doc[13] != 1 || binary.LittleEndian.Uint16(doc[14:]) != boardChannel {
		t.Fatalf("doc % x", doc[:24])
	}
	n := int(binary.LittleEndian.Uint16(text[4:]))
	if n != int(doc[12])+boardMsgShown || line(int(doc[8])) != "Bo: F-Zero now, 1 in" || line(int(doc[8])+1) != "" || line(int(doc[12])) != "Cy: GG, well played!" {
		t.Errorf("%d lines, %q %q %q", n, line(int(doc[8])), line(int(doc[8])+1), line(int(doc[12])))
	}
	// the live channel
	get := func() []byte {
		w := httptest.NewRecorder()
		bsxChannelHandler(bsxConfig{On: true, Board: b}, func(http.ResponseWriter, *http.Request) bool { return true })(w,
			httptest.NewRequest("GET", "/bsx/ch?lci="+strconv.Itoa(boardChannel), nil))
		if w.Code != 200 {
			t.Fatalf("live: %d", w.Code)
		}
		_, files := bsxDecode(t, w.Body.Bytes())
		return files[0].Data
	}
	p := get()
	rec := func(i int) string { return strings.TrimRight(string(p[8+i*29+1:8+(i+1)*29]), " ") }
	msg := func(j int) string {
		o := 8 + boardShown*29 + j*28
		return strings.TrimRight(string(p[o:o+28]), " ")
	}
	if string(p[:4]) != "NPBL" || len(p) != boardLiveLen || p[6] != 1 || p[7] != 1 || p[8] != 1 || rec(0) != "Bo: F-Zero now, 1 in" || msg(0) != "Cy: GG, well played!" {
		t.Fatalf("packet % x", p[:40])
	}
	mark := binary.LittleEndian.Uint16(p[4:])
	if q := get(); binary.LittleEndian.Uint16(q[4:]) != mark {
		t.Error("the same board, another mark")
	}
	// someone writes, someone joins: the next packet has it, another mark
	b.act(boardSay+3, "Dee", games)
	b.act(boardJoin+1, "Dee", games)
	p = get()
	if p[7] != 2 || msg(0) != "Dee: Join my room!" || msg(1) != "Cy: GG, well played!" || rec(0) != "Bo: F-Zero now, 2 in" || binary.LittleEndian.Uint16(p[4:]) == mark {
		t.Errorf("after: %d messages %q %q, %q", p[7], msg(0), msg(1), rec(0))
	}
}
