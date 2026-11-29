package main

import (
	"bytes"
	"encoding/binary"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

// The live quiz: the times (waiting, asking, the answer, the end), the
// points (more the faster, the first answer counts, wrong gives none), the
// state each player gets on the live channel, the town's line and the admin
// page.
func TestLiveQuiz(t *testing.T) {
	p := newPolls(t.TempDir())
	clock := time.Date(2026, 11, 22, 20, 0, 0, 0, time.UTC)
	p.now = func() time.Time { return clock }
	quiz, err := p.put("", "quiz", "Kvällens quiz", "Q1?\n*Ja\nNej\n\nQ2?\nA\nB\n*C")
	if err != nil {
		t.Fatal(err)
	}
	poll, _ := p.put("", "poll", "P", "Q?\nA\nB")
	if p.goLive(poll.ID, 0, 10) == nil || p.goLive(quiz.ID, 0, 2) == nil {
		t.Error("a poll live, or 2 seconds a question")
	}
	if err := p.goLive(quiz.ID, time.Minute, 10); err != nil {
		t.Fatal(err)
	}
	packet := func(name, addr string) []byte { return p.livePacket(name, addr) }
	// waiting: 60 s left, the players who fetch the state count
	b := packet("Alex", "10.0.0.1")
	packet("Bo", "10.0.0.2")
	if string(b[:4]) != "NPLQ" || b[4] != liveLobby || b[6] != 2 || b[7] != 0 || b[8] != 1 {
		t.Fatalf("lobby % x", b[:20])
	}
	if b = packet("", "x"); b[11] != 2 {
		t.Errorf("players %d", b[11])
	}
	if e := p.liveEntry(); e == nil || e.Name != "LIVE: Kvällens quiz" || !strings.Contains(e.Text, "20:01") || e.View.Live == nil {
		t.Fatalf("entry %+v", e)
	}
	if l := p.listing(); len(l) != 3 || !strings.HasPrefix(l[0].Name, "LIVE:") {
		t.Errorf("listing %+v", l)
	}
	if _, err := p.vote(pollFirst+quiz.Slot*16, "Alex", "10.0.0.1"); err == nil {
		t.Error("an answer before the start")
	}
	// question 1: Alex right at once, Bo right after 5 s, Cy wrong
	clock = clock.Add(time.Minute)
	b = packet("Alex", "10.0.0.1")
	if b[4] != liveQuestion || b[5] != 0 || b[7] != 10 || b[8] != 10 || b[9] != 0xFF || b[10] != 2 || !bytes.HasPrefix(b[20:], []byte("Q1?")) || !bytes.HasPrefix(b[20+3*28:], []byte("Ja")) {
		t.Fatalf("question % x %q", b[:20], b[20:20+5*28])
	}
	p.vote(pollFirst+quiz.Slot*16+0, "Alex", "10.0.0.1")
	p.vote(pollFirst+quiz.Slot*16+1, "Alex", "10.0.0.1") // the first counts
	clock = clock.Add(5 * time.Second)
	p.vote(pollFirst+quiz.Slot*16+0, "Bo", "10.0.0.2")
	p.vote(pollFirst+quiz.Slot*16+1, "Cy", "10.0.0.3")
	// the answer: the right one, Alex's points and place
	clock = clock.Add(5 * time.Second)
	b = packet("Alex", "10.0.0.1")
	if b[4] != liveAnswer || b[9] != 0 || binary.LittleEndian.Uint16(b[12:]) != 1000 || b[14] != 1 || b[15] != 0 || binary.LittleEndian.Uint16(b[16:]) != 1000 {
		t.Fatalf("answer % x", b[:20])
	}
	if c := packet("Cy", "10.0.0.3"); binary.LittleEndian.Uint16(c[12:]) != 0 || c[14] != 3 || c[15] != 1 {
		t.Errorf("Cy % x", c[:20])
	}
	if !strings.HasPrefix(string(b[20+7*28:20+8*28]), "1. Alex") || !strings.HasSuffix(strings.TrimRight(string(b[20+7*28:20+8*28]), " "), "1000") ||
		!strings.HasSuffix(strings.TrimRight(string(b[20+8*28:20+9*28]), " "), "750") {
		t.Errorf("ranking %q", b[20+7*28:20+10*28])
	}
	// question 2, then the end
	clock = clock.Add(liveReveal)
	if b = packet("Bo", "10.0.0.2"); b[4] != liveQuestion || b[5] != 1 || b[10] != 3 {
		t.Errorf("question 2 % x", b[:20])
	}
	p.vote(pollFirst+quiz.Slot*16+2, "Bo", "10.0.0.2")
	clock = clock.Add(10*time.Second + liveReveal)
	b = packet("Bo", "10.0.0.2")
	if b[4] != liveEnd || binary.LittleEndian.Uint16(b[12:]) != 1750 || b[14] != 1 {
		t.Errorf("end % x", b[:20])
	}
	if e := p.liveEntry(); e == nil || !strings.Contains(e.Text, "over") {
		t.Errorf("entry after %+v", e)
	}
	clock = clock.Add(time.Hour)
	if p.liveEntry() != nil {
		t.Error("an old live quiz still in the town")
	}
	// the viewer's file and the live channel over HTTP
	parts, _ := viewerFile(viewDoc{Title: "Q", Live: &liveDoc{Title: "Q", Slot: 3}}, time.Now(), nil)
	doc := parts[0].Data[viewDocOff:]
	if doc[5] != 4 || binary.LittleEndian.Uint16(doc[8:]) != liveChannel || binary.LittleEndian.Uint16(doc[10:]) != pollFirst+3*16 {
		t.Errorf("doc % x", doc[:16])
	}
	h := bsxChannelHandler(bsxConfig{On: true, Polls: p}, func(http.ResponseWriter, *http.Request) bool { return true })
	w := httptest.NewRecorder()
	h(w, httptest.NewRequest("GET", "/bsx/ch?lci=16192&name=Alex", nil))
	if w.Code != 200 || !bytes.Contains(w.Body.Bytes(), []byte("NPLQ")) {
		t.Errorf("live channel %d", w.Code)
	}
	if !p.stopLive() || p.stopLive() {
		t.Error("stop")
	}
	if b = packet("Alex", "x"); b[4] != liveNone {
		t.Errorf("after stop %d", b[4])
	}
}

// The admin page starts and stops a live quiz and tells its state.
func TestAdminLive(t *testing.T) {
	fx := newAdminFixture(t)
	fx.a.bsx.Polls = newPolls(fx.a.bsx.Dir)
	fx.login()
	q, _ := fx.a.bsx.Polls.put("", "quiz", "Fredagsquiz", "Q?\n*A\nB")
	if ok, msg := redirectMsg(fx.form("/admin/polls/live", url.Values{"csrf": {fx.csrf}, "id": {q.ID}, "minutes": {"5"}, "seconds": {"15"}}, "")); ok == "" {
		t.Fatalf("live: %q", msg)
	}
	page := fx.do("GET", "/admin", "127.0.0.1:5000", nil, "", "").Body.String()
	if !strings.Contains(page, `id="livebox"`) || !strings.Contains(page, "Waiting to start") {
		t.Error("the page does not show the live quiz")
	}
	w := fx.do("GET", "/admin/live", "127.0.0.1:5000", nil, "", "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"On":true`) {
		t.Errorf("status %d %s", w.Code, w.Body.String())
	}
	if ok, _ := redirectMsg(fx.form("/admin/polls/stoplive", url.Values{"csrf": {fx.csrf}}, "")); ok == "" || fx.a.bsx.Polls.liveStatus().On {
		t.Error("stop")
	}
}
