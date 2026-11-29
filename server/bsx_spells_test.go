package main

import (
	"encoding/binary"
	"fmt"
	"math/rand"
	"os"
	"strings"
	"testing"
	"time"
)

// TestSpellArmory: the spells in the armory (ROADMAP E7): everyone's five
// owned, the default four worn (the packet's 500-503), the others bought with
// shards and put on (the wear and buy channels after the gear's), one worn
// taken off, at most four worn (one bought then is not worn), not in the
// fight; the catalog's records after the gear's.
func TestSpellArmory(t *testing.T) {
	ff := newFight(t)
	x, b, a := ff.x, ff.b, ff.arm
	b.set("Seraph", 3000, ff.clock, 2, nil, "seraph")
	b.setMech("seraph")
	n := len(a.Gear)
	worn := func() []int {
		p := x.packet("Ann", "1")
		var out []int
		for _, v := range p[500:504] {
			if v != 255 {
				out = append(out, int(v))
			}
		}
		return out
	}
	owned := func(k int) bool {
		p := x.packet("Ann", "1")
		i := n + k
		return p[392+i/8]&(1<<(i%8)) != 0
	}
	if w := worn(); len(w) != 4 || w[0] != spFire || w[1] != spIce || w[2] != spCure || w[3] != spLife {
		t.Fatalf("the default: %v", w)
	}
	if !owned(spBolt) || !owned(spLife) || owned(spHoly) {
		t.Errorf("owned: bolt %v life %v holy %v", owned(spBolt), owned(spLife), owned(spHoly))
	}
	if _, err := x.command("Ann@1", "Ann", battleBuy+n+spHoly); err == nil {
		t.Error("Holy bought with no shards")
	}
	if what, err := x.command("Ann@1", "Ann", battleEquip+n+spBolt); err == nil {
		t.Errorf("a fifth worn: %q", what)
	}
	if what, err := x.command("Ann@1", "Ann", battleEquip+n+spIce); err != nil || !strings.Contains(what, "takes Ice off") {
		t.Errorf("off: %q %v", what, err)
	}
	a.give("Ann", 50)
	if what, err := x.command("Ann@1", "Ann", battleBuy+n+spHoly); err != nil || !strings.Contains(what, "buys Holy for 45") {
		t.Fatalf("buy: %q %v", what, err)
	}
	p := x.packet("Ann", "1")
	if w := worn(); len(w) != 4 || w[3] != spHoly || !owned(spHoly) || binary.LittleEndian.Uint16(p[390:]) != 5 {
		t.Errorf("after buying Holy: worn %v, shards %d", w, binary.LittleEndian.Uint16(p[390:]))
	}
	a.give("Ann", 40)
	if what, err := x.command("Ann@1", "Ann", battleBuy+n+spHaste); err != nil || !strings.Contains(what, "buys Haste") || !owned(spHaste) {
		t.Errorf("bought with four worn: %q %v", what, err)
	}
	if w := worn(); len(w) != 4 || w[3] != spHoly {
		t.Errorf("a fifth put on: %v", w)
	}
	if _, err := x.command("Ann@1", "Ann", battleEquip+n+spHaste); err == nil {
		t.Error("Haste on over four")
	}
	x.command("Ann@1", "Ann", battleEquip+n+spFire)
	x.command("Ann@1", "Ann", battleEquip+n+spHaste)
	if w := worn(); len(w) != 4 || w[0] != spCure || w[3] != spHaste {
		t.Errorf("Fire off, Haste on: %v", w)
	}
	ff.join("Ann", "1")
	if _, err := x.command("Ann@1", "Ann", battleEquip+n+spHaste); err == nil {
		t.Error("spells changed in the fight")
	}
	c := a.catalog()
	h := c[16+32*(n+spDrain):]
	if strings.TrimSpace(string(h[:10])) != "Drain" || h[18] != 3 || binary.LittleEndian.Uint16(h[19:]) != 35 || h[21] != spDrain || h[22] != 10 || h[23] != tgFoe || h[24] != 9 {
		t.Errorf("Drain's record % x", h[:32])
	}
	if l := c[16+32*(n+spLife):]; l[23] != tgFallen || l[24] != 0 {
		t.Errorf("Life: target %d, duel MP %d", l[23], l[24])
	}
	// gear up to 64 less the spells
	if gearValid(make([]gearItem, maxGear+1)) == nil {
		t.Error("more gear than the catalog holds with the spells")
	}
}

// TestSpellFight: the worn spells in the boss fight (ROADMAP E7): cast by
// their place (cmdSlot + k), a spell not worn refused (by its place or its
// own command); Holy and Drain on the boss (Drain heals its caster), Poison
// biting it every 2 s for 30 s, Slow and Silence on it (no magic move while
// silenced), Dispel taking its barrier, Haste and Regen on a friend; the
// packet's spells on the boss (487) and the friend's statuses.
func TestSpellFight(t *testing.T) {
	noTraits(t)
	ff := newFight(t)
	x, b, a := ff.x, ff.b, ff.arm
	b.set("Seraph", 30000, ff.clock, 2, nil, "seraph")
	b.setMech("seraph")
	a.give("Ann", 500)
	n := len(a.Gear)
	x.packet("Ann", "1")
	for _, k := range []int{spFire, spIce, spLife, spCure} { // off: the default four
		x.command("Ann@1", "Ann", battleEquip+n+k)
	}
	for _, k := range []int{spHoly, spDrain, spPoison, spSilence} {
		if _, err := x.command("Ann@1", "Ann", battleBuy+n+k); err != nil {
			t.Fatalf("buy %s: %v", spells[k].Name, err)
		}
	}
	ann := ff.join("Ann", "1")
	bo := ff.join("Bo", "2")
	ff.ready(ann)
	if _, err := x.act("Ann@1", "Ann", cmdFire, 7); err == nil {
		t.Error("Fire, not worn")
	}
	left := func() int { e, _, _ := b.snapshot(); return e.Left }
	// Holy (place 0)
	ff.ready(ann)
	l0 := left()
	if what, err := x.act("Ann@1", "Ann", cmdSlot+0, 7); err != nil || lastDeed(x.packet("Ann", "1")).kind != actHoly || left() >= l0 || ann.MP != ann.st.MP-12 {
		t.Errorf("Holy: %q %v, took %d, MP %d", what, err, l0-left(), ann.MP)
	}
	// Drain (place 1): the boss hurt, Ann healed by half
	ff.ready(ann)
	ann.HP = 10
	l0 = left()
	x.act("Ann@1", "Ann", cmdSlot+1, 7)
	d := lastDeed(x.packet("Ann", "1"))
	if d.kind != actDrain || left() >= l0 || ann.HP != 10+d.amount/2 {
		t.Errorf("Drain: %+v, HP %d", d, ann.HP)
	}
	// Poison (place 2): 15 bites in 30 s, then none
	ff.ready(ann)
	x.act("Ann@1", "Ann", cmdSlot+2, 7)
	if p := x.packet("Ann", "1"); p[487]&1 == 0 || lastDeed(p).kind != actHex || lastDeed(p).flags != stPoison {
		t.Errorf("poisoned: %d %+v", p[487], lastDeed(p))
	}
	bite := x.hex.bite
	x.next = ff.clock.Add(time.Hour) // (the boss still: only its bites)
	l0 = left()
	for i := 0; i < 32; i++ {
		ff.clock = ff.clock.Add(time.Second)
		x.next = ff.clock.Add(time.Hour)
		x.packet("Bo", "2")
		x.packet("Ann", "1") // (both still there: the pool's share)
	}
	if got := l0 - left(); bite <= 0 || got != 15*toPool(bite, 2) || x.packet("Bo", "2")[487]&1 != 0 {
		t.Errorf("poison: %d taken, a bite %d (pool %d)", got, bite, toPool(bite, 2))
	}
	// Silence (place 3): no magic move while it lasts
	ff.ready(ann)
	x.act("Ann@1", "Ann", cmdSlot+3, 7)
	e, _, _ := b.snapshot()
	p := &x.b.defOf(e).Phases[max(0, x.phase)]
	for i := 0; i < 200; i++ {
		if m := x.pick(p); m != nil && hexed(m) {
			t.Fatalf("silenced, it picked %s (%s)", m.Name, m.Kind)
		}
	}
	if x.packet("Bo", "2")[487]&4 == 0 {
		t.Error("silenced: not in the packet")
	}
	// Bo: Haste, Regen on Ann, Dispel and Slow on the boss
	a.give("Bo", 500)
	x.mu.Lock()
	bo.In = false
	x.mu.Unlock()
	for _, k := range []int{spFire, spIce, spLife, spCure} {
		x.command("Bo@2", "Bo", battleEquip+n+k)
	}
	for _, k := range []int{spHaste, spRegen, spDispel, spSlow} {
		if _, err := x.command("Bo@2", "Bo", battleBuy+n+k); err != nil {
			t.Fatalf("Bo buys %s: %v", spells[k].Name, err)
		}
	}
	x.mu.Lock()
	bo.In = true
	x.mu.Unlock()
	slot := func(f *fighter) int { // Ann's place on Bo's screen
		v := x.view["Bo@2"]
		for i, id := range v {
			if id == f.id {
				return i
			}
		}
		return -1
	}
	ff.ready(bo)
	ann.slow = ff.clock.Add(time.Minute)
	if _, err := x.act("Bo@2", "Bo", cmdSlot+0, slot(ann)); err != nil || !ann.slow.IsZero() || atbOf(ann, ff.clock) != battleATB*20/time.Duration(10+ann.st.Spd)*2/3 {
		t.Errorf("Haste on Ann: %v, slow %v", err, ann.slow)
	}
	ff.ready(bo)
	ann.HP = 10
	x.act("Bo@2", "Bo", cmdSlot+1, slot(ann))
	if p := x.packet("Ann", "1"); p[56+12]&(stHaste|stRegen) != stHaste|stRegen {
		t.Errorf("Ann's statuses %d", p[56+12])
	}
	x.next = ff.clock.Add(time.Hour)
	for i := 0; i < 10; i++ {
		ff.clock = ff.clock.Add(time.Second)
		x.next = ff.clock.Add(time.Hour)
		x.packet("Ann", "1")
	}
	if ann.HP != 10+3*max(1, ann.st.HP*3/100) {
		t.Errorf("Regen: HP %d after 10 s (%d max)", ann.HP, ann.st.HP)
	}
	ff.ready(bo)
	x.barrier, x.barHits = "magic", 3
	x.act("Bo@2", "Bo", cmdSlot+2, 7)
	if x.barrier != "" || lastDeed(x.packet("Bo", "2")).kind != actDispel {
		t.Errorf("Dispel: barrier %q", x.barrier)
	}
	ff.ready(bo)
	x.act("Bo@2", "Bo", cmdSlot+3, 7)
	if x.packet("Bo", "2")[487]&2 == 0 {
		t.Error("slowed: not in the packet")
	}
	// silenced, a player casts none
	ff.ready(bo)
	bo.silence = ff.clock.Add(time.Minute)
	if _, err := x.act("Bo@2", "Bo", cmdSlot+3, 7); err == nil {
		t.Error("a spell while silenced")
	}
}

// TestSpellDuel: the worn spells in a duel (ROADMAP E7): by their place
// ($2F8B + k), their MP and spells in the packet (336-343; Life none for a
// duel), cast in 1.5 s and hidden from the other; Holy a quarter above Fire,
// Drain healing its caster by half (sent back: the other), Poison biting 3 % every
// 2 s for 20 s (1 HP left at least; Cure does not end it in a duel), Slow and Haste on the bar,
// Silence (no spells), Regen, Dispel taking the other's shields; the spells
// on each in the packet (29 of a block).
func TestSpellDuel(t *testing.T) {
	noTraits(t)
	df := newDuelFixture(t)
	a := df.arm
	a.mu.Lock()
	a.record("Alex").Spells = []string{"holy", "drain", "poison", "slow"}
	a.record("Alex").Owned = []string{"spell-holy", "spell-drain", "spell-poison", "spell-slow"}
	a.record("Bo").Spells = []string{"silence", "haste", "regen", "dispel"}
	a.record("Bo").Owned = []string{"spell-silence", "spell-haste", "spell-regen", "spell-dispel"}
	a.mu.Unlock()
	df.start()
	m := df.h.vis["Alex@1"].match
	al, bo := m.side[0], m.side[1]
	if al.Name != "Alex" {
		al, bo = bo, al
	}
	ready := func(d *duelist) {
		d.Ready, d.cast, d.MP = df.clock, -1, d.st.MP
	}
	land := func() { df.wait(duelCastTime); df.pkt("Alex", "1"); df.pkt("Bo", "2") }
	p := df.pkt("Alex", "1")
	if p[340] != spHoly || p[343] != spSlow || p[336] != byte(duelCmdCost(duelSpell+spHoly, al.st.Level)) || p[336] == 255 {
		t.Errorf("Alex's places: % x", p[336:344])
	}
	if _, err := df.h.command("Alex@1", "Alex", duelCmd+duelFire); err == nil {
		t.Error("Fire, not worn")
	}
	// Holy, hidden until it lands
	ready(al)
	if err := df.cmd("Alex", "1", duelCmd+duelSlot+0); err != nil {
		t.Fatal(err)
	}
	if pa, pb := df.pkt("Alex", "1"), df.pkt("Bo", "2"); pa[16+13] != byte(duelSpell+spHoly) || pb[48+13] != 255 || pb[48+11]&dsCasting == 0 {
		t.Errorf("the cast: mine %d, the other's %d (flags %d)", pa[16+13], pb[48+13], pb[48+11])
	}
	hp := bo.HP
	land()
	holy := hp - bo.HP
	if d := m.deeds[len(m.deeds)-1]; d.Kind != dkHoly || holy <= 0 {
		t.Errorf("Holy: %+v", d)
	}
	// Drain: Alex healed by what Bo lost
	ready(al)
	al.HP, hp = al.st.HP/2, bo.HP
	df.cmd("Alex", "1", duelCmd+duelSlot+1)
	land()
	if d := m.deeds[len(m.deeds)-1]; d.Kind != dkDrain || hp-bo.HP != d.Amount || al.HP != al.st.HP/2+d.Amount/2 {
		t.Errorf("Drain: %+v, Alex %d", d, al.HP)
	}
	// Poison: 10 bites of 3 %, 1 HP left at least
	ready(al)
	df.cmd("Alex", "1", duelCmd+duelSlot+2)
	land()
	if pb := df.pkt("Bo", "2"); pb[16+29]&dxPoison == 0 {
		t.Errorf("Bo poisoned: % x", pb[16+29])
	}
	bo.HP = bo.st.HP
	for i := 0; i < 22; i++ {
		df.wait(time.Second)
		df.pkt("Bo", "2")
	}
	if want := bo.st.HP - 10*max(1, bo.st.HP*3/100); bo.HP != want {
		t.Errorf("poison: %d left, %d wanted", bo.HP, want)
	}
	// Slow: Bo's bar half as long again
	ready(al)
	df.cmd("Alex", "1", duelCmd+duelSlot+3)
	land()
	if duelATB(bo, df.clock) != duelATB(bo, df.clock.Add(time.Hour))*2 {
		t.Errorf("slow: %v", duelATB(bo, df.clock))
	}
	// Bo: Silence on Alex (no spells), Haste ends his slow, Regen, Dispel
	ready(bo)
	df.cmd("Bo", "2", duelCmd+duelSlot+0)
	land()
	ready(al)
	if err := df.cmd("Alex", "1", duelCmd+duelSlot+0); err == nil {
		t.Error("a spell while silenced")
	}
	ready(bo)
	df.cmd("Bo", "2", duelCmd+duelSlot+1)
	land()
	if !bo.slow.IsZero() || duelATB(bo, df.clock) != duelATB(bo, df.clock.Add(time.Hour))/2 {
		t.Errorf("haste: %v", duelATB(bo, df.clock))
	}
	ready(bo)
	bo.HP = 10
	df.cmd("Bo", "2", duelCmd+duelSlot+2)
	land()
	for i := 0; i < 4; i++ {
		df.wait(time.Second)
		df.pkt("Bo", "2")
	}
	if bo.HP != 10+2*max(1, bo.st.HP*2/100) {
		t.Errorf("regen: %d", bo.HP)
	}
	al.reflect, al.protect, al.shell = df.clock.Add(time.Minute), df.clock.Add(time.Minute), df.clock.Add(time.Minute)
	ready(bo)
	df.cmd("Bo", "2", duelCmd+duelSlot+3)
	land()
	if al.reflect.After(df.clock) || al.protect.After(df.clock) || al.shell.After(df.clock) {
		t.Error("Dispel left a shield")
	}
	// Alex's Drain on Bo's Reflect: Alex loses, Bo heals
	al.silence, bo.regen = time.Time{}, time.Time{} // (no mending in between)
	bo.reflect = df.clock.Add(time.Minute)
	ready(al)
	al.HP, bo.HP = al.st.HP, bo.st.HP/2
	df.cmd("Alex", "1", duelCmd+duelSlot+1)
	land()
	if d := m.deeds[len(m.deeds)-1]; d.Flags&dfReflected == 0 || al.HP != al.st.HP-d.Amount || bo.HP != bo.st.HP/2+d.Amount/2 {
		t.Errorf("Drain sent back: %+v, Alex %d, Bo %d", d, al.HP, bo.HP)
	}
	// Life: not for a duel
	a.mu.Lock()
	a.record("Cy").Spells = nil
	a.mu.Unlock()
	if p := df.pkt("Cy", "3"); p[340+3] != spLife || p[336+3] != 255 {
		t.Errorf("Cy's Life: % x", p[336:344])
	}
}

// spellBot: duelBot with the worn spells (ROADMAP E7): Cure or Regen when
// low, Haste when not hasted, Dispel on the other's shields, Poison, Slow
// and Silence when the other has none, the best damage spell when magic is
// the better; else duelBot's choice.
func spellBot(h *duelHall, m *duelMatch, i int, now time.Time, rng *rand.Rand, think map[int]time.Time) {
	d, o := m.side[i], m.side[1-i]
	if d.cast >= 0 || now.Before(d.Ready) {
		delete(think, i)
		return
	}
	at, ok := think[i]
	if !ok {
		think[i] = now.Add(time.Duration(300+rng.Intn(900)) * time.Millisecond)
		return
	}
	if now.Before(at) {
		return
	}
	place := func(k int) int { // its place, -1 not worn or not enough MP
		for s, w := range d.spells {
			if w == k && d.MP >= duelCmdCost(duelSpellCmd(k), d.st.Level) {
				return s
			}
		}
		return -1
	}
	try := func(k int) bool {
		if s := place(k); s >= 0 && !now.Before(d.silence) {
			if _, err := h.act(m, i, duelSlot+s, now); err == nil {
				delete(think, i)
				return true
			}
		}
		return false
	}
	switch {
	case d.HP < d.st.HP*35/100 && try(spCure):
		return
	case d.HP < d.st.HP*60/100 && !now.Before(d.regen) && try(spRegen):
		return
	case !now.Before(d.haste) && rng.Intn(2) == 0 && try(spHaste):
		return
	case (now.Before(o.reflect) || now.Before(o.protect) || now.Before(o.shell) || now.Before(o.haste)) && rng.Intn(2) == 0 && try(spDispel):
		return
	case !now.Before(o.poison) && rng.Intn(2) == 0 && try(spPoison):
		return
	case !now.Before(o.slow) && rng.Intn(2) == 0 && try(spSlow):
		return
	case !now.Before(o.silence) && lastKind(m, 1-i) >= dkFire && rng.Intn(2) == 0 && try(spSilence):
		return
	}
	magic := magicDamage(d.st.Level, d.st.Mag, spellPower(d.st.Level))*spellScale(d.st.Level)*defFactor(o.st.MDef) >
		physDamage(d.st.Level, d.st.Str, d.st.WP)*duelScale(d.st.Level)*defFactor(o.st.Def)
	if magic && rng.Intn(3) > 0 && !now.Before(o.reflect) {
		for _, k := range []int{spHoly, spDrain, spFire, spIce, spBolt} {
			if try(k) {
				return
			}
		}
	}
	duelBot(h, m, i, now, rng, think)
}

// TestSpellDuelPace: duels between four sets of spells (the default; Holy,
// Drain, Cure, Fire; Poison, Slow, Fire, Cure; Haste, Regen, Dispel, Fire), each played by spellBot, on levels 5, 20 and 50, Cael against
// Veyra and the other way: about 45 s to 3 min, and no set far ahead (each
// one's wins 30-70 %). NP_DUEL_SIM=1 shows the numbers.
func TestSpellDuelPace(t *testing.T) {
	sets := [][]string{{"fire", "ice", "cure", "life"}, {"holy", "drain", "cure", "fire"}, {"poison", "slow", "fire", "cure"}, {"haste", "regen", "dispel", "fire"}}
	names := []string{"default", "power", "hex", "tempo"}
	runs := 8
	if os.Getenv("NP_DUEL_SIM") != "" {
		runs = 16
	}
	for _, level := range []int{5, 20, 50} {
		wins, games := make([]int, len(sets)), make([]int, len(sets))
		var total time.Duration
		n := 0
		for a := range sets {
			for b := range sets {
				if a == b {
					continue
				}
				for k := 0; k < runs; k++ {
					df := newDuelFixture(t)
					df.h.rng = rand.New(rand.NewSource(int64(1000*level + 100*a + 10*b + k)))
					for j, p := range []struct {
						n   string
						set int
					}{{"Alex", a}, {"Bo", b}} {
						df.arm.setLevel(p.n, level)
						df.arm.mu.Lock()
						r := df.arm.record(p.n)
						r.Hero = (j + k) % 2 // Cael and Veyra in turn
						if r.Hero == 1 {
							r.Gear = [slotCount]string{"staff", "tunic", "trinket"}
						}
						r.Spells = sets[p.set]
						for _, id := range sets[p.set] {
							r.Owned = append(r.Owned, "spell-"+id)
						}
						df.arm.mu.Unlock()
					}
					df.start()
					m := df.h.vis["Alex@1"].match
					rng := rand.New(rand.NewSource(int64(k + 7*a + 13*b + level)))
					think := map[int]time.Time{}
					for !m.over {
						df.wait(100 * time.Millisecond)
						df.h.mu.Lock()
						df.h.step(m, df.clock)
						if !m.over {
							spellBot(df.h, m, 0, df.clock, rng, think)
							spellBot(df.h, m, 1, df.clock, rng, think)
						}
						df.h.mu.Unlock()
					}
					total += m.ended.Sub(m.start)
					n++
					games[a]++
					games[b]++
					switch m.winner {
					case 0:
						wins[a]++
					case 1:
						wins[b]++
					}
				}
			}
		}
		avg := total / time.Duration(n)
		line := fmt.Sprintf("level %d: %v a duel; wins", level, avg.Round(time.Second))
		for s := range sets {
			line += fmt.Sprintf(" %s %d/%d", names[s], wins[s], games[s])
		}
		if os.Getenv("NP_DUEL_SIM") != "" {
			t.Log(line)
		}
		if avg < 45*time.Second || avg > 3*time.Minute {
			t.Error("the pace: " + line)
		}
		for s := range sets {
			if r := float64(wins[s]) / float64(games[s]); r < 0.3 || r > 0.7 {
				t.Errorf("%s wins %.0f %%: %s", names[s], 100*r, line)
			}
		}
	}
}
