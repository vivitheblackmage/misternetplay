package main

import (
	"encoding/binary"
	"fmt"
	"math"
)

// Levels (ROADMAP E5b, research/bossfight-nivaer.md; the user 2026-11-27:
// "ja till nivåerna"): a player's level, 1 to 99, grows with the XP of
// every boss fight they are in: a share for being in it, a share by what
// they did, a bonus for a victory, more against a boss above their level
// and less below. A boss has a level of its own (bossEvent.Level).

const (
	levelMax       = 99
	bossLevelFirst = 5 // a boss's level when none is set
)

// fightWorth: what a fight against a boss of level b is worth in all.
func fightWorth(b int) float64 {
	return 20 + 8*float64(b) + float64(b*b)/2
}

// fightXP: what one of level l earns in a fight against a boss of level b:
// 40 % of its worth for being in it, 40 % by what they did (their share
// of the best one's, 0-1), 20 % for a victory; times 1 + 5 % a level the
// boss is above them (twice at most), 1 - 10 % a level below (a tenth at
// least).
func fightXP(b, l int, did float64, won bool) int {
	k := 0.4 + 0.4*min(1, max(0, did))
	if won {
		k += 0.2
	}
	switch {
	case l > b:
		k *= max(0.1, 1-0.1*float64(l-b))
	case b > l:
		k *= min(2, 1+0.05*float64(b-l))
	}
	return max(1, int(fightWorth(b)*k+0.5))
}

// levelNeed: the XP from level l to the next: about one fight on its own
// level at first, two at 10, four at 30, ten at the top.
func levelNeed(l int) int {
	return int(fightWorth(l)*(1+float64(l)/10) + 0.5)
}

// level: the record's level (levelStart when it has none, or less).
func (r *heroRecord) level() int {
	return min(max(r.Level, levelStart), levelMax)
}

// gainXP: n XP on the record, its level up as far as they reach; the levels
// it went up.
func (r *heroRecord) gainXP(n int) int {
	lv, up := r.level(), 0
	r.XP += max(0, n)
	for lv < levelMax && r.XP >= levelNeed(lv) {
		r.XP -= levelNeed(lv)
		lv++
		up++
	}
	if lv >= levelMax {
		r.XP = 0
	}
	r.Level = lv
	return up
}

// levelLine: "level 7 (120 of 520 XP to 8)", or "level 99".
func (r *heroRecord) levelLine() string {
	if r.level() >= levelMax {
		return fmt.Sprintf("level %d", levelMax)
	}
	return fmt.Sprintf("level %d (%d of %d XP to %d)", r.level(), r.XP, levelNeed(r.level()), r.level()+1)
}

// level: the boss's level (bossLevelFirst when none is set).
func (e *bossEvent) level() int {
	if e == nil || e.Level < 1 {
		return bossLevelFirst
	}
	return min(e.Level, levelMax)
}

// The fight's numbers by level (the user's material,
// research/bossfight-skalning-underlag.md): HP and MP from its table by
// level times the class's multipliers, physical damage growing with the
// level squared, magic with the level, defence as (255 - Def) / 256; a
// boss's blows as a share of the HP of a player on its level (the
// material's section 7: a usual blow 15-25 %; here 16 %).

const levelStart = 5 // a new player's level (the material's first boss)

var levelHP = [][2]int{{1, 45}, {5, 120}, {10, 280}, {20, 650}, {30, 1250}, {40, 2100}, {50, 3200}, {60, 4500}, {70, 6000}, {80, 7500}, {90, 8800}, {99, 9999}}
var levelMP = [][2]int{{1, 15}, {5, 30}, {10, 60}, {20, 120}, {30, 210}, {40, 330}, {50, 450}, {60, 570}, {70, 690}, {80, 810}, {90, 920}, {99, 999}}

// tableAt: the table's value at level l, a straight line between its points.
func tableAt(t [][2]int, l int) float64 {
	l = min(max(l, t[0][0]), t[len(t)-1][0])
	for i := 1; i < len(t); i++ {
		if l <= t[i][0] {
			a, b := t[i-1], t[i]
			return float64(a[1]) + float64(b[1]-a[1])*float64(l-a[0])/float64(b[0]-a[0])
		}
	}
	return float64(t[len(t)-1][1])
}

// heroClass: the material's class a fighter's gear makes them.
type heroClass struct {
	Name   string
	HP, MP float64
	Str    bool // grows in strength (else in magic)
}

var (
	classKnight = heroClass{"Knight", 1.40, 0.50, true}
	classHealer = heroClass{"Healer", 0.90, 1.50, false}
	classMage   = heroClass{"Mage", 0.80, 1.40, false}
	classHybrid = heroClass{"Hybrid", 1.00, 1.00, true}
)

// classOf: taunt a Knight, heal a Healer, more magic than strength from the
// gear a Mage, else a Hybrid.
func classOf(s stats, gearStr, gearMag int) heroClass {
	switch {
	case s.spec["taunt"]:
		return classKnight
	case s.spec["heal"]:
		return classHealer
	case gearMag > gearStr:
		return classMage
	}
	return classHybrid
}

// physDamage: a blow: weapon power + L² x A / 256 x 1.5, A = weapon power +
// 2 x strength (that at most 255); the weapon's power (weaponPower, the
// iron sword's; refining adds to it: bsx_refine.go).
func physDamage(l, str, wp int) float64 {
	a := float64(wp + min(2*str, 255))
	return float64(wp) + float64(l*l)*a/256*1.5
}

// spellPower: a spell's power at level l (its tier grows with the level:
// 5.5 at 5, 28 at 50: as strong as a blow up there, stronger below).
func spellPower(l int) float64 { return 3 + 0.5*float64(l) }

// magicDamage: 4P + L x M x P / 32.
func magicDamage(l, mag int, p float64) float64 {
	return 4*p + float64(l)*float64(mag)*p/32
}

// defFactor: what is left of a hit after a defence (gear's DEF counts
// three times on the material's 0-255 scale; 240 at most).
func defFactor(def int) float64 {
	return float64(255-min(240, 3*max(0, def))) / 256
}

// bossBlow: a boss move's damage before the target's defence: 16 % of the
// HP of a player on its level (the material's usual blow, 15-25 %; the
// fight as it was: 25 of 150), times the move's and the phase's power,
// times its attack (or magic) / 25.
func bossBlow(level int, atk, movePower, phasePower int) float64 {
	return tableAt(levelHP, level) * 0.16 * float64(movePower) / 100 * float64(phasePower) / 100 * float64(atk) / 25
}

// bossHPFor: the HP that makes a fight about 3 to 5 minutes for players on
// the boss's level: 1000 on level 5, then (level / 5)^1.75 times that
// (11300 on 20, 23000 on 30, 56200 on 50: near the material's table), at
// most 100000; checked by TestFightPace.
func bossHPFor(level int) int {
	v := 1000 * math.Pow(float64(max(1, level))/levelStart, 1.75)
	return min(100000, int(v/50+0.5)*50)
}

// strAt, magAt: a class's strength and magic at a level: the base, a point
// every 5 levels, another for the class's own.
func strAt(l int, c heroClass, base int) int {
	n := base + l/5
	if c.Str {
		n += l / 5
	}
	return n
}

func magAt(l int, c heroClass, base int) int {
	n := base + l/5
	if !c.Str {
		n += l / 5
	}
	return n
}

// heroLooks: the four heroes in four colours each (the wardrobe, ROADMAP
// E5a): palette hero*4+look of 16 BGR555 words; look 0 as drawn, looks 1-3
// the hero's costume (its colours in heroCostume) in another colour, its
// light and dark kept; skin, hair and outlines stay. base: the four
// palettes as drawn (4 x 32 bytes).
func heroLooks(base []byte) []byte {
	out := make([]byte, 0, 16*32)
	for h := 0; h < 4; h++ {
		c := heroCostume[h]
		for look := 0; look < 4; look++ {
			for i := 0; i < 16; i++ {
				w := binary.LittleEndian.Uint16(base[h*32+i*2:])
				if look > 0 && i > 0 {
					w = c.recolour(w, c.To[look-1])
				}
				out = binary.LittleEndian.AppendUint16(out, w)
			}
		}
	}
	return out
}

// costume: what of a hero's colours is its costume (hues from Lo to Hi
// degrees, round past 360 when Lo > Hi, values from VLo to VHi, 0-1), the
// hues it takes in looks 1-3 (-1: grey) and its saturation in them (times
// Sat: a pale armour stronger in red, bright leather calmer in green).
type costume struct {
	Lo, Hi, VLo, VHi, Sat float64
	To                    [3]float64
}

var heroCostume = [4]costume{
	{200, 300, 0.2, 1, 1.4, [3]float64{352, 135, -1}}, // Cael: his blue armour: crimson, green, steel
	{260, 335, 0.2, 1, 1, [3]float64{215, 135, 355}},  // Veyra: her violet: blue, green, red
	{0, 40, 0.2, 0.6, 0.7, [3]float64{130, 215, -1}},  // Brann: his dark leather: green, blue, grey
	{325, 15, 0.2, 1, 1, [3]float64{215, 275, 35}},    // Astra: her red cloth: blue, violet, amber
}

// recolour: a BGR555 colour of the costume in hue to (its saturation and
// value kept; to < 0: grey), others as they are.
func (c costume) recolour(w uint16, to float64) uint16 {
	r, g, b := float64(w&31)/31, float64(w>>5&31)/31, float64(w>>10&31)/31
	hi, lo := max(r, g, b), min(r, g, b)
	if hi < c.VLo || hi > c.VHi || hi-lo < 0.15*hi {
		return w
	}
	var h float64
	switch hi {
	case r:
		h = math.Mod((g-b)/(hi-lo)+6, 6)
	case g:
		h = (b-r)/(hi-lo) + 2
	default:
		h = (r-g)/(hi-lo) + 4
	}
	h *= 60
	if c.Lo <= c.Hi && (h < c.Lo || h > c.Hi) || c.Lo > c.Hi && h < c.Lo && h > c.Hi {
		return w
	}
	s, v := min(1, (hi-lo)/hi*c.Sat), hi
	if to < 0 {
		s, to = (hi-lo)/hi*0.15, 210
	}
	return hsv555(to, s, v)
}

// hsv555: a hue (degrees), saturation and value (0-1) as BGR555.
func hsv555(h, s, v float64) uint16 {
	h = math.Mod(h+360, 360)
	c := v * s
	x := c * (1 - math.Abs(math.Mod(h/60, 2)-1))
	var r, g, b float64
	switch {
	case h < 60:
		r, g = c, x
	case h < 120:
		r, g = x, c
	case h < 180:
		g, b = c, x
	case h < 240:
		g, b = x, c
	case h < 300:
		r, b = x, c
	default:
		r, b = c, x
	}
	m := v - c
	to5 := func(f float64) uint16 { return uint16(min(31, max(0, math.Round((f+m)*31)))) }
	return to5(r) | to5(g)<<5 | to5(b)<<10
}
