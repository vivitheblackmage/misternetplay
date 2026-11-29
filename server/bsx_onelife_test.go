package main

import (
	"testing"
	"time"
)

// One life (SPEC.md 16.5, the user 2026-11-28: "man borde bara ha ett liv,
// men man ska kunna kasta phoenix downs på sina medspelare"): one knocked
// out stays down; a friend's Phoenix Down (two each a fight) brings them back
// with a quarter of their HP, never on one who is up; alone, or all down, the
// party has fallen and is out until the boss comes again (it keeps its HP,
// others may still fight it); after a brink the boss waits 10 s; its blows
// are lighter for one or two.
func TestOneLife(t *testing.T) {
	ff := newFight(t)
	x, b := ff.x, ff.b
	if err := b.set("Seraph", 5000, ff.clock, 2, nil, "seraph"); err != nil {
		t.Fatal(err)
	}
	alex, bo := ff.join("Alex", "1"), ff.join("Bo", "2")
	if alex.Phoenix != 2 {
		t.Fatalf("Phoenix Downs: %d", alex.Phoenix)
	}
	x.packet("Alex", "1")
	// Bo down: a minute on, still down
	bo.HP, bo.KO = 0, ff.clock
	ff.clock = ff.clock.Add(time.Minute)
	alex.Seen, bo.Seen = ff.clock, ff.clock
	p := x.packet("Bo", "2")
	if bo.KO.IsZero() || p[5] != 3 || pktLine(p) != lineKO { // (whole: the packet's line holds 48)
		t.Fatalf("down a minute: %v %d %q", bo.KO, p[5], pktLine(p))
	}
	p = x.packet("Alex", "1")
	if p[438] != 2 {
		t.Errorf("the packet's Phoenix Downs: %d", p[438])
	}
	boAt := -1
	for i, id := range x.view["Alex@1"] {
		if id == bo.id {
			boAt = i
		}
	}
	// on one up: no; on Bo: up with a quarter of the HP, one left
	ff.ready(alex)
	if _, err := x.act("Alex@1", "Alex", cmdPhoenix, 0); err == nil {
		t.Error("a Phoenix Down on one who is up")
	}
	ff.ready(alex)
	if _, err := x.act("Alex@1", "Alex", cmdPhoenix, boAt); err != nil {
		t.Fatal(err)
	}
	if !bo.KO.IsZero() || bo.HP != bo.st.HP/4 || alex.Phoenix != 1 {
		t.Errorf("brought back: KO %v HP %d of %d, %d left", bo.KO, bo.HP, bo.st.HP, alex.Phoenix)
	}
	// both down: the party has fallen; entering again does not bring them back
	alex.HP, alex.KO, bo.HP, bo.KO = 0, ff.clock, 0, ff.clock
	ff.clock = ff.clock.Add(time.Minute)
	alex.Seen, bo.Seen = ff.clock, ff.clock
	if p := x.packet("Alex", "1"); pktLine(p) != lineFallen {
		t.Errorf("fallen: %q", pktLine(p))
	}
	x.command("Alex@1", "Alex", battleEnter)
	if alex.KO.IsZero() {
		t.Error("in again after falling")
	}
	if e, ph, _ := b.snapshot(); ph != "here" || e.Left == 0 {
		t.Errorf("the boss stays: %s", ph)
	}
	// another player may still fight it
	cy := ff.join("Cy", "3")
	if !cy.In || !cy.KO.IsZero() {
		t.Error("a new player in")
	}
	if hurtScale(1) != 0.75 || hurtScale(2) != 0.9 || hurtScale(4) != 1 {
		t.Error("hurtScale")
	}
}

// A base saved before one life ("ko", no "phoenix") gets the Phoenix Downs.
func TestOneLifeBase(t *testing.T) {
	dir := t.TempDir()
	a := newArmory(dir)
	a.mu.Lock()
	a.Base.KO, a.Base.Phoenix = 20, 0
	err := a.saveGear()
	a.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	if b := newArmory(dir).Base; b.Phoenix != defaultBase.Phoenix || b.KO != 0 {
		t.Errorf("loaded: %d Phoenix Downs, ko %d", b.Phoenix, b.KO)
	}
}
