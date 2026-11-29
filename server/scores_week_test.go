package main

import (
	"strings"
	"testing"
	"time"
)

// The game of the week: scores in its time rank the week (a lower one than
// the player's all-time best too), the winner goes on the news line when it
// ends, "again" starts the next week, {week} and the list follow.
func TestScoresWeek(t *testing.T) {
	dir := t.TempDir()
	s := newScores(dir)
	s.ticker = newTicker(dir)
	clock := time.Date(2026, 11, 23, 18, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return clock }
	s.ticker.now = s.now
	s.add("Kung Fu", "Alex", "", 90000) // before the week: the all-time best
	if err := s.startWeek("Contra", 7, false); err == nil {
		t.Error("a game without a description")
	}
	if err := s.startWeek("Kung Fu", 7, true); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(s.weekText(), "No scores yet") {
		t.Errorf("%q", s.weekText())
	}
	clock = clock.Add(time.Hour)
	if best, _, _ := s.add("Kung Fu", "Alex", "", 40000); best {
		t.Error("40000 is not Alex's best")
	}
	s.add("Kung Fu", "Bo", "", 52000)
	s.add("Super Mario World", "Bo", "", 99990) // another game: not the week
	if w := s.weekText(); w != "Game of the week: Kung Fu, until Mon 18:00. Leader: Bo 52000." {
		t.Errorf("%q", w)
	}
	if e := s.weekEntry(); e == nil || e.Name != "WEEK: Kung Fu" || !strings.Contains(e.Text, "1. Bo 52000  2. Alex 40000") {
		t.Errorf("%+v", e)
	}
	if tk := s.ticker.text(); !strings.Contains(tk, "Bo set a new Super Mario World record: 99990!") {
		t.Errorf("ticker %q", tk)
	}
	clock = clock.Add(7 * 24 * time.Hour) // over: Bo won; the next week runs
	if w := s.weekText(); !strings.Contains(w, "Game of the week: Kung Fu") || !strings.Contains(w, "No scores yet") {
		t.Errorf("the next week %q", w)
	}
	b := s.board()
	if len(b.Weeks) != 1 || b.Weeks[0].Name != "Bo" || b.Week == nil || !b.Week.Start.Equal(time.Date(2026, 11, 30, 18, 0, 0, 0, time.UTC)) {
		t.Errorf("%+v %+v", b.Weeks, b.Week)
	}
	if tk := s.ticker.text(); tk != "Bo won the Kung Fu week with 52000!" {
		t.Errorf("ticker %q", tk)
	}
	if !s.stopWeek() || !strings.Contains(s.weekText(), "ended without scores") {
		t.Errorf("stopped %q", s.weekText())
	}
	clock = clock.Add(4 * 24 * time.Hour)
	if s.weekText() != "No game of the week." {
		t.Errorf("%q", s.weekText())
	}
}

// The news line: newest first, three shown, a day kept, the challenge board
// and the live quiz put lines on it.
func TestTicker(t *testing.T) {
	dir := t.TempDir()
	tk := newTicker(dir)
	clock := time.Date(2026, 11, 23, 18, 0, 0, 0, time.UTC)
	tk.now = func() time.Time { return clock }
	if tk.text() != "Nothing new in town today." {
		t.Error(tk.text())
	}
	b := newBoard(dir)
	b.now, b.ticker = tk.now, tk
	games := []boardGame{{"NES", "Kung Fu.nes"}}
	b.act(boardNew+4, "Alex", games) // at 20:00
	clock = clock.Add(time.Minute)
	tk.add("One.")
	tk.add("Two.")
	if tk.text() != "Two. One. Alex challenges all to Kung Fu at 20:00." {
		t.Errorf("%q", tk.text())
	}
	tk.add("Three.")
	if tk.text() != "Three. Two. One." {
		t.Errorf("%q", tk.text())
	}
	if tk2 := newTicker(dir); len(tk2.Items) != 4 {
		t.Error("not kept")
	}
	clock = clock.Add(25 * time.Hour)
	if tk.text() != "Nothing new in town today." {
		t.Errorf("old %q", tk.text())
	}
	// the live quiz's winner, once
	p := newPolls(dir)
	p.now, p.ticker = tk.now, tk
	e, err := p.put("", "quiz", "Music", "Who?\n*A\nB\n", false)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.goLive(e.ID, 0, 5); err != nil {
		t.Fatal(err)
	}
	p.live.Players["Cy@1"] = &livePlayer{Name: "Cy", Points: 900}
	clock = clock.Add(time.Minute)
	p.liveEntry()
	p.liveEntry()
	if items := tk.recent(); len(items) != 1 || items[0].Text != "Cy won the live quiz Music with 900 points!" {
		t.Errorf("%+v", items)
	}
}
