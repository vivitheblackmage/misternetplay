package main

import (
	"encoding/binary"
	"strings"
	"testing"
	"time"
)

// Gear that grows (bsx_refine.go, SPEC.md 16.5 "Refining"): the steps' costs
// and levels, an item on a step (its bonuses, a weapon's power, its drawbacks
// as they were), a weapon's power in a blow, the shards by the boss's level,
// the command (its own, the level, the shards, out of the fight), the packet
// (the steps, the stats, the power) and the catalog's bytes.
func TestRefine(t *testing.T) {
	ff := newFight(t)
	x, arm := ff.x, ff.arm
	g := func(id string) (int, gearItem) {
		i := arm.item(id)
		return i, arm.Gear[i]
	}
	_, flame := g("flamebrand")
	if refineCost(flame, 1) != 30 || refineCost(flame, 9) != 810 || refineCost(flame, 10) != 0 {
		t.Errorf("Flamebrand's steps: %d, %d", refineCost(flame, 1), refineCost(flame, 9))
	}
	_, sword := g("sword")
	_, wing := g("seraphwing")
	if refineCost(sword, 1) != 20 || refineCost(wing, 1) != 60 {
		t.Errorf("a free item's first step %d, a boss's own %d", refineCost(sword, 1), refineCost(wing, 1))
	}
	if refineLevel(1) != 5 || refineLevel(2) != 15 || refineLevel(9) != 85 {
		t.Error("the steps' levels")
	}
	ai, axe := g("greataxe")
	if r := refined(axe, 2); r.Str != 12 || r.Spd != -3 || r.Power != 20 {
		t.Errorf("Great Axe +2: STR %d SPD %d power %d", r.Str, r.Spd, r.Power)
	}
	if r := refined(axe, 9); r.Str != 33 || r.Power != 34 {
		t.Errorf("Great Axe +9: STR %d power %d", r.Str, r.Power)
	}
	if physDamage(50, 30, 28) <= physDamage(50, 30, weaponPower)*1.2 {
		t.Error("a weapon +9 hits harder up there")
	}
	if shardScale(5) != 1 || shardScale(50) < 7.9 || shardScale(50) > 8 {
		t.Errorf("shards by level: %v", shardScale(50))
	}

	// the command: Alex (level 5) owns the axe
	x.packet("Alex", "1")
	arm.mu.Lock()
	r := arm.record("Alex")
	r.Shards = 1000
	r.Owned = append(r.Owned, "greataxe")
	arm.mu.Unlock()
	if _, err := x.command("Alex@1", "Alex", battleEquip+ai); err != nil {
		t.Fatal(err)
	}
	str0 := x.f["Alex@1"].st.Str
	if _, err := x.command("Alex@1", "Alex", battleRefine+ai); err != nil {
		t.Fatalf("+1: %v", err)
	}
	f := x.f["Alex@1"]
	if r.Refine["greataxe"] != 1 || r.Shards != 1000-60 || f.st.Str != str0+3 || f.st.WP != 18 {
		t.Errorf("+1: step %d shards %d STR %d (was %d) power %d", r.Refine["greataxe"], r.Shards, f.st.Str, str0, f.st.WP)
	}
	if _, err := x.command("Alex@1", "Alex", battleRefine+ai); err == nil || !strings.Contains(err.Error(), "level 15") {
		t.Errorf("+2 on level 5: %v", err)
	}
	if _, err := x.command("Alex@1", "Alex", battleRefine+arm.item("ribbon")); err == nil {
		t.Error("refined what is not theirs")
	}
	arm.setLevel("Alex", 15)
	arm.mu.Lock()
	r.Shards = 10
	arm.mu.Unlock()
	if _, err := x.command("Alex@1", "Alex", battleRefine+ai); err == nil || !strings.Contains(err.Error(), "shards") {
		t.Errorf("+2 without the shards: %v", err)
	}
	arm.mu.Lock()
	r.Shards = 1000
	arm.mu.Unlock()
	if _, err := x.command("Alex@1", "Alex", battleRefine+ai); err != nil || r.Refine["greataxe"] != 2 || r.Shards != 1000-12*14 {
		t.Errorf("+2 on level 15: %v, step %d, shards %d", err, r.Refine["greataxe"], r.Shards)
	}
	// the packet
	p := x.packet("Alex", "1")
	if len(p) != battlePacket || p[440+ai/2]>>(4*(ai%2))&15 != 2 {
		t.Errorf("the packet: %d bytes, the axe's step %d", len(p), p[440+ai/2]>>(4*(ai%2))&15)
	}
	f = x.f["Alex@1"]
	if binary.LittleEndian.Uint16(p[472:]) != uint16(f.st.HP) || int(p[476]) != f.st.Str || int(p[485]) != f.st.WP ||
		int(binary.LittleEndian.Uint16(p[482:])) != f.st.power() || f.st.power() == 0 {
		t.Errorf("the stats: HP %d STR %d power %d / %d", binary.LittleEndian.Uint16(p[472:]), p[476], binary.LittleEndian.Uint16(p[482:]), f.st.power())
	}
	// in the fight: no refining
	ff.b.set("Seraph", 1000, ff.clock, 1, nil, "seraph")
	ff.join("Alex", "1")
	if _, err := x.command("Alex@1", "Alex", battleRefine+ai); err == nil {
		t.Error("refined in the fight")
	}
	// the catalog: a weapon's power, the refine base in fives
	c := arm.catalog()
	if c[16+32*ai+30] != 16 || c[16+32*ai+31] != 12 || c[16+32*arm.item("ribbon")+30] != 0 {
		t.Errorf("the catalog: power %d, base %d", c[16+32*ai+30], c[16+32*ai+31])
	}
}

// The results after a fight (fightOver): its time from the first blow to the
// last, for those in it; the level now.
func TestFightResults(t *testing.T) {
	ff := newFight(t)
	x, b := ff.x, ff.b
	b.set("Seraph", 1000, ff.clock, 1, nil, "seraph")
	ff.join("Alex", "1")
	b.damage("Alex", 10)
	ff.clock = ff.clock.Add(3 * time.Minute)
	b.damage("Alex", 990)
	p := x.packet("Alex", "1")
	if p[4] != 3 || binary.LittleEndian.Uint16(p[488:]) != 180 || p[491] == 0 {
		t.Errorf("the results: phase %d, time %d s, level %d", p[4], binary.LittleEndian.Uint16(p[488:]), p[491])
	}
	if _, ok := x.won["Alex@1"]; !ok {
		t.Error("no reward")
	}
}

// noTraits: the heroes all alike for a test of the formulas (as they were
// after it).
func noTraits(t *testing.T) {
	old := heroTraits
	for i := range heroTraits {
		heroTraits[i] = heroTrait{HP: 1, MP: 1}
	}
	t.Cleanup(func() { heroTraits = old })
}

// The heroes differ a little (heroTraits): each one's stats against a hero
// without a lean, the knack in its stats; another hero taken in the armory
// changes the stats at once; the knacks in the fight: Veyra's spells, Cael's
// guard, Astra's heals.
func TestHeroTraits(t *testing.T) {
	arm := newArmory(t.TempDir())
	r := &heroRecord{}
	plain := func(h int) stats {
		old := heroTraits[h]
		heroTraits[h] = heroTrait{HP: 1, MP: 1}
		defer func() { heroTraits[h] = old }()
		r.Hero = h
		return arm.statsOf(r, 20)
	}
	sum := func(s stats) int { return s.Str + s.Mag + s.Def + s.MDef + s.Spd + s.Lck }
	for h, k := range []string{"bulwark", "focus", "keen", "mend"} {
		r.Hero = h
		s, p := arm.statsOf(r, 20), plain(h)
		tr := heroTraits[h]
		if s.Str-p.Str != tr.Str || s.Mag-p.Mag != tr.Mag || s.Def-p.Def != tr.Def || s.Spd-p.Spd != tr.Spd || !s.spec[k] {
			t.Errorf("hero %d: %+v against %+v", h, s, p)
		}
		if d := sum(s) - sum(p); d < -1 || d > 2 {
			t.Errorf("hero %d leans %+d in all (a little, not more)", h, d)
		}
		if h == 0 && s.HP <= p.HP || h == 1 && (s.MP <= p.MP || s.Mag <= p.Mag) {
			t.Errorf("hero %d: HP %d/%d MP %d/%d", h, s.HP, p.HP, s.MP, p.MP)
		}
	}
	// another hero in the armory: the stats at once
	ff := newFight(t)
	x := ff.x
	x.packet("Alex", "1")
	if _, err := x.command("Alex@1", "Alex", battleHero+0); err != nil {
		t.Fatal(err)
	}
	cael := x.f["Alex@1"].st
	if _, err := x.command("Alex@1", "Alex", battleHero+1); err != nil {
		t.Fatal(err)
	}
	if v := x.f["Alex@1"].st; v.Mag <= cael.Mag || v.HP >= cael.HP || !v.spec["focus"] {
		t.Errorf("Veyra after Cael: %+v, %+v", v, cael)
	}
}
