package main

import (
	"encoding/binary"
	"strings"
	"testing"
	"time"
)

// The wardrobe (SPEC.md 16.5, ROADMAP E5a): the fight's program when there
// is no fight (ARMORY in the boss's list), the player's hero first in its
// colours, their stats on the top line, the boss shown only when it is
// coming; a hero in its colours ($2F20 + hero * 4 + look) and gear any time
// out of the fight, kept on their record; the victory for those in the
// fight for 10 minutes, then the wardrobe.
func TestWardrobe(t *testing.T) {
	noTraits(t) // (the formulas: every hero alike)
	ff := newFight(t)
	x, b, arm := ff.x, ff.b, ff.arm
	// no boss: the armory alone, its program "Armory"
	l := b.entry()
	if len(l) != 1 || l[0].Name != "ARMORY: your hero" || l[0].View == nil || l[0].View.Battle == nil || l[0].View.Battle.Title != "Armory" {
		t.Fatalf("no boss: %+v", l)
	}
	parts, _ := battleFile(l[0].View.Battle, ff.clock, newFastStore())
	if h := parts[0].Data[viewHeader+0x10 : viewHeader+0x20]; !strings.Contains(string(bsxText("Armory", false)), strings.TrimSpace(string(h))) {
		t.Error("the program's name: Armory")
	}
	p := x.packet("Alex", "1")
	if p[4] != 1 || binary.LittleEndian.Uint32(p[12:]) != 0 || partyName(p, 0) != "Alex" || p[389] != levelStart || !strings.HasPrefix(pktLine(p), "Hybrid HP 120 MP 30 STR") {
		t.Fatalf("the wardrobe: phase %d HP %d %q %q", p[4], binary.LittleEndian.Uint32(p[12:]), partyName(p, 0), pktLine(p))
	}
	// a hero in its colours, gear: no boss needed
	if _, err := x.command("Alex@1", "Alex", battleLook+2*4+3); err != nil {
		t.Fatal(err)
	}
	if _, err := x.command("Alex@1", "Alex", battleEquip+arm.item("staff")); err != nil {
		t.Errorf("gear without a boss: %v", err)
	}
	p = x.packet("Alex", "1")
	if p[385] != 2|3<<2 || p[57] != 2|3<<2 {
		t.Errorf("Brann in grey: the armory % x, place 0 % x", p[385], p[57])
	}
	arm.mu.Lock()
	r := arm.record("Alex")
	hero, look := r.Hero, r.Look
	arm.mu.Unlock()
	if hero != 2 || look != 3 {
		t.Errorf("the record: hero %d look %d", hero, look)
	}
	if _, err := x.command("Alex@1", "Alex", battleLook+16); err == nil {
		t.Error("a look out of range")
	}
	// a new battle (a restart) keeps it
	x2 := newBattle(b, arm)
	x2.now = b.now
	if p := x2.packet("Alex", "1"); p[57] != 2|3<<2 {
		t.Errorf("kept: % x", p[57])
	}
	// coming: the boss shown (its HP), its name; in the fight: no change of hero
	b.set("Seraph Vorn", 1000, ff.clock.Add(time.Hour), 2, nil, "seraph")
	if l := b.entry(); len(l) != 2 || l[1].Name != "ARMORY: your hero" || l[1].View.Battle.Boss == nil {
		t.Errorf("coming: the armory with the boss: %+v", l)
	}
	p = x.packet("Alex", "1")
	if p[4] != 1 || binary.LittleEndian.Uint32(p[12:]) != 1000 || !strings.HasPrefix(pktLine(p), "It comes ") {
		t.Errorf("coming: phase %d %q", p[4], pktLine(p))
	}
	ff.clock = ff.clock.Add(time.Hour)
	if l := b.entry(); len(l) != 2 || !strings.HasPrefix(l[1].Name, "FIGHT: ") {
		t.Errorf("here: the fight: %+v", l)
	}
	alex := ff.join("Alex", "1")
	if _, err := x.command("Alex@1", "Alex", battleLook+1); err == nil {
		t.Error("a new look in the fight")
	}
	if p := x.packet("Alex", "1"); p[4] != 2 || p[57] != 2|3<<2 {
		t.Errorf("in the fight: phase %d hero % x", p[4], p[57])
	}
	// the victory for those in it, the wardrobe for the others; after 10
	// minutes the wardrobe for all
	b.damage("Server", 1000)
	_ = alex
	if p := x.packet("Alex", "1"); p[4] != 3 {
		t.Errorf("the victory: phase %d", p[4])
	}
	if p := x.packet("Bo", "2"); p[4] != 1 {
		t.Errorf("one not in it: phase %d", p[4])
	}
	if p := x.packet("Alex", "1"); !strings.Contains(pktLine(p), "A: to the armory") {
		t.Errorf("the victory's line: %q", pktLine(p))
	}
	// A on the victory: the armory at once, and when the program comes again
	if _, err := x.command("Alex@1", "Alex", battleLeave); err != nil {
		t.Fatal(err)
	}
	if p := x.packet("Alex", "1"); p[4] != 1 {
		t.Errorf("the victory left: phase %d", p[4])
	}
	ff.clock = ff.clock.Add(11 * time.Minute)
	if p := x.packet("Alex", "1"); p[4] != 1 || binary.LittleEndian.Uint32(p[12:]) != 0 {
		t.Errorf("10 minutes on: phase %d", p[4])
	}
	if _, err := x.command("Bo@2", "Bo", battleLeave); err != nil {
		t.Errorf("leave after the time: %v", err)
	}
}

// heroLooks: four palettes a hero, the first as drawn, the others with its
// costume in other colours (some of its colours changed, its clear colour
// and outline kept, no two alike).
func TestHeroLooks(t *testing.T) {
	b := artFile("heroes.bin")
	n := 16 + 384*32
	base := b[n : n+128]
	l := heroLooks(base)
	if len(l) != 16*32 {
		t.Fatalf("%d bytes", len(l))
	}
	for h := 0; h < 4; h++ {
		seen := map[string]bool{}
		for look := 0; look < 4; look++ {
			p := l[(h*4+look)*32 : (h*4+look)*32+32]
			changed := 0
			for i := 0; i < 16; i++ {
				if p[i*2] != base[h*32+i*2] || p[i*2+1] != base[h*32+i*2+1] {
					changed++
				}
			}
			switch {
			case look == 0 && changed != 0, look > 0 && changed < 2:
				t.Errorf("hero %d look %d: %d colours changed", h, look, changed)
			case string(p[:4]) != string(base[h*32:h*32+4]):
				t.Errorf("hero %d look %d: its clear colour or outline changed", h, look)
			case seen[string(p)]:
				t.Errorf("hero %d look %d: as another", h, look)
			}
			seen[string(p)] = true
		}
	}
}
