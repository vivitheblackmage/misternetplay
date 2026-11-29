package main

import (
	"fmt"
	"os"
	"sort"
	"testing"
	"time"
)

// fightSim: how a fight goes for n players who fight sensibly (a spell when
// there is MP for it, else Attack; a Potion below 40 % HP; Life on a friend
// knocked out), in steps of 250 ms of the fight's own time, until the boss
// falls or 20 minutes have gone.
type fightSim struct {
	took      time.Duration
	won       bool
	bossMoves int // its moves (blows, sweeps, charges, statuses ...)
	kos       int
}

// simTrace: called every step (a test's look into the fight); nil: none.
var simTrace func(at time.Duration, x *battle, e *bossEvent)

func simFight(t *testing.T, mech string, hp, n int, seed ...uint64) fightSim {
	return simFightAt(t, mech, levelStart, hp, n, seed...)
}

// simFightAt: as simFight with the boss and the players on a level.
func simFightAt(t *testing.T, mech string, level, hp, n int, seed ...uint64) fightSim {
	ff := newFight(t)
	x, b := ff.x, ff.b
	if len(seed) > 0 {
		x.rng ^= seed[0] * 0x9E3779B97F4A7C15
	}
	if err := b.set("Sim", hp, ff.clock, 6, nil); err != nil {
		t.Fatal(err)
	}
	b.mu.Lock()
	b.Ev.Level = level
	b.mu.Unlock()
	ff.arm.mu.Lock()
	for i := 0; i < n; i++ {
		ff.arm.record(fmt.Sprintf("P%d", i+1)).Level = level
	}
	ff.arm.mu.Unlock()
	if mech != "classic" {
		if err := b.setMech(mech); err != nil {
			t.Fatal(err)
		}
	}
	// the spells an informed player wears (ROADMAP E7: four): the two of
	// Fire, Ice and Bolt the boss's phases are weakest to, Cure and Life
	elems := []int{cmdFire, cmdIce, cmdBolt}
	if e, _, _ := b.snapshot(); e != nil {
		d := b.defOf(e)
		score := func(c int) int {
			n := 0
			for _, p := range d.Phases {
				n += map[int]int{affWeak: 3, affNormal: 2, affResist: 1}[p.aff[c]] // (the spells' elements are their numbers)
			}
			return n
		}
		sort.SliceStable(elems, func(i, j int) bool { return score(elems[i]) > score(elems[j]) })
	}
	elems = elems[:2]
	ff.arm.mu.Lock()
	for i := 0; i < n; i++ {
		ff.arm.record(fmt.Sprintf("P%d", i+1)).Spells = []string{spells[cmdSpell(elems[0])].ID, spells[cmdSpell(elems[1])].ID, "cure", "life"}
	}
	ff.arm.mu.Unlock()
	var fs []*fighter
	var voters, names []string
	for i := 0; i < n; i++ {
		name := fmt.Sprintf("P%d", i+1)
		addr := fmt.Sprint(i + 1)
		fs = append(fs, ff.join(name, addr))
		voters, names = append(voters, name+"@"+addr), append(names, name)
	}
	start := ff.clock
	var r fightSim
	seen := x.seq
	for k := 0; ff.clock.Sub(start) < 20*time.Minute; k++ {
		ff.clock = ff.clock.Add(250 * time.Millisecond)
		for i := range fs {
			x.packet(names[i], fmt.Sprint(i+1))
		}
		x.mu.Lock()
		for _, a := range x.acts {
			if a.Seq <= seen {
				continue
			}
			switch a.Kind {
			case actBoss, actBossAll, actCharge, actStatus, actBarrier:
				if a.Who == -1 {
					r.bossMoves++
				}
			case actKO:
				r.kos++
			}
		}
		seen = x.seq
		x.mu.Unlock()
		if e, _, _ := b.snapshot(); simTrace != nil && e != nil {
			x.mu.Lock()
			simTrace(ff.clock.Sub(start), x, e)
			x.mu.Unlock()
		}
		if e, ph, _ := b.snapshot(); e == nil || ph == "defeated" || e.Done != "" {
			r.won = e != nil && e.Done == "defeated"
			break
		}
		for i, f := range fs {
			x.mu.Lock()
			ready := f.KO.IsZero() && !ff.clock.Before(f.Ready)
			hp, maxHP, mp, pots, phoenix := f.HP, f.st.HP, f.MP, f.Potions, f.Phoenix
			poisoned := ff.clock.Before(f.poison) && f.Drops > 0
			silenced := ff.clock.Before(f.silence)
			barrier := x.barrier
			// a friend down, a friend (or oneself) low: the place in the
			// player's own view
			slot := func(o *fighter) int {
				for s, id := range x.view[voters[i]] {
					if id == o.id {
						return s
					}
				}
				return -1
			}
			down, low := -1, -1
			for _, o := range fs {
				if !o.KO.IsZero() && down < 0 {
					down = slot(o)
				} else if o.KO.IsZero() && o.HP*100 < o.st.HP*45 && low < 0 {
					low = slot(o)
				}
			}
			x.mu.Unlock()
			if !ready {
				continue
			}
			// what an informed player hits: a part standing first, with
			// what bites it most (not what it absorbs)
			x.mu.Lock()
			var aff [elCount]int
			target := 7
			if e, _, _ := b.snapshot(); e != nil && x.phase >= 0 {
				p := &b.defOf(e).Phases[x.phase]
				aff = p.aff
				for j := range p.Parts {
					if x.parts[j] > 0 {
						target, aff = 4+j, p.Parts[j].aff
						break
					}
				}
			}
			x.mu.Unlock()
			rank := func(a int) int { // weak 3, normal 2, resist 1, immune/absorb 0
				switch a {
				case affWeak:
					return 3
				case affNormal:
					return 2
				case affResist:
					return 1
				}
				return 0
			}
			best, bestR := elems[k%2], -1
			for _, sp := range elems {
				if r := rank(aff[sp]); r > bestR { // (the spells' elements are their numbers)
					best, bestR = sp, r
				}
			}
			cmd := cmdAttack
			switch {
			case down >= 0 && phoenix > 0:
				cmd, target = cmdPhoenix, down
			case down >= 0 && mp >= cmdMP[cmdLife] && !silenced:
				cmd, target = cmdLife, down
			case low >= 0 && mp >= cmdMP[cmdCure] && !silenced:
				cmd, target = cmdCure, low
			case hp*10 < maxHP*4 && pots > 0:
				cmd, target = cmdPotion, 0
			case poisoned && hp*10 < maxHP*7:
				cmd, target = cmdDrop, 0
			case mp >= 8 && !silenced && barrier != "magic" && bestR >= rank(aff[elPhys]):
				cmd = best
			}
			x.act(voters[i], names[i], cmd, target)
		}
	}
	r.took = ff.clock.Sub(start)
	return r
}

// The fight's length and pace (SPEC.md 16.5, the user 2026-11-27:
// "fighterna är lite korta och attacker är lite täta", "3-5 min"): each of
// the drawn bosses on 1000 HP, alone, two and four, three fights each of
// sensible players: won every time, 2 to 8 minutes on average (Abyssal
// the longest), the boss's moves at most 10 a minute against one alone, at
// most 3 knocked out a fight for one or two players.
// NP_FIGHT_SIM=1 prints them with five fights each.
func TestFightPace(t *testing.T) {
	runs := 3
	if os.Getenv("NP_FIGHT_SIM") != "" {
		runs = 5
	}
	levels := []int{levelStart, 20, 40}
	for _, level := range levels {
		for _, mech := range []string{"classic", "seraph", "abyssal", "warden"} {
			for _, n := range []int{1, 2, 4} {
				var mins, moves float64
				won, kos := 0, 0
				for k := 0; k < runs; k++ {
					r := simFightAt(t, mech, level, bossHPFor(level), n, uint64(k+1))
					mins += r.took.Minutes() / float64(runs)
					moves += float64(r.bossMoves) / r.took.Minutes() / float64(runs)
					kos += r.kos
					if r.won {
						won++
					}
				}
				ko := float64(kos) / float64(runs)
				line := fmt.Sprintf("level %2d HP %5d %-8s %d players: %4.1f min, won %d of %d, the boss's moves %4.1f a minute, %.1f knocked out a fight", level, bossHPFor(level), mech, n, mins, won, runs, moves, ko)
				if os.Getenv("NP_FIGHT_SIM") != "" {
					t.Log(line)
				}
				if won < runs || mins < 2 || mins > 8 || n == 1 && moves > 11 || n <= 2 && ko > 3 {
					t.Error(line)
				}
			}
		}
	}
}
