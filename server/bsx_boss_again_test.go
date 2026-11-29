package main

import (
	"net/url"
	"strings"
	"testing"
	"time"
)

// A boss that comes back (SPEC.md 16.5, the user 2026-11-27: "reseta en
// boss om man dödat den, typ revive", "schemalagd att den spawnar varje
// torsdag"): every week at its start's hour (the broadcast's clock, across
// the change from summer time), set again 10 minutes after its defeat once
// its time is over, with all its HP, new hitters, a new fight, its secrets
// hidden again when asked; every day after an escape; once: stays done;
// Again from the admin page at once or later, as long as before or not.
func TestBossComesBack(t *testing.T) {
	old := broadcastZoneName()
	if err := setBroadcastZone("Europe/Stockholm"); err != nil {
		t.Skip("no time zone data")
	}
	defer setBroadcastZone(old)
	z := broadcastZone()
	clock := time.Date(2026, 10, 22, 19, 0, 0, 0, z) // a Thursday, summer time
	b := newBoss(t.TempDir())
	b.now = func() time.Time { return clock }
	b.ticker = newTicker(t.TempDir())
	start := time.Date(2026, 10, 22, 20, 0, 0, 0, z)
	if err := b.set("Seraph Vorn", 1000, start, 2, nil, "seraph"); err != nil {
		t.Fatal(err)
	}
	if b.setRepeat("monthly", false) == nil {
		t.Error("a repeat it does not know")
	}
	b.setRepeat("weekly", true)
	clock = start.Add(30 * time.Minute)
	b.damage("Alex", 400)
	b.mu.Lock()
	b.Ev.Found = []bossFound{{"0:weak:ice", "Alex"}}
	b.mu.Unlock()
	b.damage("Bo", 600)
	e, ph, _ := b.snapshot()
	rev := e.Rev
	if ph != "defeated" || !strings.Contains(b.text(), "It comes back Thu 20:00") {
		t.Fatalf("defeated: %s %q", ph, b.text())
	}
	// 10 minutes on, its time not over: still defeated
	clock = start.Add(45 * time.Minute)
	if _, ph, _ := b.snapshot(); ph != "defeated" {
		t.Errorf("before its time is over: %s", ph)
	}
	// its time over: the next Thursday 20:00 (winter time now), all its HP
	clock = start.Add(2 * time.Hour)
	e, ph, hs := b.snapshot()
	want := time.Date(2026, 10, 29, 20, 0, 0, 0, z)
	if ph != "coming" || !e.Start.Equal(want) || e.Start.In(z).Hour() != 20 || e.End.Sub(e.Start) != 2*time.Hour || e.Left != 1000 || len(hs) != 0 ||
		e.Rev != rev+1 || e.Found != nil || e.Done != "" || !strings.Contains(b.text(), "comes Thu 20:00") {
		t.Fatalf("its next coming: %s %v left %d hitters %d rev %d found %v %q", ph, e.Start, e.Left, len(hs), e.Rev, e.Found, b.text())
	}
	var news []string
	for _, it := range b.ticker.recent() {
		news = append(news, it.Text)
	}
	if !strings.Contains(strings.Join(news, "\n"), "Seraph Vorn comes back Thu 20:00!") {
		t.Errorf("the news line: %v", news)
	}
	// every day, its secrets kept: an escape, the next day
	b.setRepeat("daily", false)
	b.mu.Lock()
	b.Ev.Found = []bossFound{{"0:weak:ice", "Alex"}}
	b.mu.Unlock()
	clock = want.Add(2*time.Hour + 5*time.Minute)
	if _, ph, _ := b.snapshot(); ph != "escaped" {
		t.Fatalf("escaped: %s", ph)
	}
	clock = want.Add(2*time.Hour + 10*time.Minute)
	if e, ph, _ := b.snapshot(); ph != "coming" || !e.Start.Equal(want.AddDate(0, 0, 1)) || len(e.Found) != 1 {
		t.Errorf("the next day: %s %v found %v", ph, e.Start, e.Found)
	}
	// once: stays done
	b.setRepeat("", false)
	clock = want.AddDate(0, 0, 1).Add(30 * time.Minute)
	b.damage("Cy", 1000)
	clock = clock.Add(5 * time.Hour)
	if _, ph, _ := b.snapshot(); ph != "defeated" || strings.Contains(b.text(), "comes back") {
		t.Errorf("once: %s %q", ph, b.text())
	}
	// Again: at once, as long as before, secrets kept; then in 5 minutes for 3 hours, hidden
	e, _, _ = b.snapshot()
	rev = e.Rev
	if err := b.again(0, 0, false); err != nil {
		t.Fatal(err)
	}
	e, ph, _ = b.snapshot()
	if ph != "here" || e.Left != 1000 || e.End.Sub(e.Start) != 2*time.Hour || e.Rev != rev+1 || len(e.Found) != 1 {
		t.Errorf("again: %s left %d %v rev %d found %v", ph, e.Left, e.End.Sub(e.Start), e.Rev, e.Found)
	}
	b.again(5, 3, true)
	e, ph, _ = b.snapshot()
	if ph != "coming" || e.Start.Sub(clock.Truncate(time.Minute)) != 5*time.Minute || e.End.Sub(e.Start) != 3*time.Hour || e.Found != nil {
		t.Errorf("again later: %s %v %v %v", ph, e.Start, e.End.Sub(e.Start), e.Found)
	}
	if b.again(-1, 0, false) == nil || b.again(0, 200, false) == nil {
		t.Error("again out of range")
	}
}

// The admin page: a boss sent for a day and hour that comes every week,
// its card with when it comes back, Comes back changed, Again once done.
func TestAdminBossComesBack(t *testing.T) {
	old := broadcastZoneName()
	if err := setBroadcastZone("Europe/Stockholm"); err != nil {
		t.Skip("no time zone data")
	}
	defer setBroadcastZone(old)
	f := newAdminFixture(t)
	f.a.bsx.Boss = newBoss(f.a.bsx.Dir)
	b := f.a.bsx.Boss
	f.login()
	form := func(path string, v url.Values) (string, string) {
		v.Set("csrf", f.csrf)
		return magMsg(f.form(path, v, ""))
	}
	at := time.Now().In(broadcastZone()).Add(48 * time.Hour).Truncate(time.Minute)
	if ok, msg := form("/admin/boss/set", url.Values{"name": {"Seraph Vorn"}, "hp": {"1000"}, "at": {at.Format("2006-01-02T15:04")}, "hours": {"2"}, "repeat": {"weekly"}, "art": {"seraph"}}); ok != "ok" || !strings.Contains(msg, at.Format("Mon 2 Jan 15:04")) {
		t.Fatalf("sent: %s %s", ok, msg)
	}
	e, ph, _ := b.snapshot()
	if ph != "coming" || !e.Start.Equal(at) || e.Repeat != "weekly" || e.HP != 1000 {
		t.Fatalf("its coming: %s %v %q", ph, e.Start, e.Repeat)
	}
	if ok, _ := form("/admin/boss/set", url.Values{"name": {"Late"}, "hp": {"1000"}, "at": {time.Now().Add(9 * 24 * time.Hour).Format("2006-01-02T15:04")}, "hours": {"2"}}); ok != "err" {
		t.Error("a start more than a week on")
	}
	if ok, msg := form("/admin/boss/repeat", url.Values{"repeat": {"daily"}, "hide": {"1"}}); ok != "ok" || !strings.Contains(msg, "every day at "+at.Format("15:04")) {
		t.Errorf("comes back: %s %s", ok, msg)
	}
	page := f.do("GET", "/admin", "127.0.0.1:5000", nil, "", "").Body.String()
	if !strings.Contains(page, `action="/admin/boss/repeat"`) || !strings.Contains(page, `<option value="daily" selected>Every day</option>`) ||
		strings.Contains(page, `action="/admin/boss/again"`) {
		t.Error("the card: Comes back, no Again while it is coming")
	}
	b.again(0, 0, false)
	b.damage("Alex", 1000)
	page = f.do("GET", "/admin", "127.0.0.1:5000", nil, "", "").Body.String()
	if !strings.Contains(page, `action="/admin/boss/again"`) || !strings.Contains(page, "Comes back ") {
		t.Error("the card once defeated: Again, when it comes back")
	}
	if ok, msg := form("/admin/boss/again", url.Values{"minutes": {"0"}, "hours": {"1"}}); ok != "ok" || !strings.Contains(msg, "back in town") {
		t.Errorf("again: %s %s", ok, msg)
	}
	if e, ph, _ := b.snapshot(); ph != "here" || e.Left != 1000 || e.End.Sub(e.Start) != time.Hour {
		t.Errorf("back: %s %d", ph, e.Left)
	}
}
