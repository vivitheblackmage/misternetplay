package main

import (
	"strings"
	"testing"
	"time"
)

// Shards (SPEC.md 16.5, the user 2026-11-27: "få ingame pengar när man
// dödat den"): an escape pays those who did something a third of a
// victory's base and share (no bonus, no win, no item), with nobody's
// program open (the fight looked at by the server); {me} and the boss's page
// tell the player their shards.
func TestBossShards(t *testing.T) {
	ff := newFight(t)
	x, b := ff.x, ff.b
	b.set("Seraph", 1000, ff.clock, 1, nil, "seraph")
	b.setMech("seraph")
	alex, _ := ff.join("Alex", "1"), ff.join("Bo", "2")
	ff.ready(alex)
	if _, err := x.act("Alex@1", "Alex", cmdAttack, 7); err != nil {
		t.Fatal(err)
	}
	// its time over with nobody looking: the server's look at the fight pays
	ff.clock = ff.clock.Add(time.Hour + time.Minute)
	x.mu.Lock()
	x.step(ff.clock)
	x.mu.Unlock()
	ff.arm.mu.Lock()
	ra, rb := *ff.arm.record("Alex"), *ff.arm.record("Bo")
	base := ff.arm.Base
	ff.arm.mu.Unlock()
	if want := (base.ShardsWin + base.ShardsShare) / 3; ra.Shards != want || ra.Wins != 0 || len(ra.Drops) != 0 {
		t.Errorf("Alex after the escape: %d shards (want %d), %d wins, drops %v", ra.Shards, want, ra.Wins, ra.Drops)
	}
	if rb.Shards != 0 {
		t.Errorf("Bo did nothing and got %d shards", rb.Shards)
	}
	x.mu.Lock() // once
	x.step(ff.clock.Add(time.Minute))
	x.mu.Unlock()
	if r, _ := ff.arm.peek("Alex"); r.Shards != ra.Shards {
		t.Error("paid twice")
	}
	// the town: {me} and the boss's page
	c := bsxConfig{Armory: ff.arm, Boss: b}
	if s := c.meLine(playerID{Name: "Alex"}); !strings.Contains(s, "no member card") || !strings.Contains(s, "shards") {
		t.Errorf("{me}: %q", s)
	}
	b.again(0, 0, false)
	l := c.fillFor(playerID{Name: "Alex"}).List("boss")
	if len(l) == 0 || l[0].View == nil || !strings.HasPrefix(l[0].View.Body, "You are level 5; it is level 5. You have ") || !strings.Contains(l[0].View.Body, "armory") {
		t.Errorf("the boss's page: %q", l[0].View.Body)
	}
	if l := c.fillFor(playerID{Name: "Bo"}).List("boss"); len(l) == 0 || strings.Contains(l[0].View.Body, "You have ") {
		t.Error("Bo has no shards to tell")
	}
}
