package main

import (
	"errors"
	"fmt"
	"time"
)

// Spells (ROADMAP E7, research/spells.md; the user 2026-11-29: "i shoppen
// kan sätta spells på sin gubbe ... ett visst antal spells så det blir lite
// variation i fighterna ... lite taktik", "lägg gärna på fler spells"): a
// player owns spells (Fire, Ice, Bolt, Cure and Life everyone's, the rest
// bought with shards in the armory) and wears four (spellSlots), the same in
// the boss fight and the arena's duel. In the catalog they follow the gear
// (slot 3, the armory's SPELLS row), so the armory's wear and buy channels
// take them: one owned goes on or off, one not owned is bought and put on.

const spellSlots = 4

// the spells (their ids in the packets and the program's tables)
const (
	spFire = iota
	spIce
	spBolt
	spHoly
	spDrain
	spPoison
	spSlow
	spSilence
	spCure
	spRegen
	spHaste
	spLife
	spDispel
	spCount
)

// a spell's target
const (
	tgFoe    = iota // the boss (or a part of it); the other in a duel
	tgFriend        // a friend up; oneself in a duel
	tgFallen        // a friend knocked out (none in a duel)
)

type spellDef struct {
	ID     string // "spell-" + this in heroRecord.Owned; this in heroRecord.Spells
	Name   string // (10 characters)
	Tag    string // the armory's word (8)
	Price  int    // shards; 0 everyone's
	MP     int    // the boss fight's
	DuelMP int    // the duel's: 64ths of the level's MP table (duelCost); 0 not in a duel
	Target int
	Elem   int // a damage spell's element (elPhys: none)
}

var spells = [spCount]spellDef{
	spFire:    {"fire", "Fire", "FIRE", 0, 8, 8, tgFoe, elFire},
	spIce:     {"ice", "Ice", "ICE", 0, 8, 8, tgFoe, elIce},
	spBolt:    {"bolt", "Bolt", "BOLT", 0, 8, 8, tgFoe, elBolt},
	spHoly:    {"holy", "Holy", "HOLY", 45, 12, 12, tgFoe, elHoly},
	spDrain:   {"drain", "Drain", "DRAIN", 35, 10, 9, tgFoe, elPhys},
	spPoison:  {"poison", "Poison", "POISON", 25, 8, 7, tgFoe, elPhys},
	spSlow:    {"slow", "Slow", "SLOW", 30, 8, 7, tgFoe, elPhys},
	spSilence: {"silence", "Silence", "SILENCE", 30, 8, 7, tgFoe, elPhys},
	spCure:    {"cure", "Cure", "HEAL", 0, 6, 8, tgFriend, elPhys},
	spRegen:   {"regen", "Regen", "REGEN", 30, 8, 8, tgFriend, elPhys},
	spHaste:   {"haste", "Haste", "HASTE", 40, 10, 8, tgFriend, elPhys},
	spLife:    {"life", "Life", "REVIVE", 0, 14, 0, tgFallen, elPhys},
	spDispel:  {"dispel", "Dispel", "DISPEL", 35, 8, 6, tgFoe, elPhys},
}

// defaultSpells: what a player wears until they choose (a friend can be
// brought back in the boss fight).
var defaultSpells = []int{spFire, spIce, spCure, spLife}

// maxGear: the gear's items at most (the catalog's 64 hold the spells too).
const maxGear = 64 - spCount

// spellOf: a spell by its id, -1 none.
func spellOf(id string) int {
	for k, s := range spells {
		if s.ID == id {
			return k
		}
	}
	return -1
}

// ownsSpell: r has spell k (locked).
func ownsSpell(r *heroRecord, k int) bool {
	if k < 0 || k >= spCount {
		return false
	}
	if spells[k].Price == 0 {
		return true
	}
	for _, id := range r.Owned {
		if id == "spell-"+spells[k].ID {
			return true
		}
	}
	return false
}

// wornSpells: the spells r wears, in their order (at most spellSlots, owned
// ones; the default before they choose) (locked).
func wornSpells(r *heroRecord) []int {
	if r.Spells == nil {
		return append([]int(nil), defaultSpells...)
	}
	var out []int
	for _, id := range r.Spells {
		if k := spellOf(id); k >= 0 && ownsSpell(r, k) && len(out) < spellSlots {
			out = append(out, k)
		}
	}
	return out
}

// wearSpell: spell k on r, or off when it is worn (buy: pay for it first when
// it is not theirs) (locked); what happened.
func wearSpell(r *heroRecord, k int, buy bool, who string) (string, error) {
	s := spells[k]
	what := ""
	if !ownsSpell(r, k) {
		if !buy {
			return "", errors.New("not theirs")
		}
		if r.Shards < s.Price {
			return "", errors.New("not enough shards")
		}
		r.Shards -= s.Price
		r.Owned = append(r.Owned, "spell-"+s.ID)
		what = fmt.Sprintf("%s buys %s for %d", who, s.Name, s.Price)
	}
	worn := wornSpells(r)
	ids := []string{}
	off := false
	for _, w := range worn {
		if w == k {
			off = true
			continue
		}
		ids = append(ids, spells[w].ID)
	}
	if off && what == "" {
		r.Spells = ids
		return fmt.Sprintf("%s takes %s off", who, s.Name), nil
	}
	if !off {
		if len(worn) >= spellSlots {
			if what != "" { // bought, not worn: four already
				return what, nil
			}
			return "", fmt.Errorf("%d spells worn: take one off first", spellSlots)
		}
		ids = append(ids, s.ID)
	}
	r.Spells = ids
	if what == "" {
		what = fmt.Sprintf("%s wears %s", who, s.Name)
	}
	return what, nil
}

// spellCatalog: the spells' records in the catalog, after the gear's (32
// bytes each as an item's: name, tag, slot 3, price, then the spell's id, its
// MP in the boss fight, its target and its MP in a duel (64ths; 0 none)).
func spellCatalog(out []byte) {
	for k, s := range spells {
		p := out[32*k:]
		for i := 0; i < 18; i++ {
			p[i] = ' '
		}
		copy(p[0:10], viewChars(s.Name))
		copy(p[10:18], viewChars(s.Tag))
		p[18] = 3
		p[19], p[20] = byte(s.Price), byte(s.Price>>8)
		p[21], p[22], p[23], p[24] = byte(k), byte(s.MP), byte(s.Target), byte(s.DuelMP)
		if s.Elem > 0 {
			p[29] = byte(s.Elem)
		}
	}
}

// cast: a spell after the first five in the boss fight (locked; f has paid,
// a is named): Holy and Drain on the boss (a part), Poison, Slow and Silence
// on it, Dispel its barrier and regeneration, Haste and Regen on a friend
// (who).
func (x *battle) cast(e *bossEvent, d *bossDef, f, who *fighter, a *battleAction, k int, now time.Time, part int) {
	base := magicDamage(f.st.Level, f.st.Mag, spellPower(f.st.Level))
	switch k {
	case spHoly:
		a.Kind = actHoly
		x.strike(e, d, f, a, elHoly, true, base*1.25, 100, now, part)
	case spDrain:
		a.Kind = actDrain
		x.strike(e, d, f, a, elNone, true, base*0.7, 100, now, part)
		if n := min(a.Amount/2, f.st.HP-f.HP); n > 0 && f.KO.IsZero() { // half of it to its caster
			f.HP += n
			f.healed += n
		}
	case spPoison, spSlow, spSilence:
		a.Kind, a.Targets = actHex, []int{0}
		switch k {
		case spPoison: // 0.12 of a spell's bite (its MDEF) every 2 s for 30 s
			p := &d.Phases[x.phase]
			if !now.Before(x.hex.poison) {
				x.hex.poisonAt = now
			}
			x.hex.poison, x.hex.by = now.Add(30*time.Second), f
			x.hex.bite = max(1, int(base*0.12*float64(100-p.MDef)/100+0.5))
			a.Flags = stPoison
		case spSlow:
			x.hex.slow, a.Flags = now.Add(15*time.Second), stSlow
		case spSilence:
			x.hex.silence, a.Flags = now.Add(12*time.Second), stSilence
		}
		f.threat += 20
		x.deed(*a)
	case spDispel:
		a.Kind, a.Targets = actDispel, []int{0}
		if x.barrier != "" {
			x.barrier, x.barHits = "", 0
		}
		if p := &d.Phases[x.phase]; p.Regen > 0 {
			x.seared = now.Add(20 * time.Second)
		}
		f.threat += 20
		x.deed(*a)
	case spHaste:
		who.haste, who.slow = now.Add(20*time.Second), time.Time{}
		who.Ready = minTime(who.Ready, now.Add(atbOf(who, now))) // (its bar from now at the new pace)
		a.Kind, a.Targets = actHaste, []int{who.id}
		x.deed(*a)
	case spRegen:
		if !now.Before(who.regen) {
			who.regenAt = now
		}
		who.regen = now.Add(30 * time.Second)
		a.Kind, a.Targets = actRegen, []int{who.id}
		x.deed(*a)
	}
}

func minTime(a, b time.Time) time.Time {
	if b.Before(a) {
		return b
	}
	return a
}

// silenced: a player's Silence on the boss (locked).
func (x *battle) silenced() bool {
	return x.now().Before(x.hex.silence)
}

// hexed: a move Silence takes from the boss: its magic (a charge, a barrier,
// a status, its healing, a dispel, a magic blow).
func hexed(m *bossMove) bool {
	switch m.Kind {
	case "charge", "barrier", "status", "heal", "dispel":
		return true
	}
	return m.Magic
}

// hexBites: the boss's poison bites, every 2 s (locked); true when it fell.
func (x *battle) hexBites(e *bossEvent, now time.Time) bool {
	h := &x.hex
	if h.bite == 0 || h.by == nil {
		return false
	}
	if now.Sub(h.poisonAt) > 10*time.Second { // (away a while: not a storm of old bites)
		h.poisonAt = now.Add(-2 * time.Second)
	}
	for !h.poisonAt.After(h.poison) && now.Sub(h.poisonAt) >= 2*time.Second {
		h.poisonAt = h.poisonAt.Add(2 * time.Second)
		if h.poisonAt.After(h.poison) {
			break
		}
		_, fell := x.b.damage(h.by.Name, toPool(h.bite, x.party(now)))
		h.by.dealt += h.bite
		if fell {
			x.deed(battleAction{Who: h.by.id, Kind: actDefeat, Name: "Defeated!"})
			h.bite = 0
			return true
		}
	}
	return false
}

// hexFlags: the spells on the boss in the packet (byte 487: 1 poisoned, 2
// slowed, 4 silenced).
func (x *battle) hexFlags(now time.Time) byte {
	var b byte
	if now.Before(x.hex.poison) && x.hex.bite > 0 {
		b |= 1
	}
	if now.Before(x.hex.slow) {
		b |= 2
	}
	if now.Before(x.hex.silence) {
		b |= 4
	}
	return b
}

// the duel's spells (research/spells.md): their times
const (
	duelPoisonFor  = 20 * time.Second // 3 % of the HP every 2 s
	duelSlowFor    = 15 * time.Second // the bar twice as long
	duelSilenceFor = 10 * time.Second // no spells
	duelHasteFor   = 20 * time.Second // the bar half as long
	duelRegenFor   = 20 * time.Second // 2 % of the HP every 2 s
)

// cast: a duel's spell after the first ones lands (locked): Holy and Drain
// hurt the other (Reflect sends them back; Drain heals by half whom it was cast for),
// Poison, Slow and Silence on the other (sent back too; a Ribbon keeps all
// three off, a Haste Pin Slow), Haste and Regen on oneself, Dispel takes the
// other's Reflect, Protect, Shell, Haste and Regen (Reflect does not send it
// back).
func (h *duelHall) cast(m *duelMatch, i, k int, t time.Time, roll func() float64) {
	d, o := m.side[i], m.side[1-i]
	target, ti, flags := o, 1-i, 0
	if k != spDispel && spells[k].Target == tgFoe && t.Before(o.reflect) { // back on its caster
		o.reflect = time.Time{}
		target, ti, flags = d, i, dfReflected
	}
	base := magicDamage(d.st.Level, d.st.Mag, spellPower(d.st.Level)) * spellScale(max(d.st.Level, 1))
	if d.st.spec["focus"] {
		base *= 1.10
	}
	deed := duelDeed{Who: i, Target: ti, Name: spells[k].Name}
	switch k {
	case spHoly, spDrain:
		n := base * roll() * defFactor(target.st.MDef)
		deed.Kind = dkHoly
		if k == spHoly { // (a duel has no elements: a little more than Fire, half its MP again)
			n *= 1.15
		} else {
			n *= 0.7
			deed.Kind = dkDrain
		}
		if t.Before(target.shell) {
			n /= 2
			flags |= dfHalved
		}
		amt := max(1, int(n+0.5))
		target.HP = max(0, target.HP-amt)
		if k == spDrain { // half of it to whom it was not cast on (its caster, or the Reflect's wearer)
			to := m.side[1-ti]
			to.HP = min(to.st.HP, to.HP+amt/2)
		}
		deed.Amount = amt
	case spPoison, spSlow, spSilence:
		deed.Kind = map[int]int{spPoison: dkPoison, spSlow: dkSlow, spSilence: dkSilence}[k]
		switch {
		case target.st.spec["ribbon"], k == spSlow && target.st.spec["haste"]:
			flags |= dfNone
		case k == spPoison:
			if !t.Before(target.poison) {
				target.poisonAt = t
			}
			target.poison = t.Add(duelPoisonFor)
		case k == spSlow:
			target.slow, target.haste = t.Add(duelSlowFor), time.Time{}
		case k == spSilence:
			target.silence = t.Add(duelSilenceFor)
		}
	case spHaste:
		d.haste, d.slow = t.Add(duelHasteFor), time.Time{}
		deed.Kind, deed.Target = dkHaste, i
	case spRegen:
		if !t.Before(d.regen) {
			d.regenAt = t
		}
		d.regen = t.Add(duelRegenFor)
		deed.Kind, deed.Target = dkRegen, i
	case spDispel:
		o.reflect, o.protect, o.shell, o.haste, o.regen = time.Time{}, time.Time{}, time.Time{}, time.Time{}, time.Time{}
		deed.Kind = dkDispel
	}
	deed.Flags = flags
	h.deed(m, deed)
}

// ticks: the duel's poison and Regen up to now (locked): a bite of 3 % of
// the HP (it leaves 1 at least), a mend of 2 %, every 2 s while they last.
func (h *duelHall) ticks(m *duelMatch, now time.Time) {
	if m.over || now.Before(m.start) {
		return
	}
	for _, d := range m.side {
		for !d.poisonAt.IsZero() && !now.Before(d.poisonAt.Add(2*time.Second)) && !d.poisonAt.Add(2*time.Second).After(d.poison) {
			d.poisonAt = d.poisonAt.Add(2 * time.Second)
			if d.HP > 0 {
				d.HP = max(1, d.HP-max(1, d.st.HP*3/100))
			}
		}
		for !d.regenAt.IsZero() && !now.Before(d.regenAt.Add(2*time.Second)) && !d.regenAt.Add(2*time.Second).After(d.regen) {
			d.regenAt = d.regenAt.Add(2 * time.Second)
			if d.HP > 0 {
				d.HP = min(d.st.HP, d.HP+max(1, d.st.HP*2/100))
			}
		}
	}
}
