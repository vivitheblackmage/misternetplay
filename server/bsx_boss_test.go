package main

import (
	"strings"
	"testing"
	"time"
)

// The boss: it comes, running sessions hit it a HP a minute per player, a
// record hits it 25, it falls (the final blow on the news line) or escapes;
// {boss}, its page and the admin's test hit.
func TestBoss(t *testing.T) {
	dir := t.TempDir()
	tk := newTicker(dir)
	b := newBoss(dir)
	clock := time.Date(2026, 11, 22, 20, 0, 0, 0, time.Local)
	b.now, tk.now, b.ticker = func() time.Time { return clock }, func() time.Time { return clock }, tk
	rooms := []roomInfo{
		{id: "a", state: "playing", host: "Alex", join: "Bo"},
		{id: "b", state: "waiting", host: "Cy"},
	}
	b.rooms = func() []roomInfo { return rooms }
	if err := b.set("", 100, clock, 2, nil); err == nil {
		t.Error("no name")
	}
	if err := b.set("Mecha Kong", 60, clock.Add(10*time.Minute), 2, nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.text(), "Mecha Kong comes Sun 20:10") {
		t.Errorf("%q", b.text())
	}
	b.tick() // not here yet
	if e, _, _ := b.snapshot(); e.Left != 60 {
		t.Errorf("hit before it came: %d", e.Left)
	}
	clock = clock.Add(10 * time.Minute)
	for i := 0; i < 5; i++ {
		b.tick()
		clock = clock.Add(time.Minute)
	}
	e, ph, hs := b.snapshot()
	if ph != "here" || e.Left != 50 || len(hs) != 2 || hs[0].HP != 5 {
		t.Fatalf("%s %d %+v", ph, e.Left, hs)
	}
	if !strings.Contains(b.text(), "Mecha Kong attacks! HP 50/60 until Sun 22:10.") {
		t.Errorf("%q", b.text())
	}
	l := b.entry()
	if len(l) != 2 || l[0].Name != "BOSS: Mecha Kong" || l[1].Name != "FIGHT: Mecha Kong" || !strings.Contains(l[0].View.Body, "HP 50 of 60\n[######################----]") {
		t.Errorf("%+v", l)
	}
	// kept
	if b2 := newBoss(dir); b2.Ev == nil || b2.Ev.Left != 50 {
		t.Error("not kept")
	}
	// a record and the admin's hits: the final blow
	b.record("Cy") // 50 - 25
	b.testHit(10)  // 15
	b.testHit(10)  // 5
	if e, ph, _ := b.snapshot(); ph != "here" || e.Left != 5 {
		t.Fatalf("%s %d", ph, e.Left)
	}
	b.record("Dee")
	e, ph, _ = b.snapshot()
	if ph != "defeated" || e.Finisher != "Dee" || e.Left != 0 {
		t.Fatalf("%s %s %d", ph, e.Finisher, e.Left)
	}
	if !strings.Contains(tk.text(), "Mecha Kong is defeated! Dee dealt the final blow.") || !strings.Contains(strings.Join(func() []string {
		var o []string
		for _, it := range tk.recent() {
			o = append(o, it.Text)
		}
		return o
	}(), "|"), "Mecha Kong attacks the town!") {
		t.Errorf("ticker %+v", tk.recent())
	}
	if err := b.testHit(10); err == nil {
		t.Error("hit after it fell")
	}
	// another one escapes
	b.set("Slime", 1000, clock, 1, nil)
	b.tick()
	clock = clock.Add(2 * time.Hour)
	b.tick()
	if b.text() != "Slime escaped with 998 HP left." { // one tick: Alex and Bo
		t.Errorf("%q", b.text())
	}
	clock = clock.Add(25 * time.Hour)
	if b.text() != "No boss in town." {
		t.Errorf("a day later %q", b.text())
	}
	if !b.remove() || b.text() != "No boss in town." || !validList("boss") {
		t.Error("remove")
	}
}
