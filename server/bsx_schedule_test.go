package main

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// The broadcast's schedule (SPEC.md 16.5, the schedule): on now, always on,
// then the week from today day by day in the broadcast's zone, as a page; the
// list "schedule" and the first line of "programs".
func TestSchedule(t *testing.T) {
	defer setBroadcastZone("")
	setBroadcastZone("Europe/Stockholm")
	zone := broadcastZone()
	now := time.Date(2026, 11, 26, 22, 30, 0, 0, zone) // a Thursday
	items := []schedItem{
		{"Dr. Mario BS", []radioBlock{{1 << 3, 22 * 60, 23 * 60}}},           // Thursdays
		{"Radio: Night FM", []radioBlock{{1<<0 | 1<<4, 19*60 + 22, 2 * 60}}}, // Mondays and Fridays, past midnight
		{"BS Zelda 1", nil}, // always
		{"Radio: Morning", []radioBlock{{1 << 5, 8 * 60, 9 * 60}, {1 << 5, 7 * 60, 7*60 + 30}}}, // Saturday, two
	}
	d := scheduleDoc(items, nil, now)
	body := d.Body
	for _, want := range []string{
		"\x01On now\n\x02until 23:00\tProgram\tDr. Mario BS\n\x02always\tProgram\tBS Zelda 1\n",
		"\x01Today, Thursday 26 Nov\n\x0222:00-23:00\tProgram\tDr. Mario BS",
		"\x01Tomorrow, Friday 27 Nov\n\x0219:22-02:00\tRadio\tNight FM",
		"Saturday 28 Nov\n\x0207:00-07:30\tRadio\tMorning\n\x0208:00-09:00\tRadio\tMorning",
		"Monday 30 Nov\n\x0219:22-02:00\tRadio\tNight FM",
		"An end before the start runs past midnight.",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("no %q in:\n%s", want, body)
		}
	}
	if strings.Contains(body, "Thursday 3 Dec") || !strings.Contains(d.Head, "Europe/Stockholm") || d.Title != "Schedule" {
		t.Errorf("a week from today, the zone in the head: %q %q", d.Title, d.Head)
	}
	if e := scheduleDoc(nil, nil, now); !strings.Contains(e.Body, "Nothing") {
		t.Errorf("an empty schedule: %q", e.Body)
	}
	if !validList("schedule") {
		t.Error("the list schedule")
	}
	// the programs' and the stations' items, the list and the programs' first line
	dir := t.TempDir()
	ps := newPrograms(dir)
	ps.now = func() time.Time { return now }
	putFile(t, dir+"/programs/Dr Mario/Dr Mario.bs", []byte("a .bs game"))
	ps.setMeta("Dr Mario", programMeta{Title: "Dr. Mario BS", Hours: []radioBlock{{1 << 3, 22 * 60, 23 * 60}}})
	r := newRadio(dir + "/radio")
	r.addStation("Night FM")
	r.Stations[0].Hours = []radioBlock{{1 << 0, 19 * 60, 20 * 60}}
	c := bsxConfig{On: true, Dir: dir, Programs: ps, Radio: r, Rooms: func() []roomInfo { return nil },
		Games: func() map[string][]string { return nil }, Town: newTownVisits()}
	l := c.fill().List("schedule")
	if len(l) != 1 || l[0].View == nil || !strings.Contains(l[0].View.Body, "22:00-23:00\tProgram\tDr. Mario BS") || !strings.Contains(l[0].View.Body, "Radio\tNight FM") {
		t.Errorf("the list schedule: %+v", l)
	}
	if p := c.fill().List("programs"); len(p) < 2 || p[0].Name != "Schedule" || p[0].View == nil {
		t.Errorf("the programs' first line: %+v", p)
	}
}

// The town's week with its events (SPEC.md 16.5, the schedule): the boss's
// comings, a live quiz, a challenge and the game of the week, in the viewer's
// page and on /schedule, which the admin page can keep to itself.
func TestScheduleEvents(t *testing.T) {
	defer setBroadcastZone("")
	setBroadcastZone("Europe/Stockholm")
	zone := broadcastZone()
	now := time.Date(2026, 11, 26, 18, 0, 0, 0, zone) // a Thursday
	dir := t.TempDir()
	b := newBoss(dir + "/boss")
	b.Ev = &bossEvent{Name: "Abyssal", HP: 900, Left: 900, Start: time.Date(2026, 11, 27, 19, 0, 0, 0, zone), End: time.Date(2026, 11, 27, 21, 0, 0, 0, zone), Repeat: "daily"}
	p := newPolls(dir + "/polls")
	p.now = func() time.Time { return now }
	quiz, err := p.put("", "quiz", "Retro trivia", "Q1?\n*Yes\nNo")
	if err != nil {
		t.Fatal(err)
	}
	if err := p.goLive(quiz.ID, 150*time.Minute, 10); err != nil { // 20:30
		t.Fatal(err)
	}
	bd := newBoard(dir + "/board")
	bd.Challenges = []*boardChallenge{{N: 1, Who: "Alex", Game: "F-Zero", Core: "SNES", At: now.Add(3 * time.Hour), In: []string{"Alex", "Bo"}},
		{N: 2, Who: "Cy", Game: "Contra", Core: "NES", At: now.Add(-10 * time.Minute), In: []string{"Cy"}},
		{N: 3, Who: "Di", Game: "Gone", Core: "NES", At: now.Add(-time.Hour), In: []string{"Di"}}}
	s := newScores(dir + "/scores")
	s.now = func() time.Time { return now }
	s.save(scoreBoard{Week: &scoreWeek{Game: "Kung Fu", Start: now.AddDate(0, 0, -2), End: time.Date(2026, 11, 29, 20, 0, 0, 0, zone), Top: []scoreEntry{{Name: "Alex", Score: 12000}}}})
	c := bsxConfig{On: true, Dir: dir, Boss: b, Polls: p, Board: bd, Scores: s}
	w := c.scheduleWeek(now)
	body := w.doc().Body
	for _, want := range []string{
		"\x02since 17:50\tChallenge\tContra (Cy)\n\x02until Sun 20:00\tGame of the week\tKung Fu, leader Alex 12000\n",
		"Today, Thursday 26 Nov\n\x0220:30\tLive quiz\tRetro trivia\n\x0221:00\tChallenge\tF-Zero (Alex, Bo)",
		"Tomorrow, Friday 27 Nov\n\x0219:00\tBoss\tAbyssal comes, until Fri 21:00 (every day)",
		"Saturday 28 Nov\n\x0219:00\tBoss\tAbyssal comes, until Sat 21:00 (every day)",
		"Wednesday 2 Dec\n\x0219:00\tBoss\tAbyssal comes",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("no %q in:\n%s", want, body)
		}
	}
	if strings.Contains(body, "Gone") || strings.Contains(body, "Thursday 3 Dec") {
		t.Errorf("an old challenge, or past the week:\n%s", body)
	}
	// the boss here: on now with its HP
	b.Ev.Start, b.Ev.End, b.Ev.Left = now.Add(-time.Hour), now.Add(time.Hour), 400
	if body := c.scheduleWeek(now).doc().Body; !strings.Contains(body, "\x02until Thu 19:00\tBoss\tAbyssal, 400 HP left") || !strings.Contains(body, "Friday 27 Nov\n\x0217:00\tBoss\tAbyssal comes") {
		t.Errorf("the boss here:\n%s", body)
	}
	// the list, and the web page: for everyone, or not
	l := c.fill().List("schedule")
	if len(l) != 1 || l[0].View == nil || l[0].View.Title != "Schedule" { // (the town's clock: now)
		t.Errorf("the list: %+v", l)
	}
	defer func() { schedPage.week = nil; setSchedulePage(true) }()
	schedPage.week = func(time.Time) schedWeek { return w }
	setSchedulePage(true)
	rec := httptest.NewRecorder()
	scheduleHandler(rec, httptest.NewRequest("GET", "/schedule", nil))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "F-Zero (Alex, Bo)") || !strings.Contains(rec.Body.String(), "Europe/Stockholm") || !schedulePublic() {
		t.Errorf("the page: %d", rec.Code)
	}
	setSchedulePage(false)
	rec = httptest.NewRecorder()
	scheduleHandler(rec, httptest.NewRequest("GET", "/schedule", nil))
	if rec.Code != 404 || schedulePublic() {
		t.Errorf("off: %d", rec.Code)
	}
	attrs, lines := viewLines(*w.doc())
	found := false
	for i, l := range lines {
		if l == "21:00 Challenge" && i+1 < len(lines) && lines[i+1] == "  F-Zero (Alex, Bo)" && attrs[i] == 0 {
			found = true
		}
		if l == "Today, Thursday 26 Nov" && attrs[i] != viewAttrHead {
			t.Errorf("a day's heading: attribute %d", attrs[i])
		}
	}
	long := false
	for i, l := range lines {
		long = long || l == "until Sun 20:00" && i+1 < len(lines) && lines[i+1] == "  Game of the week: Kung Fu,"
	}
	if !long {
		t.Errorf("a long kind before what:\n%s", strings.Join(lines, "\n"))
	}
	if !found {
		t.Errorf("a row: its time and kind, what under them:\n%s", strings.Join(lines, "\n"))
	}
	if h := schedHTML(schedWeek{}); !strings.Contains(h, "Nothing is on the schedule") {
		t.Errorf("empty: %s", h)
	}
}
