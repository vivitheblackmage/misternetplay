package main

import (
	"encoding/binary"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Polls and quizzes: the admin page's text, votes (one per player, a new one
// replaces it), a quiz's best score, the results, the viewer's file, the
// vote over HTTP, the list in the town and the admin page.
func TestPolls(t *testing.T) {
	dir := t.TempDir()
	p := newPolls(dir)
	clock := time.Date(2026, 11, 22, 12, 0, 0, 0, time.UTC)
	p.now = func() time.Time { clock = clock.Add(2 * time.Second); return clock }
	for _, bad := range []struct{ kind, text string }{
		{"poll", "Only a question"},
		{"poll", "Q\nA\nB\nC\nD\nE"},
		{"poll", "Q1\nA\nB\n\nQ2\nA\nB"},
		{"quiz", "Q\nA\nB"},
		{"quiz", "Q\n*A\n*B"},
		{"poll", "Q\n" + strings.Repeat("x", 27) + "\nB"},
		{"vote", "Q\nA\nB"},
	} {
		if _, err := p.put("", bad.kind, "T", bad.text); err == nil {
			t.Errorf("accepted %s %q", bad.kind, bad.text)
		}
	}
	poll, err := p.put("", "poll", "Best game", "Which game on Friday?\nSuper Mario Kart\nF-Zero\nBomberman")
	if err != nil {
		t.Fatal(err)
	}
	quiz, err := p.put("", "quiz", "SNES quiz", "When did the SNES come out in Japan?\n*1990\n1991\n\nWhat is Mode 7?\n1990\n*A graphics mode\nA sound chip")
	if err != nil {
		t.Fatal(err)
	}
	if poll.Slot != 0 || quiz.Slot != 1 || quiz.Questions[1].Correct != 1 || len(quiz.Questions[1].Answers) != 3 {
		t.Fatalf("%+v %+v", poll, quiz)
	}
	// votes: the latest per player; others
	for _, v := range []struct {
		ch   int
		name string
	}{{pollFirst + 1, "Alex"}, {pollFirst + 0, "Alex"}, {pollFirst + 1, "Bo"}, {pollFirst + 1, "Cy"}} {
		if _, err := p.vote(v.ch, v.name, "10.0.0.1"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := p.vote(pollFirst+3, "Alex", "10.0.0.1"); err == nil {
		t.Error("a fourth answer to three")
	}
	if _, err := p.vote(pollFirst+5*16, "Alex", "10.0.0.1"); err == nil {
		t.Error("a slot with no poll")
	}
	// the quiz: the best score stays
	p.vote(pollFirst+16+1, "Alex", "10.0.0.1")
	p.vote(pollFirst+16+2, "Bo", "10.0.0.2")
	p.vote(pollFirst+16+0, "Bo", "10.0.0.2")
	if _, err := p.vote(pollFirst+16+3, "Bo", "10.0.0.2"); err == nil {
		t.Error("a score above the questions")
	}
	all := newPolls(dir).all() // kept on disk
	var pv, qv pollView
	for _, v := range all {
		if v.Kind == "poll" {
			pv = v
		} else {
			qv = v
		}
	}
	if pv.Total != 3 || pv.Counts[0] != 1 || pv.Counts[1] != 2 || pv.Pct[1] != 67 {
		t.Errorf("poll results %+v %+v %d", pv.Counts, pv.Pct, pv.Total)
	}
	if len(qv.Top) != 2 || qv.Top[0].Name != "Bo" || qv.Top[0].Score != 2 || qv.Top[1].Score != 1 {
		t.Errorf("quiz top %+v", qv.Top)
	}
	// the viewer's file: the document's questions, answers and shares
	parts, size := viewerFile(viewDoc{Title: pv.Title, Poll: &pv}, time.Now(), nil)
	img := parts[0].Data
	doc := img[viewDocOff:]
	text := img[viewText:]
	line := func(i int) string { return strings.TrimRight(string(text[6+i*29+1:6+(i+1)*29]), " ") }
	if size != 0x8000 || string(doc[:4]) != "NPD3" || doc[4] != 1 || doc[5] != 2 || binary.LittleEndian.Uint16(doc[8:]) != pollFirst {
		t.Fatalf("doc % x", doc[:16])
	}
	r := doc[16:]
	if line(int(r[0])) != "Which game on Friday?" || r[2] != 1 || r[3] != 3 || line(int(r[4])) != "Super Mario Kart" || line(int(r[8])) != "Bomberman" || r[13] != 33 || r[14] != 67 {
		t.Errorf("record % x", r[:20])
	}
	if x := int(binary.LittleEndian.Uint16(doc[10:])); line(x) != "3 votes so far." || doc[12] != 1 {
		t.Errorf("votes line %q", line(x))
	}
	parts, _ = viewerFile(viewDoc{Title: qv.Title, Poll: &qv}, time.Now(), nil)
	img = parts[0].Data
	doc, text = img[viewDocOff:], img[viewText:]
	if doc[4] != 2 || doc[5] != 3 || binary.LittleEndian.Uint16(doc[8:]) != pollFirst+16 || doc[16+20+12] != 1 || doc[12] != 2 {
		t.Errorf("quiz doc % x", doc[:56])
	}
	if x := int(binary.LittleEndian.Uint16(doc[10:])); !strings.HasPrefix(line(x), "1. Bo") || !strings.HasSuffix(line(x), "2/2") {
		t.Errorf("top line %q", line(x))
	}
	// over HTTP (at most one vote a second from an address)
	p.now = func() time.Time { return clock }
	h := p.voteHandler(func(http.ResponseWriter, *http.Request) bool { return true })
	w := httptest.NewRecorder()
	h(w, httptest.NewRequest("POST", "/bsx/vote?ch="+itoa(pollFirst+2)+"&name=Dee", nil))
	if w.Code != 200 {
		t.Errorf("vote: %d %s", w.Code, w.Body.String())
	}
	w = httptest.NewRecorder()
	h(w, httptest.NewRequest("POST", "/bsx/vote?ch="+itoa(pollFirst+2)+"&name=Dee", nil))
	if w.Code != http.StatusTooManyRequests {
		t.Errorf("a second vote at once: %d", w.Code)
	}
	if w := httptest.NewRecorder(); true {
		h(w, httptest.NewRequest("GET", "/bsx/vote?ch=1", nil))
		if w.Code != http.StatusMethodNotAllowed {
			t.Errorf("GET: %d", w.Code)
		}
	}
	// in the town
	if !validList("polls") {
		t.Error("validList")
	}
	d := townDoc{Source: "town", Buildings: []townBuilding{{Building: 1, Name: "Votes", List: "polls"}}}
	town := d.expand(bsxConfig{Polls: p}.fill())
	if f := town.Folders[0].Files; len(f) != 2 || f[0].Name != "SNES quiz" || f[0].Dest != 1 || f[1].Name != "Best game" {
		t.Errorf("town %+v", f)
	}
	// changed questions start the votes again; the same keep them
	if e, _ := p.put(poll.ID, "poll", "Best game!", "Which game on Friday?\nSuper Mario Kart\nF-Zero\nBomberman"); len(e.Votes) == 0 {
		t.Error("a new title lost the votes")
	}
	if e, _ := p.put(poll.ID, "poll", "Best game", "Which game?\nA\nB"); len(e.Votes) != 0 {
		t.Error("new questions kept the votes")
	}
	if !p.remove(quiz.ID) || p.remove(quiz.ID) {
		t.Error("remove")
	}
}

func itoa(n int) string { return strconv.Itoa(n) }

// The admin page: a quiz is added with the form and listed with its players.
func TestAdminPolls(t *testing.T) {
	fx := newAdminFixture(t)
	fx.a.bsx.Polls = newPolls(fx.a.bsx.Dir)
	fx.login()
	w := fx.form("/admin/polls/save", url.Values{"csrf": {fx.csrf}, "kind": {"quiz"}, "title": {"Kvällens quiz"}, "questions": {"Q1?\n*Ja\nNej\n\nQ2?\nJa\n*Nej"}}, "")
	if ok, msg := redirectMsg(w); ok == "" {
		t.Fatalf("save: %q", msg)
	}
	page := fx.do("GET", "/admin", "127.0.0.1:5000", nil, "", "").Body.String()
	if !strings.Contains(page, `id="polls"`) || !strings.Contains(page, "Kvällens quiz") || !strings.Contains(page, "Polls and quizzes") {
		t.Error("the page does not show the quiz")
	}
	id := fx.a.bsx.Polls.all()[0].ID
	if ok, _ := redirectMsg(fx.form("/admin/polls/remove", url.Values{"csrf": {fx.csrf}, "id": {id}}, "")); ok == "" || len(fx.a.bsx.Polls.all()) != 0 {
		t.Error("remove")
	}
}

// Drafts: kept but not in the town; published again they are the newest.
func TestDrafts(t *testing.T) {
	dir := t.TempDir()
	a := newArticles(dir)
	pub, _ := a.put(articleInput{Title: "Out", Text: "x", Category: "C"})
	draft, _ := a.put(articleInput{Title: "Draft", Text: "y", Category: "C", Draft: true})
	if !draft.Draft || pub.Draft || len(a.listing("")) != 1 || len(a.magazine("C", time.Now())) != 1 {
		t.Fatalf("draft in the town: %+v", a.listing(""))
	}
	if !a.setDraft(pub.ID, true) || len(a.listing("")) != 0 {
		t.Error("unpublish")
	}
	if !a.setDraft(draft.ID, false) || len(a.listing("")) != 1 || a.listing("")[0].Name != "Draft" {
		t.Error("publish")
	}
	if !newArticles(dir).all()[1].Draft {
		t.Error("not kept")
	}
	p := newPolls(dir)
	q, _ := p.put("", "quiz", "Q", "Q?\n*A\nB", true)
	if !q.Draft || len(p.listing()) != 0 {
		t.Error("a draft poll in the town")
	}
	if err := p.goLive(q.ID, 0, 10); err != nil || p.liveEntry() == nil {
		t.Errorf("a draft quiz cannot go live: %v", err)
	}
	p.stopLive()
	if !p.setDraft(q.ID, false) || len(p.listing()) != 1 {
		t.Error("publish poll")
	}
}
