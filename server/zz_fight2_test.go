package main

import (
	"encoding/binary"
	"fmt"
	"os"
	"testing"
	"time"
)

// TestZZFight2 (FIGHT_OUT=dir): the program as a ROM, its parts as their
// channels' files (tools/bsx_mesen/prog.lua PARTS) and a fight's packets
// q0.bin... to play in Mesen. FIGHT_BOSS picks the look, FIGHT_MECH the
// mechanics (default seraph: its three phases).
func TestZZFight2(t *testing.T) {
	out := os.Getenv("FIGHT_OUT")
	if out == "" {
		t.Skip()
	}
	dir := t.TempDir()
	b := newBoss(dir)
	arm := newArmory(dir)
	b.arm = arm
	clock := time.Date(2026, 11, 22, 23, 0, 0, 0, time.Local)
	b.now = func() time.Time { return clock }
	if os.Getenv("FIGHT_MECH") == "wardrobe" { // the wardrobe: no boss, Mesen as Veyra in red
		arm.give("Mesen", 300)
		arm.setLevel("Mesen", 15)
		x := newBattle(b, arm)
		x.now = b.now
		x.packet("Mesen", "1")
		x.command("Mesen@1", "Mesen", battleLook+1*4+3)
		arm.mu.Lock()            // the great axe, +1, worn (the armory's page: a step to buy); Holy and
		r := arm.record("Mesen") // Drain theirs, Holy worn with Fire, Cure and Life
		r.Owned = append(r.Owned, "greataxe", "spell-holy", "spell-drain")
		r.Refine = map[string]int{"greataxe": 1}
		r.Spells = []string{"fire", "holy", "cure", "life"}
		arm.mu.Unlock()
		x.command("Mesen@1", "Mesen", battleEquip+arm.item("greataxe"))
		for i := 0; i <= 16; i++ {
			os.WriteFile(fmt.Sprintf("%s/q%d.bin", out, i), x.packet("Mesen", "1"), 0o644)
		}
		fightROM(t, out, &battleDoc{Name: "Armory", Title: "Armory", Gear: arm.catalog()}, clock)
		return
	}
	name := map[string]string{"abyssal": "The Abyssal Maw", "warden": "Iron Warden"}[os.Getenv("FIGHT_MECH")]
	if name == "" {
		name = "Seraph Vorn the Fallen"
	}
	b.set(name, 600, clock, 1, nil)
	if p := os.Getenv("FIGHT_MUSIC"); p != "" { // its battle music (an MP3): the packet's flag and mark
		data, err := os.ReadFile(p)
		if err != nil || b.setMusic(data) != nil {
			t.Fatalf("FIGHT_MUSIC: %v", err)
		}
	}
	b.setFight(2, cmdFire)
	b.setLevels(8, 0) // (above the players' 5: the victory brings a level)
	mech := os.Getenv("FIGHT_MECH")
	if mech == "" {
		mech = "seraph"
	}
	if mech == "spells" { // the spells (ROADMAP E7) on the seraph
		b.setMech("seraph")
	} else {
		b.setMech(mech)
	}
	arm.give("Mesen", 80)
	x := newBattle(b, arm)
	x.now = b.now
	arenas := os.Getenv("FIGHT_ARENAS") != "" // each boss on its own arena, fetched by the program (the packet's channels)
	var fast *fastStore
	if arenas {
		fast = newFastStore()
		x.fast = fast
	}
	clock = clock.Add(-time.Hour) // qc: an hour before it comes, the armory
	os.WriteFile(out+"/qc.bin", x.packet("Mesen", "1"), 0o644)
	clock = clock.Add(time.Hour)
	n := 0
	pkt := func() {
		x.packet("Bo", "2")
		x.packet("Cy", "3")
		os.WriteFile(fmt.Sprintf("%s/q%d.bin", out, n), x.packet("Mesen", "1"), 0o644)
		n++
	}
	ready := func(v string) {
		f := x.f[v]
		f.Ready, f.MP = clock, f.st.MP
	}
	force := func(name string) { // the boss does this move now
		e, _, _ := b.snapshot()
		d := b.defOf(e)
		p := &d.Phases[x.phase]
		x.bossDo(e, d, p, x.up(clock), clock, p.move(name))
	}
	x.packet("Mesen", "1")
	for i, v := range []string{"Bo@2", "Cy@3"} { // Bo and Cy in the fight, as Cael in green and Cael in steel
		name := v[:2]
		x.packet(name, v[3:])
		x.command(v, name, battleLook+2+i)
		x.command(v, name, battleEnter)
	}
	switch mech {
	case "spells": // each wears four: Mesen Holy, Drain, Haste, Cure; Bo Poison, Slow; Cy Silence, Regen, Dispel
		arm.mu.Lock()
		for _, w := range []struct {
			n     string
			worn  []string
			owned []string
		}{
			{"Mesen", []string{"holy", "drain", "haste", "cure"}, []string{"holy", "drain", "haste"}},
			{"Bo", []string{"poison", "slow", "fire", "cure"}, []string{"poison", "slow"}},
			{"Cy", []string{"silence", "regen", "dispel", "life"}, []string{"silence", "regen", "dispel"}},
		} {
			r := arm.record(w.n)
			r.Spells = w.worn
			for _, o := range w.owned {
				r.Owned = append(r.Owned, "spell-"+o)
			}
		}
		arm.mu.Unlock()
		act := func(v string, cmd, target int) {
			ready(v)
			if _, err := x.act(v, v[:len(v)-2], cmd, target); err != nil {
				t.Fatalf("%s %d: %v", v, cmd, err)
			}
		}
		pkt() // q0: Mesen in the armory
		x.command("Mesen@1", "Mesen", battleEnter)
		ready("Mesen@1")
		pkt()                        // q1: in the fight, ready: the Magic menu
		act("Bo@2", cmdSlot+0, 7)    // Poison on the seraph
		pkt()                        // q2
		act("Mesen@1", cmdSlot+0, 7) // Holy
		pkt()                        // q3
		act("Bo@2", cmdSlot+1, 7)    // Slow
		pkt()                        // q4
		act("Cy@3", cmdSlot+0, 7)    // Silence: all three on it
		pkt()                        // q5
		act("Mesen@1", cmdSlot+1, 7) // Drain
		pkt()                        // q6
		act("Cy@3", cmdSlot+1, 1)    // Regen on a friend
		pkt()                        // q7
		act("Mesen@1", cmdSlot+2, 1) // Haste on Bo
		pkt()                        // q8
		act("Cy@3", cmdSlot+2, 7)    // Dispel
		pkt()                        // q9
		ready("Mesen@1")
		pkt() // q10: Mesen ready again
	case "rush": // a rush: the seraph falls, the abyssal comes, falls, the seraph again; the victory
		b.setMech("seraph")
		b.setRush([]string{"abyssal", "seraph"})
		pkt() // q0: Mesen in the armory
		x.command("Mesen@1", "Mesen", battleEnter)
		pkt() // q1: in the fight
		e, _, _ := b.snapshot()
		b.damage("Server", e.Left-1)
		ready("Mesen@1")
		x.act("Mesen@1", "Mesen", cmdAttack, 7)
		pkt() // q2: the seraph falls; the abyssal next
		for i := 0; i < 4; i++ {
			clock = clock.Add(3 * time.Second)
			pkt() // q3-q6: the abyssal (its part comes meanwhile)
		}
		ready("Mesen@1")
		x.act("Mesen@1", "Mesen", cmdFire, 7)
		pkt() // q7: a blow on the abyssal
		e, _, _ = b.snapshot()
		b.damage("Server", e.Left-1)
		ready("Mesen@1")
		x.act("Mesen@1", "Mesen", cmdAttack, 7)
		pkt() // q8: the abyssal falls; the seraph next
		for i := 0; i < 4; i++ {
			clock = clock.Add(3 * time.Second)
			pkt() // q9-q12
		}
		e, _, _ = b.snapshot()
		b.damage("Server", e.Left-1)
		ready("Mesen@1")
		x.act("Mesen@1", "Mesen", cmdAttack, 7)
		pkt() // q13: the rush won
		for n <= 16 {
			pkt()
		}
		e, _, _ = b.snapshot()
		rd := &battleDoc{Name: "Seraph", Boss: bossArt("seraph"), Gear: arm.catalog(), Stages: [][]byte{bossArt("seraph"), bossArt("abyssal"), bossArt("seraph")}}
		if !arenas {
			fightROM(t, out, rd, clock)
			return
		}
		rd.Scene = artFile("scene_seraph.bin") // (the first boss's arena; the next ones' by the packets' channels)
		fightROMWith(t, out, rd, clock, fast)
		fast.mu.Lock()
		for ch, g := range fast.byLCI {
			os.WriteFile(fmt.Sprintf("%s/part_%04x.bin", out, ch), g.block(int(ch-g.base)), 0o644)
		}
		fast.mu.Unlock()
		t.Logf("%d packets, %s, stage %d", n, e.Done, e.Stage)
		return
	case "abyssal": // its coils: aimed at, broken; the pearl found
		for _, n := range []string{"Bo", "Cy"} {
			r := arm.record(n)
			r.Owned = append(r.Owned, "deeppearl")
		}
		pkt() // q0: Mesen in the armory
		x.command("Mesen@1", "Mesen", battleEnter)
		pkt() // q1: in the fight
		e, _, _ := b.snapshot()
		b.damage("Server", e.Left-e.HP*54/100)
		clock = clock.Add(time.Second)
		ready("Mesen@1")
		pkt() // q2: phase 2, the coils rise; Mesen ready
		ready("Bo@2")
		x.act("Bo@2", "Bo", cmdBolt, 4) // the left coil: weak to bolt
		pkt()                           // q3
		ready("Cy@3")
		x.act("Cy@3", "Cy", cmdFire, 5) // the right coil: weak to fire
		pkt()                           // q4
		x.parts[0] = 1
		ready("Mesen@1")
		x.act("Mesen@1", "Mesen", cmdAttack, 4)
		pkt() // q5: the left coil breaks
		force("Ink Cloud")
		pkt() // q6: blind on all
		e, _, _ = b.snapshot()
		b.damage("Server", e.Left-8)
		ready("Mesen@1")
		x.act("Mesen@1", "Mesen", cmdFire, 7)
		ready("Bo@2")
		x.act("Bo@2", "Bo", cmdBolt, 7)
		pkt() // q7: victory, the pearl
	default:
		pkt() // q0: Mesen in the armory
		x.command("Mesen@1", "Mesen", battleBuy+arm.item("frostlance"))
		pkt() // q1: bought the Frostlance
		x.command("Mesen@1", "Mesen", battleEnter)
		pkt() // q2: in the fight
		ready("Mesen@1")
		x.act("Mesen@1", "Mesen", cmdAttack, 7) // an ice blow: weak
		pkt()                                   // q3
		ready("Bo@2")
		x.act("Bo@2", "Bo", cmdFire, 7) // absorbed
		pkt()                           // q4
		force("Gather Light")
		pkt() // q5: charging
		ready("Cy@3")
		x.act("Cy@3", "Cy", cmdIce, 7)
		ready("Bo@2")
		x.act("Bo@2", "Bo", cmdBolt, 7) // a combo
		ready("Mesen@1")
		x.act("Mesen@1", "Mesen", cmdAttack, 7)
		pkt() // q6: staggered?
		force("Judgement")
		pkt() // q7: Mesen marked
		ready("Mesen@1")
		x.act("Mesen@1", "Mesen", cmdGuard, 7)
		pkt() // q8: guarded
		e, _, _ := b.snapshot()
		b.damage("Server", e.Left-e.HP*58/100)
		clock = clock.Add(time.Second)
		pkt() // q9: phase 2, Ascended
		force("Radiance")
		pkt() // q10: barrier vs magic
		force("Hush")
		pkt() // q11: silence on all
		ready("Mesen@1")
		x.act("Mesen@1", "Mesen", cmdScope, 7)
		pkt() // q12: a secret
		ready("Mesen@1")
		x.act("Mesen@1", "Mesen", cmdAttack, 7)
		pkt() // q13
		e, _, _ = b.snapshot()
		b.damage("Server", e.Left-e.HP*24/100)
		clock = clock.Add(time.Second)
		pkt() // q14: phase 3, Fallen
		force("Execution")
		cy := x.f["Cy@3"]
		cy.HP = 0
		x.downs(x.up(clock), clock)
		ready("Mesen@1")
		pkt() // q15: Cy knocked out, Mesen ready (a Phoenix Down for Cy)
		e, _, _ = b.snapshot()
		b.damage("Server", e.Left-8)
		ready("Mesen@1")
		x.act("Mesen@1", "Mesen", cmdAttack, 7)
		ready("Mesen@1")
		x.act("Mesen@1", "Mesen", cmdAttack, 7)
		pkt() // q16: victory
	}
	art := os.Getenv("FIGHT_BOSS")
	if art == "" {
		art = mech
		if mech == "spells" {
			art = "seraph"
		}
	}
	d := &battleDoc{Name: "Seraph", Boss: bossArt(art), Gear: arm.catalog()}
	if os.Getenv("FIGHT_SCENE") == "space" { // the built-in starfield
		d.Scene = artFile("scene_space.bin")
	} else if p := os.Getenv("FIGHT_SCENE"); p != "" { // a part ("NPS1": an arena), else own art (bsx_bossart.go)
		raw, _ := os.ReadFile(p)
		if sceneValid(raw) {
			d.Scene = raw
		} else {
			var err error
			if d.Scene, err = sceneFrom(raw, artFile("scene.bin")); err != nil {
				t.Fatal(err)
			}
		}
	}
	if p := os.Getenv("FIGHT_IDLE"); p != "" {
		idle, _ := os.ReadFile(p)
		att, _ := os.ReadFile(os.Getenv("FIGHT_ATTACK"))
		var err error
		if d.Boss, err = bossFramesFrom(idle, att); err != nil {
			t.Fatal(err)
		}
	}
	if arenas {
		d.Scene = artFile("scene_seraph.bin") // (the first boss's)
		fightROMWith(t, out, d, clock, fast)
		fast.mu.Lock()
		for ch, g := range fast.byLCI {
			os.WriteFile(fmt.Sprintf("%s/part_%04x.bin", out, ch), g.block(int(ch-g.base)), 0o644)
		}
		fast.mu.Unlock()
	} else {
		fightROM(t, out, d, clock)
	}
	t.Logf("%d packets", n)
}

// fightROM: the program as a ROM and its parts as their channels' files.
func fightROM(t *testing.T, out string, d *battleDoc, clock time.Time) {
	fightROMWith(t, out, d, clock, newFastStore())
}

// fightROMWith: as fightROM, its parts in fast (with the fight's own channels).
func fightROMWith(t *testing.T, out string, d *battleDoc, clock time.Time, fast *fastStore) {
	parts, _ := battleFile(d, clock, fast)
	img := make([]byte, 0x8000)
	for _, p := range parts {
		copy(img[p.Off:], p.Data)
	}
	os.WriteFile(out+"/fight3.sfc", img, 0o644)
	base := binary.LittleEndian.Uint16(img[battleDocOff+4:])
	for i := uint16(0); i < uint16(img[battleDocOff+6]); i++ {
		os.WriteFile(fmt.Sprintf("%s/part_%04x.bin", out, base+i), fast.get(base+i), 0o644)
	}
}
