package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
)

// Gear that grows (the user 2026-11-28: "se till att items och sånt skalar
// ordentligt, man ska bli belönad att lvla upp och skaffa gear", for the boss
// fight now and the arena's PvP later): every item a player owns can be
// refined +1 to +9 in the armory, with shards, each step on a higher level
// (+1 on 5, +2 on 15 .. +9 on 85); each step adds half of the item's own
// bonuses again (+9: 5.5 times them; its drawbacks stay as they are) and a
// weapon 2 power. A weapon's power is in every blow (physDamage), so up there
// the weapon is what hits. The shards a fight gives grow with the boss's
// level (shardScale), so the dearer steps come within reach.

const (
	refineMax   = 9
	weaponPower = 10 // a weapon's power when its item gives none (the iron sword's)
)

// refineSteps: a step's cost in the item's refine base (its price, at least
// 20; a boss's own 60) in fives: about n^1.5 times the base (the program
// multiplies the same bytes: battle.s rcost).
var refineSteps = [refineMax + 1]int{0, 5, 14, 26, 40, 56, 74, 92, 113, 135}

// refineLevel: the level a player needs for step n.
func refineLevel(n int) int { return 5 + 10*(n-1) }

// refineBase: what an item's steps cost per unit (a multiple of 5, at most
// 1275: the catalog's byte times 5).
func refineBase(g gearItem) int {
	b := g.Price
	switch {
	case b < 0:
		b = 60
	case b < 20:
		b = 20
	}
	return min(1275, (b+4)/5*5)
}

// refineCost: the shards for step n of item g.
func refineCost(g gearItem, n int) int {
	if n < 1 || n > refineMax {
		return 0
	}
	return refineBase(g) / 5 * refineSteps[n]
}

// refined: item g on step n: its bonuses half again a step, a weapon's power
// 2 a step.
func refined(g gearItem, n int) gearItem {
	n = min(max(n, 0), refineMax)
	up := func(v int) int {
		if v <= 0 {
			return v
		}
		return v * (2 + n) / 2
	}
	g.Str, g.Mag, g.Def, g.MDef = up(g.Str), up(g.Mag), up(g.Def), up(g.MDef)
	g.Spd, g.Lck, g.HP, g.MP = up(g.Spd), up(g.Lck), up(g.HP), up(g.MP)
	if g.Slot == "weapon" {
		if g.Power == 0 {
			g.Power = weaponPower
		}
		g.Power += 2 * n
	}
	return g
}

// shardScale: a fight's shards by its boss's level: (level / 5)^0.9 (1 on 5,
// 2.7 on 15, 7.9 on 50, 12.8 on 85).
func shardScale(level int) float64 {
	return math.Pow(float64(max(level, levelStart))/levelStart, 0.9)
}

// power: one number for a hero (the armory shows it; the arena's ranks may
// weigh by it): the stats, HP / 10, MP / 5 and the weapon's power twice.
func (s stats) power() int {
	return s.Str + s.Mag + s.Def + s.MDef + s.Spd + s.Lck + s.HP/10 + s.MP/5 + 2*s.WP
}

var classIndex = map[string]byte{"Hybrid": 0, "Knight": 1, "Healer": 2, "Mage": 3}

// armoryStats: the player's stats in the packet for the armory's page
// (472-485): HP, MP (16 bits), STR, MAG, DEF, MDEF, SPD, LCK (at most 255),
// power (16 bits), class, the weapon's power.
func armoryStats(out []byte, s stats) {
	binary.LittleEndian.PutUint16(out[472:], uint16(s.HP))
	binary.LittleEndian.PutUint16(out[474:], uint16(s.MP))
	for k, v := range []int{s.Str, s.Mag, s.Def, s.MDef, s.Spd, s.Lck} {
		out[476+k] = byte(min(255, max(0, v)))
	}
	binary.LittleEndian.PutUint16(out[482:], uint16(min(65535, s.power())))
	out[484] = classIndex[s.Class]
	out[485] = byte(min(255, s.WP))
}

// fightOver: the results' window after a fight (488-491): the time from
// its first blow to its end in seconds (a rush: its run's), the levels it
// brought, the level now.
func fightOver(out []byte, e *bossEvent, w battleReward, a *armory, me *fighter) {
	from, to := e.FirstAt, e.DoneAt
	if e.rush() && !e.RunAt.IsZero() {
		from = e.RunAt
	}
	if !from.IsZero() && to.After(from) {
		binary.LittleEndian.PutUint16(out[488:], uint16(min(65535, int(to.Sub(from).Seconds()+0.5))))
	}
	out[490] = byte(min(255, w.Up))
	if me != nil {
		if r, ok := a.peek(me.Name); ok {
			out[491] = byte(r.level())
		}
	}
}

// refine: item i a step up for f (in the armory): theirs, below +9, on the
// level the step needs, the shards paid.
func (x *battle) refine(voter, name string, i int) (string, error) {
	x.mu.Lock()
	defer x.mu.Unlock()
	now := x.now()
	x.step(now)
	f := x.fighter(voter, name, now)
	f.Seen = now
	if f.In {
		return "", errors.New("in the fight: refining is for the armory")
	}
	even := x.evenLevel()
	a := x.arm
	a.mu.Lock()
	defer a.mu.Unlock()
	if i < 0 || i >= len(a.Gear) {
		return "", errors.New("no such item")
	}
	r := a.record(f.Name)
	g := a.Gear[i]
	if !a.owns(r, i) {
		return "", errors.New("not theirs")
	}
	n := r.Refine[g.ID] + 1
	switch {
	case n > refineMax:
		return "", errors.New("refined all it can be")
	case r.level() < refineLevel(n):
		return "", fmt.Errorf("+%d needs level %d", n, refineLevel(n))
	case r.Shards < refineCost(g, n):
		return "", errors.New("not enough shards")
	}
	r.Shards -= refineCost(g, n)
	if r.Refine == nil {
		r.Refine = map[string]int{}
	}
	r.Refine[g.ID] = n
	f.st = a.statsOf(r, fightLevel(r, even))
	f.HP, f.MP = f.st.HP, f.st.MP
	return fmt.Sprintf("%s refines %s to +%d for %d", f.Name, g.Name, n, refineCost(g, n)), a.saveHeroes()
}

// heroTrait: what a hero brings (the user 2026-11-28: "de olika karaktärerna
// har ingen som helst olika attribut, det spelar ju inte roll vad man
// väljer", "det kan skilja lite på hjältarna iaf"): a little more of some
// stats and less of others, and a knack in the fight. The gear still makes
// the class (classOf); the hero leans it. battle.s heroln shows the same.
type heroTrait struct {
	HP, MP                        float64 // times
	Str, Mag, Def, MDef, Spd, Lck int
	Knack                         string // its stats.spec key
}

var heroTraits = [4]heroTrait{
	{HP: 1.10, MP: 0.90, Mag: -2, Def: 2, MDef: -1, Knack: "bulwark"},         // Cael, the knight: guarding, blows a third lighter again
	{HP: 0.95, MP: 1.15, Str: -2, Mag: 2, MDef: 1, Knack: "focus"},            // Veyra, the mage: spells a tenth harder
	{HP: 1, MP: 1, Str: -1, Mag: -2, MDef: -1, Spd: 2, Lck: 3, Knack: "keen"}, // Brann, the ranger: critical blows 5 % more often
	{HP: 1, MP: 1.05, Str: -2, Mag: 2, MDef: 1, Lck: -1, Knack: "mend"},       // Astra, the cleric: heals 15 % more
}

// trait: hero h's (0-3; another: none)
func trait(h int) heroTrait {
	if h < 0 || h >= len(heroTraits) {
		return heroTrait{HP: 1, MP: 1}
	}
	return heroTraits[h]
}
